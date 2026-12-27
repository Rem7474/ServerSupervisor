# Exposition réseau

Chaque agent remonte, à chaque rapport, une photo **passive** de la surface réseau de son
hôte. Le serveur en déduit des **constats** (findings) classés par sévérité, les résout tout
seul quand la cause disparaît, et les expose à l'alerting.

Ne pas confondre avec les *Domaines publics* de la fiche hôte (domaines NPM qui routent vers
l'hôte, `GET /hosts/:id/exposure`) : c'est un autre modèle de données — ce qui
est publié *par le reverse proxy*, pas ce qui écoute *sur la machine*.

## Ce que l'agent collecte

Clé `collect_exposure` (défaut `true`, variable `SUPERVISOR_COLLECT_EXPOSURE`) :

| Donnée | Source |
|---|---|
| Sockets en écoute (TCP, UDP) avec PID et processus | `/proc/net/{tcp,udp}[6]` + `/proc/*/fd` |
| Portée : `loopback`, `any` (`0.0.0.0` / `::`) ou `specific` | adresse d'écoute |
| Exposition du démon Docker (`tcp://…`, `tlsverify`) | `/etc/docker/daemon.json` et ligne de commande de `dockerd` |
| Politique SSH effective | `sshd -T` (5 s max) |
| Pare-feu de l'hôte : politique d'entrée et nombre de règles | `nft -j list ruleset`, sinon `iptables -S INPUT` (5 s max) |

Le pare-feu de l'hôte est affiché à titre d'information : les règles ne sont pas évaluées port
par port, il ne change donc la sévérité d'aucun constat. Les ports publiés par Docker ne passent
pas par la chaîne d'entrée.

Bornes : 512 sockets au maximum, les plus exposées d'abord ; un indicateur `truncated`
signale la coupe. Si `sshd` est installé mais que `sshd -T` échoue, la politique SSH n'est pas
remontée et la page de l'hôte affiche un diagnostic — jamais un faux « conforme ».

Les ports publiés par les conteneurs Docker en cours d'exécution sont fusionnés côté serveur
depuis le rapport Docker (utile avec `userland-proxy=false`, où aucun `docker-proxy` n'écoute).

## Règles

| Règle | Condition | Sévérité |
|---|---|---|
| `docker_api_plain_tcp` | le démon écoute en TCP sans `tlsverify`, ou le port 2375 est ouvert sur `any` | critique |
| `sensitive_port_exposed` | 5432, 3306, 6379, 27017, 9200, 11211, 1883, 2049, 111, 445, 5900, 3389, 10250, 8500 ou 8200 sur `any` | élevée |
| `ssh_root_password` | `permitrootlogin yes` | élevée |
| `admin_ui_exposed` | 8006, 8007, 9000, 9443 ou 81 (TCP) sur `any` | moyenne |
| `ssh_password_auth` | `passwordauthentication yes` | moyenne |
| `docker_engine_eol` | version majeure du moteur Docker sous `EXPOSURE_DOCKER_MIN_MAJOR` (29 par défaut, 0 désactive) | moyenne |
| `new_listener` | port `any` absent du dernier état connu (le premier rapport d'un hôte n'en génère aucun) | faible |

La version du moteur vient du démon lui-même. Un paquet de distribution (`docker.io` de Debian
ou d'Ubuntu) reçoit des correctifs sans changer de version majeure : acquittez le constat ou
abaissez le seuil. La règle demande un agent qui remonte la version.

Un constat se résout automatiquement quand sa condition disparaît, et se rouvre (comme neuf)
si elle revient. Seule la portée `any` compte : un service lié à `127.0.0.1` n'est jamais signalé.

## Acquittement

`POST /api/v1/exposure/findings/:id/ack` avec `{"reason": "…"}` — le **motif est obligatoire**
(« Proxmox doit écouter sur 8006 »). Il faut être Opérateur sur l'hôte concerné. Un constat
acquitté reste visible mais ne déclenche plus d'alerte ; `DELETE` sur la même route le réarme.
Les deux actions sont tracées (`exposure_ack`, `exposure_unack`). Un acquittement est
supprimé quand le constat se résout puis revient.

## API

| Route | Rôle |
|---|---|
| `GET /hosts/:id/exposure/surface` | sockets en écoute, démon Docker, sshd de l'hôte |
| `GET /hosts/:id/exposure/findings` | constats de l'hôte (`status` = `open`/`resolved`/`all`, `severity`) |
| `GET /exposure/findings` | constats de tous les hôtes autorisés pour l'utilisateur |
| `GET /exposure/summary` | nombre de constats ouverts non acquittés par sévérité |

## Pare-feu Proxmox

Quand l'hôte est lié à un invité Proxmox par un lien **confirmé** et que le pare-feu de cet invité
est lisible par le token (page **Sécurité › Pare-feu Proxmox**, privilèges dans
[Proxmox](Proxmox.md#1-prérequis-côté-proxmox--créer-un-token-api)), chaque constat porté par un socket (`tcp/5432`…) est confronté
à ce pare-feu pour une source Internet quelconque. Le constat indique le verdict (`pve_firewall` :
`allowed`, `denied`, `unknown`, `unfiltered`). Un socket **refusé** par le pare-feu reste signalé — la
règle peut disparaître — mais avec une sévérité réduite d'un cran. Sans lien confirmé, sans lecture
possible du pare-feu ou sans verdict sûr, rien n'est dit : un doute n'abaisse jamais une sévérité.

## Interface

- **Sécurité › Exposition réseau** (`/security/exposure`) : compteurs par sévérité (un clic filtre), liste
  des constats de tous les hôtes accessibles, acquittement avec raison obligatoire (Operator+ sur
  l'hôte) et ré-armement.
- **Fiche hôte › Réseau & Exposition** : trois sections — *Constats* de l'hôte, *Surface*
  (sockets en écoute, daemon Docker, politique SSH) et *Domaines publics* (corrélation NPM).
- **Tableau de bord** : une carte résume les constats ouverts par sévérité ; elle disparaît
  quand il n'y en a aucun.

## Alertes

Deux métriques d'alerte agent, utilisables dans une règle, un modèle de règle, un groupe ou un
ciblage par tags comme les autres métriques agent :

- `exposure_max_severity` — rang du constat ouvert non acquitté le plus grave de l'hôte
  (0 aucun, 1 faible, 2 moyenne, 3 élevée, 4 critique) ; seuil `≥ 3` pour « élevée ou pire » ;
- `exposure_new_listener` — nombre de nouveaux ports ouverts non acquittés.

Les logs de l'hôte (journald, conteneurs) se consultent depuis la page Logs ; voir [Logs](Logs.md).

## Hôte sans constat

Un hôte dont l'agent ne remonte pas l'exposition (version trop ancienne, ou `collect_exposure:
false`) n'a aucun constat : cela ne signifie pas que rien n'y est exposé.
