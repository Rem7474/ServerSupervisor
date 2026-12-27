# Moteur d'alertes

Ce guide détaille comment une règle d'alerte est évaluée, quand un incident
s'ouvre et se referme, et quels mécanismes existent pour que le bruit reste
gérable en production (hystérésis, cooldown, acquittement, escalade,
corrélation, fenêtres de maintenance).

Le README donne la vue d'ensemble et la liste des endpoints ; ce document
explique le comportement.

---

## 1. Anatomie d'une règle

Une règle relie **une métrique** à **un ou deux seuils**, et décrit ce qui se
passe quand ils sont franchis.

| Champ | Rôle |
|---|---|
| `source_type` | `agent` (métriques d'un hôte), `proxmox` (cluster/nœud/guest), `docker` (conteneurs et projets compose), `synthetic` (sondes uptime / certificats SSL) ou `ups` ([onduleurs](UPS.md#4-alertes)) |
| `target_type` (+ `host_id` / `host_group_id` / `target_tags`) | La cible d'une règle agent : un hôte, tous les hôtes, un groupe d'hôtes ou des tags — voir [§8](#8-ciblage-des-règles-agent--hôte-groupe-tags) |
| `proxmox_scope` / `docker_scope` | La cible d'une règle Proxmox ou Docker. Une règle Docker est forcément rattachée à un hôte ; une règle Proxmox est au niveau cluster |
| `metric` + `operator` | Ce qu'on mesure (`cpu`, `memory`, `status_offline`, …) et la comparaison (`>`, `>=`, `<`, `<=`) |
| `threshold_warn` / `threshold_crit` | Les deux niveaux de sévérité. Les deux sont optionnels, mais au moins un doit être renseigné |
| `threshold_clear_warn` / `threshold_clear_crit` | Seuils de **sortie** (hystérésis) — voir [§2](#2-hystérésis--pourquoi-deux-jeux-de-seuils) |
| `duration_seconds` | Durée pendant laquelle la condition doit tenir avant de déclencher — voir [ci-dessous](#ce-que-fait-duration_seconds) |
| `baseline_window_seconds` | Uniquement pour `bandwidth_vs_rolling_avg` : fenêtre de moyenne glissante (1h / 6h / 24h) |
| `actions` | Canaux de notification, cooldown, escalade, commande à déclencher — voir [§4](#4-notifications) |
| `enabled` | Une règle désactivée n'est pas évaluée du tout |

Les métriques réellement disponibles ne sont pas une liste figée dans la doc :
elles dépendent de ce que la source sait produire, et sont exposées par
`GET /api/v1/alert-rules/capabilities/{agent,proxmox,synthetic,docker,ups}` —
c'est ce que le formulaire de création utilise pour peupler ses menus.

**Cadence.** Le job `alert-eval` évalue toutes les règles **toutes les 60
secondes**, dès qu'un onduleur change d'état, plus une passe immédiate au démarrage du serveur (pour que des
incidents restés ouverts après un redémarrage se referment sans attendre le
premier tick).

### Ce que fait `duration_seconds`

La condition doit rester vraie, sans interruption, pendant cette durée avant
que l'incident ne s'ouvre. `0` = dès la première évaluation qui la constate.

- Les règles sont évaluées chaque minute : l'incident s'ouvre à la première
  évaluation qui suit la fin de la durée. Un dépassement qui commence et finit
  entre deux évaluations n'est pas vu.
- Le compte repart de zéro si la valeur repasse sous le seuil, si elle n'est
  pas connue, si l'hôte est en maintenance ou si les seuils de la règle sont
  modifiés. Pour le CPU, la mémoire, le disque, la charge et la température
  CPU, il repart aussi de zéro quand l'hôte est hors ligne : sa dernière mesure
  ne prouve pas que la condition dure.
- Un redémarrage du serveur remet aussi le compte à zéro. Les incidents déjà
  ouverts le restent.
- La durée retarde l'ouverture, jamais la résolution, ni le passage de `warn` à
  `crit` d'un incident déjà ouvert.
- **Tester la règle** compare la valeur du moment aux seuils, sans attendre la
  durée.

Trois cas particuliers :

| Métrique | Effet |
|---|---|
| `status_offline` | La durée est comptée depuis le dernier contact de l'agent, redémarrage du serveur compris |
| Métriques `ups` | La durée est comptée depuis le changement d'état de l'onduleur |
| `proxmox_auth_failures_recent` | Fenêtre dans laquelle les échecs sont comptés (`0` = 10 minutes), sans attente |

## 2. Hystérésis : pourquoi deux jeux de seuils

Une règle « CPU > 80 % » sur une machine qui oscille autour de 80 % ouvrirait
et refermerait un incident à chaque cycle. Les seuils de sortie évitent ça :
l'incident **s'ouvre** au franchissement de `threshold_warn`/`threshold_crit`,
mais ne **se referme** qu'au franchissement de `threshold_clear_*`, réglé plus
bas.

À chaque évaluation :

1. La sévérité est calculée à partir des seuils de déclenchement, `crit` avant
   `warn`.
2. **Si une sévérité est active**, l'incident ouvert prend cette sévérité, dans
   les deux sens. Un incident `crit` dont la valeur redescend dans la zone
   `warn` devient aussitôt un incident `warn`, même si `threshold_clear_crit`
   n'est pas franchi. Ce changement n'envoie pas de nouvelle notification.
3. **Si aucune sévérité n'est active**, l'incident se résout quand la valeur a
   aussi franchi le seuil de sortie de sa sévérité courante
   (`threshold_clear_crit` ou `threshold_clear_warn`). Sans seuil de sortie, il
   se résout immédiatement.

Avec deux niveaux de sévérité, c'est donc surtout `threshold_clear_warn` qui
évite les oscillations : `threshold_clear_crit` ne sert que si la valeur passe
directement de la zone critique à la normale, ou si la règle n'a qu'un seuil
critique.

`status_offline` est le seul cas particulier : pas de seuil du tout, la
sévérité est `crit` si l'hôte est hors ligne, `none` sinon.

## 3. Cycle de vie d'un incident

```
        seuil franchi (pendant duration_seconds)
                        │
                        ▼
                  ┌───────────┐   ack (admin)    ┌──────────────────────┐
                  │  ouvert   │ ───────────────► │ ouvert + acquitté    │
                  └───────────┘                  └──────────────────────┘
                        │                                   │
      seuil de sortie franchi, ou résolution manuelle       │
                        │◄──────────────────────────────────┘
                        ▼
                    ┌────────┐
                    │ résolu │
                    └────────┘
```

- **Acquitter** (`POST /alerts/incidents/:id/ack`, admin) marque l'incident
  « en cours de traitement ». Il reste ouvert — l'acquittement ne le referme
  pas, il **stoppe l'escalade**.
- **Résoudre** (`POST /alerts/incidents/:id/resolve`, admin) le referme à la
  main, sans attendre que la métrique redescende.
- L'acquittement n'a pas de sens une fois l'incident résolu : les deux
  dimensions sont indépendantes, un incident peut être
  ouvert/non-acquitté, ouvert/acquitté, ou résolu.

L'onglet **Vue active** de `/alerts` (onglet par défaut) est la vue « war
room » : uniquement les incidents ouverts, groupés par sévérité et triés du
plus ancien au plus récent.

## 4. Notifications

`actions.channels` liste les canaux à activer pour cette règle :

| Canal | Effet | Configuration requise |
|---|---|---|
| `smtp` | Email | `SMTP_HOST`/`SMTP_FROM` globaux ; `actions.smtp_to` sur la règle, sinon le destinataire global `SMTP_TO` |
| `ntfy` | Push ntfy | `NOTIFY_URL` global fournit le serveur (schéma + hôte) ; `actions.ntfy_topic` surcharge le topic par règle |
| `slack` | Message Slack (webhook entrant) | URL enregistrée dans **Paramètres → Notifications** (`SLACK_WEBHOOK_URL`) |
| `teams` | Carte adaptive Microsoft Teams (webhook entrant Workflows) | URL enregistrée dans **Paramètres → Notifications** (`TEAMS_WEBHOOK_URL`) |
| `discord` | Embed Discord (webhook) | URL enregistrée dans **Paramètres → Notifications** (`DISCORD_WEBHOOK_URL`) |
| `browser` | Notification in-app (WebSocket) **et** Web Push si le navigateur est abonné | Aucune — les clés VAPID sont générées et persistées automatiquement au premier envoi (voir [Notifications](Notifications.md)) |
| `notify` | **Déprécié.** POST JSON brut vers `NOTIFY_URL` | `NOTIFY_URL` |

Un canal dont la destination n'est pas configurée est **journalisé et ignoré**,
il ne fait pas échouer les autres canaux de la même notification. Le Web Push ne délivre
qu'aux comptes **admin** abonnés, quel que soit le rôle ciblé par la règle — voir
[Notifications](Notifications.md#3-portée--qui-reçoit-quoi).

Les canaux `slack`, `teams` et `discord` partagent les mêmes règles :

- L'URL du webhook est un **secret** : stockée côté serveur, jamais renvoyée par l'API (seul un indicateur « configuré » l'est) ni écrite dans les logs. Saisir une nouvelle URL dans la carte « Webhooks de messagerie » remplace l'ancienne ; laisser le champ vide la conserve.
- Seules les URL `https` visant une destination publique sont acceptées : une adresse littérale locale, privée ou link-local, `localhost` ou des identifiants dans l'URL sont refusés à l'enregistrement, et le serveur refuse aussi de se connecter à une adresse locale/privée résolue par DNS. Les redirections ne sont pas suivies, et aucun proxy n'est utilisé. Un serveur compatible Slack hébergé sur le réseau privé n'est donc pas joignable.
- Le bouton **Tester** de la carte envoie un message de test à l'URL enregistrée (`POST /api/v1/settings/test-webhook/{slack|teams|discord}`).
- Comme `smtp` et `ntfy`, ces canaux ne notifient que le déclenchement d'une alerte, pas sa résolution. La résolution n'est signalée que par le Web Push.

### Cooldown et escalade

Deux réglages distincts, souvent confondus :

- **`cooldown`** (secondes) — délai minimum entre deux notifications pour la
  même règle. Empêche le spam quand une condition bat de l'aile. `0` = pas de
  cooldown. Le délai est compté **par règle, tous hôtes confondus** : sur une
  règle qui vise plusieurs hôtes, l'alerte du premier retient la notification
  des suivants. Leurs incidents sont quand même ouverts et visibles.
- **`escalate_after_minutes`** — si > 0, **relance** la notification d'un
  incident toujours ouvert et **non acquitté**, toutes les N minutes. `0`
  (défaut) désactive l'escalade.

Contrairement au cooldown, l'escalade ne supprime jamais la *première*
notification : elle ne fait que répéter une notification non acquittée. Et
elle ne redéclenche **jamais** `command_trigger` — répéter une commande de
remédiation en boucle est une action bien plus risquée que répéter un message.

### Commande déclenchée (`command_trigger`)

Une règle peut dispatcher une commande agent quand elle se déclenche. Le
vocabulaire (module / action / cible) est le même que celui des runbooks et
est validé côté serveur contre une whitelist — voir
[Runbooks-and-Scheduled-Tasks.md](Runbooks-and-Scheduled-Tasks.md).

## 5. Corrélation : éviter la cascade « hôte down »

Quand un hôte tombe, chaque conteneur Docker et chaque guest Proxmox qui en
dépend franchit ses propres seuils. Sans garde-fou, c'est une notification par
règle affectée.

Un incident qui s'ouvre alors qu'un incident `status_offline` /
`heartbeat_timeout` est déjà ouvert sur le même hôte est donc **rattaché** à
celui-ci (`alert_incidents.correlated_with`) au lieu d'émettre sa propre
notification.

Ce qu'il faut en retenir :

- L'incident corrélé est **quand même enregistré** et visible dans l'UI (avec
  une icône de lien) — rien n'est masqué, seule la notification bruyante et le
  `command_trigger` sont supprimés.
- Un incident corrélé n'escalade jamais non plus.
- La corrélation est calculée **une fois, à la création**. Si l'incident
  hôte-down se résout avant, le rattachement n'est pas recalculé.
- Seules les cibles ramenables à un hôte réel sont corrélées : l'hôte
  lui-même (ses autres métriques agent), ses conteneurs et projets compose, et
  le guest Proxmox dont le lien est confirmé. Une sonde synthétique, un
  onduleur ou un scope Proxmox autre qu'un guest n'a pas d'hôte propriétaire
  unique et n'est jamais corrélé.

## 6. Fenêtres de maintenance

Une fenêtre de maintenance suspend les notifications sur une plage horaire —
onglet **Maintenance** de `/alerts`.

| Portée | Qui peut la créer |
|---|---|
| Un hôte (`host_id` renseigné) | Operator+ **sur cet hôte** |
| Tous les hôtes (`host_id` NULL) | **Admin uniquement** — elle rend tout le système silencieux |

Pendant la fenêtre, une cible couverte est **entièrement sautée** : aucun
nouvel incident n'est créé, et un incident déjà ouvert est résolu
silencieusement. La liste des incidents se rafraîchit toujours, mais aucun
canal bruyant (smtp/ntfy/push/navigateur) ni `command_trigger` ne part — une
intervention planifiée produit zéro bruit, dans les deux sens.

> **Limite connue** : une cible qui n'est pas un hôte agent (guest Proxmox,
> conteneur Docker, sonde synthétique) n'existe pas dans la table `hosts` et
> ne peut donc matcher qu'une fenêtre **globale**, jamais une fenêtre par
> hôte. C'est le même compromis que pour les permissions par hôte, pas un
> oubli.

## 7. Modèles de règles

Un modèle (`alert_rule_templates`, onglet **Modèles**) est une recette sans
hôte : nom, métrique, opérateur, seuils, actions. `POST
/alert-rule-templates/:id/apply` avec une liste d'`host_ids` crée **une règle
indépendante par hôte**, par le même chemin de validation qu'une création
manuelle.

Ce n'est **pas** un lien vivant :

- Modifier ou supprimer un modèle ne touche jamais les règles déjà créées.
- L'application n'est pas atomique : l'échec sur un hôte n'empêche pas les
  autres (les erreurs sont renvoyées par hôte).
- Volontairement limité aux métriques agent. Les règles Docker, Proxmox,
  synthétiques et onduleurs ont leur propre portée et ne correspondent pas à
  « appliquer la même recette à N hôtes ».

Le filtrage du sélecteur d'hôtes accepte le nom **ou** un tag d'hôte.

Pour qu'une seule règle suive automatiquement un ensemble d'hôtes (y compris
ceux ajoutés plus tard), une règle ciblant un groupe ou un tag (§8) est plus
adaptée qu'un modèle.

## 8. Ciblage des règles agent : hôte, groupe, tags

Une règle agent choisit ses hôtes par `target_type` :

| `target_type` | Champ associé | Hôtes évalués |
|---|---|---|
| `host` | `host_id` | Cet hôte uniquement |
| `all` | — | Tous les hôtes |
| `group` | `host_group_id` | Les membres actuels du groupe |
| `tag` | `target_tags` | Les hôtes portant **au moins un** des tags |

La cible est résolue **à chaque évaluation** (toutes les 60 s), à partir des
tags courants des hôtes : un hôte qui reçoit un tag entre dans les règles qui
ciblent ce tag ou un groupe qui le contient, sans modifier la règle. Un hôte
qui sort du périmètre (tag retiré, groupe redéfini, règle reciblée) voit ses
incidents ouverts sur cette règle résolus silencieusement, comme pour une
fenêtre de maintenance : pas de notification « résolu », seulement le
rafraîchissement de la liste et une entrée d'audit
`alert_resolved_out_of_scope`.

La suppression d'une règle résout de la même façon ses incidents encore
ouverts, sans notification, avec une entrée d'audit
`alert_resolved_rule_deleted` au nom de l'utilisateur qui supprime.

Les comparaisons de tags ignorent la casse (`Prod` = `prod`).

**Groupes d'hôtes** (Paramètres › Groupes d'hôtes, admin uniquement,
`/api/v1/host-groups`). Un groupe stocke une **règle**, jamais une liste
d'hôtes :

- `tags` + `match_mode` : `all` (l'hôte porte tous les tags) ou `any` (au moins
  un) ;
- `os_contains` (optionnel) : le nom de l'OS de l'hôte doit contenir ce texte
  (par exemple `debian`), en plus des tags. Un filtre d'OS seul suffit à
  définir un groupe ;
- un groupe sans tag ni filtre d'OS est refusé : il ne correspondrait à aucun
  hôte.

Les membres affichés (`member_ids`) sont calculés à la lecture. Un groupe
ciblé par au moins une règle ne peut pas être supprimé : la règle cesserait
d'alerter sans que personne ne le voie. Il faut d'abord changer la cible des
règles concernées.

Les tags se modifient depuis la page d'un hôte (bouton **Modifier**, Operator+
sur cet hôte). Ils sont affichés dans l'en-tête de l'hôte et dans la liste du
tableau de bord, qui permet de filtrer par tag.

**Valeur par défaut.** Une règle agent sans `target_type` cible l'hôte de son
`host_id` (`host`) s'il est renseigné, tous les hôtes (`all`) sinon : un
`POST /api/v1/alert-rules` agent sans `target_type` ni `host_id` crée donc une
règle sur **tous les hôtes**. Pour
cibler un seul hôte, envoyer `host_id` (ou `target_type: "host"` avec
`host_id`).

`target_type` n'accepte que `host`, `all`, `group`, `tag` (et la valeur vide
des règles non agent) ; une règle `group` a toujours un `host_group_id`
(contrainte `chk_alert_rules_target_type`). Les identifiants de groupe sont
des UUID, comparés sans tenir compte de la casse.

Pour une métrique globale, non liée à un hôte, le formulaire ne propose que
la cible « Tous les hôtes ».
Les règles Docker et Proxmox gardent leur propre portée (`docker_scope`,
`proxmox_scope`) et ignorent `target_type`. Les règles synthétiques
(`source_type: "synthetic"`, métriques `uptime_down_count` et
`ssl_min_days_remaining`) sont évaluées une seule fois par règle et ignorent
aussi `target_type`.

Dans la liste des règles, un utilisateur non admin voit « groupe masqué » à la
place du nom du groupe, avec une infobulle qui en donne la raison : la
définition des groupes n'est lisible que par les admins.

## Dépannage

| Symptôme | Cause probable |
|---|---|
| Une règle ne déclenche jamais | `enabled` à faux, ou condition qui ne tient pas sans interruption pendant `duration_seconds` (voir [§1](#ce-que-fait-duration_seconds)) |
| Aucune notification quand un incident passe de `warn` à `crit` | L'incident change de sévérité sans nouvelle notification ; seule l'escalade le relance (voir [§2](#2-hystérésis--pourquoi-deux-jeux-de-seuils)) |
| L'incident s'ouvre et se referme en boucle | Pas de seuil de sortie — renseignez `threshold_clear_warn`/`threshold_clear_crit` nettement en dessous du seuil de déclenchement (voir [§2](#2-hystérésis--pourquoi-deux-jeux-de-seuils)) |
| Incident visible dans l'UI mais aucune notification reçue | Canal non configuré (destination SMTP/ntfy manquante — c'est journalisé côté serveur), cooldown encore actif, incident corrélé à un hôte down, ou fenêtre de maintenance en cours |
| L'escalade ne se déclenche pas | L'incident est acquitté (c'est le but), ou corrélé, ou `escalate_after_minutes` est à 0 |
| Un hôte tombe et je ne reçois qu'une alerte au lieu de dix | Comportement voulu — les incidents fils sont corrélés (voir [§5](#5-corrélation--éviter-la-cascade--hôte-down-)). Ils sont bien enregistrés, marqués d'une icône de lien |
| Modifier un modèle n'a rien changé sur les règles existantes | Voulu — un modèle est un moule, pas un lien vivant (voir [§7](#7-modèles-de-règles)) |
| Une règle sur un guest Proxmox n'est pas couverte par ma fenêtre de maintenance d'hôte | Seule une fenêtre **globale** couvre une cible non-agent (voir [§6](#6-fenêtres-de-maintenance)) |
| Un nouvel hôte n'est pas surveillé par une règle de groupe | Il ne porte pas les tags du groupe, ou son OS ne contient pas le filtre d'OS. L'aperçu « N hôtes correspondent » du formulaire de groupe le montre (voir [§8](#8-ciblage-des-règles-agent--hôte-groupe-tags)) |
| Impossible de supprimer un groupe d'hôtes | Une règle le cible encore : changez la cible de ces règles d'abord |

## Pour aller plus loin

- [Logs.md](Logs.md) : métriques « Logs — <règle> » et « hôte silencieux », fondées sur les logs centralisés
- [README — Alertes](https://github.com/Rem7474/ServerSupervisor/blob/main/README.md#alertes) : liste des endpoints
- [Runbooks-and-Scheduled-Tasks.md](Runbooks-and-Scheduled-Tasks.md) : le
  vocabulaire module/action/cible partagé par `command_trigger`
- [ROADMAP.md](https://github.com/Rem7474/ServerSupervisor/blob/main/ROADMAP.md) : évolutions prévues
