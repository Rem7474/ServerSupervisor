# Webhooks Git et suivi de releases

Deux façons complémentaires de réagir à un événement Git dans
ServerSupervisor : le **suivi de releases** interroge périodiquement une
API de dépôt ou de registre Docker (modèle *pull*), tandis qu'un **webhook
Git** est appelé directement par votre plateforme Git à chaque push/tag
(modèle *push*, temps réel). Les deux peuvent, optionnellement, déclencher
la même chose côté agent : une [tâche custom](https://github.com/Rem7474/ServerSupervisor/blob/main/README.md#tâches-custom-tasksyaml)
déclarée dans `tasks.yaml`.

---

## 1. Suivi de releases (Release Trackers)

Dashboard → **Git / Automatisation** → onglet **Suivi de versions**.

### 1.1 Tracker Git (GitHub / GitLab / Gitea)

| Champ | Valeur |
|---|---|
| Nom | Libre |
| Provider | `github` (défaut) / `gitlab` / `gitea` |
| URL de l'instance / Token d'accès | `gitlab` et `gitea` uniquement, voir ci-dessous |
| Dépôt | `owner` + `repo` (deux champs séparés) |
| Déclencher une tâche lors d'une mise à jour | Décoché = **surveillance seule**, enregistre juste la nouvelle version détectée. Coché = exécute une tâche `tasks.yaml` sur l'hôte choisi |
| Cooldown (heures) | `0`–`168`, délai avant de redéclencher après détection |

**Instance auto-hébergée (GitLab / Gitea / Forgejo)** — pour `gitlab` et
`gitea`, deux champs supplémentaires apparaissent :

| Champ | Valeur |
|---|---|
| URL de l'instance | Racine de l'instance, sous-chemin accepté (`https://git.example.lan`, `https://example.com/gitlab`). Vide = instance publique (`gitlab.com` / `codeberg.org`). Stockée sans `/` final |
| Token d'accès | Optionnel (dépôts privés). Envoyé en `PRIVATE-TOKEN` (GitLab) ou `Authorization: token` (Gitea). Écriture seule : l'API n'expose que `has_git_token`; laisser le champ vide à l'édition conserve le token, la case « Supprimer le token enregistré » l'efface |

Le token est propre au tracker et n'est jamais envoyé qu'à l'instance
configurée. `GITHUB_TOKEN` (variable serveur, rate limit 60 → 5000 req/h) ne
sert que pour GitHub; sans lui GitHub reste utilisable en anonyme. Le champ
« Dépôt Git lié » d'un tracker Docker accepte les mêmes champs.

Les releases sont lues via `/api/v4/projects/:id/releases` (GitLab) et
`/api/v1/repos/:owner/:repo/releases` (Gitea); sans release, le tag le plus
récent est utilisé. Le propriétaire peut être un sous-groupe GitLab
(`groupe/sous-groupe`).

**Politique réseau de l'URL d'instance** : les instances sur réseau privé
(RFC 1918, ULA) sont autorisées, puisqu'une instance auto-hébergée est
typiquement sur le LAN. Sont refusés : tout schéma autre que `http`/`https`,
les identifiants intégrés à l'URL, query string et fragment,
`localhost`, les adresses loopback, lien-local (dont `169.254.169.254`),
non spécifiées et multicast. La vérification porte sur l'URL saisie puis sur
chaque adresse résolue à la connexion (résolution DNS comprise); les
redirections HTTP ne sont pas suivies et aucun proxy d'environnement n'est
utilisé. Une instance qui tourne sur la même machine que le serveur doit être
jointe par son adresse LAN, pas par `localhost`.

### 1.2 Tracker Docker (registre d'images)

| Champ | Valeur |
|---|---|
| Hôte | L'hôte sur lequel tourne le conteneur à suivre |
| Conteneur | Un conteneur en cours d'exécution sur cet hôte. L'image et le tag surveillés en sont déduits |
| Registre privé | Optionnel. Les identifiants se gèrent dans **Paramètres** ; à la vérification, ceux qui servent sont retrouvés d'après l'hôte du registre de l'image |
| Dépôt Git lié | Optionnel et informatif : affiche les notes de version à côté de l'historique des digests. La détection reste fondée sur le registre |
| Déclencher une tâche lors d'une mise à jour | Idem — décoché = surveillance seule |
| Mode | **Compose (natif)** ou **Tâche (`tasks.yaml`)** |

**Mode Compose** — `pull` + `up -d` directement dispatchés à l'agent, sans
script à écrire :

| Champ | Rôle |
|---|---|
| Hôte cible + Projet compose | Requis (contrainte en base : les deux ou aucun) |
| Service | Optionnel — vide = tout le projet |
| Healthcheck (s) | `0`–`3600` |
| Rollback si échec / unhealthy | Revert automatique si le healthcheck échoue |
| Nettoyer les images orphelines | `docker image prune` ciblé après mise à jour |
| Pré/post-update task | Deux hooks `tasks.yaml` optionnels autour du déploiement |
| Réconcilier automatiquement en cas de dérive | Voir [§1.3](#13-réconciliation-de-dérive-mode-compose) |

**Mode Tâche** — comme un tracker Git avec dispatch : exécute une tâche
`tasks.yaml` de votre choix sur l'hôte cible.

**Import groupé** : `POST /api/v1/release-trackers/bulk` accepte jusqu'à
100 trackers Docker en un seul appel (utilisé par l'UI "détecter les
conteneurs suivables" — chaque entrée est validée indépendamment, le
résultat liste succès/erreurs par item).

### 1.3 Réconciliation de dérive (mode Compose)

Si `reconcile_drift` est activé, la vérification ne se limite pas à « y a-t-il
une nouvelle image en amont ? » : quand l'image du registre est inchangée mais
qu'aucun conteneur suivi ne l'exécute (modification manuelle, échec silencieux,
rollback externe…), le serveur envoie de nouveau `compose_pull` + `up -d` pour
ramener le déploiement en conformité. Désactivé par défaut ; sans cette option,
une dérive est seulement signalée sur le tracker.

Quand une nouvelle image est détectée et que l'hôte l'exécute déjà, rien n'est
envoyé. Un déclenchement manuel déploie toujours.

### 1.4 Versions et états affichés

Les tableaux Docker comparent l'image exécutée à l'image publiée sous le même
tag, y compris pour les tags mouvants comme `latest` :

| État | Signification |
|---|---|
| À jour | Le conteneur exécute l'image publiée |
| Mise à jour disponible | Une autre image est publiée, avec une autre version, ou sans version comparable sur un tag mouvant |
| Image reconstruite | Une autre image est publiée sous la même version, ou sous un tag fixe sans version comparable |
| Version inconnue | La comparaison n'est pas possible ; l'infobulle en donne la raison quand elle est connue |

La version affichée vient, dans l'ordre : de la variable de version que
l'application déclare dans son image, de son label OCI (sauf s'il vient de
l'image de base), d'un tag de version qui désigne la même image dans le
registre, puis du tag du conteneur s'il est complet. Quand rien ne la donne,
la date de l'image est affichée. Une image construite sur la machine n'est pas
cherchée en ligne.

### 1.5 Cadence de vérification

Deux intervalles globaux s'appliquent ; il n'y a pas de fréquence par tracker.

| Variable | Défaut | Rôle |
|---|---|---|
| `GITHUB_POLL_INTERVAL` | `15m` | Passage sur tous les trackers. Un tracker Git (GitHub, GitLab ou Gitea) interroge son dépôt à chaque passage |
| `DOCKER_IMAGE_POLL_INTERVAL` | `6h` | Interrogation des registres Docker. Un tracker Docker lit ce résultat à chaque passage : une nouvelle image peut donc mettre jusqu'à 6 heures à être détectée |

**Vérifier maintenant** sur un tracker force un check immédiat, registre
compris si le dernier résultat est plus ancien que l'intervalle.

### 1.5 Notifications

Cases à cocher `smtp` / `ntfy` / `browser`, plus une option "Notifier à
chaque mise à jour détectée" (grisée tant qu'aucun canal n'est coché).

---

## 2. Webhooks Git

Dashboard → **Git / Automatisation** → onglet **Webhooks entrants**.

### 2.1 Créer un webhook

| Champ | Valeur |
|---|---|
| Nom | Libre |
| Provider | `github` / `gitlab` / `gitea` / `forgejo` / `custom` |
| Événement | `push` (défaut) / `tag` (couvre aussi `create`/`tag_push`) / `release` |
| Filtre repo | Glob optionnel (ex : `myorg/*`) |
| Filtre branche | Glob optionnel (ex : `main`) |
| VM cible | Requis — l'hôte dont l'agent exécute la tâche |
| Tâche (`tasks.yaml`) | Requis — l'id de la tâche à exécuter côté agent |
| Notifications | En cas de succès / échec, canaux `smtp`/`ntfy`/`browser` |
| Activer ce webhook | Switch |

### 2.2 Récupérer l'URL et le secret

La page détail d'un webhook affiche :
- **URL** à coller côté GitHub/GitLab/Gitea/Forgejo : `<origine du dashboard>/api/v1/webhooks/git/<id>/receive`, avec bouton copier.
- **Secret** masqué (bouton révéler + copier). Généré par 32 octets aléatoires (hex) à la création.
- Un bloc d'aide spécifique au provider : GitLab attend le secret dans un header `X-Gitlab-Token`, les autres providers attendent `Content-Type: application/json` et le secret collé dans le champ "Secret" du webhook côté plateforme (signature HMAC, voir ci-dessous).

**Régénérer le secret** invalide l'ancien **immédiatement** — pensez à
mettre à jour la configuration côté plateforme Git dans la foulée, ou le
prochain push échouera la vérification de signature.

### 2.3 Vérification de signature par provider

| Provider | Mécanisme |
|---|---|
| GitLab | Header `X-Gitlab-Token`, comparé directement (temps constant) au secret — pas de HMAC, GitLab envoie le token brut |
| GitHub / Gitea / Forgejo / Custom | `X-Hub-Signature-256` (ou `X-Gitea-Signature` / `X-Forgejo-Signature`) au format `sha256=<hex>`, HMAC-SHA256 du corps brut avec le secret |

### 2.4 Variables d'environnement injectées

Disponibles dans la commande/le script `tasks.yaml` déclenché :

| Variable | Contenu |
|---|---|
| `SS_REPO_NAME` | Dépôt (`owner/repo`) |
| `SS_BRANCH` | Branche poussée |
| `SS_COMMIT_SHA` | SHA du dernier commit |
| `SS_COMMIT_MESSAGE` | Message du commit |
| `SS_PUSHER` | Auteur du push |
| `SS_WEBHOOK_NAME` | Nom du webhook ServerSupervisor |
| `SS_EVENT_TYPE` | Type d'événement : `push`, `tag` ou `release` |

### 2.5 Filtres et anti-doublon

À la réception, dans l'ordre : vérification de signature → filtre
événement → filtre repo (glob) → filtre branche (glob) → garde anti-doublon
(si une exécution est déjà `pending`/`running` pour ce webhook, la nouvelle
requête est ignorée) → dispatch de la tâche.

Le filtre événement n'accepte que l'événement choisi : un webhook réglé sur
`push` ignore les releases, les annonces de tag et le ping de la plateforme.
Chez GitHub, Gitea et Forgejo, pousser un tag envoie aussi un événement
`push` ; filtrez sur la branche pour l'écarter. Pour réagir à plusieurs
événements, créez un webhook par événement. Une requête qui n'annonce aucun
événement (provider `custom`) est traitée comme un `push`.

Un événement `release` ne contient ni branche ni commit : `SS_BRANCH` et
`SS_COMMIT_SHA` sont vides, et un filtre branche l'écarte.

Une requête écartée par un filtre ne laisse **aucune ligne** dans
l'historique ; la réponse HTTP, visible côté plateforme Git, en donne la raison
(`event_filter`, `repo_filter`, `branch_filter`). Une requête écartée par la
garde anti-doublon y figure avec le statut `skipped`.

### 2.6 Limites

- Endpoint **public**, sans JWT — seule protection : la signature/le token
  ci-dessus, plus un rate limiter dédié **5 req/s (burst 10) par IP source**
  (respecte `TRUSTED_PROXIES` pour résoudre l'IP réelle derrière un reverse
  proxy).
- Taille max du payload accepté : **5 Mo**. Le payload brut est conservé
  (tronqué à 64 Ko) pour debug via le bouton **Voir le payload reçu** sur
  chaque exécution.
- Pas de liste blanche d'IP — ni pour ce endpoint, ni ailleurs dans l'app.

---

## 3. Historique d'exécution

Commun aux deux fonctions, 20 lignes par page :

- **Trackers** : date, release (tag + nom, lien vers la release), hôte,
  statut, un badge cliquable **⚠ N** quand N incidents d'alerte se sont
  déclenchés sur l'hôte cible dans les 15 minutes suivant le déploiement
  (renvoie vers `/alerts` → onglet Incidents), et l'accès aux logs de la
  commande.
- **Webhooks** : date, repo + branche, commit (SHA court + message tronqué),
  statut, logs, et le bouton **Voir le payload reçu** si disponible.

## Dépannage

| Symptôme | Cause probable |
|---|---|
| Tracker GitHub bloqué en erreur de rate limit | `GITHUB_TOKEN` non configuré (60 req/h en anonyme, partagé par tous les trackers GitHub) |
| Tracker GitLab/Gitea sur une instance auto-hébergée ne trouve jamais de release | **URL de l'instance** vide (l'instance publique est alors interrogée), adresse refusée (`localhost`, loopback, lien-local), ou token d'accès manquant pour un dépôt privé (voir [§1.1](#11-tracker-git-github--gitlab--gitea)) |
| Tracker Docker en mode Compose échoue silencieusement | Vérifiez `Hôte cible`/`Projet compose` (les deux sont requis ensemble) et que le projet compose existe bien sur l'agent visé |
| Webhook reçu par la plateforme Git mais rien ne se passe côté ServerSupervisor | Vérifiez les filtres événement/repo/branche : une requête filtrée n'apparaît pas dans l'historique, la raison est dans la réponse HTTP côté plateforme. Une exécution déjà `pending`/`running` écarte aussi la requête (voir [§2.5](#25-filtres-et-anti-doublon)) |
| Webhook renvoie une erreur de signature | Secret désynchronisé après un **Régénérer**, ou header de signature absent/mal formé côté plateforme (voir [§2.3](#23-vérification-de-signature-par-provider) pour le header attendu par provider) |
| Payload volumineux tronqué dans "Voir le payload reçu" | Normal — seuls les 64 premiers Ko du payload sont conservés, même si jusqu'à 5 Mo sont acceptés en entrée |
| `reconcile_drift` ne redéploie jamais malgré une dérive visible | L'option doit être explicitement activée sur le tracker — par défaut la dérive est seulement affichée, jamais corrigée automatiquement |

## Pour aller plus loin

Voir aussi les sections [Runbooks & Tâches planifiées](Runbooks-and-Scheduled-Tasks.md)
pour l'autre mécanisme de dispatch de commandes, et la section
[Git Webhooks & Suivi de releases](https://github.com/Rem7474/ServerSupervisor/blob/main/README.md#git-webhooks--suivi-de-releases)
du README pour le tableau complet des routes API.
