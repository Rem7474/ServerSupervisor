# Logs centralisés

Les agents peuvent envoyer au serveur le journal système (journald) et les logs des
conteneurs Docker. Le serveur les stocke dans **VictoriaLogs** ; l'interface les expose en
recherche plein texte, par hôte et globalement, et le moteur d'alertes peut s'appuyer dessus.

Le stockage est **opt-in côté serveur** (`LOGS_ENABLED=false` par défaut). Côté agent, les logs
Docker sont envoyés par défaut ; le journal système reste opt-in, car il fait sortir des
logs système de la machine.

## Ce que l'agent collecte

| Source | Clé | Défaut | Contenu |
|---|---|---|---|
| Docker | `collect_docker_logs` | `true` | stdout/stderr des conteneurs en cours d'exécution |
| journald | `collect_journal_stream` | `false` | journal systemd (`journalctl --follow`) |

Les deux sources sont indépendantes : activer l'une n'active pas l'autre.

### Logs Docker

- Les logs sont lus par l'API Docker (le socket déjà utilisé par `collect_docker`). La source
  s'arrête donc avec `collect_docker: false` : un hôte qui a désactivé la supervision Docker
  n'envoie pas non plus de logs de conteneurs.
- Pilotes de logs pris en charge : `json-file`, `local` (et pilote non renseigné). Les
  conteneurs utilisant un autre pilote (`journald`, `syslog`, `gelf`, `none`…) sont ignorés,
  avec une ligne dans le journal de l'agent, une seule fois par conteneur. Un conteneur en
  pilote `journald` est déjà couvert par la source journald.
- Au premier démarrage de l'agent, l'historique des conteneurs déjà lancés n'est **pas**
  importé : la lecture commence à l'instant du démarrage. Un conteneur démarré après l'agent
  est lu depuis son démarrage.
- Le point de reprise est mémorisé par **nom** de conteneur : un conteneur recréé (nouvel
  identifiant, même nom) reprend là où l'ancien s'était arrêté, sans doublon. Les conteneurs
  arrêtés ne sont plus suivis ; la liste est réévaluée toutes les 15 secondes.
- Champs ajoutés à chaque ligne : `container`, `unit` (= nom du conteneur), `image`, `stream`
  (`stdout`/`stderr`), et `compose_project` / `compose_service` quand le conteneur vient de
  Docker Compose.

### Logs journald

- Nécessite `journalctl` dans le `PATH` et un utilisateur d'agent autorisé à lire tout le
  journal (groupe `systemd-journal`).
- `journal_min_priority` garde les lignes de priorité inférieure ou égale au seuil
  (0 urgence … 3 erreur, 4 avertissement, 6 info, 7 debug).
- Champs : `unit`, `priority`, `ident`, `pid`, `comm`, `uid`, `transport`.

## Prérequis serveur

1. Démarrer VictoriaLogs : le service `victorialogs` du `docker-compose.yml` est dans le
   profil `logs`. Dans `.env` :

   ```bash
   COMPOSE_PROFILES=logs
   LOGS_ENABLED=true
   # LOGS_RETENTION=90d      # rétention par âge
   # LOGS_MAX_DISK=20GiB     # plafond disque ; la première limite atteinte l'emporte
   ```

   puis `docker compose up -d`. VictoriaLogs n'est jamais publié sur l'hôte : seul le serveur
   l'atteint, par le réseau compose, et il applique les droits par hôte à chaque lecture.
2. Variables du serveur (lecture seule dans l'interface, définies par l'environnement) :

| Variable | Défaut | Rôle |
|---|---|---|
| `LOGS_ENABLED` | `false` | Active la réception (`POST /api/agent/logs`) et la consultation |
| `VICTORIALOGS_URL` | `http://victorialogs:9428` | Adresse interne de VictoriaLogs |
| `LOGS_MAX_BATCH_BYTES` | `5242880` | Taille décompressée maximale d'un envoi ; au-delà, 413 |
| `LOGS_HOST_RATE` | `500` | Lignes par seconde acceptées par hôte ; au-delà, 429 (l'agent réessaie) |

Les variables `LOGS_RETENTION` et `LOGS_MAX_DISK` sont lues par `docker-compose.yml` pour
VictoriaLogs (`-retentionPeriod`, `-retention.maxDiskSpaceUsageBytes`), pas par le serveur.
Voir aussi [admin-configuration](https://github.com/Rem7474/ServerSupervisor/blob/main/docs/admin-configuration.md).

## Configuration de l'agent

Fichier `agent.yaml` (modèle généré par `--init`, exemple dans `agent/agent.yaml.example`).
Une clé absente du fichier prend sa valeur par défaut : un ancien `agent.yaml` envoie donc
les logs Docker sans modification.

| Clé | Défaut | Variable d'environnement | Rôle |
|---|---|---|---|
| `collect_docker_logs` | `true` | `SUPERVISOR_COLLECT_DOCKER_LOGS` | Logs des conteneurs (exige `collect_docker: true`) |
| `docker_logs_exclude` | `[]` | — | Noms de conteneurs à ignorer (nom exact ou glob) |
| `collect_journal_stream` | `false` | `SUPERVISOR_COLLECT_JOURNAL_STREAM` | Journal systemd |
| `journal_min_priority` | `6` | — | Priorité maximale envoyée (0 … 7) |
| `journal_units_exclude` | `[]` | — | Unités systemd à ignorer (nom exact ou glob) |
| `journal_buffer_max_mb` | `64` | — | Plafond du tampon disque |
| `logs_spool_dir` | `/var/lib/serversupervisor/logs-spool` | — | Dossier du tampon disque |

Les variables d'environnement booléennes acceptent `true` ou `1`.

```yaml
collect_docker_logs: true
docker_logs_exclude:
  - "watchtower"
  - "monitoring-*"      # glob : tous les conteneurs dont le nom commence par monitoring-

collect_journal_stream: true
journal_min_priority: 4          # erreurs et avertissements seulement
journal_units_exclude:
  - "cron.service"
  - "docker-*"
```

Pour désactiver les logs Docker sur un hôte : `collect_docker_logs: false`.

## Masquage des secrets

Avant de quitter l'hôte, chaque message passe par une série de masques : en-têtes
`Authorization`, couples `password=`, `token=`, `api_key=`, `secret=`… , identifiants dans les
URL (`scheme://user:mot-de-passe@hôte`), clés d'API ServerSupervisor, clés AWS `AKIA…`,
jetons GitHub/GitLab, JWT. C'est un filet de sécurité, pas une garantie : les lignes
ordinaires (par exemple « Failed password for root » de sshd) restent intactes. Excluez un
conteneur ou une unité dont les logs contiennent des données sensibles non reconnues.

## Tampon disque et indisponibilité du serveur

Les lignes sont regroupées en lots (toutes les 5 s ou 1 Mio), écrits dans `logs_spool_dir`,
puis envoyés dans l'ordre. Un lot n'est acquitté, et le point de reprise ne bouge, qu'après la
réponse 204 du serveur : un redémarrage de l'agent ou une coupure renvoie les lignes au lieu
de les perdre.

| Réponse du serveur | Comportement de l'agent |
|---|---|
| 204 | lot acquitté, point de reprise avancé |
| erreur réseau, 5xx | le lot reste sur disque ; nouvel essai avec attente croissante (1 s à 1 min) |
| 429 | le lot reste ; attente du `Retry-After` |
| 400, 413 | lot abandonné (il ne sera jamais accepté), la collecte continue |
| 404 avec l'en-tête `X-Logs-Disabled: 1` (`LOGS_ENABLED=false`) | le tampon est vidé et les sources (journald, Docker) sont arrêtées pendant 10 minutes ; la collecte reprend ensuite à l'instant présent, sans rejouer l'intervalle |
| 404 sans cet en-tête (reverse proxy mal routé, serveur sans la route) | le tampon est conservé et la collecte continue ; les envois reprennent après 10 minutes |

Tant que le serveur est injoignable, le tampon est limité à `journal_buffer_max_mb` : au-delà,
les lots les plus anciens sont supprimés en premier.

## Interface

- **Fiche hôte → onglet Logs** : logs de cet hôte.
- **Observer → Logs** (`/logs`) : recherche sur tous les hôtes que l'utilisateur peut voir.
  Filtres : hôte, texte, unité ou conteneur, niveau, période ; histogramme du nombre de lignes.
  La requête LogsQL brute est réservée aux administrateurs. Des liens profonds (fenêtre d'un
  incident, constat d'exposition) ouvrent la page déjà filtrée.
- **Paramètres → Logs** (administrateur) : état de VictoriaLogs (joignable, données stockées,
  disque libre), hôtes émetteurs, et gestion des règles de détection.

La lecture exige au moins le rôle Viewer sur l'hôte. Si `LOGS_ENABLED=false`, les pages Logs
affichent un message d'activation à la place des résultats.

## Détection et alertes

**Règles de détection** (Paramètres → Logs) : une règle est un filtre LogsQL appliqué à tous
les hôtes, avec une fenêtre glissante en secondes. Toutes les 60 secondes, le serveur compte
par hôte les lignes qui correspondent. Les champs utilisables dans le filtre : `ident`, `unit`,
`comm`, `priority`, `container`, `image`. La clé d'une règle (minuscules, chiffres, `_`) n'est
plus modifiable après création.

Chaque règle activée apparaît dans le moteur d'alertes comme métrique **« Logs — <nom de la
règle> »** : créez une règle d'alerte sur cette métrique avec un seuil sur le nombre de
correspondances (voir [Alerting](Alerting.md)).

**Hôte silencieux** : la métrique **« Logs — hôte silencieux »** (`log_silence_seconds`) donne,
par hôte, le temps écoulé depuis sa dernière ligne stockée. Une règle d'alerte avec un seuil en
secondes détecte un agent ou une source qui a cessé d'envoyer. Un hôte compte comme actif s'il
a au moins une ligne stockée dans les 2 dernières minutes. Cette métrique n'a de sens que pour
un hôte qui envoie en continu des logs : un hôte sans conteneur ni journal actif paraît
silencieux.

## Dépannage

Les problèmes de configuration de l'agent apparaissent dans le bandeau de diagnostic de la
fiche hôte (re-vérifiés à chaque rapport) :

| Collecteur du diagnostic | Cause | Action |
|---|---|---|
| `docker` | socket Docker introuvable alors que `collect_docker` est activé | installer ou démarrer Docker, définir `DOCKER_HOST`, ou `collect_docker: false` |
| `docker_logs` | le socket existe mais le démon refuse la lecture des logs | vérifier que l'utilisateur de l'agent a accès au socket (groupe `docker`) et que le démon répond |
| `journal_stream` | `journalctl` absent, journal non lisible, ou dossier tampon inaccessible | installer systemd, ajouter l'utilisateur au groupe `systemd-journal`, corriger les droits de `logs_spool_dir` |

Autres cas, sans diagnostic :

- **Aucun log n'arrive et l'agent écrit « centralized logs are not enabled on the server »** :
  `LOGS_ENABLED=false` (réponse 404 avec `X-Logs-Disabled: 1`). Ce n'est pas signalé comme anomalie, car c'est l'état par
  défaut du serveur. Activez les logs côté serveur (voir plus haut) ; l'agent reprend au plus
  tard 10 minutes après, ou au redémarrage.
- **L'agent écrit « log endpoint not found on the server, keeping the spool »** : le serveur
  répond 404 sans l'en-tête `X-Logs-Disabled`. Le plus souvent, un reverse proxy ne transmet pas
  `/api/agent/logs`, ou le serveur est d'une version sans logs centralisés. Les lignes restent
  dans le tampon, dans la limite de `journal_buffer_max_mb`.
- **Un conteneur n'apparaît pas** : vérifier son pilote de logs (`docker inspect -f
  '{{.HostConfig.LogConfig.Type}}' <nom>`), `docker_logs_exclude`, et le journal de l'agent
  (`journalctl -u serversupervisor-agent`).
- **Pas d'historique d'un conteneur** : la lecture commence au démarrage de l'agent, pas avant.
- **Lignes manquantes après une panne longue** : le tampon est plafonné par
  `journal_buffer_max_mb` ; augmentez-le si les coupures sont longues.
- **429 répétés** : l'hôte dépasse `LOGS_HOST_RATE` ; filtrer à la source
  (`journal_min_priority`, exclusions) plutôt que d'augmenter la limite.
