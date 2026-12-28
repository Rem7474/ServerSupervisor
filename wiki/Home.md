# ServerSupervisor

Système de supervision d'infrastructure : monitoring de VMs, conteneurs Docker, mises à jour
APT, services systemd, logs, tâches planifiées, sauvegardes Restic, suivi des releases Git et des
images Docker, supervision Proxmox VE et onduleurs, exposition réseau, inventaire des versions et
monitoring synthétique (sondes uptime, certificats SSL, intégration Nginx Proxy Manager).

Ce wiki couvre les intégrations qui demandent une vraie procédure de configuration côté
service tiers (dépannage inclus). Pour l'installation, la liste complète des fonctionnalités
et la référence API, voir le
[README](https://github.com/Rem7474/ServerSupervisor/blob/main/README.md) du dépôt.

## Guides

| Guide | Sujet |
|---|---|
| [Agent](Agent.md) | Installer, mettre à jour et configurer l'agent : toutes les options et les prérequis |
| [Proxmox](Proxmox.md) | Connecter un cluster Proxmox VE (token API, permissions, actions en écriture) |
| [NPM](NPM.md) | Connecter Nginx Proxy Manager (sync, monitoring auto par proxy host) |
| [Apt-Repositories](Apt-Repositories.md) | Dépôts apt à corriger : détection, corrections proposées, limites |
| [UPS](UPS.md) | Superviser les onduleurs avec NUT (`upsd`, droits, alertes, commandes) |
| [Inventory](Inventory.md) | Versions installées sur chaque machine : collecte, fraîcheur, consultation |
| [MCP](MCP.md) | Donner à un assistant un accès en lecture aux données de supervision |
| [Git-Webhooks-and-Releases](Git-Webhooks-and-Releases.md) | Webhooks Git et suivi de releases GitHub/GitLab/Gitea/Docker |
| [Pull-Requests](Pull-Requests.md) | Pull requests et alertes Dependabot de vos dépôts GitHub, en lecture seule |
| [Runbooks-and-Scheduled-Tasks](Runbooks-and-Scheduled-Tasks.md) | Runbooks multi-étapes vs tâches planifiées par hôte |
| [Restic-Backups](Restic-Backups.md) | Sauvegardes Restic (installation, resticprofile, déclenchement) |
| [Restic-Example-Nextcloud-AIO](Restic-Example-Nextcloud-AIO.md) / [Restic-Example-Immich](Restic-Example-Immich.md) | Recettes resticprofile complètes pour deux apps auto-hébergées courantes |
| [Alerting](Alerting.md) | Moteur d'alertes : seuils, hystérésis, incidents, ack/escalade, corrélation, maintenance, modèles |
| [Monitoring](Monitoring.md) | Sondes uptime HTTP/TCP/ICMP et certificats SSL/TLS |
| [Logs](Logs.md) | Logs centralisés (journald, conteneurs Docker), VictoriaLogs, règles de détection |
| [Prometheus-Metrics](Prometheus-Metrics.md) | Endpoint `/metrics` d'auto-observabilité du serveur (Prometheus) |
| [Notifications](Notifications.md) | Centre de notifications in-app et Web Push (VAPID) |
| [API](API.md) | Clés API personnelles (portées, routes refusées) et spécification OpenAPI |
| [Two-Factor-Authentication](Two-Factor-Authentication.md) | TOTP et clés de sécurité/passkeys (WebAuthn) |
| [SSO-OIDC](SSO-OIDC.md) | Connexion unique OpenID Connect (client, groupes → rôles, rattachement des comptes) |
| [Host-Discovery](Host-Discovery.md) | Scan de sous-réseau et ajout en masse |
| [Exposure](Exposure.md) | Ports en écoute, Docker/SSH exposés, constats et acquittement |
| [Custom-Tasks-Examples](Custom-Tasks-Examples.md) | Exemples de `tasks.yaml` prêts à copier |
| [Internationalization](Internationalization.md) | Langues de l'interface, choix de la langue, ajout d'une traduction |

## Autres ressources

- [Vision produit & roadmap](https://github.com/Rem7474/ServerSupervisor/blob/main/ROADMAP.md)
- [Signaler une vulnérabilité](https://github.com/Rem7474/ServerSupervisor/blob/main/SECURITY.md)
- [Contribuer](https://github.com/Rem7474/ServerSupervisor/blob/main/CONTRIBUTING.md)

---

*Ce wiki est généré automatiquement depuis le dossier [`wiki/`](https://github.com/Rem7474/ServerSupervisor/tree/main/wiki)
du dépôt à chaque push sur `main` — toute modification doit passer par une pull request sur
ce dossier, pas par l'éditeur du wiki GitHub (il serait écrasé au prochain déploiement).*
