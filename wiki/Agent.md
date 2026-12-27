# Agent

L'agent est un binaire Linux sans dépendances qui tourne sur chaque machine supervisée, en
service systemd. Il lit `/etc/serversupervisor/agent.yaml` et, pour les
[tâches personnalisées](Custom-Tasks-Examples), `/etc/serversupervisor/tasks.yaml`. Le serveur
ne modifie aucun de ces deux fichiers.

## Installer

Enregistrez l'hôte dans l'interface (**Ajouter un hôte**), puis lancez sur la machine la
commande affichée :

```bash
curl -sSL https://raw.githubusercontent.com/Rem7474/ServerSupervisor/main/agent/install.sh | sudo bash -s -- --server-url https://serversupervisor.exemple.fr --api-key CLE_DE_L_HOTE
```

| Option | Effet |
|---|---|
| `--server-url` | Adresse du serveur (obligatoire à la première installation) |
| `--api-key` | Clé API de l'hôte (obligatoire à la première installation) |
| `--interval` | Intervalle des rapports en secondes, de 5 à 86400 |
| `--no-docker` | Désactive la supervision Docker |
| `--no-apt` | Désactive la supervision APT |

Le script télécharge la version publiée pour l'architecture de la machine (`amd64`, `arm64`,
`armv7`, `armv6`), vérifie sa somme sha256, écrit la configuration (lisible par `root` seul),
crée le service et le démarre.

### Sans le script

```bash
# ARCH : amd64, arm64, armv7 ou armv6
BASE=https://github.com/Rem7474/ServerSupervisor/releases/latest/download
curl -fsSLO "$BASE/agent-linux-ARCH.gz"
curl -fsSLO "$BASE/agent-linux-ARCH.gz.sha256"
sha256sum -c agent-linux-ARCH.gz.sha256
gunzip agent-linux-ARCH.gz
sudo install -m 755 agent-linux-ARCH /usr/local/bin/serversupervisor-agent

sudo serversupervisor-agent --init --config /etc/serversupervisor/agent.yaml \
  --server-url https://serversupervisor.exemple.fr --api-key CLE_DE_L_HOTE

sudo tee /etc/systemd/system/serversupervisor-agent.service >/dev/null <<'UNIT'
[Unit]
Description=ServerSupervisor Agent
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/serversupervisor-agent --config /etc/serversupervisor/agent.yaml
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
UNIT

sudo systemctl daemon-reload
sudo systemctl enable --now serversupervisor-agent
```

`--init` écrit toutes les options avec leur valeur par défaut. Il refuse de remplacer un
fichier existant sans `--init-force` ; `--config -` l'affiche au lieu de l'écrire.

## Mettre à jour

Depuis la page de l'hôte (onglet **Capacités → Mettre à jour l'agent**), ou sur la machine :

```bash
curl -sSL https://raw.githubusercontent.com/Rem7474/ServerSupervisor/main/agent/install.sh | sudo bash
```

Le fichier `agent.yaml` est conservé. Seuls les réglages passés en option sont modifiés, après
une copie du fichier précédent (`agent.yaml.bak-…`). Le service existant est conservé tel quel,
puis redémarré.

## Vérifier la configuration

```bash
sudo journalctl -u serversupervisor-agent -n 50
```

L'agent démarre même si la configuration contient une erreur de ce type : clé inconnue, valeur
hors limites, `log_level` ou `log_format` invalide, variable d'environnement illisible, adresse
ou clé d'exemple. Il l'écrit dans son journal et la page de l'hôte l'affiche ; la valeur par
défaut (ou celle du fichier, pour une variable) est utilisée à la place.

La page de l'hôte signale aussi les prérequis manquants des collecteurs activés. Les simples
informations (compteurs de flux désactivés, service SSH arrêté) n'apparaissent que dans
l'onglet **Capacités** et ne comptent pas comme des problèmes.

## Prérequis

| Fonction | Ce qu'il faut sur la machine |
|---|---|
| Exécution de l'agent | `ca-certificates` |
| Docker | Docker et l'accès à son socket |
| APT | `apt-get` (Debian, Ubuntu) |
| SMART | `smartmontools` |
| Température CPU | Un capteur dans `/sys`, ou `lm-sensors` |
| Journal système | `journalctl` et le droit de lire le journal (groupe `systemd-journal`) |
| Flux réseau | Le module `nf_conntrack` avec la comptabilité activée (ci-dessous) |
| Domaines des flux (SNI) | `setcap cap_net_raw+ep /usr/local/bin/serversupervisor-agent` si l'agent ne tourne pas en `root`, à refaire après chaque mise à jour |
| Restic | `restic`, et au besoin `resticprofile` : voir [Restic-Backups](Restic-Backups) |

### Comptabilité des flux réseau

`collect_network_flows` est activé par défaut, mais le noyau ne compte les octets par
connexion que sur demande :

```bash
sudo sysctl -w net.netfilter.nf_conntrack_acct=1
echo 'net.netfilter.nf_conntrack_acct = 1' | sudo tee /etc/sysctl.d/90-conntrack-acct.conf
```

Le module `nf_conntrack` est chargé dès qu'un pare-feu suit les connexions ; sinon, ajoutez-le
à `/etc/modules-load.d/`. Dans un conteneur LXC, le réglage se fait sur l'hôte.

## Options

Chaque option a une variable d'environnement : `SUPERVISOR_` suivi de son nom en majuscules
(`report_interval` → `SUPERVISOR_REPORT_INTERVAL`). La variable l'emporte sur le fichier. Les
booléens acceptent `true`/`1`/`yes`/`on` et `false`/`0`/`no`/`off` ; les listes se séparent par
des virgules.

### Connexion

| Clé | Défaut | Rôle |
|---|---|---|
| `server_url` | `http://localhost:8080` | Adresse du serveur |
| `api_key` | vide | Clé API de l'hôte, obligatoire sauf avec `inventory_only` |
| `insecure_skip_verify` | `false` | Accepte un certificat TLS non vérifié |
| `report_interval` | `30` | Secondes entre deux rapports, de 5 à 86400 |
| `max_report_body_bytes` | `3145728` | Taille maximale d'un rapport ; les requêtes web brutes sont rognées au-delà |
| `disable_ws_push` | `false` | Ferme le canal qui réveille l'agent dès qu'une commande arrive |

### Collecte

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_docker` | `true` | Conteneurs, réseaux et projets Compose |
| `collect_apt` | `true` | Mises à jour APT, dont un `apt-get update` à chaque démarrage, et [dépôts à corriger](Apt-Repositories) |
| `collect_smart` | `false` | Santé des disques |
| `collect_cpu_temperature` | `false` | Température du processeur |
| `collect_exposure` | `true` | Ports en écoute, Docker sur TCP et politique SSH : voir [Exposure](Exposure) |
| `allow_network_scan` | `false` | Autorise les sondes de [découverte réseau](Host-Discovery) (ports TCP, SNMP) depuis cette machine |

### Flux réseau

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_network_flows` | `true` | Volume échangé par pair distant |
| `network_flows_top_n` | `50` | Nombre de pairs remontés |
| `network_flows_l7_capture` | `false` | Lit le nom de domaine (SNI) des connexions TLS sortantes |

### Logs web

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_web_logs` | `false` | Trafic et menaces à partir des logs d'accès |
| `web_logs_log_paths` | quatre chemins Nginx, Apache, httpd et NPM | Fichiers lus, jokers admis |
| `web_logs_tail_lines` | `5000` | Lignes lues par fichier |
| `web_logs_top_n` | `10` | Nombre d'IP, domaines et chemins remontés |
| `web_logs_requests_limit` | `200` | Requêtes brutes jointes à un rapport |
| `web_logs_cursor_file` | `/var/lib/serversupervisor/web_logs_cursor.json` | Position de lecture |

Les variables `SUPERVISOR_COLLECT_BOT_DETECTION`, `SUPERVISOR_COLLECT_NPM_ANALYTICS` et leurs
variantes `_LOG_PATHS`, `_TAIL_LINES`, `_TOP_N` sont des alias.

### CrowdSec

Rapproche les IP vues dans les logs web des décisions de l'API locale CrowdSec. Nécessite
`collect_web_logs: true`.

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_crowdsec_correlation` | `false` | Active le rapprochement |
| `crowdsec_connection_string` | `http://localhost:8080` | Adresse HTTP(S) de l'API locale |
| `crowdsec_api_key` | vide | Clé « bouncer » (`cscli bouncers add serversupervisor`), pour lire les décisions |
| `crowdsec_alerts_machine_id` | vide | Identifiant de machine, pour les alertes, le bannissement et le débannissement |
| `crowdsec_alerts_password` | vide | Mot de passe associé (`/etc/crowdsec/local_api_credentials.yaml`) |

L'adresse par défaut de CrowdSec est aussi le port par défaut du serveur ServerSupervisor :
sur la machine qui héberge les deux, indiquez le port réel de CrowdSec.

### Inventaire

Voir [Inventory](Inventory).

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_inventory` | `true` | Versions installées, toutes les six heures |
| `inventory_app_probes` | `false` | Lit aussi les versions de Nginx Proxy Manager et Nextcloud dans leurs conteneurs |
| `inventory_only` | `false` | N'envoie que l'inventaire : ni rapport ni commande |
| `inventory_token` | vide | Jeton créé dans l'interface, obligatoire avec `inventory_only` |
| `inventory_token_file` | `/var/lib/serversupervisor/inventory_token` | Où l'agent garde le jeton qu'il obtient avec `api_key` |

### Logs centralisés

Voir [Logs](Logs).

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_docker_logs` | `true` | Logs des conteneurs (avec `collect_docker`) |
| `docker_logs_exclude` | vide | Conteneurs ignorés, par nom ou motif |
| `collect_journal_stream` | `false` | Journal système |
| `journal_min_priority` | `6` | Priorité la moins grave envoyée, de 0 (urgence) à 7 (debug) |
| `journal_units_exclude` | vide | Unités ignorées, par nom ou motif |
| `journal_buffer_max_mb` | `64` | Taille du tampon quand le serveur est injoignable |
| `logs_spool_dir` | `/var/lib/serversupervisor/logs-spool` | Dossier de ce tampon |

### Restic

Voir [Restic-Backups](Restic-Backups). Les identifiants du dépôt restent dans `resticconf`.

| Clé | Défaut | Rôle |
|---|---|---|
| `collect_restic` | `false` | Suivi des sauvegardes |
| `restic_bin` | vide | Chemin de `restic` ; vide : celui du `PATH` |
| `restic_conf_path` | vide | Fichier d'identifiants, nécessaire au suivi |
| `restic_run_script_path` | vide | Script lancé par « Lancer un backup » |
| `restic_status_file_path` | vide | Fichier d'état écrit par resticprofile |
| `restic_profile_config_path` | vide | `resticprofile.yaml`, pour la liste des profils |
| `restic_enable_progress` | `true` | Progression en direct d'un backup |
| `restic_progress_fps` | `0.1` | Fréquence de cette progression |
| `restic_backup_idle_timeout_minutes` | `20` | Silence au-delà duquel un backup est arrêté |

### Journal de l'agent

| Clé | Défaut | Rôle |
|---|---|---|
| `log_level` | `info` | `debug`, `info`, `warn` ou `error` (`--verbose` force `debug`) |
| `log_format` | `text` | `text` ou `json` |
