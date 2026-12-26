# Audit frontend, étape 1 : état des lieux

Date : 24 décembre 2026. Version étudiée : `dev` au commit `0bd304d7`, module Inventaire (PR #596) compris. C'est le dernier commit de `dev` à cette date.

## Synthèse

**L'application est saine dans le détail et confuse dans l'ensemble.** Le typecheck, les lints et les 2 284 tests du frontend passent, et les briques communes sont bonnes. En revanche, il manque quatre choses partagées : un modèle de module, une couche de données, une source unique des droits et des gabarits de page pensés pour le mobile. Chaque nouvelle fonction les réinvente. La confusion vient de là.

**Ce qui existe.** 37 routes, 36 vues, 182 composants, 106 composables, 4 stores, 318 méthodes d'API et 9 canaux temps réel. Le menu compte 24 entrées pour un administrateur et 16 pour un lecteur.

**Les problèmes à connaître en premier**

| Gravité | Problème | Conséquence |
|---|---|---|
| Critique | P1. Passer d'une fiche à une autre du même type garde l'ancienne à l'écran | Sur un nœud Proxmox, « Redémarrer » vise **un autre nœud** que celui affiché, sans confirmation |
| Majeur | P2. Ouvrir la page Topologie enregistre la configuration | Écriture et ligne d'audit à chaque visite, erreur pour un lecteur |
| Majeur | P3. Droits incohérents entre l'écran et le serveur | Un lecteur voit des boutons d'administrateur et une erreur en ouvrant 5 pages. **Côté serveur, un compte limité à un hôte lit les données des autres** |
| Majeur | P4. Menu construit par ajouts | Pas d'entrée « Hôtes », noms différents entre menu, titre et URL, 5 entrées sous la ligne de flottaison |
| Majeur | P5. Mobile non conçu | Tableaux de 1 000 px dans un cadre de 372 px, menu inaccessible après défilement, pages de plus de 10 000 px |
| Majeur | P6. Mêmes fonctions à plusieurs endroits | Suivi de versions, tâches planifiées et historique des commandes ont 2 ou 3 écrans |
| Majeur | P7. Code rangé par type technique | Le module Inventaire a dû modifier 20 fichiers existants |
| Majeur | P8. Pas de couche de données commune | 54 méthodes d'API appelées depuis plusieurs endroits, requêtes en double, 5 façons de rafraîchir |
| Majeur | P9. Fichiers trop gros | 27 fichiers dépassent 580 lignes, la fiche Hôte peut appeler 77 méthodes d'API |

**Ce qu'il faut garder.** Le menu et la recherche partagent déjà une source unique. Le temps réel se reconnecte proprement. Les onglets, les états vides, les modales, les types générés, la traduction et les tests sont de bonnes fondations. **Une réécriture n'est pas justifiée** : il faut ajouter la structure manquante, module par module.

**Trois correctifs n'ont pas besoin d'attendre la cible** : P1, P2 et le cloisonnement des lectures par hôte côté serveur (section 8).

**Limites.** Les consoles VNC et terminal, la double authentification, l'OIDC et les graphiques Proxmox en direct n'ont pas pu être atteints sans instance réelle. La liste complète est en section 7.

---

## 1. Méthode et niveau de preuve

L'application a tourné en local avec une base neuve, un VictoriaLogs local et des données fictives : 12 hôtes, 52 conteneurs, 2 nœuds et 5 machines Proxmox. Trois comptes ont servi : administrateur, opérateur et lecteur. Aucune instance ni aucun agent réel n'a été contacté. Une exception réseau est signalée en section 8.

- **Parcours** : 36 des 37 routes sur la version étudiée, soit 101 états d'écran distincts (page, onglet ou sous-onglet) en 1440 × 900 et autant en 390 × 844. La 37e, `/release-trackers/:id`, a été parcourue sur le commit précédent `1487ff9b`. Les comptes opérateur et lecteur ont été parcourus en bureau. Un compte lecteur limité à un seul hôte a servi à tester le cloisonnement.
- **Limite** : le service worker était bloqué pendant les mesures.
- **Inventaire** : extrait du code par script (imports, appels d'API, WebSocket, stores), hors tests.
- **Actions** : pour P1, les requêtes d'écriture ont été interceptées dans le navigateur. Aucune n'est partie vers un agent. Les captures 01 et 02 portent l'URL en légende, ajoutée au-dessus de l'image.

Chaque constat porte une mention :

- **Vérifié** : observé dans l'application ou mesuré.
- **Lu** : établi par lecture du code, non provoqué à l'écran.
- **Supposé** : déduction à confirmer.

Les chemins de fichiers sont relatifs à `frontend/src/`, sauf mention contraire. Les captures sont dans [captures/](captures/).

## 2. Documents existants et ce qui a changé

| Document | Ce qu'il disait | État constaté |
|---|---|---|
| `AUDIT-2025.md` | Notifications temps réel en double, statut des hôtes à deux sources, vues appelant l'API | Corrigé pour les vues : seule `StatusPageView` appelle encore l'API. Le problème s'est déplacé vers 27 composants (annexe C). Le store `hosts` est la source du statut, mais la pastille « hors ligne » dépend de la page (P10). |
| `AUDIT-PRODUIT-2026.md` (août 2026) | 29 routes, navigation « déjà saine », pas de refonte nécessaire | **À réviser.** 37 routes aujourd'hui. Logs, Posture, Exposition, Pare-feu, Politique réseau, Inventaire et Accès de Claude se sont ajoutés. La page de statut publique et la vue active des alertes, alors manquantes, existent. |
| `AUDIT-SONARQUBE-2026.md` | Qualité du code | Les lints et le typecheck passent. Il ne traite pas l'architecture. |
| `ROADMAP.md`, `docs/task.md` | Fonctions prévues | Aucune organisation cible du frontend. |
| `TERMINOLOGIE_UI.md` | Vocabulaire commun | Le menu, les titres et les URL divergent encore (P4). |
| `CLAUDE.md` (racine) | Principal document d'architecture | **Périmé par endroits.** Il annonce `MigrateGuest` et `NodeServiceAction` ouverts à tout compte, alors que `router.go:783-785` les réserve à l'administrateur. Il cite la route `/exposure`, le composant `DashboardExposure.vue` et l'usage de `useExposureSummary`, absents du front, et dit les options, alias et ensembles d'IP du pare-feu en lecture seule alors que des routes d'écriture existent (`router.go:765-775`). À corriger à l'étape 2. |
| `wiki/` | Guides d'utilisation par fonction | Documentation utilisateur, sans organisation du frontend. Non comparée page à page. |
| `frontend/CLAUDE.md` | Un composable par vue, 4 stores, pas de modale générique, règles visuelles | Règles utiles et globalement suivies. Elles ne disent rien des modules, des données partagées, des droits ni du mobile. |

## 3. Navigation actuelle

### 3.1 Carte

En orange : pages sans entrée de menu. « A » : administrateur seulement. « O » : opérateur et administrateur.

```mermaid
flowchart LR
  Menu([Menu]) --> D["Dashboard /"] & AL["Alertes /alerts"]
  Menu --> Parc & Obs[Observer] & Sec[Sécurité] & Res[Réseau] & Auto[Automatisation] & Adm[Administration]
  Parc --> PX["Proxmox /proxmox"] & DK["Docker /docker"] & INV["Inventaire /inventory"] & APT["Mises à jour /apt"]
  Obs --> MON["Monitoring /monitoring"] & LOG["Logs /logs"] & TRA["Trafic web /traffic (A)"]
  Sec --> POS["Posture /security"] & EXP["Exposition réseau /security/exposure"] & FW["Pare-feu Proxmox /security/firewall"] & POL["Politique réseau /security/policy"] & THR["Menaces web /security/threats (A)"] & CLA["Accès de Claude /claude-access"]
  Res --> NET["Topologie /network"] & NPM["NPM /npm"]
  Auto --> CMD["Commandes /audit?tab=commands (O)"] & TSK["Tâches planifiées /scheduled-tasks"] & RUN["Runbooks /runbooks (A)"] & GIT["Git / Automatisation /git-webhooks (A)"]
  Adm --> SET["Paramètres /settings (A)"] & USR["Utilisateurs /users (A)"] & AUD["Audit /audit?tab=audit-log (A)"]
  D --> H["Fiche hôte /hosts/:id"]
  D --> HN["Ajouter un hôte /hosts/new"]
  PX --> N["Nœud /proxmox/nodes/:id"] --> G["Machine /proxmox/guests/:id"]
  INV --> IT["Fiche inventaire /inventory/:id"]
  MON --> P["Sonde /monitoring/probes/:id"] & SSL["Certificat /monitoring/ssl/:id"]
  NPM --> MH["Service publié /monitoring/host/:id"]
  GIT --> W["Webhook /git-webhooks/:id (A)"] & T["Suivi /release-trackers/:id (A)"]
  AL --> T
  Compte([Menu du compte]) --> ACC["/account"]
  Hors([Hors menus]) --> LGN["/login"] & STA["/status"] & CON["/oauth/consent"]
  classDef cache fill:#f59f00,color:#000
  class H,HN,N,G,IT,P,SSL,MH,W,T,ACC,LGN,STA,CON cache
```

Sources : `config/navigation.ts`, `router/index.ts`. La recherche (Ctrl+K, [capture](captures/16-palette.jpg)) reprend ces entrées et ajoute les objets : hôtes, conteneurs, adresses IP, nœuds, sondes, certificats, règles, tâches, runbooks, suivis, webhooks, incidents et étiquettes.

### 3.2 Routes, écrans et fonctionnalités

Accès : « tous » signifie tout compte connecté. Il s'agit de l'accès à la page ; les droits de modification sont en 3.3. Les droits par hôte ne filtrent qu'une partie des lectures (P3). Le détail des composants, API et stores de chaque vue est en annexe A.

| Route | Vue | Accès | Fonctionnalités | Onglets |
|---|---|---|---|---|
| `/login` | LoginView | public | Mot de passe, passkey, OIDC, code TOTP | |
| `/status` | StatusPageView | public | État des services publiés, disponibilité sur 90 jours, incidents ([capture](captures/14-page-statut-mobile.jpg)) | |
| `/` | DashboardView | tous | Points d'attention, indicateurs, cluster Proxmox, posture, **liste des hôtes** avec filtres et actions groupées, tendance CPU/RAM, versions Docker | |
| `/hosts/:id` | HostDetailView | tous | Fiche hôte : état, lien Proxmox, édition, suppression, console | Vue d'ensemble ; Métriques et disques ; Services et conteneurs (Docker, système, processus) ; Maintenance (APT, sauvegardes) ; Inventaire ; Réseau et exposition (flux, exposition [constats, surface, domaines publics]) ; Logs ; Automatisation et activité (tâches planifiées, tâches personnalisées, chronologie, permissions (A)) ; Capacités |
| `/hosts/new` | AddHostView | tous à l'écran, mais création et découverte réservées à A par le serveur | Ajout manuel avec commande d'installation, découverte du réseau | Manuel ; Scan (ping, table ARP, ports, SNMP) |
| `/docker` | DockerView | tous | Conteneurs, actions, inspection, projets Compose, logs | Conteneurs ; Projets Compose |
| `/inventory` | InventoryView | tous | Versions installées par machine, fraîcheur des relevés, changements, agents | Machines ; Changements ; Agents (A) |
| `/inventory/:id` | InventoryTargetView | tous | Sections et composants installés d'une machine | |
| `/apt` | AptView | tous | Paquets à mettre à jour, CVE, actions groupées, planification | |
| `/proxmox` | ProxmoxView | tous | Clusters, nœuds, machines, liens avec les hôtes | |
| `/proxmox/nodes/:id` | ProxmoxNodeView | tous | Santé du nœud, températures, actions, migration | VM ; LXC ; Stockage ; Disques ; Tâches ; Sauvegardes ; Mises à jour ; Services ; Journaux sécurité ; Pare-feu |
| `/proxmox/guests/:id` | ProxmoxGuestView | tous | Machine virtuelle ou conteneur LXC, métriques, réseau, exposition, console, pare-feu | |
| `/monitoring` | MonitoringView | tous | Sondes, certificats, services publiés, disponibilité, réglage de la page publique | |
| `/monitoring/probes/:id` | UptimeProbeDetailView | tous | Historique et latence d'une sonde | |
| `/monitoring/ssl/:id` | SSLCertificateDetailView | tous | Validité d'un certificat | |
| `/monitoring/host/:id` | MonitoringHostDetailView | tous | Service publié par NPM : sonde, certificat, trafic. **L'identifiant est celui d'un proxy NPM, pas d'un hôte.** | |
| `/logs` | LogsView | tous | Recherche dans les logs centralisés, volume, filtres | |
| `/traffic` | TrafficThreatsShell | A | Statistiques du trafic web par domaine et par IP | |
| `/security/threats` | TrafficThreatsShell | A | Menaces web, chronologie par IP, blocage CrowdSec | |
| `/security` | SecurityPostureView | tous | Résumé des quatre volets de sécurité | |
| `/security/exposure` | ExposureView | tous, acquittement O | Constats d'exposition par hôte | |
| `/security/firewall` | SecurityFirewallView | tous | Pare-feu Proxmox | Constats ; Règles ; Historique ; Évaluer |
| `/security/policy` | NetworkPolicyView | tous | Politique réseau voulue et écarts | Zones ; Flux ; Conformité |
| `/claude-access` | ClaudeAccessView | tous | Accès accordés à Claude et leur retrait | |
| `/oauth/consent` | ConsentView | tous, sans menu | Accord demandé par Claude | |
| `/network` | NetworkView | tous | Topologie en graphe ou en cartes, configuration des ports et services | Topologie ; Configuration |
| `/npm` | NPMView | tous | Services publiés par Nginx Proxy Manager, activation, sondes liées | |
| `/alerts` | AlertsView | tous | Alertes et règles | Vue active ; Règles ; Suivi de versions ; Historique ; Maintenance ; Modèles |
| `/audit` | AuditLogsView | O | Historique des actions | Commandes ; Connexions (A) ; Journal (A) |
| `/scheduled-tasks` | GlobalScheduledTasksView | tous, gestion O | Tâches planifiées de tous les hôtes | |
| `/runbooks` | RunbooksView | A | Suites d'actions et leurs exécutions | |
| `/git-webhooks` | GitWebhooksView | A | Webhooks Git et suivi de versions | Webhooks ; Suivi de versions |
| `/git-webhooks/:id` | GitWebhookDetailView | A | Détail et exécutions d'un webhook | |
| `/release-trackers/:id` | ReleaseTrackerDetailView | A | Détail et exécutions d'un suivi | |
| `/users` | UsersView | A | Comptes, rôles, accès | |
| `/settings` | SettingsView | A | Configuration du serveur | Général ; Notifications ; Intégrations ; Groupes d'hôtes ; Logs ; Rétention ; Menaces ; Avancé ; Maintenance |
| `/account` | AccountView | tous | Profil, mot de passe, MFA, passkeys | Profil ; Historique ; Connexions ; Clés API |
| toute autre URL | redirection vers `/` | | Aucune page « introuvable » | |

`/hosts/new` et `/hosts/:id` coexistent : `new` est réservé par la route fixe.

### 3.3 Droits de modification appliqués par le serveur

Établi par lecture de `server/internal/api/router.go` et des contrôles dans `handlers/`.

| Rôle minimal | Modifications |
|---|---|
| Administrateur | Hôtes : création, modification, suppression, clé, découverte, permissions. Proxmox : connexions, actions sur les machines, services, migration, capteurs, liens, pare-feu. NPM. Sondes, certificats, page de statut. Règles et modèles d'alerte, incidents, fenêtre de maintenance globale. Politique réseau. Runbooks, webhooks, création de suivis, identifiants de registre. Utilisateurs, paramètres, agents d'inventaire, détection dans les logs, blocage d'IP |
| Opérateur, ou droit « opérateur » sur l'hôte | Docker, APT, services système, journal, processus, sauvegardes, mise à jour de l'agent, tâches planifiées et personnalisées, maintenance d'un hôte, acquittement d'exposition. Configuration de la topologie et lancement d'un suivi : rôle global opérateur |
| Tout compte | Son profil, ses clés, sa double authentification, ses notifications |

### 3.4 Coquille de l'application

Présente autour de toutes les pages sauf `/login`, `/status` et `/oauth/consent`.

| Élément | Rôle |
|---|---|
| Barre latérale (`App.vue`, `navigation.ts`) | Menu, pastille des liens Proxmox à confirmer |
| Barre du haut | Recherche, pastille « hors ligne », cloche, menu du compte (profil, langue, déconnexion) |
| `NotificationBell` | Liste des notifications, résolution d'incident par l'administrateur, abonnement aux notifications du navigateur |
| `LocaleSwitcher` | Français ou anglais, aussi sur `/login` et `/status` |
| Bannières | Hors ligne, serveur injoignable, erreur HTTP |
| `ConfirmDialog`, `ToastContainer`, `CommandPalette` | Confirmation, messages brefs, recherche |
| `ErrorBoundary` | Isole les erreurs de rendu d'une page |
| `CommandLogPanel` | Panneau de sortie des commandes, partagé par 12 fichiers |
| `AppFooter` | Lien GitHub et version |
| PWA (`public/manifest.json`, `public/service-worker.js`, `main.ts`) | Installation, cache, notifications push, rechargement à la mise à jour. **Non testée** |

### 3.5 Modales

28 fichiers contiennent une fenêtre modale ou un panneau. **Ouvertes pendant l'audit** : palette de commandes (`CommandPalette`), confirmation (`ConfirmDialog`), règle d'alerte (`AlertRuleModal`), webhook (`WebhookModal`), tâche planifiée (`GlobalScheduledTasksView`) et runbook (`RunbooksView`).

**Repérées dans le code, non ouvertes** : `AccountApiKeysPanel`, `AlertRuleTemplateApplyModal`, `AlertRuleTemplateModal`, `AptScheduleModal`, `ComposeProjectsTab`, `DockerContainerComposeModal`, `DockerContainerInspectModal`, `HostPermissionModal`, `HostTasksTab`, `InventoryTokenDialog`, `MonitoringCertEditForm`, `MonitoringCreateForm`, `MonitoringProbeEditForm`, `MonitoringTrackerModal`, `StatusPageSettingsModal`, `NetworkFlowsTable`, `ProxmoxVncConsole`, `PveFirewallRuleModal`, `PayloadViewerModal`, `TrackableContainersModal`, `GitWebhooksView`, `ProxmoxNodeView`. `IPTimelineModal` et `DomainDetailsModal` construisent leur propre fenêtre, sans la classe commune ; elles n'ont pas été ouvertes non plus. `ProxmoxConsole` (terminal LXC) et le panneau de `NotificationBell` se comportent aussi comme des modales.

### 3.6 Temps réel

| Canal `/api/v1/ws/…` | Ouvert par | Rôle |
|---|---|---|
| `notifications` | `useNotifications`, partagé par toute l'application | Notifications |
| `dashboard`, `docker`, `apt`, `network` | `useDashboard`, `useDocker`, `useApt`, `useNetwork` | Image complète de la page |
| `hosts/:id` | `useHostDetail` | Image complète de la fiche |
| `commands/stream/:id` | `useCommandStream` | Sortie d'une commande |
| `proxmox/console/:id`, `proxmox/vnc/:id` | `useProxmoxConsole`, `useProxmoxVnc` | Consoles |

Les autres pages se rafraîchissent par minuteur. 14 composables, `StatusPageView` et `main.ts` contiennent un `setInterval` (annexe D).

## 4. Problèmes par gravité

### Critique

#### P1. Changer de fiche garde l'ancienne à l'écran (vérifié)

**Constat.** Depuis la fiche `web-01`, la recherche Ctrl+K vers `db-01` change l'URL en `/hosts/demo-db-01`, mais la page affiche toujours `web-01` ([capture](captures/01-mauvaise-fiche-hote.jpg)). Il faut recharger pour voir la bonne fiche.

| Fiche | Résultat | Preuve dans le code |
|---|---|---|
| Hôte | Ancienne fiche. Les actions visent l'hôte **affiché** : `apt update` est parti vers `demo-web-01` alors que l'URL indiquait `demo-db-01` | `composables/useHostDetail.ts:48` |
| Nœud Proxmox | Ancien titre. Les actions et les rechargements visent le nœud **de l'URL** : l'écran peut mélanger deux nœuds (lu : `:183`, `:205`, `:380`, `:488`) | `composables/useProxmoxNode.ts:520` |
| Machine Proxmox | Ancienne fiche. Elle peut se corriger seule à l'actualisation suivante (lu) | `composables/useProxmoxGuest.ts:104` |
| Webhook | Ancienne fiche | `composables/useGitWebhookDetail.ts:20` |
| Sonde | Ancienne fiche | `composables/useUptimeProbeDetail.ts:65`, `views/UptimeProbeDetailView.vue:40` |
| Certificat | Ancienne fiche | `composables/useSSLCertificateDetail.ts:23`, `views/SSLCertificateDetailView.vue:44` |
| Inventaire | Bonne machine, seul le titre reste faux | `components/inventory/InventoryTargetPanel.vue:260` : `loaded` n'est émis qu'au montage |
| Service publié, suivi de versions | Supposé : même code figé | `composables/useMonitoringHostDetail.ts:13`, `composables/useReleaseTrackerDetail.ts:23` |

**Pourquoi c'est critique.** Écran titré `pve-node-01`, onglet Services, clic sur « Redémarrer » : la requête interceptée est `POST /proxmox/nodes/ffa18d94-…/services/pveproxy/restart`, soit `pve-node-02`. Le nœud affiché est `bcdd47b9-…`. Aucune confirmation n'est demandée ([capture](captures/02-action-mauvais-noeud.jpg)). La liste des services et la réponse ont été simulées pour ce test, faute de nœud réel. La migration et l'actualisation APT lisent l'URL de la même façon (`useProxmoxNode.ts:469`, `:565`, lu).

**Cause.** `App.vue:268` affiche `<router-view />` sans clé, donc Vue réutilise la page. La plupart des fiches lisent l'identifiant une seule fois. Les tests des routes ont été faits par la recherche pour l'hôte, le nœud et la machine Proxmox, et par le routeur pour les autres.

### Majeur

#### P2. Consulter la topologie écrit la configuration (vérifié)

Chaque ouverture de `/network` envoie `PUT /api/v1/network/config` et ajoute une ligne `update_network_config` à l'audit. Le lecteur reçoit un refus, une bannière rouge et « ✗ Erreur » ([capture](captures/04-lecteur-reseau.jpg)).

- **Cause** : douze observateurs (`composables/useNetwork.ts:81-92`) se déclenchent quand la configuration arrive, comme si l'utilisateur l'avait modifiée.
- **Risque de perte (supposé)** : si la lecture échoue, `topologyConfigLoaded` passe quand même à vrai (`useNetwork.ts:121`). La modification suivante enregistrerait alors les valeurs par défaut par-dessus la vraie configuration.

#### P3. Droits dispersés et messages d'erreur injustifiés (vérifié)

- **Le lecteur voit « Vous n'avez pas les droits nécessaires pour cette action » en ouvrant simplement** `/`, `/network`, `/proxmox`, `/security` et `/account` ([capture](captures/03-lecteur-dashboard.jpg)). Les pages appellent des API d'administration sans vérifier le rôle, et `api/client.ts:166` affiche tout refus en bannière.
- **D'autres refus partent sans bannière durable** : `/alerts` (4 appels `capabilities`), `/hosts/new` (`discovery/limits`), la fiche d'une machine Proxmox (`proxmox/instances/:id`). L'opérateur est touché aussi : `/`, `/security`, `/proxmox`, `/alerts`, `/hosts/new`, machine Proxmox.
- **Des commandes réservées à l'administrateur s'affichent pour tous**, sans test de rôle dans le composant :
  - « Ajouter un hôte », y compris pour l'opérateur, à qui `ROLE_PERMISSIONS` accorde `manage:hosts` alors que le serveur refuse (`handlers/hosts.go:26`) ;
  - « Modifier » sur la fiche hôte, la source des métriques et la suppression du lien Proxmox ;
  - 19 interrupteurs actifs sur `/npm` et 356 champs actifs dans la configuration réseau, mesurés avec le compte lecteur ;
  - services, migration et source des capteurs d'un nœud Proxmox (lu).
- **Un lien sans issue** : « Suivi via Git / Automatisation » sur le Dashboard mène un lecteur à une page interdite.
- **Une page interdite renvoie à l'accueil sans explication** (`router/index.ts:291-294`).
- **Les droits sont décrits à quatre endroits** : routes, `config/navigation.ts`, `ROLE_PERMISSIONS` (`stores/auth.ts:20`) et tests de rôle recopiés (`useDashboard.ts:127`, `useApt.ts:123`, `useDocker.ts:34`, `useGlobalScheduledTasks.ts:135`, `useAuditLogs.ts:48`, `DashboardDockerVersions.vue:252`) alors que `auth.canManage` existe (`stores/auth.ts:78`).
- **Les droits par hôte sont inconnus de l'interface** : `getMyHostPermissions` n'est appelée nulle part (lu).
- **Le serveur ne les applique qu'en partie (vérifié).** Un lecteur limité à `web-01` a pu lire `db-01` :

| Refusé (403) ou filtré | Lisible malgré la limite |
|---|---|
| `/hosts/demo-db-01`, `/complete`, `/metrics/history` | `/hosts` (12 hôtes) |
| `/exposure/findings`, `/inventory/targets` | `/hosts/demo-db-01/containers`, `/commands/history`, `/compose-projects`, `/apt`, `/timeline`, `/backup`, `/scheduled-tasks` |
| | `/scheduled-tasks`, `/docker/containers` |
| | WebSocket `hosts/demo-db-01`, `dashboard`, `docker`, `apt`, `network` |

  La fiche `db-01` s'affiche donc à l'écran, remplie par le WebSocket. `/logs/search` n'a pas pu être départagé.

#### P4. On ne sait plus où se trouve chaque fonction (vérifié)

- **« Hôtes » n'existe pas dans le menu.** L'objet central de l'outil se trouve dans le Dashboard, sous les points d'attention, les indicateurs, le cluster et la posture ([bureau](captures/05-dashboard-bureau.jpg), [mobile](captures/06-dashboard-mobile.jpg)). Sur mobile, il faut descendre d'environ 1 700 px.
- **Le menu n'indique plus où l'on est** sur `/hosts/:id`, `/hosts/new`, `/account` et `/release-trackers/:id`.
- **24 entrées en 6 groupes.** En 1440 × 900, Runbooks, Git / Automatisation, Paramètres, Utilisateurs et Audit sont sous l'écran.
- **Les noms changent d'un endroit à l'autre** :

| Menu | Titre | URL |
|---|---|---|
| Trafic web | Stats web | `/traffic` |
| Topologie | Architecture réseau logique | `/network` |
| NPM | Proxy Hosts NPM | `/npm` |
| Mises à jour | APT — Mises à jour système | `/apt` |
| Commandes et Audit | Audit | `/audit` |
| Posture | Posture de sécurité | `/security` |

- **Un mot, plusieurs sens.** « Maintenance » désigne les fenêtres de silence des alertes, l'onglet APT et sauvegardes d'un hôte, et la zone sensible des Paramètres. « Logs » désigne une page, un onglet d'hôte et un réglage.
- **Le classement mélange les logiques** : par objet (Docker, Proxmox), par intention (Observer), par outil (NPM, Git). Deux entrées, Commandes et Audit, mènent à la même page. « Accès de Claude » est rangé dans Sécurité, à côté des constats réseau.
- **Tous les onglets du navigateur s'appellent « ServerSupervisor »** : aucun titre par page.

#### P5. Le mobile est une réduction du bureau (vérifié, 390 px)

- **Tableaux.** Environ 75 fichiers contiennent un tableau, aucun n'a de présentation mobile. Le contenu défile latéralement dans un cadre de 372 px : Docker 1 241, conteneurs d'un hôte 1 200, Monitoring 1 177, métriques d'un hôte 1 123, Intégrations 1 094, Dashboard 1 082, Proxmox 1 072. Les colonnes de droite, dont les actions, sont hors écran ([projets Compose](captures/08-docker-compose-mobile.jpg)).
- **Règles d'alerte** : une règle occupe environ 270 à 340 px de haut, son nom tenant dans une colonne étroite ([capture](captures/09-regles-alerte-mobile.jpg)).
- **En-tête** : deux barres, 113 px au total. Aucune ne reste visible : après défilement, il faut remonter toute la page pour atteindre le menu, la recherche ou les notifications.
- **Menu** : 24 liens de 32 px, 1 132 px de haut ([capture](captures/07-menu-mobile.jpg)).
- **Pages interminables** : `/logs` 72 967 px (500 lignes sans pagination), Paramètres avancés 13 072, logs d'un hôte 9 497, APT 5 191, Dashboard 3 565.
- **Longs formulaires** : la première étape d'une règle d'alerte mesure 2 024 px, ses boutons sont tout en bas ([capture](captures/11-modale-regle-mobile.jpg)).
- **Petites cibles** : moins de 32 px pour 251 éléments sur 414 dans la configuration réseau, 47 sur 213 dans Docker, 27 sur 58 sur le Dashboard, 27 sur 34 dans NPM.
- **Débordements de page** : onglet réseau d'un hôte 482 px, APT d'un hôte 412, compte 394, flux de la politique réseau 392. Le reste tient dans 390 px.
- **Superpositions** : le bouton bleu de console couvre du contenu ([capture](captures/15-hote-mobile.jpg)) ; la légende cache une partie du graphe réseau ([capture](captures/10-topologie-mobile.jpg)).
- **Seuils dispersés** : 480, 575, 576, 640, 767, 768, 900, 991, 992 et 1200 px cohabitent.

#### P6. La même fonction existe à plusieurs endroits (vérifié)

| Fonction | Emplacements |
|---|---|
| Suivi de versions | `/alerts?tab=releases`, `/git-webhooks?tab=trackers`, bloc du Dashboard, `/release-trackers/:id` |
| Tâches planifiées | `/scheduled-tasks` (vue de 886 lignes) et onglet d'hôte (`HostTasksTab`, 617 lignes), deux codes distincts avec chacun sa modale |
| Historique des commandes | `/audit`, `/account`, fiche hôte |
| Services publiés | `/npm`, `/monitoring`, `/monitoring/host/:id`, exposition d'un hôte |
| Conteneurs | `/docker` et onglet d'hôte |
| Mises à jour | `/apt`, onglet d'hôte, onglet d'un nœud Proxmox, inventaire (correctifs) |
| Pare-feu Proxmox | `/security/firewall`, onglet d'un nœud, fiche d'une machine |
| Posture | `/security` et bloc du Dashboard |

Montrer un objet dans son contexte et dans une vue globale est utile. Le problème est de l'écrire deux fois, ou de ne pas savoir quel écran est la référence.

#### P7. Ajouter un module oblige à modifier les autres (vérifié)

Le code est rangé par type : 106 composables à plat dans un seul dossier, les API dans un objet unique, les types dans un fichier généré de 3 866 lignes. Une fonction est donc éparpillée.

Le module Inventaire, le plus récent, a modifié **20 fichiers existants** hors tests et types générés : `api/client.ts`, `api/index.ts`, `useHostTabs.ts`, `useLogin.ts`, `useUsers.ts`, `navigation.ts`, `router/index.ts`, `agentInstall.ts`, `HostDetailView.vue`, `UsersView.vue` et 10 fichiers de traduction. Une partie vient de l'accès de Claude, livré en même temps.

Trois points obligent toujours à toucher l'existant : le routeur, le menu et les onglets de la fiche hôte. S'y ajoutent les cas particuliers de `App.vue:380-396`, qui connaît `/security` et `/audit`.

#### P8. Pas de règle commune pour les données (vérifié)

- **Où vit une donnée ?** 4 stores Pinia (318 lignes), des variables partagées au niveau du module (`useNotifications`, `useAttentionCenter`, `useCommandPalette`, `useConfirmDialog`) et l'état local des composables. Rien n'indique quand utiliser quoi.
- **Qui appelle l'API ?** 27 composants l'appellent directement, ainsi que `App.vue`, `StatusPageView` et la majorité des composables. 54 méthodes ont au moins deux appelants, sans cache commun : `getIPInventory`, `getProxmoxNodes`, `getNotifications` et `runReleaseTracker` en ont 4.
- **Requêtes en double** : `GET /notifications` part 2 fois sur chaque page connectée, 3 fois sur les alertes et la fiche hôte, dont une avec d'autres paramètres. La fiche hôte lance 20 requêtes, le Dashboard, Monitoring et un nœud 14, les Paramètres 12.
- **Cinq façons de rafraîchir** : image WebSocket, `useAutoRefresh`, `setInterval` manuel, suivi d'une commande, bouton.
- **L'état d'un onglet se garde de quatre façons** : dans l'URL (hôte, nœud, paramètres, audit, alertes, webhooks, inventaire), dans le navigateur (Docker, vue réseau), nulle part (politique, pare-feu, ajout d'hôte, topologie), ou lu sans être écrit (compte). Un lien partagé ou un retour arrière ne donne donc pas toujours le même écran.

#### P9. Quelques fichiers portent trop de choses (vérifié)

27 fichiers applicatifs, hors types générés, font 583 lignes ou plus. Les principaux :

| Fichier | Lignes | Ce qu'il mélange |
|---|---|---|
| `views/HostDetailView.vue` + `useHostDetail.ts` | 906 + 744 | 9 domaines dans une fiche |
| `views/GlobalScheduledTasksView.vue` | 886 | Liste, filtres, modale, exécution |
| `views/DashboardView.vue` + `useDashboard.ts` | 885 + 564 | Accueil et gestion du parc |
| `components/network/NetworkTopologyConfig.vue` | 832 | Formulaire de tous les hôtes et ports |
| `components/alerts/AlertRuleStepSource.vue` | 828 | Toutes les sources d'alerte |
| `components/settings/SettingsAdvancedConfigCard.vue` | 825 | Tous les réglages serveur, page de 9 418 px |
| `components/security/IPTimelineModal.vue` | 821 | Modale devenue une page |
| `views/ProxmoxNodeView.vue` + `useProxmoxNode.ts` | 812 + 665 | 10 onglets |
| `composables/useCommandPalette.ts` | 746 | Connaît tous les domaines |
| `App.vue` | 703 | Coquille, menu, session, hors-ligne |

### Moyen

| N° | Problème | Preuve |
|---|---|---|
| P10 | **La pastille « 2 hors ligne » dépend de la page visitée.** Présente sur le Dashboard ou les Alertes, absente sur Docker, NPM, Monitoring ou une fiche hôte ouverte directement | Vérifié. `App.vue:330` compte les hôtes du store, que seules certaines pages chargent |
| P11 | **Une page peut s'ouvrir en bas.** Du Dashboard défilé, une fiche hôte s'ouvre déjà défilée, à 68 px en bureau et 479 en mobile | Vérifié. Aucun `scrollBehavior`, et c'est `body` qui défile (`style.css:4`, `:129`) |
| P12 | **Une erreur JavaScript imprévue remplace toute l'application** par un écran fatal, même si elle vient d'un bloc secondaire | Lu : `main.ts:50-70`, `:113`, `:173`. Les erreurs réseau connues sont filtrées et `ErrorBoundary` retient les erreurs de rendu. Restent les erreurs globales et les promesses rejetées |
| P13 | **La session n'est jamais prolongée.** Le jeton dure 24 h par défaut. Le serveur propose un renouvellement que le front n'appelle pas : un refus 401 déconnecte aussitôt | Lu : `api/auth.ts:22` sans appelant, `api/client.ts:161`, `server/internal/config/config.go:285` |
| P14 | **Une même gravité change de couleur.** « Élevée » est orange dans Exposition et rouge dans Politique ; « Moyenne » est bleue puis jaune | Vérifié : `utils/exposure.ts:5-10`, `views/NetworkPolicyView.vue:674`, captures [12](captures/12-exposition-bureau.jpg) et [13](captures/13-politique-conformite-bureau.jpg) |
| P15 | **Chaque page refait son cadre.** En-tête recopié dans la plupart des vues, fil d'Ariane absent d'Exposition, Logs, Pare-feu, Posture, Inventaire et Accès de Claude, 14 valeurs différentes de l'attribut `class` des tableaux, 18 fichiers avec des cartes d'indicateur faites main | Vérifié par recherche. Politique réseau n'utilise pas les onglets communs |
| P16 | **JavaScript lourd sur les pages à graphiques** : 1,5 à 1,8 Mo décompressés, contre 0,6 à 0,8 sur la plupart des autres et 1,2 pour la topologie. La connexion charge 1,1 Mo | Vérifié. La bibliothèque de graphiques pèse 960 Ko, 284 compressés. Une seconde variante de 957 Ko est construite, mais n'a pas été chargée sur les pages mesurées |
| P17 | **La page de statut publique, ouverte en étant connecté, lance les appels privés** (notifications et temps réel). Sans session, elle n'appelle que l'API publique | Vérifié : 4 requêtes contre 1 |
| P18 | **Redémarrer un service Proxmox ne demande aucune confirmation**, alors que Docker, les services d'un hôte, `apt upgrade` et l'alimentation des machines en demandent une | Vérifié pour Proxmox, lu pour les autres : `useDocker.ts:58`, `HostSystemdPanel.vue:145`, `utils/aptConfirm.ts`, `useProxmoxGuestActions.ts:48` |

### Mineur

- **P19.** Le pied de page affiche `v1.0.0`, version de `frontend/package.json` (`vite.config.js:15`), alors que le produit est en 12.x. Le numéro passé à la publication n'alimente pas ce fichier (lu : `.github/workflows/release.yml:243`, `server/Dockerfile:16`).
- **P20.** Code inutilisé : `useExposureSummary.ts`, `useFormValidator.ts` et 18 méthodes d'API marquées « personne » en annexe E.
- **P21.** Environ 25 usages de `any`, concentrés dans `HostDetailView` et `DashboardView`. `useHostDetail` manipule des objets non typés.
- **P22.** Clés d'onglet en deux langues : `planifiees`, `securite`, `reseau-flux` à côté de `metrics`, `capabilities`.
- **P23.** Une URL inconnue renvoie à l'accueil, sans message.

## 5. Causes communes

| Cause | Problèmes expliqués |
|---|---|
| **C1. Pas de notion de module.** Une fonction n'a ni dossier, ni déclaration unique de ses routes, menus, droits et onglets | P4, P6, P7, P9, P20, P21 |
| **C2. Pas de couche de données commune.** Chaque écran choisit son chargement, son cache et son rafraîchissement | P2, P8, P10, P17 |
| **C3. L'URL n'est pas la référence de l'écran.** Identifiant, onglet et défilement sont gérés au cas par cas | P1, P8, P11, P22, P23 |
| **C4. Droits sans source unique.** Le front devine, le serveur refuse | P3, P18 |
| **C5. Pas de gabarits partagés pour la page, la liste et la fiche** | P5, P14, P15, P18 |
| **C6. Coquille de l'application trop chargée ou incomplète** | P11, P12, P13, P16, P19 |

Côté serveur, trois contrats contraignent le front :

- **Les droits par hôte sont appliqués en partie et ne sont pas joints aux données.** Une fiche ne dit pas ce que l'utilisateur peut y faire. Des droits par hôte fiables demandent un travail serveur.
- **Les WebSocket de page envoient une image complète.** Le découpage d'une page en blocs indépendants en dépend.
- **Certaines lectures utiles à tous sont réservées aux administrateurs**, comme `/settings` lu par le Dashboard et `/proxmox/instances`.

## 6. Ce qui fonctionne et doit être conservé

- **`config/navigation.ts`** : une seule liste pour le menu et la recherche, filtrée par rôle. C'est la base d'un registre de modules.
- **La recherche Ctrl+K**, qui trouve pages et objets.
- **`useWebSocket`** : reconnexion progressive, reprise après veille, connexion de notifications partagée.
- **Le store `hosts`**, source unique du statut des hôtes quand il est chargé.
- **Les briques communes** : `EntityTabShell` (10 fichiers), `useModalChrome` (27), `EmptyState` (81), `LoadingSkeleton` (79), `SortableHeader` (36), `PageRefreshBar` (15), `getMetricColorClass`.
- **Le chargement des pages à la demande**, avec reprise après un déploiement.
- **Les types générés depuis Go** et la règle « un composable par vue ». Les vues n'appellent plus l'API.
- **La traduction français / anglais** avec contrôle automatique.
- **Les tests** : 291 fichiers, 2 284 tests, tous réussis, à côté du code.
- **L'accessibilité de base** : lien d'évitement, onglets et modales au clavier.
- **Les écrans récents** comme modèle. L'Inventaire est le seul à avoir des listes lisibles en 390 px, un identifiant réactif et son onglet dans l'URL.
- **Peu de débordements** : 4 écrans dépassent 390 px. Aucune erreur dans la console en administrateur, hors Proxmox désactivé.

## 7. Ce qui n'a pas été atteint

| Écran ou état | Raison |
|---|---|
| Consoles VNC et terminal, graphiques en direct, services et pare-feu réels de Proxmox | Il faut un vrai nœud. Les requêtes répondent 502 |
| Code TOTP, passkey, connexion OIDC, changement de mot de passe obligatoire | Non configurés dans la base de test |
| Demande d'accès de Claude valide et liste d'accès | Fonction désactivée : seuls les états « indisponible » ont été vus |
| Inventaire rempli, onglet Changements rempli | Aucun relevé dans les données fictives |
| Résultats de découverte réseau, exécution d'une commande et sa sortie | Aucun scan ni agent lancé |
| `/release-trackers/:id` sur la version étudiée | Vu sur le commit précédent, non rouvert à cause de l'appel externe décrit en section 8 |
| 22 fichiers de modales, `IPTimelineModal`, `DomainDetailsModal` et panneau de notifications | Repérés dans le code seulement (section 3.5) |
| Capture mobile de `/logs` | Page trop haute pour être encodée. Mesures valides |
| Service worker, installation et notifications push | Bloqués pendant les mesures |
| Mobile en opérateur et lecteur, interface en anglais, vrai téléphone, tablette, mode hors ligne | Non parcourus |

## 8. Hors sujet, non corrigé

- **Sécurité : cloisonnement par hôte incomplet (vérifié).** Un compte limité à certains hôtes lit une grande partie des données des autres, par l'API et par le temps réel. Le détail est en P3. Côté code, `registerDockerRoutes` et `registerAPTRoutes` n'utilisent pas `HostPermissionMiddleware`, et les canaux de page vérifient la session mais pas l'hôte (`server/internal/ws/endpoints.go`). Les écritures n'ont pas été testées. **Sans effet si aucun compte n'a de restriction par hôte.** Aucune recherche de faille systématique n'a été faite.
- **Appel externe en mode démonstration.** Ouvrir un suivi de versions fictif a fait interroger l'API publique de GitHub par le serveur, pour le dépôt `grafana/grafana`. C'est arrivé pendant cet audit. `DEMO_MODE` ne bloque pas cet appel, alors que sa description annonce le contraire (`server/internal/config/registry.go:106`).
- **Migrations concurrentes.** Deux processus démarrés ensemble sur une base vide ont tous deux échoué. Observé une fois, à cause de mon lancement simultané. Cela compte surtout si plusieurs serveurs partagent une base.

## 9. Questions avant l'étape 2

Une proposition par défaut suit chaque question.

1. **Qui utilise l'outil, et avec quels rôles ?** Vous seul, ou aussi des opérateurs et lecteurs avec des droits par hôte ? *Par défaut : droits complets, y compris par hôte, ce qui impose de compléter le serveur.*
2. **Que doit-on pouvoir faire sur mobile ?** Consulter et traiter l'urgence (alerte, redémarrage, mise à jour), ou tout, y compris les longs formulaires ? *Par défaut : consultation et actions partout, configuration avancée utilisable mais pensée pour le bureau.*
3. **Séparer « Hôtes » du Dashboard ?** *Par défaut : oui. Le Dashboard dit ce qui demande attention, Hôtes liste le parc.*
4. **Peut-on regrouper des entrées de menu ?** Par exemple une page Automatisation pour les tâches, runbooks, webhooks et suivis, et NPM réuni aux services surveillés. *Par défaut : oui, une dizaine d'entrées au plus.*
5. **Les anciennes adresses doivent-elles continuer à marcher ?** *Par défaut : oui, par redirection.*
6. **Quels modules prévoyez-vous ensuite ?** Cela décide des points d'extension : menu, onglet d'hôte, bloc du Dashboard, réglages.
7. **P1, P2 et le cloisonnement par hôte : correction immédiate ou dans les lots ?** *Par défaut : un premier petit lot, avant le module pilote.*

---

# Inventaire détaillé

Annexes extraites du code par script, au commit `0bd304d7`. Les imports et appels indirects écrits de façon inhabituelle peuvent échapper à l'extraction.

## Annexe A. Liens de chaque vue

Pour chaque vue : ce qu'elle atteint par ses imports, directs ou non. Les méthodes d'API sont celles qu'appelle le code atteint, y compris dans une fenêtre jamais ouverte. Le détail HTTP est en annexe E.

### `AccountView` (483 lignes)

- Composants directs (6) : AccountApiKeysPanel, AccountSecurityPanel, CommandLogPanel, EmptyState, EntityTabShell, LoadingSkeleton
- Composants indirects (5) : SortableHeader, ConnectionsTable, SystemdTable, ResticBackupSummaryCard, ProcessesTable
- Composables directs (1) : useAccount
- Composables indirects (11) : useTableSort, useApiKeys, useAbortSignal, useConfirmDialog, useDateFormatter, useModalChrome, useAccountSecurity, useStatusBadge, useHostProcesses, useCommandStream, useCommandLogViewer
- Stores : useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (18) : beginWebAuthnRegistration, changePassword, createApiKey, deleteWebAuthnCredential, disableMFA, finishWebAuthnRegistration, getCommandStatus, getCommandsHistory, getLoginEvents, getMFAStatus, getProfile, listMyApiKeys, listWebAuthnCredentials, revokeAllSessions, revokeApiKey, sendProcessesCommand, setupMFA, verifyMFA

### `AddHostView` (454 lignes)

- Composants directs (1) : NetworkDiscoveryPanel
- Composants indirects (3) : EmptyState, AgentDiscoveryPanel, DiscoveryJobResult
- Composables directs (1) : useAddHost
- Composables indirects (4) : useAgentDiscovery, useCommandStream, useConfirmDialog, useNetworkDiscovery
- Stores : aucun
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (12) : cancelDiscoveryJob, discoverHosts, getDiscoveryJob, getDiscoveryLimits, getHost, getHosts, getIPInventory, registerHost, registerHostsBulk, startArpDiscovery, startPortScan, startSnmpProbe

### `AlertsView` (462 lignes)

- Composants directs (11) : AlertIncidentList, AlertReleaseSummary, AlertRuleList, AlertRuleModal, AlertRuleTemplateList, AlertRuleTemplateModal, AlertRuleTemplateApplyModal, MaintenanceWindowsPanel, WarRoomPanel, ErrorBoundary, EntityTabShell
- Composants indirects (13) : BadgePill, SortableHeader, EmptyState, LoadingSkeleton, PaginationNav, AlertRuleStepSource, AlertRuleStepConditions, AlertRuleStepNotifications, AlertRuleCommandTrigger, DispatchStepEditor, CronBuilder, RestrictedSelect, WarRoomSeverityColumn
- Composables directs (5) : useAutoRefresh, useAlertsPage, useNotificationHistory, useAlertRuleTemplates, useNotifications
- Composables indirects (8) : useDateFormatter, useTableSort, useAlertRuleForm, useModalChrome, useMaintenanceWindows, useConfirmDialog, useGlobalToast, useWebSocket
- Stores : useAuthStore, useAlertRulesStore, useHostsStore
- Temps réel : `/api/v1/ws/notifications`
- Méthodes d'API (34) : acknowledgeAlertIncident, applyAlertRuleTemplate, createAlertRule, createAlertRuleTemplate, createGlobalMaintenanceWindow, createMaintenanceWindow, deleteAlertRule, deleteAlertRuleTemplate, deleteMaintenanceWindow, downloadAlertRuleTestLogs, getAgentAlertRuleCapabilities, getAlertRuleTemplates, getAlertRules, getAllMaintenanceWindows, getBackupGroups, getBackupProfiles, getDockerAlertCapabilities, getHostCapabilities, getHostCustomTasks, getHostGroups, getHosts, getMaintenanceWindowsForHost, getNotifications, getProxmoxAlertRuleCapabilities, getPushVapidPublicKey, getReleaseTrackers, getSyntheticAlertRuleCapabilities, markNotificationsRead, resolveAlertIncident, subscribePush, testAlertRule, unsubscribePush, updateAlertRule, updateAlertRuleTemplate

### `AptView` (279 lignes)

- Composants directs (7) : CommandLogPanel, WsStatusBar, LoadingSkeleton, EmptyState, AptToolbar, AptHostCard, AptScheduleModal
- Composants indirects (9) : SystemdTable, SortableHeader, ResticBackupSummaryCard, ProcessesTable, DataToolbar, CVEList, CVEBadge, AptPendingPackagesList, CronBuilder
- Composables directs (2) : useApt, useGlobalToast
- Composables indirects (9) : useStatusBadge, useDateFormatter, useHostProcesses, useCommandStream, useTableSort, useModalChrome, useWebSocket, useConfirmDialog, usePendingCommand
- Stores : useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`, `/api/v1/ws/apt`
- Méthodes d'API (4) : createScheduledTask, sendAptCommand, sendProcessesCommand, updateHostAgent

### `AuditLogsView` (538 lignes)

- Composants directs (9) : EntityTabShell, PaginationNav, CommandLogPanel, EmptyState, DataToolbar, SortableHeader, LoadingSkeleton, AuditSecurityPanel, ConnectionsTable
- Composants indirects (3) : SystemdTable, ResticBackupSummaryCard, ProcessesTable
- Composables directs (2) : useDateFormatter, useAuditLogs
- Composables indirects (7) : useConfirmDialog, useGlobalToast, useStatusBadge, useCommandLogViewer, useCommandStream, useHostProcesses, useTableSort
- Stores : useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (9) : cancelCommand, exportAuditLogs, getAuditLogs, getCommandStatus, getCommandsHistory, getLoginEventsAdmin, getSecuritySummary, sendProcessesCommand, unblockIP

### `ClaudeAccessView` (188 lignes)

- Composants directs (2) : EmptyState, LoadingSkeleton
- Composants indirects (0) : aucun
- Composables directs (2) : useClaudeAccess, useDateFormatter
- Composables indirects (2) : useAbortSignal, useConfirmDialog
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (2) : getClaudeAccess, revokeClaudeAccess

### `ConsentView` (244 lignes)

- Composants directs (1) : LoadingSkeleton
- Composants indirects (0) : aucun
- Composables directs (1) : useConsent
- Composables indirects (1) : useAbortSignal
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (4) : approveConsent, beginConsentWebAuthn, denyConsent, getConsentRequest

### `DashboardView` (885 lignes)

- Composants directs (11) : RelativeTime, WsStatusBar, ProxmoxClusterCard, DashboardKPIs, DashboardDockerVersions, DashboardPosture, LoadingSkeleton, PaginationNav, SortableHeader, EmptyState, BulkActionBar
- Composants indirects (0) : aucun
- Composables directs (2) : useDashboard, useAttentionCenter
- Composables indirects (6) : useRelativeTime, useDateFormatter, useAutoRefresh, useSecurityPosture, useWebSocket, useConfirmDialog
- Stores : useDashboardStore, useHostsStore, useAuthStore
- Temps réel : `/api/v1/ws/dashboard`
- Méthodes d'API (15) : getAptCVESummary, getAttention, getDashboardInit, getExposureSummary, getHosts, getMetricsSummary, getNetworkPolicy, getNetworkPolicyCompliance, getProxmoxNodeMetrics, getProxmoxSummary, getPveFirewallOverview, getSettings, getWebLogsSummary, runReleaseTracker, sendAptCommand

### `DockerView` (131 lignes)

- Composants directs (5) : WsStatusBar, EntityTabShell, DockerContainersTab, ComposeProjectsTab, CommandLogPanel
- Composants indirects (14) : SortableHeader, EmptyState, PaginationNav, BulkActionBar, DockerContainersToolbar, DataToolbar, DockerContainerRow, DockerPortBadges, DockerComposeBadge, DockerContainerComposeModal, DockerContainerInspectModal, SystemdTable, ResticBackupSummaryCard, ProcessesTable
- Composables directs (2) : useLocalStorage, useDocker
- Composables indirects (14) : useModalChrome, useDockerContainerPorts, useDockerContainerVersions, useDockerContainerList, usePagination, useStatusBadge, useDateFormatter, useHostProcesses, useCommandStream, useTableSort, useWebSocket, useConfirmDialog, useGlobalToast, usePendingCommand
- Stores : useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`, `/api/v1/ws/docker`
- Méthodes d'API (3) : runReleaseTracker, sendDockerCommand, sendProcessesCommand

### `ExposureView` (132 lignes)

- Composants directs (2) : LoadingSkeleton, ExposureFindingsTable
- Composants indirects (1) : EmptyState
- Composables directs (1) : useExposureFindings
- Composables indirects (0) : aucun
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (5) : ackExposureFinding, getExposureFindings, getExposureSummary, getHostExposureFindings, unackExposureFinding

### `GitWebhookDetailView` (256 lignes)

- Composants directs (7) : RelativeTime, LoadingSkeleton, WebhookUrlCard, WebhookExecutionList, WebhookModal, PayloadViewerModal, CommandLogPanel
- Composants indirects (9) : PaginationNav, EmptyState, WebhookTrackerFields, WebhookGitInstanceFields, WebhookEnvVarsCard, SystemdTable, SortableHeader, ResticBackupSummaryCard, ProcessesTable
- Composables directs (1) : useGitWebhookDetail
- Composables indirects (12) : useRelativeTime, useDateFormatter, useConfirmDialog, usePagination, useModalChrome, useWebhookForm, useStatusBadge, useHostProcesses, useCommandStream, useTableSort, useCommandLogViewer, useAbortSignal
- Stores : useHostsStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (10) : getCommandStatus, getGitWebhook, getHostCustomTasks, getHosts, getPickableContainers, getRegistryCredentials, getWebhookExecutions, regenerateWebhookSecret, sendProcessesCommand, updateGitWebhook

### `GitWebhooksView` (654 lignes)

- Composants directs (8) : EmptyState, EntityTabShell, LoadingSkeleton, WebhookUrlCard, WebhookExecutionList, WebhookModal, TrackableContainersModal, CommandLogPanel
- Composants indirects (9) : RelativeTime, PaginationNav, WebhookTrackerFields, WebhookGitInstanceFields, WebhookEnvVarsCard, SystemdTable, SortableHeader, ResticBackupSummaryCard, ProcessesTable
- Composables directs (2) : useGitWebhooksPage, useModalChrome
- Composables indirects (10) : useConfirmDialog, useWebhookForm, useCommandLogViewer, useCommandStream, useRelativeTime, useDateFormatter, usePagination, useStatusBadge, useHostProcesses, useTableSort
- Stores : useHostsStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (18) : checkReleaseTrackerNow, createGitWebhook, createReleaseTracker, createReleaseTrackersBulk, deleteGitWebhook, deleteReleaseTracker, getCommandStatus, getGitWebhooks, getHostCustomTasks, getHosts, getPickableContainers, getRegistryCredentials, getReleaseTrackers, getTrackableContainers, regenerateWebhookSecret, sendProcessesCommand, updateGitWebhook, updateReleaseTracker

### `GlobalScheduledTasksView` (886 lignes)

- Composants directs (9) : DataToolbar, SortableHeader, BulkActionBar, EmptyState, LoadingSkeleton, CronBuilder, DispatchStepEditor, PageRefreshBar, CommandLogPanel
- Composants indirects (4) : RestrictedSelect, SystemdTable, ResticBackupSummaryCard, ProcessesTable
- Composables directs (2) : useGlobalScheduledTasks, useModalChrome
- Composables indirects (10) : useStatusBadge, useDateFormatter, useHostProcesses, useCommandStream, useTableSort, useGlobalToast, useConfirmDialog, usePendingCommand, useHostCommandConsole, useAutoRefresh
- Stores : useHostsStore, useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (11) : createScheduledTask, deleteScheduledTask, getAllScheduledTasks, getBackupGroups, getBackupProfiles, getHostCustomTasks, getHosts, getScheduledTaskExecutions, runScheduledTask, sendProcessesCommand, updateScheduledTask

### `HostDetailView` (906 lignes)

- Composants directs (25) : NetworkFlowsTable, HostProcessesPanel, WsStatusBar, HostAptTab, HostBackupTab, HostDiagnosticsBanner, EntityTabShell, HostDockerTab, HostDetailHeader, HostProxmoxLinkPanel, HostOverviewTab, HostMetricsTab, HostSecurityTab, HostPermissionModal, HostEditForm, HostExposureTab, InventoryTargetPanel, LogViewer, HostSystemTab, HostTasksTab, HostCustomTasksTab, HostTimelineTab, HostCapabilitiesTab, LoadingSkeleton, CommandLogPanel
- Composants indirects (33) : ProxmoxConsole, SystemdTable, SortableHeader, ResticBackupSummaryCard, ProcessesTable, ProxmoxVncConsole, EmptyState, NetworkFlowsHistoryChart, TimeRangePicker, CVEList, CVEBadge, AptPendingPackagesList, RestrictedSelect, DockerPortBadges, DockerComposeBadge, RelativeTime, BadgePill, HostMetricsPanel, MetricsSourceBadge, DiskMetricsCard, DiskHistoryChart, DiskHealthCard, ProxmoxHostDiskHealthCard, ExposureDomainsPanel, DomainDetailsModal, PaginationNav, PageRefreshBar, ExposureFindingsTable, ExposureSurfacePanel, InventoryStatusBadge, HostSystemdPanel, CronBuilder, DispatchStepEditor
- Composables directs (5) : useHostDetail, useHostLxcConsole, useHostTabs, useDiskMetrics, useDiskHealth
- Composables indirects (34) : useHostCommandConsole, useCommandStream, usePendingCommand, useConfirmDialog, useWebSocket, useStatusBadge, useDateFormatter, useHostProcesses, useTableSort, useProxmoxConsole, useModalChrome, useProxmoxVnc, useNetworkFlowsHistory, useNetworkFlows, useBackup, useDockerContainerPorts, useGlobalToast, useRelativeTime, useHostMetricsHistory, useDiskMetricsHistory, useProxmoxHostDisks, useAutoRefresh, useDomainDetails, useUptimeProbes, usePagination, useSslCertificates, useExposureFindings, useExposureSurface, useInventoryTarget, useAbortSignal, useInventoryText, useLogs, useLocalStorage, useToast
- Stores : useAuthStore, useHostsStore
- Temps réel : `/api/v1/ws/hosts/${hostId}`, `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`, `${protocol}://${window.location.host}/api/v1/ws/proxmox/console/${encodeURIComponent(guestId)}`, `${protocol}://${window.location.host}/api/v1/ws/proxmox/vnc/${encodeURIComponent(guestId)}`
- Méthodes d'API (77) : ackExposureFinding, blockCrowdSecIP, checkSSLCertificateNow, checkUptimeProbeNow, createProxmoxLink, createSSLCertificate, createScheduledTask, createUptimeProbe, deleteHost, deleteHostPermission, deleteProxmoxLink, deleteSSLCertificate, deleteScheduledTask, deleteUptimeProbe, getBackupGroups, getBackupProfiles, getBackupRuns, getBackupStatus, getDiskHealth, getDiskMetrics, getDiskMetricsAggregated, getDomainDetails, getExposureFindings, getExposureSummary, getHostCommandHistory, getHostComplete, getHostCustomTasks, getHostExposure, getHostExposureFindings, getHostExposureSurface, getHostLogs, getHostPermissions, getHostProxmoxCandidates, getHostProxmoxDisks, getHostProxmoxLink, getHostTimeline, getHosts, getInventoryComponents, getInventoryTarget, getLogHits, getMetricsAggregated, getMetricsHistory, getNetworkFlows, getNetworkFlowsHistory, getNetworkFlowsSummary, getNotifications, getProxmoxGuestMetrics, getSSLCertificates, getScheduledTasks, getUURuns, getUUStatus, getUptimeHistory, getUptimeProbes, getUptimeStats, getUsers, installUU, rotateHostKey, runBackup, runCustomTask, runScheduledTask, runUUNow, searchLogs, sendAptCommand, sendDockerCommand, sendJournalCommand, sendProcessesCommand, sendSystemdCommand, setHostPermission, unackExposureFinding, updateHost, updateHostAgent, updateProxmoxLink, updateProxyHost, updateSSLCertificate, updateScheduledTask, updateUU, updateUptimeProbe

### `InventoryTargetView` (36 lignes)

- Composants directs (1) : InventoryTargetPanel
- Composants indirects (3) : EmptyState, LoadingSkeleton, InventoryStatusBadge
- Composables directs (0) : aucun
- Composables indirects (4) : useDateFormatter, useInventoryTarget, useAbortSignal, useInventoryText
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (2) : getInventoryComponents, getInventoryTarget

### `InventoryView` (94 lignes)

- Composants directs (7) : EntityTabShell, LoadingSkeleton, PageRefreshBar, InventoryAgentsPanel, InventoryChangesPanel, InventoryOverviewCards, InventoryTargetList
- Composants indirects (4) : EmptyState, SortableHeader, InventoryTokenDialog, InventoryStatusBadge
- Composables directs (1) : useInventory
- Composables indirects (9) : useModalChrome, useDateFormatter, useInventoryAgents, useAbortSignal, useConfirmDialog, useTableSort, useInventoryChanges, useInventoryText, useAutoRefresh
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (7) : createInventoryAgent, deleteInventoryAgent, getInventoryAgents, getInventoryChanges, getInventoryTargets, renewInventoryToken, revokeInventoryToken

### `LoginView` (211 lignes)

- Composants directs (1) : LocaleSwitcher
- Composants indirects (0) : aucun
- Composables directs (1) : useLogin
- Composables indirects (0) : aucun
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (6) : beginDiscoverableWebAuthnLogin, beginWebAuthnLogin, finishDiscoverableWebAuthnLogin, finishWebAuthnLogin, getOIDCStatus, login

### `LogsView` (32 lignes)

- Composants directs (1) : LogViewer
- Composants indirects (2) : EmptyState, LoadingSkeleton
- Composables directs (1) : useLogs
- Composables indirects (0) : aucun
- Stores : useHostsStore
- Temps réel : aucun
- Méthodes d'API (4) : getHostLogs, getHosts, getLogHits, searchLogs

### `MonitoringHostDetailView` (208 lignes)

- Composants directs (4) : LoadingSkeleton, PageRefreshBar, UptimeDetailSection, SslDetailSection
- Composants indirects (2) : EmptyState, RelativeTime
- Composables directs (2) : useMonitoringHostDetail, useUptimeProbeDetail
- Composables indirects (5) : useAbortSignal, useAutoRefresh, useRelativeTime, useDateFormatter, useSSLCertificateDetail
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (7) : getSSLCertificate, getSSLCertificateHistory, getUptimeHistory, getUptimeHistoryBuckets, getUptimeProbe, getUptimeStats, listAllProxyHosts

### `MonitoringView` (82 lignes)

- Composants directs (3) : MonitoringOverviewPanel, MonitoringSlaPanel, StatusPageSettingsModal
- Composants indirects (13) : EmptyState, LoadingSkeleton, PageRefreshBar, DataToolbar, MonitoringKpiStrip, MonitoringRowsTable, RelativeTime, PaginationNav, SortableHeader, MonitoringTrackerModal, MonitoringProbeEditForm, MonitoringCertEditForm, MonitoringCreateForm
- Composables directs (0) : aucun
- Composables indirects (12) : useRelativeTime, useDateFormatter, useMonitoringOverview, useUptimeProbes, useConfirmDialog, usePagination, useAutoRefresh, useSslCertificates, useModalChrome, useProbeTargetHints, useMonitoringCreateForm, useGlobalToast
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (16) : checkSSLCertificateNow, checkUptimeProbeNow, createSSLCertificate, createUptimeProbe, deleteSSLCertificate, deleteUptimeProbe, getSSLCertificates, getStatusPageConfig, getUptimeHistory, getUptimeProbes, getUptimeSLA, getUptimeStats, updateProxyHost, updateSSLCertificate, updateStatusPageConfig, updateUptimeProbe

### `NPMView` (362 lignes)

- Composants directs (5) : DataToolbar, SortableHeader, PageRefreshBar, LoadingSkeleton, EmptyState
- Composants indirects (0) : aucun
- Composables directs (1) : useNPM
- Composables indirects (2) : useConfirmDialog, useAutoRefresh
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (3) : listAllProxyHosts, setNPMEnabled, updateProxyHost

### `NetworkPolicyView` (697 lignes)

- Composants directs (2) : EmptyState, LoadingSkeleton
- Composants indirects (0) : aucun
- Composables directs (2) : useNetworkPolicy, useConfirmDialog
- Composables indirects (0) : aucun
- Stores : useAuthStore, useHostsStore
- Temps réel : aucun
- Méthodes d'API (13) : ackNetworkPolicyFinding, addNetworkZoneMember, approveNetworkFlow, createNetworkFlow, deleteNetworkFlow, getHosts, getIPInventory, getNetworkPolicy, getNetworkPolicyCompliance, getNetworkPolicyNPM, removeNetworkZoneMember, syncNetworkPolicyNPM, unackNetworkPolicyFinding

### `NetworkView` (478 lignes)

- Composants directs (8) : WsStatusBar, EntityTabShell, LoadingSkeleton, NetworkGraph, ErrorBoundary, NetworkNodeDetail, NetworkPortList, NetworkTopologyConfig
- Composants indirects (4) : buildNetworkElements, networkGraphStyle, SortableHeader, EmptyState
- Composables directs (1) : useNetwork
- Composables indirects (3) : useCytoscape, useConfirmDialog, useWebSocket
- Stores : useAuthStore
- Temps réel : `/api/v1/ws/network`
- Méthodes d'API (4) : getIPInventory, getNetworkSnapshot, getTopologyConfig, saveTopologyConfig

### `ProxmoxGuestView` (503 lignes)

- Composants directs (8) : LoadingSkeleton, PageRefreshBar, EmptyState, PveFirewallScopeCard, GuestExposureCard, GuestLinkCell, ProxmoxConsole, ProxmoxVncConsole
- Composants indirects (15) : PveFirewallScopeDetail, PveFirewallObjects, PveFirewallRuleSection, PveFirewallRulesTable, PveFirewallRuleModal, PveFirewallRulePreview, PveFirewallOptions, ExposureDomainsPanel, SortableHeader, DomainDetailsModal, PaginationNav, CommandLogPanel, SystemdTable, ResticBackupSummaryCard, ProcessesTable
- Composables directs (1) : useProxmoxGuest
- Composables indirects (21) : useModalChrome, usePveFirewallRuleEdit, useConfirmDialog, usePveFirewallWrite, usePveFirewallSuggestions, usePveFirewallForScope, useDomainDetails, useGlobalToast, useUptimeProbes, usePagination, useAutoRefresh, useSslCertificates, useTableSort, useAbortSignal, useProxmoxGuestActions, useStatusBadge, useDateFormatter, useHostProcesses, useCommandStream, useProxmoxConsole, useProxmoxVnc
- Stores : useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`, `${protocol}://${window.location.host}/api/v1/ws/proxmox/console/${encodeURIComponent(guestId)}`, `${protocol}://${window.location.host}/api/v1/ws/proxmox/vnc/${encodeURIComponent(guestId)}`
- Méthodes d'API (35) : blockCrowdSecIP, checkSSLCertificateNow, checkUptimeProbeNow, createPveFirewallRule, createSSLCertificate, createUptimeProbe, deleteProxmoxLink, deletePveFirewallRule, deleteSSLCertificate, deleteUptimeProbe, getDomainDetails, getProxmoxGuestExposure, getProxmoxGuestLink, getProxmoxGuestMetrics, getProxmoxGuests, getProxmoxInstance, getProxmoxNodeGuestNetworks, getProxmoxNodes, getPveFirewallMacros, getPveFirewallOverview, getPveFirewallScope, getSSLCertificates, getUptimeHistory, getUptimeProbes, getUptimeStats, previewPveFirewallRule, proxmoxGuestAction, sendProcessesCommand, setPveFirewallOptions, updateProxmoxLink, updateProxyHost, updatePveFirewallRule, updateSSLCertificate, updateUptimeProbe, writePveFirewallObject

### `ProxmoxNodeView` (812 lignes)

- Composants directs (14) : PveFirewallScopeCard, CommandLogPanel, ProxmoxNodeChartsPanel, LoadingSkeleton, PageRefreshBar, EntityTabShell, ProxmoxNodeDisksTab, ProxmoxNodeStorageTab, ProxmoxNodeTasksTab, ProxmoxNodeUpdatesTab, ProxmoxNodeServicesTab, ProxmoxNodeBackupsTab, ProxmoxNodeSecurityTab, ProxmoxNodeGuestsTab
- Composants indirects (13) : EmptyState, PveFirewallScopeDetail, PveFirewallObjects, PveFirewallRuleSection, PveFirewallRulesTable, PveFirewallRuleModal, PveFirewallRulePreview, PveFirewallOptions, SystemdTable, SortableHeader, ResticBackupSummaryCard, ProcessesTable, RRDChartCard
- Composables directs (2) : useProxmoxNode, useModalChrome
- Composables indirects (12) : usePveFirewallRuleEdit, useConfirmDialog, usePveFirewallWrite, usePveFirewallSuggestions, usePveFirewallForScope, useStatusBadge, useDateFormatter, useHostProcesses, useCommandStream, useTableSort, useProxmoxGuestActions, useGlobalToast
- Stores : useAuthStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (29) : createPveFirewallRule, deletePveFirewallRule, getProxmoxBackupJobs, getProxmoxBackupRuns, getProxmoxNode, getProxmoxNodeCpuTempHistory, getProxmoxNodeFanRPMHistory, getProxmoxNodeGuestExposure, getProxmoxNodeGuestNetworks, getProxmoxNodeRRD, getProxmoxNodeSensorSourceCandidates, getProxmoxNodeServices, getProxmoxNodeStatus, getProxmoxNodeSyslog, getProxmoxNodes, getProxmoxTaskLog, getPveFirewallMacros, getPveFirewallOverview, getPveFirewallScope, migrateProxmoxGuest, previewPveFirewallRule, proxmoxGuestAction, proxmoxNodeServiceAction, refreshProxmoxNodeApt, sendProcessesCommand, setProxmoxNodeSensorSource, setPveFirewallOptions, updatePveFirewallRule, writePveFirewallObject

### `ProxmoxView` (612 lignes)

- Composants directs (4) : SortableHeader, PageRefreshBar, EmptyState, LoadingSkeleton
- Composants indirects (0) : aucun
- Composables directs (1) : useProxmox
- Composables indirects (2) : useAbortSignal, useAutoRefresh
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (3) : getProxmoxInstances, getProxmoxNodes, getProxmoxSummary

### `ReleaseTrackerDetailView` (238 lignes)

- Composants directs (7) : WebhookExecutionList, LoadingSkeleton, WebhookModal, CommandLogPanel, TrackerConfigCard, TrackerScriptHelpCard, TrackerVersionHistoryCard
- Composants indirects (10) : RelativeTime, PaginationNav, EmptyState, WebhookTrackerFields, WebhookGitInstanceFields, WebhookEnvVarsCard, SystemdTable, SortableHeader, ResticBackupSummaryCard, ProcessesTable
- Composables directs (1) : useReleaseTrackerDetail
- Composables indirects (11) : useRelativeTime, useDateFormatter, usePagination, useModalChrome, useWebhookForm, useStatusBadge, useHostProcesses, useCommandStream, useTableSort, useCommandLogViewer, useAbortSignal
- Stores : useHostsStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (14) : checkReleaseTrackerNow, getCommandStatus, getHostComposeProjects, getHostCustomTasks, getHostTasksYaml, getHosts, getPickableContainers, getRegistryCredentials, getReleaseTracker, getReleaseTrackerExecutions, getReleaseTrackerVersionHistory, runReleaseTracker, sendProcessesCommand, updateReleaseTracker

### `RunbooksView` (643 lignes)

- Composants directs (5) : EmptyState, LoadingSkeleton, SortableHeader, DispatchStepEditor, CommandLogPanel
- Composants indirects (5) : CronBuilder, RestrictedSelect, SystemdTable, ResticBackupSummaryCard, ProcessesTable
- Composables directs (3) : useRunbooks, useConfirmDialog, useModalChrome
- Composables indirects (5) : useStatusBadge, useDateFormatter, useHostProcesses, useCommandStream, useTableSort
- Stores : useHostsStore
- Temps réel : `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}`
- Méthodes d'API (12) : createRunbook, deleteRunbook, getBackupGroups, getBackupProfiles, getHostCustomTasks, getHosts, getRunbookExecution, getRunbookExecutions, getRunbooks, runRunbook, sendProcessesCommand, updateRunbook

### `SSLCertificateDetailView` (57 lignes)

- Composants directs (1) : SslDetailSection
- Composants indirects (4) : LoadingSkeleton, EmptyState, RelativeTime, PageRefreshBar
- Composables directs (0) : aucun
- Composables indirects (5) : useRelativeTime, useDateFormatter, useSSLCertificateDetail, useAbortSignal, useAutoRefresh
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (2) : getSSLCertificate, getSSLCertificateHistory

### `SecurityFirewallView` (143 lignes)

- Composants directs (6) : EntityTabShell, LoadingSkeleton, PveFirewallFindingsPanel, PveFirewallHistoryPanel, PveFirewallEvaluatePanel, PveFirewallRulesPanel
- Composants indirects (8) : EmptyState, PveFirewallScopeDetail, PveFirewallObjects, PveFirewallRuleSection, PveFirewallRulesTable, PveFirewallRuleModal, PveFirewallRulePreview, PveFirewallOptions
- Composables directs (2) : usePveFirewall, usePveFirewallScope
- Composables indirects (7) : usePveFirewallChanges, usePveFirewallEvaluate, useModalChrome, usePveFirewallRuleEdit, useConfirmDialog, usePveFirewallWrite, usePveFirewallSuggestions
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (12) : createPveFirewallRule, deletePveFirewallRule, evaluatePveFirewall, getProxmoxGuests, getPveFirewallChanges, getPveFirewallMacros, getPveFirewallOverview, getPveFirewallScope, previewPveFirewallRule, setPveFirewallOptions, updatePveFirewallRule, writePveFirewallObject

### `SecurityPostureView` (242 lignes)

- Composants directs (1) : LoadingSkeleton
- Composants indirects (0) : aucun
- Composables directs (3) : useAutoRefresh, usePveFirewall, useSecurityPosture
- Composables indirects (0) : aucun
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (6) : getExposureSummary, getNetworkPolicy, getNetworkPolicyCompliance, getProxmoxGuests, getPveFirewallOverview, getWebLogsSummary

### `SettingsView` (281 lignes)

- Composants directs (14) : SettingsAdvancedConfigCard, SettingsDatabaseCard, SettingsMaintenanceCard, SettingsNotificationsCard, SettingsRetentionCard, SettingsSmtpCard, SettingsThreatDetectionCard, SettingsSystemInfoCard, SettingsProxmoxCard, SettingsNPMCard, SettingsRegistryCredentialsCard, SettingsLogsCard, SettingsHostGroupsCard, SettingsChatWebhooksCard
- Composants indirects (2) : EmptyState, LoadingSkeleton
- Composables directs (2) : useSettings, useChatWebhooks
- Composables indirects (5) : useGlobalToast, useConfirmDialog, useConnectionCrud, useLogDetection, useAbortSignal
- Stores : useHostsStore, useAuthStore
- Temps réel : aucun
- Méthodes d'API (38) : cleanupAudit, cleanupMetrics, createConnection, createHostGroup, createLogDetectionRule, createProxmoxInstance, createRegistryCredential, deleteConnection, deleteHostGroup, deleteLogDetectionRule, deleteProxmoxInstance, deleteRegistryCredential, getConfig, getHostGroups, getHosts, getLogDetectionRules, getLogsStatus, getProxmoxInstances, getRegistryCredentials, getSettings, listConnections, pollProxmoxNow, refreshNow, resetParam, testConnection, testNtfy, testProxmoxConnection, testProxmoxInstanceById, testSmtp, testWebhook, updateBulk, updateConnection, updateHostGroup, updateLogDetectionRule, updateParam, updateProxmoxInstance, updateRegistryCredential, updateSettings

### `StatusPageView` (302 lignes)

- Composants directs (1) : LocaleSwitcher
- Composants indirects (0) : aucun
- Composables directs (0) : aucun
- Composables indirects (0) : aucun
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (1) : getPublicStatus

### `TrafficThreatsShell` (59 lignes)

- Composants directs (2) : TrafficOverviewPanel, ThreatsPanel
- Composants indirects (15) : LoadingSkeleton, PageRefreshBar, EmptyState, TrafficThreatsFilterBar, TrafficKpiCards, CountryMapRow, TrafficWorldMap, TrafficRequestsChart, TrafficStatusChart, TimeRangePicker, DomainDetailsModal, SortableHeader, PaginationNav, IPTimelineModal, ThreatsTodoCard
- Composables directs (0) : aucun
- Composables indirects (10) : useTraffic, useDomainDetails, useGlobalToast, useConfirmDialog, useWebLogsFilters, useModalChrome, useIpTimeline, useBot, useAutoRefresh, usePagination
- Stores : useHostsStore
- Temps réel : aucun
- Méthodes d'API (9) : blockCrowdSecIP, getCommand, getDomainDetails, getHosts, getIPTimeline, getWebLogsLive, getWebLogsSummary, getWebLogsTimeseries, unblockCrowdSecIP

### `UptimeProbeDetailView` (53 lignes)

- Composants directs (1) : UptimeDetailSection
- Composants indirects (3) : LoadingSkeleton, PageRefreshBar, EmptyState
- Composables directs (0) : aucun
- Composables indirects (3) : useUptimeProbeDetail, useAbortSignal, useAutoRefresh
- Stores : aucun
- Temps réel : aucun
- Méthodes d'API (4) : getUptimeHistory, getUptimeHistoryBuckets, getUptimeProbe, getUptimeStats

### `UsersView` (329 lignes)

- Composants directs (4) : LoadingSkeleton, PageRefreshBar, EmptyState, SortableHeader
- Composants indirects (0) : aucun
- Composables directs (1) : useUsers
- Composables indirects (3) : useConfirmDialog, useAbortSignal, useAutoRefresh
- Stores : useAuthStore
- Temps réel : aucun
- Méthodes d'API (5) : createUser, deleteUser, getUsers, setUserClaudeAccess, updateUserRole

## Annexe B. États d'écran parcourus

Compte administrateur, sans doublon : quand une page a des onglets, son état initial est celui du premier onglet, et un onglet parent équivaut à son premier sous-onglet. Hauteur de page en pixels ; largeur de contenu mobile à comparer à 390. « Défilement interne » : largeur du contenu le plus large dans un cadre qui défile. « Cibles < 32 » : éléments cliquables dont un côté fait moins de 32 px, sur le total de la zone principale.

| État | URL | Hauteur 1440 | Hauteur 390 | Largeur 390 | Défilement interne | Cibles < 32 |
|---|---|---|---|---|---|---|
| login | `/login?__` | 900 | 844 | 390 | non | 1/6 |
| network--0-topologie | `/network` | 1131 | 1572 | 390 | non | 3/11 |
| network--1-configuration | `/network` | 1214 | 1636 | 390 | 609 | 251/414 |
| alerts--0-vue-active | `/alerts?tab=warroom` | 900 | 844 | 390 | non | 1/7 |
| alerts--1-regles | `/alerts?tab=rules` | 900 | 1113 | 390 | 795 | 3/17 |
| alerts--2-suivi-de-versions | `/alerts?tab=releases` | 900 | 844 | 390 | 707 | 1/15 |
| alerts--3-historique-notifications | `/alerts?tab=incidents` | 900 | 1285 | 390 | 956 | 4/26 |
| alerts--4-maintenance | `/alerts?tab=maintenance` | 900 | 844 | 390 | 607 | 1/14 |
| alerts--5-modeles | `/alerts?tab=templates` | 900 | 844 | 390 | non | 1/9 |
| tasks | `/scheduled-tasks` | 900 | 1179 | 390 | 484 | 14/39 |
| monitoring | `/monitoring` | 1443 | 1916 | 390 | 1177 | 9/56 |
| consent | `/oauth/consent` | 900 | 844 | 390 | non | 0/1 |
| status | `/status` | 900 | 941 | 390 | non | 1/3 |
| policy--0-zones | `/security/policy` | 900 | 1980 | 390 | non | 1/24 |
| policy--1-flux | `/security/policy` | 900 | 844 | 392 | 565 | 1/7 |
| policy--2-conformite | `/security/policy` | 1358 | 2667 | 390 | 461 | 1/21 |
| audit--0-commandes | `/audit` | 900 | 852 | 390 | 772 | 2/16 |
| audit--1-connexions | `/audit?tab=logins` | 1354 | 1984 | 390 | 574 | 1/7 |
| audit--2-journal | `/audit?tab=audit-log` | 1261 | 1406 | 390 | 775 | 17/28 |
| webhooks--0-webhooks-entrants | `/git-webhooks` | 923 | 1692 | 390 | 435 | 4/19 |
| webhooks--1-suivi-de-versions | `/git-webhooks?tab=trackers` | 1037 | 1482 | 390 | non | 3/18 |
| probe | `/monitoring/probes/:id` | 1103 | 1359 | 390 | 538 | 2/10 |
| dashboard | `/` | 2615 | 3565 | 390 | 1082 | 27/58 |
| logs | `/logs` | 14534 | 72967 | 390 | 590 | 0/9 |
| traffic | `/traffic` | 1843 | 2776 | 390 | non | 1/3 |
| webhook | `/git-webhooks/:id` | 1254 | 1592 | 390 | 435 | 1/8 |
| ssl | `/monitoring/ssl/:id` | 948 | 1337 | 390 | non | 2/2 |
| host--0-vue-densemble | `/hosts/demo-web-01` | 1019 | 1534 | 390 | non | 6/23 |
| host--1-metriques-disques | `/hosts/demo-web-01?tab=metrics` | 1792 | 2616 | 390 | 1123 | 1/43 |
| host--2-services-conteneurs | `/hosts/demo-web-01?tab=services` | 1159 | 1490 | 390 | 1200 | 1/39 |
| host--2-services-conteneurs__systeme | `/hosts/demo-web-01?tab=systeme` | 901 | 1290 | 390 | non | 1/25 |
| host--2-services-conteneurs__processus | `/hosts/demo-web-01?tab=processus` | 900 | 1087 | 390 | non | 1/21 |
| host--3-maintenance | `/hosts/demo-web-01?tab=maintenance` | 1820 | 2939 | 412 | non | 8/34 |
| host--3-maintenance__sauvegardes | `/hosts/demo-web-01?tab=backup` | 900 | 1541 | 390 | non | 1/22 |
| host--4-inventaire | `/hosts/demo-web-01?tab=inventory` | 900 | 993 | 390 | non | 1/17 |
| host--5-reseau-exposition | `/hosts/demo-web-01?tab=network` | 1432 | 2043 | 482 | 845 | 3/44 |
| host--6-logs | `/hosts/demo-web-01?tab=logs` | 2273 | 9497 | 390 | 481 | 1/25 |
| host--7-automatisation-activite | `/hosts/demo-web-01?tab=automation` | 900 | 1180 | 390 | 956 | 2/28 |
| host--7-automatisation-activite__taches-perso | `/hosts/demo-web-01?tab=taches-personnalisees` | 900 | 1133 | 390 | non | 1/25 |
| host--7-automatisation-activite__timeline | `/hosts/demo-web-01?tab=timeline` | 900 | 1395 | 390 | 742 | 2/26 |
| host--7-automatisation-activite__permissions | `/hosts/demo-web-01?tab=securite` | 911 | 1300 | 390 | non | 1/22 |
| host--8-capacites | `/hosts/demo-web-01?tab=capabilities` | 2141 | 3662 | 390 | 499 | 1/26 |
| security | `/security` | 900 | 950 | 390 | non | 4/4 |
| threats | `/security/threats` | 2172 | 3445 | 390 | 899 | 2/37 |
| runbooks | `/runbooks` | 900 | 844 | 390 | 390 | 1/12 |
| monitoring-host | `/monitoring/host/:id` | 1304 | 2453 | 390 | 538 | 3/11 |
| host-never--0-vue-densemble | `/hosts/:id` | 900 | 1100 | 390 | non | 3/14 |
| host-never--1-metriques-disques | `/hosts/:id?tab=metrics` | 1819 | 2385 | 390 | non | 1/25 |
| host-never--2-services-conteneurs | `/hosts/:id?tab=services` | 900 | 844 | 390 | non | 1/12 |
| host-never--3-inventaire | `/hosts/:id?tab=inventory` | 900 | 844 | 390 | non | 1/11 |
| host-never--4-automatisation-activite | `/hosts/:id?tab=automation` | 900 | 1095 | 390 | non | 1/17 |
| host-never--4-automatisation-activite__taches-perso | `/hosts/:id?tab=taches-personnalisees` | 900 | 991 | 390 | non | 1/15 |
| host-never--4-automatisation-activite__timeline | `/hosts/:id?tab=timeline` | 900 | 1053 | 390 | 502 | 2/20 |
| host-never--4-automatisation-activite__permissions | `/hosts/:id?tab=securite` | 900 | 1089 | 390 | non | 1/16 |
| host-never--5-capacites | `/hosts/:id?tab=capabilities` | 2090 | 3451 | 390 | 488 | 1/11 |
| exposure | `/security/exposure` | 1477 | 2835 | 390 | 604 | 14/37 |
| users | `/users` | 900 | 1081 | 390 | 457 | 5/18 |
| proxmox | `/proxmox` | 900 | 1293 | 390 | 1072 | 5/18 |
| npm | `/npm` | 1007 | 1132 | 390 | 725 | 27/34 |
| host-new--0-ajout-manuel | `/hosts/new` | 900 | 933 | 390 | non | 1/9 |
| host-new--1-scanner-un-sousreseau | `/hosts/new` | 900 | 844 | 390 | non | 1/10 |
| host-new--1-scanner-un-sousreseau__table-arp | `/hosts/new` | 900 | 870 | 390 | non | 1/10 |
| host-new--1-scanner-un-sousreseau__scan-de-ports | `/hosts/new` | 900 | 1079 | 390 | non | 1/12 |
| host-new--1-scanner-un-sousreseau__snmp | `/hosts/new` | 900 | 1253 | 390 | non | 2/15 |
| firewall--0-constats | `/security/firewall` | 900 | 844 | 390 | non | 0/9 |
| firewall--1-regles | `/security/firewall` | 900 | 1236 | 390 | 390 | 0/12 |
| firewall--2-historique | `/security/firewall` | 900 | 844 | 390 | non | 0/6 |
| firewall--3-evaluer | `/security/firewall` | 900 | 1076 | 390 | non | 0/11 |
| settings--0-general | `/settings` | 900 | 1653 | 390 | non | 1/10 |
| settings--1-notifications | `/settings?tab=notifications` | 1777 | 2742 | 390 | non | 2/32 |
| settings--2-integrations | `/settings?tab=integrations` | 1077 | 1764 | 390 | 1094 | 1/20 |
| settings--3-groupes-dhotes | `/settings?tab=hostGroups` | 900 | 1334 | 390 | non | 1/11 |
| settings--4-logs | `/settings?tab=logs` | 1075 | 1841 | 390 | 780 | 1/20 |
| settings--5-retention | `/settings?tab=retention` | 900 | 1532 | 390 | non | 1/17 |
| settings--6-detection-de-menaces | `/settings?tab=threats` | 1182 | 2154 | 390 | non | 1/26 |
| settings--7-configuration-avancee | `/settings?tab=advanced` | 9418 | 13072 | 390 | 726 | 10/134 |
| settings--8-maintenance | `/settings?tab=maintenance` | 900 | 1262 | 390 | non | 1/12 |
| node--0-vms | `/proxmox/nodes/:id` | 1346 | 2453 | 390 | 799 | 3/37 |
| node--1-lxc | `/proxmox/nodes/:id?tab=lxc` | 1413 | 2484 | 390 | 650 | 3/29 |
| node--2-stockage | `/proxmox/nodes/:id?tab=storage` | 1277 | 2308 | 390 | 821 | 3/29 |
| node--3-disques | `/proxmox/nodes/:id?tab=disks` | 1232 | 2283 | 390 | 644 | 3/27 |
| node--4-taches | `/proxmox/nodes/:id?tab=tasks` | 1769 | 2761 | 390 | 617 | 3/39 |
| node--5-sauvegardes | `/proxmox/nodes/:id?tab=backups` | 1588 | 2635 | 390 | non | 3/21 |
| node--6-mises-a-jour | `/proxmox/nodes/:id?tab=updates` | 1400 | 2449 | 390 | non | 3/22 |
| node--7-services | `/proxmox/nodes/:id?tab=services` | 1381 | 2487 | 390 | non | 3/24 |
| node--8-journaux-securite | `/proxmox/nodes/:id?tab=security` | 1528 | 2723 | 390 | non | 3/24 |
| node--9-parefeu | `/proxmox/nodes/:id?tab=firewall` | 1634 | 2685 | 390 | 501 | 4/22 |
| inventory--0-machines | `/inventory?tab=machines` | 1474 | 2400 | 390 | non | 2/18 |
| inventory--1-changements | `/inventory?tab=changes` | 900 | 844 | 390 | non | 0/6 |
| inventory--2-agents | `/inventory?tab=agents` | 900 | 844 | 390 | 535 | 0/8 |
| docker--0-conteneurs-actifs | `/docker` | 3116 | 3379 | 390 | 1241 | 47/213 |
| docker--1-projets-compose | `/docker` | 1132 | 1292 | 390 | 776 | 9/57 |
| apt | `/apt` | 3117 | 5191 | 390 | non | 26/96 |
| account--0-profil | `/account` | 940 | 1564 | 394 | non | 1/11 |
| account--1-historique | `/account` | 900 | 844 | 390 | 452 | 1/6 |
| account--2-connexions | `/account` | 1195 | 1458 | 390 | 467 | 1/8 |
| account--3-cles-api | `/account` | 900 | 1098 | 390 | non | 2/7 |
| guest | `/proxmox/guests/:id` | 1149 | 1594 | 390 | non | 8/18 |
| claude-access | `/claude-access` | 900 | 844 | 390 | non | 0/0 |
| host : Réseau et exposition, sous-onglet Exposition (Constats) | `/hosts/demo-web-01?tab=exposition` | 900 | 1211 | 390 | 470 | non mesuré |
| inventory-target (jamais relevée) | `/inventory/:id` | 900 | 844 | 390 | non mesuré | non mesuré |

## Annexe C. Composants (182)

### racine (17 fichiers, 2859 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `AppFooter` | 61 | App | aucun | aucun | oui |
| `BulkActionBar` | 110 | DockerContainersTab, DashboardView, GlobalScheduledTasksView | aucun | aucun | oui |
| `CommandPalette` | 367 | App | aucun | aucun | oui |
| `ConfirmDialog` | 130 | App | aucun | aucun | non |
| `CronBuilder` | 324 | DispatchStepEditor, AptScheduleModal, HostTasksTab, GlobalScheduledTasksView | aucun | aucun | oui |
| `DispatchStepEditor` | 227 | AlertRuleCommandTrigger, HostTasksTab, GlobalScheduledTasksView, RunbooksView | getHostCustomTasks, getBackupProfiles, getBackupGroups | useHostsStore | oui |
| `EmptyState` | 70 | CommandPalette, NotificationBell, AccountApiKeysPanel, AlertIncidentList, AlertReleaseSummary, AlertRuleList, AlertRuleStepConditions, AlertRuleTemplateList, MaintenanceWindowsPanel, WarRoomPanel, ConnectionsTable, DashboardDockerVersions, DiskHealthCard, DiskMetricsCard, ComposeProjectsTab, DockerContainerInspectModal, DockerContainersTab, AgentDiscoveryPanel, DiscoveryJobResult, HostBackupTab, HostCustomTasksTab, HostDockerTab, HostOverviewTab, HostSecurityTab, HostTasksTab, HostTimelineTab, NetworkDiscoveryPanel, InventoryAgentsPanel, InventoryChangesPanel, InventoryTargetList, InventoryTargetPanel, LogViewer, MonitoringOverviewPanel, SslDetailSection, UptimeDetailSection, NetworkPortList, NetworkTopologyConfig, NetworkFlowsTable, GuestExposureCard, ProxmoxHostDiskHealthCard, ProxmoxNodeBackupsTab, ProxmoxNodeDisksTab, ProxmoxNodeGuestsTab, ProxmoxNodeSecurityTab, ProxmoxNodeStorageTab, ProxmoxNodeTasksTab, ProxmoxNodeUpdatesTab, AuditSecurityPanel, CountryMapRow, DomainDetailsModal, ExposureDomainsPanel, ExposureFindingsTable, IPTimelineModal, ThreatsPanel, TrafficOverviewPanel, PveFirewallFindingsPanel, PveFirewallHistoryPanel, PveFirewallRulesPanel, PveFirewallRulesTable, PveFirewallScopeCard, PveFirewallScopeDetail, SettingsHostGroupsCard, SettingsLogsCard, SettingsNPMCard, SettingsProxmoxCard, SettingsRegistryCredentialsCard, TrackableContainersModal, TrackerVersionHistoryCard, WebhookExecutionList, AccountView, AptView, AuditLogsView, ClaudeAccessView, DashboardView, GitWebhooksView, GlobalScheduledTasksView, NPMView, NetworkPolicyView, ProxmoxGuestView, ProxmoxView, RunbooksView, UsersView | aucun | aucun | oui |
| `EntityTabShell` | 160 | useHostTabs, AccountView, AlertsView, AuditLogsView, DockerView, GitWebhooksView, HostDetailView, InventoryView, NetworkView, ProxmoxNodeView, SecurityFirewallView | aucun | aucun | oui |
| `LoadingSkeleton` | 406 | NotificationBell, AccountApiKeysPanel, AccountSecurityPanel, AlertIncidentList, AlertReleaseSummary, AlertRuleList, AlertRuleTemplateList, MaintenanceWindowsPanel, WarRoomPanel, ConnectionsTable, DiskHealthCard, DiskHistoryChart, DiskMetricsCard, HostCustomTasksTab, HostMetricsPanel, HostOverviewTab, HostProcessesPanel, HostSecurityTab, HostSystemdPanel, HostTasksTab, HostTimelineTab, InventoryAgentsPanel, InventoryChangesPanel, InventoryTargetPanel, LogViewer, MonitoringOverviewPanel, MonitoringSlaPanel, SslDetailSection, StatusPageSettingsModal, UptimeDetailSection, NetworkFlowsHistoryChart, NetworkFlowsTable, ProxmoxHostDiskHealthCard, ProxmoxNodeBackupsTab, ProxmoxNodeSecurityTab, ProxmoxNodeServicesTab, DomainDetailsModal, ExposureDomainsPanel, IPTimelineModal, ThreatsPanel, TrafficOverviewPanel, TrafficRequestsChart, TrafficStatusChart, PveFirewallHistoryPanel, PveFirewallScopeCard, PveFirewallScopeDetail, SettingsHostGroupsCard, SettingsLogsCard, SettingsNPMCard, SettingsProxmoxCard, SettingsRegistryCredentialsCard, TrackableContainersModal, TrackerScriptHelpCard, TrackerVersionHistoryCard, WebhookExecutionList, AccountView, AptView, AuditLogsView, ClaudeAccessView, ConsentView, DashboardView, ExposureView, GitWebhookDetailView, GitWebhooksView, GlobalScheduledTasksView, HostDetailView, InventoryView, MonitoringHostDetailView, NPMView, NetworkPolicyView, NetworkView, ProxmoxGuestView, ProxmoxNodeView, ProxmoxView, ReleaseTrackerDetailView, RunbooksView, SecurityFirewallView, SecurityPostureView, UsersView | aucun | aucun | non |
| `LocaleSwitcher` | 48 | App, LoginView, StatusPageView | aucun | aucun | oui |
| `NotificationBell` | 381 | App | aucun | useAuthStore | oui |
| `PageRefreshBar` | 95 | HostExposureTab, HostTimelineTab, MonitoringOverviewPanel, SslDetailSection, UptimeDetailSection, ThreatsPanel, TrafficOverviewPanel, GlobalScheduledTasksView, InventoryView, MonitoringHostDetailView, NPMView, ProxmoxGuestView, ProxmoxNodeView, ProxmoxView, UsersView | aucun | aucun | oui |
| `PaginationNav` | 106 | AlertIncidentList, DockerContainersTab, MonitoringRowsTable, DomainDetailsModal, ThreatsPanel, WebhookExecutionList, AuditLogsView, DashboardView | aucun | aucun | non |
| `RelativeTime` | 19 | NotificationBell, HostDetailHeader, HostOverviewTab, HostTimelineTab, MonitoringRowsTable, SslDetailSection, TrackerConfigCard, WebhookExecutionList, DashboardView, GitWebhookDetailView | aucun | aucun | oui |
| `RestrictedSelect` | 89 | DispatchStepEditor, HostBackupTab | aucun | aucun | oui |
| `ToastContainer` | 147 | App | aucun | aucun | oui |
| `WsStatusBar` | 119 | AptView, DashboardView, DockerView, HostDetailView, NetworkView | aucun | aucun | oui |

### account (2 fichiers, 922 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `AccountApiKeysPanel` | 459 | AccountView | aucun | useAuthStore | oui |
| `AccountSecurityPanel` | 463 | AccountView | aucun | aucun | oui |

### alerts (14 fichiers, 5338 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `AlertIncidentList` | 739 | AlertsView | aucun | aucun | oui |
| `AlertReleaseSummary` | 277 | AlertsView | aucun | aucun | oui |
| `AlertRuleCommandTrigger` | 206 | AlertRuleStepNotifications | aucun | aucun | oui |
| `AlertRuleList` | 383 | AlertsView | aucun | aucun | oui |
| `AlertRuleModal` | 733 | AlertsView | getDockerAlertCapabilities, getHostCapabilities, testAlertRule, downloadAlertRuleTestLogs | aucun | oui |
| `AlertRuleStepConditions` | 635 | AlertRuleModal | aucun | aucun | oui |
| `AlertRuleStepNotifications` | 237 | AlertRuleModal | aucun | aucun | oui |
| `AlertRuleStepSource` | 828 | AlertRuleModal | aucun | aucun | oui |
| `AlertRuleTemplateApplyModal` | 205 | AlertsView | aucun | aucun | oui |
| `AlertRuleTemplateList` | 169 | AlertsView | aucun | aucun | oui |
| `AlertRuleTemplateModal` | 340 | AlertsView | aucun | aucun | oui |
| `MaintenanceWindowsPanel` | 297 | AlertsView | aucun | useHostsStore | oui |
| `WarRoomPanel` | 131 | AlertsView | aucun | aucun | oui |
| `WarRoomSeverityColumn` | 158 | WarRoomPanel | aucun | aucun | oui |

### apt (6 fichiers, 1239 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `AptHostCard` | 422 | AptView | aucun | aucun | oui |
| `AptPendingPackagesList` | 75 | AptHostCard, HostAptTab | aucun | aucun | oui |
| `AptScheduleModal` | 208 | AptView | createScheduledTask | aucun | oui |
| `AptToolbar` | 188 | AptView | aucun | aucun | oui |
| `CVEBadge` | 58 | CVEList | aucun | aucun | non |
| `CVEList` | 288 | AptHostCard, HostAptTab | aucun | aucun | oui |

### common (8 fichiers, 665 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `BadgePill` | 71 | NotificationBell, AlertIncidentList, WarRoomSeverityColumn, MetricsSourceBadge, DiskHealthCard, HostDetailHeader, HostProxmoxLinkPanel, ProxmoxHostDiskHealthCard | aucun | aucun | non |
| `ConnectionsTable` | 94 | AccountSecurityPanel, AuditLogsView | aucun | aucun | oui |
| `DataToolbar` | 78 | AptToolbar, ComposeProjectsTab, DockerContainersToolbar, MonitoringOverviewPanel, AuditLogsView, GlobalScheduledTasksView, NPMView | aucun | aucun | oui |
| `DockerPortBadges` | 96 | DockerContainerRow, HostDockerTab | aucun | aucun | non |
| `ErrorBoundary` | 63 | App, AlertsView, NetworkView | aucun | aucun | non |
| `MetricsSourceBadge` | 48 | HostMetricsPanel | aucun | aucun | non |
| `SortableHeader` | 65 | AccountApiKeysPanel, AlertIncidentList, AlertReleaseSummary, AlertRuleList, AlertRuleTemplateList, MaintenanceWindowsPanel, DiskHealthCard, DiskMetricsCard, DockerContainersTab, HostCustomTasksTab, HostDockerTab, HostSecurityTab, HostTasksTab, ProcessesTable, SystemdTable, InventoryAgentsPanel, MonitoringRowsTable, MonitoringSlaPanel, NetworkPortList, NetworkFlowsTable, ProxmoxNodeBackupsTab, ProxmoxNodeDisksTab, ProxmoxNodeGuestsTab, ProxmoxNodeServicesTab, ProxmoxNodeStorageTab, ProxmoxNodeTasksTab, DomainDetailsModal, ExposureDomainsPanel, ThreatsPanel, AuditLogsView, DashboardView, GlobalScheduledTasksView, NPMView, ProxmoxView, RunbooksView, UsersView | aucun | aucun | oui |
| `TimeRangePicker` | 150 | NetworkFlowsHistoryChart, ThreatsPanel, TrafficOverviewPanel | aucun | aucun | oui |

### dashboard (3 fichiers, 630 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `DashboardDockerVersions` | 302 | DashboardView | runReleaseTracker | useAuthStore | oui |
| `DashboardKPIs` | 227 | DashboardView | aucun | useDashboardStore | oui |
| `DashboardPosture` | 101 | DashboardView | aucun | aucun | oui |

### disk (3 fichiers, 701 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `DiskHealthCard` | 230 | HostMetricsTab | aucun | aucun | oui |
| `DiskHistoryChart` | 279 | HostMetricsTab | aucun | aucun | oui |
| `DiskMetricsCard` | 192 | HostMetricsTab | aucun | aucun | oui |

### docker (7 fichiers, 1624 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `ComposeProjectsTab` | 575 | DockerView | runReleaseTracker | aucun | oui |
| `DockerComposeBadge` | 32 | DockerContainerRow, HostDockerTab | aucun | aucun | oui |
| `DockerContainerComposeModal` | 121 | DockerContainersTab | aucun | aucun | oui |
| `DockerContainerInspectModal` | 217 | DockerContainersTab | aucun | aucun | oui |
| `DockerContainerRow` | 283 | DockerContainersTab | aucun | aucun | non |
| `DockerContainersTab` | 298 | DockerView | aucun | aucun | oui |
| `DockerContainersToolbar` | 98 | DockerContainersTab | aucun | aucun | non |

### host (27 fichiers, 6953 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `AgentDiscoveryPanel` | 512 | NetworkDiscoveryPanel | aucun | aucun | oui |
| `CommandLogPanel` | 431 | ProxmoxConsole, AccountView, AptView, AuditLogsView, DockerView, GitWebhookDetailView, GitWebhooksView, GlobalScheduledTasksView, HostDetailView, ProxmoxNodeView, ReleaseTrackerDetailView, RunbooksView | aucun | aucun | oui |
| `DiscoveryJobResult` | 243 | AgentDiscoveryPanel | aucun | aucun | oui |
| `HostAptTab` | 478 | HostDetailView | aucun | aucun | oui |
| `HostBackupTab` | 345 | HostDetailView | aucun | aucun | oui |
| `HostCapabilitiesTab` | 284 | HostDetailView | aucun | aucun | oui |
| `HostCustomTasksTab` | 214 | HostDetailView | getHostCustomTasks, runCustomTask | aucun | oui |
| `HostDetailHeader` | 145 | HostDetailView | aucun | aucun | oui |
| `HostDiagnosticsBanner` | 123 | HostDetailView | aucun | aucun | oui |
| `HostDockerTab` | 351 | HostDetailView | sendDockerCommand | aucun | oui |
| `HostEditForm` | 328 | HostDetailView | updateHost, rotateHostKey | aucun | oui |
| `HostExposureTab` | 165 | HostDetailView | getHostExposure | useAuthStore | oui |
| `HostMetricsPanel` | 422 | HostMetricsTab | aucun | aucun | oui |
| `HostMetricsTab` | 70 | HostDetailView | aucun | aucun | non |
| `HostOverviewTab` | 281 | HostDetailView | aucun | aucun | non |
| `HostPermissionModal` | 123 | HostDetailView | aucun | aucun | non |
| `HostProcessesPanel` | 84 | HostDetailView | aucun | aucun | oui |
| `HostProxmoxLinkPanel` | 264 | HostDetailView | aucun | aucun | non |
| `HostSecurityTab` | 123 | HostDetailView | aucun | aucun | non |
| `HostSystemTab` | 109 | HostDetailView | sendJournalCommand | aucun | oui |
| `HostSystemdPanel` | 169 | HostSystemTab | sendSystemdCommand | aucun | oui |
| `HostTasksTab` | 617 | HostDetailView | getScheduledTasks, updateScheduledTask, createScheduledTask, runScheduledTask, deleteScheduledTask | aucun | oui |
| `HostTimelineTab` | 253 | HostDetailView | getHostTimeline | aucun | oui |
| `NetworkDiscoveryPanel` | 329 | AddHostView | aucun | aucun | oui |
| `ProcessesTable` | 170 | CommandLogPanel, HostProcessesPanel | aucun | aucun | non |
| `ResticBackupSummaryCard` | 112 | CommandLogPanel, structuredCommandOutput | aucun | aucun | oui |
| `SystemdTable` | 208 | CommandLogPanel, HostSystemdPanel, structuredCommandOutput | aucun | aucun | oui |

### inventory (7 fichiers, 1122 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `InventoryAgentsPanel` | 205 | InventoryView | aucun | aucun | non |
| `InventoryChangesPanel` | 207 | InventoryView | aucun | aucun | non |
| `InventoryOverviewCards` | 152 | InventoryView | aucun | aucun | non |
| `InventoryStatusBadge` | 23 | InventoryTargetList, InventoryTargetPanel | aucun | aucun | non |
| `InventoryTargetList` | 113 | InventoryView | aucun | aucun | non |
| `InventoryTargetPanel` | 264 | HostDetailView, InventoryTargetView | aucun | aucun | oui |
| `InventoryTokenDialog` | 158 | InventoryAgentsPanel | aucun | aucun | non |

### logs (1 fichiers, 259 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `LogViewer` | 259 | HostDetailView, LogsView | aucun | useHostsStore | oui |

### monitoring (11 fichiers, 2590 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `MonitoringCertEditForm` | 113 | MonitoringTrackerModal | aucun | aucun | oui |
| `MonitoringCreateForm` | 303 | MonitoringTrackerModal | aucun | aucun | oui |
| `MonitoringKpiStrip` | 58 | MonitoringOverviewPanel | aucun | aucun | non |
| `MonitoringOverviewPanel` | 240 | MonitoringView | aucun | useAuthStore | oui |
| `MonitoringProbeEditForm` | 213 | MonitoringTrackerModal | aucun | aucun | oui |
| `MonitoringRowsTable` | 277 | MonitoringOverviewPanel | aucun | aucun | oui |
| `MonitoringSlaPanel` | 265 | MonitoringView | getUptimeSLA | aucun | oui |
| `MonitoringTrackerModal` | 121 | MonitoringOverviewPanel | aucun | aucun | oui |
| `SslDetailSection` | 315 | MonitoringHostDetailView, SSLCertificateDetailView | aucun | aucun | oui |
| `StatusPageSettingsModal` | 275 | MonitoringView | getStatusPageConfig, getUptimeProbes, updateStatusPageConfig | aucun | oui |
| `UptimeDetailSection` | 410 | MonitoringHostDetailView, UptimeProbeDetailView | aucun | aucun | oui |

### network-flows (2 fichiers, 641 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `NetworkFlowsHistoryChart` | 205 | NetworkFlowsTable | aucun | aucun | oui |
| `NetworkFlowsTable` | 436 | HostDetailView | aucun | aucun | oui |

### network (6 fichiers, 3458 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `NetworkGraph` | 698 | NetworkView | aucun | aucun | oui |
| `NetworkNodeDetail` | 583 | NetworkView | aucun | aucun | oui |
| `NetworkPortList` | 733 | NetworkView | aucun | aucun | oui |
| `NetworkTopologyConfig` | 832 | NetworkView | aucun | aucun | oui |
| `buildNetworkElements` | 335 | NetworkGraph, useNetwork | aucun | aucun | oui |
| `networkGraphStyle` | 277 | NetworkGraph | aucun | aucun | non |

### proxmox (16 fichiers, 3374 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `GuestExposureCard` | 93 | ProxmoxGuestView | getProxmoxGuestExposure | aucun | oui |
| `GuestLinkCell` | 65 | ProxmoxGuestView | aucun | aucun | oui |
| `ProxmoxClusterCard` | 249 | DashboardView | aucun | aucun | oui |
| `ProxmoxConsole` | 449 | useHostLxcConsole, ProxmoxGuestView | aucun | aucun | oui |
| `ProxmoxHostDiskHealthCard` | 136 | HostMetricsTab | aucun | aucun | oui |
| `ProxmoxNodeBackupsTab` | 237 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxNodeChartsPanel` | 209 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxNodeDisksTab` | 159 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxNodeGuestsTab` | 350 | ProxmoxNodeView | aucun | useAuthStore | oui |
| `ProxmoxNodeSecurityTab` | 317 | ProxmoxNodeView | getProxmoxNodeSyslog | aucun | oui |
| `ProxmoxNodeServicesTab` | 292 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxNodeStorageTab` | 174 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxNodeTasksTab` | 244 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxNodeUpdatesTab` | 75 | ProxmoxNodeView | aucun | aucun | oui |
| `ProxmoxVncConsole` | 280 | useHostLxcConsole, ProxmoxGuestView | aucun | aucun | oui |
| `RRDChartCard` | 45 | ProxmoxNodeChartsPanel, useProxmoxNode | aucun | aucun | oui |

### security (27 fichiers, 6881 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `AuditSecurityPanel` | 168 | auth, useAuditLogs, AuditLogsView | aucun | aucun | oui |
| `CountryMapRow` | 83 | ThreatsPanel, TrafficOverviewPanel | aucun | aucun | oui |
| `DomainDetailsModal` | 610 | ExposureDomainsPanel, ThreatsPanel, TrafficOverviewPanel | aucun | aucun | oui |
| `ExposureDomainsPanel` | 363 | HostExposureTab, GuestExposureCard | aucun | aucun | oui |
| `ExposureFindingsTable` | 204 | HostExposureTab, ExposureView | aucun | aucun | oui |
| `ExposureSurfacePanel` | 232 | HostExposureTab | aucun | aucun | oui |
| `IPTimelineModal` | 821 | ThreatsPanel, TrafficOverviewPanel | aucun | aucun | oui |
| `ThreatsPanel` | 764 | TrafficThreatsShell | aucun | aucun | oui |
| `ThreatsTodoCard` | 77 | ThreatsPanel | aucun | aucun | oui |
| `TrafficKpiCards` | 134 | TrafficOverviewPanel | aucun | aucun | oui |
| `TrafficOverviewPanel` | 553 | TrafficThreatsShell | aucun | aucun | oui |
| `TrafficRequestsChart` | 117 | TrafficOverviewPanel | aucun | aucun | non |
| `TrafficStatusChart` | 77 | TrafficOverviewPanel | aucun | aucun | non |
| `TrafficThreatsFilterBar` | 169 | ThreatsPanel, TrafficOverviewPanel | aucun | useHostsStore | oui |
| `TrafficWorldMap` | 228 | CountryMapRow | aucun | aucun | non |
| `PveFirewallEvaluatePanel` | 186 | SecurityFirewallView | aucun | aucun | oui |
| `PveFirewallFindingsPanel` | 150 | SecurityFirewallView | aucun | aucun | oui |
| `PveFirewallHistoryPanel` | 102 | SecurityFirewallView | aucun | aucun | oui |
| `PveFirewallObjects` | 418 | PveFirewallScopeDetail | writePveFirewallObject | aucun | non |
| `PveFirewallOptions` | 190 | PveFirewallScopeDetail | setPveFirewallOptions | aucun | non |
| `PveFirewallRuleModal` | 452 | PveFirewallRuleSection | aucun | aucun | non |
| `PveFirewallRulePreview` | 183 | PveFirewallRuleModal | previewPveFirewallRule | aucun | non |
| `PveFirewallRuleSection` | 164 | PveFirewallObjects, PveFirewallScopeDetail | aucun | aucun | non |
| `PveFirewallRulesPanel` | 96 | SecurityFirewallView | aucun | aucun | oui |
| `PveFirewallRulesTable` | 125 | PveFirewallRuleSection | aucun | aucun | non |
| `PveFirewallScopeCard` | 107 | ProxmoxGuestView, ProxmoxNodeView | aucun | aucun | oui |
| `PveFirewallScopeDetail` | 108 | PveFirewallRulesPanel, PveFirewallScopeCard | aucun | aucun | oui |

### settings (14 fichiers, 3810 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `SettingsAdvancedConfigCard` | 825 | SettingsView | getConfig, updateParam, resetParam, updateBulk | aucun | oui |
| `SettingsChatWebhooksCard` | 117 | SettingsView | aucun | aucun | oui |
| `SettingsDatabaseCard` | 55 | SettingsView | aucun | aucun | oui |
| `SettingsHostGroupsCard` | 371 | SettingsView | getHostGroups, createHostGroup, updateHostGroup, deleteHostGroup | useHostsStore | oui |
| `SettingsLogsCard` | 309 | SettingsView | aucun | aucun | oui |
| `SettingsMaintenanceCard` | 116 | SettingsView | aucun | aucun | oui |
| `SettingsNPMCard` | 352 | SettingsView | listConnections, createConnection, updateConnection, deleteConnection, testConnection, refreshNow | aucun | oui |
| `SettingsNotificationsCard` | 136 | SettingsView | aucun | aucun | oui |
| `SettingsProxmoxCard` | 517 | SettingsView | getProxmoxInstances, createProxmoxInstance, updateProxmoxInstance, deleteProxmoxInstance, testProxmoxInstanceById, testProxmoxConnection, pollProxmoxNow | aucun | oui |
| `SettingsRegistryCredentialsCard` | 238 | SettingsView | getRegistryCredentials, createRegistryCredential, updateRegistryCredential, deleteRegistryCredential | aucun | oui |
| `SettingsRetentionCard` | 152 | SettingsView | aucun | aucun | oui |
| `SettingsSmtpCard` | 196 | SettingsView | aucun | aucun | oui |
| `SettingsSystemInfoCard` | 61 | SettingsView | aucun | aucun | oui |
| `SettingsThreatDetectionCard` | 365 | SettingsView | aucun | aucun | oui |

### webhooks (11 fichiers, 2589 lignes)

| Composant | Lignes | Utilisé par | API appelée directement | Stores | Test |
|---|---|---|---|---|---|
| `PayloadViewerModal` | 118 | GitWebhookDetailView | aucun | aucun | oui |
| `TrackableContainersModal` | 318 | GitWebhooksView | getTrackableContainers, createReleaseTrackersBulk | aucun | oui |
| `TrackerConfigCard` | 285 | ReleaseTrackerDetailView | aucun | aucun | oui |
| `TrackerScriptHelpCard` | 199 | ReleaseTrackerDetailView | aucun | aucun | oui |
| `TrackerVersionHistoryCard` | 105 | ReleaseTrackerDetailView | aucun | aucun | oui |
| `WebhookEnvVarsCard` | 34 | WebhookModal | aucun | aucun | oui |
| `WebhookExecutionList` | 267 | GitWebhookDetailView, GitWebhooksView, ReleaseTrackerDetailView | aucun | aucun | oui |
| `WebhookGitInstanceFields` | 91 | WebhookTrackerFields | aucun | aucun | oui |
| `WebhookModal` | 627 | GitWebhookDetailView, GitWebhooksView, ReleaseTrackerDetailView | aucun | aucun | oui |
| `WebhookTrackerFields` | 320 | WebhookModal | aucun | aucun | oui |
| `WebhookUrlCard` | 225 | GitWebhookDetailView, GitWebhooksView | regenerateWebhookSecret | aucun | oui |

## Annexe D. Composables, stores et utilitaires

### Composables (106)

| Composable | Lignes | Utilisé par | API | Temps réel | Minuteurs | Stores | Test |
|---|---|---|---|---|---|---|---|
| `useAbortSignal` | 18 | useAccount, useAccountSecurity, useApiKeys, useClaudeAccess, useConsent, useGitWebhookDetail, useInventory, useInventoryAgents, useInventoryChanges, useInventoryTarget, useProxmox, useProxmoxGuest, useReleaseTrackerDetail, useSSLCertificateDetail, useSettings, useUptimeProbeDetail, useUsers | aucun | aucun | 0 | aucun | non |
| `useAccount` | 222 | AccountView | changePassword, getProfile, getCommandsHistory | aucun | 0 | useAuthStore | oui |
| `useAccountSecurity` | 308 | AccountSecurityPanel | getMFAStatus, getLoginEvents, setupMFA, verifyMFA, disableMFA, revokeAllSessions, listWebAuthnCredentials, beginWebAuthnRegistration, finishWebAuthnRegistration, deleteWebAuthnCredential | aucun | 1 | useAuthStore | oui |
| `useAddHost` | 218 | AddHostView | getIPInventory, getHost, registerHost | aucun | 1 | aucun | non |
| `useAgentDiscovery` | 300 | AgentDiscoveryPanel | getHosts, getDiscoveryLimits, getDiscoveryJob, startArpDiscovery, startPortScan, startSnmpProbe, cancelDiscoveryJob | aucun | 0 | aucun | oui |
| `useAlertRuleForm` | 465 | AlertRuleModal, AlertRuleStepConditions, AlertRuleStepNotifications, AlertRuleStepSource | aucun | aucun | 0 | aucun | oui |
| `useAlertRuleTemplates` | 157 | AlertsView | getAlertRuleTemplates, createAlertRuleTemplate, updateAlertRuleTemplate, deleteAlertRuleTemplate, applyAlertRuleTemplate | aucun | 0 | aucun | oui |
| `useAlertsPage` | 275 | AlertsView | getHostGroups, getAgentAlertRuleCapabilities, getProxmoxAlertRuleCapabilities, getSyntheticAlertRuleCapabilities, getDockerAlertCapabilities, getReleaseTrackers, updateAlertRule, createAlertRule, deleteAlertRule | aucun | 0 | useHostsStore, useAlertRulesStore, useAuthStore | oui |
| `useApiKeys` | 144 | AccountApiKeysPanel | listMyApiKeys, createApiKey, revokeApiKey | aucun | 0 | aucun | oui |
| `useApt` | 561 | AptView | sendAptCommand, updateHostAgent | `/api/v1/ws/apt` | 0 | useAuthStore | oui |
| `useAttentionCenter` | 100 | App, DashboardView | getAttention | aucun | 1 | useAuthStore | non |
| `useAuditLogs` | 550 | AuditLogsView | getAuditLogs, getCommandsHistory, getCommandStatus, getLoginEventsAdmin, getSecuritySummary, exportAuditLogs, cancelCommand, unblockIP | aucun | 1 | useAuthStore | oui |
| `useAutoRefresh` | 32 | DashboardPosture, HostExposureTab, HostTimelineTab, useBot, useGlobalScheduledTasks, useInventory, useNPM, useProxmox, useSSLCertificateDetail, useSslCertificates, useUptimeProbeDetail, useUptimeProbes, useUsers, AlertsView, SecurityPostureView | aucun | aucun | 1 | aucun | oui |
| `useBackup` | 200 | HostBackupTab | getBackupStatus, getBackupRuns, getBackupProfiles, getBackupGroups, runBackup | aucun | 0 | aucun | non |
| `useBot` | 361 | ThreatsPanel | getWebLogsSummary, getIPTimeline, blockCrowdSecIP, getCommand, unblockCrowdSecIP | aucun | 0 | useHostsStore | non |
| `useChatWebhooks` | 73 | SettingsChatWebhooksCard, SettingsView | updateSettings, testWebhook | aucun | 0 | aucun | oui |
| `useClaudeAccess` | 49 | ClaudeAccessView | getClaudeAccess, revokeClaudeAccess | aucun | 0 | aucun | oui |
| `useCommandLogViewer` | 102 | useAccount, useAuditLogs, useGitWebhookDetail, useGitWebhooksPage, useReleaseTrackerDetail | getCommandStatus | aucun | 0 | aucun | oui |
| `useCommandPalette` | 746 | App, CommandPalette | getAllContainers, getIPInventory, getProxmoxNodes, getUptimeProbes, getSSLCertificates, getAllScheduledTasks, getRunbooks, getReleaseTrackers, getGitWebhooks, getNotifications | aucun | 0 | useAuthStore, useHostsStore, useAlertRulesStore | oui |
| `useCommandStream` | 238 | HostSystemdPanel, useAgentDiscovery, useApt, useBackup, useCommandLogViewer, useDocker, useGlobalScheduledTasks, useHostDetail, useHostProcesses, usePendingCommand, useRunbooks | aucun | `${protocol}://${window.location.host}/api/v1/ws/commands/stream/${commandId}` | 0 | aucun | oui |
| `useConfirmDialog` | 76 | ConfirmDialog, AgentDiscoveryPanel, HostDockerTab, HostEditForm, HostSystemdPanel, HostTasksTab, NetworkTopologyConfig, IPTimelineModal, PveFirewallObjects, PveFirewallRuleSection, SettingsAdvancedConfigCard, SettingsLogsCard, SettingsMaintenanceCard, WebhookUrlCard, useAccountSecurity, useAlertRuleTemplates, useAlertsPage, useApiKeys, useApt, useAuditLogs, useBot, useClaudeAccess, useConnectionCrud, useDashboard, useDocker, useDomainDetails, useGitWebhooksPage, useGlobalScheduledTasks, useHostDetail, useInventoryAgents, useMaintenanceWindows, useNPM, useProxmoxGuestActions, usePveFirewallWrite, useSslCertificates, useUptimeProbes, useUsers, aptConfirm, bulkActionHelpers, NetworkPolicyView, RunbooksView | aucun | aucun | 0 | aucun | oui |
| `useConnectionCrud` | 138 | SettingsHostGroupsCard, SettingsNPMCard, SettingsProxmoxCard, SettingsRegistryCredentialsCard | aucun | aucun | 0 | aucun | oui |
| `useConsent` | 70 | ConsentView | getConsentRequest, approveConsent, beginConsentWebAuthn, denyConsent | aucun | 0 | aucun | oui |
| `useCytoscape` | 29 | NetworkGraph | aucun | aucun | 0 | aucun | non |
| `useDashboard` | 564 | DashboardView | getAptCVESummary, getProxmoxNodeMetrics, getMetricsSummary, sendAptCommand, getProxmoxSummary, getDashboardInit, getSettings | `/api/v1/ws/dashboard` | 2 | useDashboardStore, useHostsStore, useAuthStore | oui |
| `useDateFormatter` | 62 | AccountApiKeysPanel, AccountSecurityPanel, AlertReleaseSummary, MaintenanceWindowsPanel, AptHostCard, CommandLogPanel, HostDiagnosticsBanner, HostTasksTab, InventoryAgentsPanel, InventoryTargetList, InventoryTargetPanel, useAlertsPage, useDashboard, useInventoryText, useRelativeTime, AuditLogsView, ClaudeAccessView | aucun | aucun | 0 | aucun | non |
| `useDiskHealth` | 35 | DiskHealthCard, HostMetricsTab, HostDetailView | getDiskHealth | aucun | 0 | aucun | oui |
| `useDiskMetrics` | 33 | DiskMetricsCard, HostMetricsTab, HostOverviewTab, HostDetailView | getDiskMetrics | aucun | 0 | aucun | oui |
| `useDiskMetricsHistory` | 17 | DiskHistoryChart | getDiskMetricsAggregated | aucun | 0 | aucun | non |
| `useDocker` | 221 | DockerView | sendDockerCommand | `/api/v1/ws/docker` | 0 | useAuthStore | oui |
| `useDockerContainerList` | 164 | DockerContainersTab | aucun | aucun | 0 | aucun | oui |
| `useDockerContainerPorts` | 40 | DockerContainersTab, HostDockerTab | aucun | aucun | 0 | aucun | non |
| `useDockerContainerVersions` | 101 | DockerContainersTab | runReleaseTracker | aucun | 0 | aucun | oui |
| `useDomainDetails` | 208 | DomainDetailsModal, ExposureDomainsPanel, useBot, useTraffic | getDomainDetails, blockCrowdSecIP | aucun | 0 | aucun | oui |
| `useExposureFindings` | 72 | HostExposureTab, ExposureView | getHostExposureFindings, getExposureFindings, getExposureSummary, ackExposureFinding, unackExposureFinding | aucun | 0 | aucun | non |
| `useExposureSummary` | 23 | aucun | getExposureSummary | aucun | 0 | aucun | non |
| `useExposureSurface` | 22 | HostExposureTab | getHostExposureSurface | aucun | 0 | aucun | non |
| `useFormValidator` | 73 | aucun | aucun | aucun | 0 | aucun | oui |
| `useGitWebhookDetail` | 142 | GitWebhookDetailView | getGitWebhook, getWebhookExecutions, updateGitWebhook | aucun | 0 | useHostsStore | non |
| `useGitWebhooksPage` | 587 | GitWebhooksView | getGitWebhooks, getReleaseTrackers, updateGitWebhook, createGitWebhook, deleteGitWebhook, updateReleaseTracker, createReleaseTracker, checkReleaseTrackerNow, deleteReleaseTracker | aucun | 2 | useHostsStore | oui |
| `useGlobalScheduledTasks` | 500 | GlobalScheduledTasksView | createScheduledTask, updateScheduledTask, deleteScheduledTask, getScheduledTaskExecutions, getAllScheduledTasks, runScheduledTask | aucun | 0 | useAuthStore, useHostsStore | oui |
| `useGlobalToast` | 27 | ToastContainer, HostDockerTab, StatusPageSettingsModal, SettingsAdvancedConfigCard, useAlertRuleTemplates, useApt, useAuditLogs, useBot, useDocker, useDomainDetails, useGlobalScheduledTasks, useNotificationHistory, useNotifications, useProxmoxGuestActions, AptView | aucun | aucun | 0 | aucun | oui |
| `useHostCommandConsole` | 126 | useGlobalScheduledTasks, useHostDetail | aucun | aucun | 0 | aucun | non |
| `useHostDetail` | 744 | HostDetailView | getNotifications, sendAptCommand, getHostComplete, getUUStatus, getUURuns, installUU, updateUU, runUUNow, getHostCommandHistory, deleteHost, updateHostAgent, getHostProxmoxLink, getHostProxmoxCandidates, updateProxmoxLink, deleteProxmoxLink, createProxmoxLink, getHostPermissions, getUsers, setHostPermission, deleteHostPermission | `/api/v1/ws/hosts/${hostId}` | 0 | useAuthStore | oui |
| `useHostLxcConsole` | 88 | HostDetailView | aucun | aucun | 0 | aucun | non |
| `useHostMetricsHistory` | 39 | HostMetricsPanel | getProxmoxGuestMetrics, getMetricsAggregated, getMetricsHistory | aucun | 0 | aucun | non |
| `useHostProcesses` | 50 | HostProcessesPanel, ProcessesTable, structuredCommandOutput | sendProcessesCommand | aucun | 0 | aucun | oui |
| `useHostTabs` | 102 | HostDetailView | aucun | aucun | 0 | aucun | non |
| `useInventory` | 64 | InventoryView | getInventoryTargets | aucun | 0 | aucun | non |
| `useInventoryAgents` | 124 | InventoryAgentsPanel | getInventoryAgents, createInventoryAgent, renewInventoryToken, revokeInventoryToken, deleteInventoryAgent | aucun | 0 | aucun | non |
| `useInventoryChanges` | 83 | InventoryChangesPanel | getInventoryChanges | aucun | 0 | aucun | non |
| `useInventoryTarget` | 69 | InventoryTargetPanel | getInventoryTarget, getInventoryComponents | aucun | 0 | aucun | non |
| `useInventoryText` | 50 | InventoryChangesPanel, InventoryTargetList, InventoryTargetPanel | aucun | aucun | 0 | aucun | non |
| `useIpTimeline` | 337 | IPTimelineModal | aucun | aucun | 0 | aucun | non |
| `useLocalStorage` | 31 | HostSystemdPanel, DockerView | aucun | aucun | 0 | aucun | non |
| `useLogDetection` | 105 | SettingsLogsCard | getLogsStatus, getLogDetectionRules, updateLogDetectionRule, createLogDetectionRule, deleteLogDetectionRule | aucun | 0 | aucun | oui |
| `useLogin` | 187 | LoginView | login, beginWebAuthnLogin, finishWebAuthnLogin, beginDiscoverableWebAuthnLogin, finishDiscoverableWebAuthnLogin, getOIDCStatus | aucun | 0 | useAuthStore | oui |
| `useLogs` | 89 | LogViewer, LogsView | getHostLogs, searchLogs, getLogHits | aucun | 0 | aucun | oui |
| `useMaintenanceWindows` | 87 | MaintenanceWindowsPanel | getMaintenanceWindowsForHost, getAllMaintenanceWindows, createMaintenanceWindow, createGlobalMaintenanceWindow, deleteMaintenanceWindow | aucun | 0 | aucun | oui |
| `useModalChrome` | 170 | CommandPalette, ConfirmDialog, AccountApiKeysPanel, AlertRuleModal, AlertRuleTemplateApplyModal, AlertRuleTemplateModal, AptScheduleModal, ComposeProjectsTab, DockerContainerComposeModal, DockerContainerInspectModal, HostPermissionModal, HostTasksTab, InventoryTokenDialog, MonitoringTrackerModal, StatusPageSettingsModal, NetworkFlowsTable, ProxmoxConsole, ProxmoxVncConsole, DomainDetailsModal, IPTimelineModal, PveFirewallRuleModal, PayloadViewerModal, TrackableContainersModal, WebhookModal, GitWebhooksView, GlobalScheduledTasksView, ProxmoxNodeView, RunbooksView | aucun | aucun | 0 | aucun | non |
| `useMonitoringCreateForm` | 97 | MonitoringCreateForm | aucun | aucun | 0 | aucun | oui |
| `useMonitoringHostDetail` | 44 | MonitoringHostDetailView | listAllProxyHosts | aucun | 0 | aucun | non |
| `useMonitoringOverview` | 221 | MonitoringOverviewPanel, MonitoringRowsTable | aucun | aucun | 0 | aucun | oui |
| `useNPM` | 196 | NPMView | listAllProxyHosts, setNPMEnabled, updateProxyHost | aucun | 0 | aucun | oui |
| `useNetwork` | 424 | NetworkView | getTopologyConfig, saveTopologyConfig, getNetworkSnapshot, getIPInventory | `/api/v1/ws/network` | 0 | aucun | oui |
| `useNetworkDiscovery` | 128 | NetworkDiscoveryPanel | discoverHosts, registerHostsBulk | aucun | 0 | aucun | oui |
| `useNetworkFlows` | 26 | NetworkFlowsTable | getNetworkFlows | aucun | 0 | aucun | non |
| `useNetworkFlowsHistory` | 22 | NetworkFlowsHistoryChart | getNetworkFlowsSummary, getNetworkFlowsHistory | aucun | 0 | aucun | non |
| `useNetworkPolicy` | 132 | NetworkPolicyView | getNetworkPolicy, getNetworkPolicyCompliance, getNetworkPolicyNPM, getIPInventory, addNetworkZoneMember, removeNetworkZoneMember, createNetworkFlow, approveNetworkFlow, deleteNetworkFlow, ackNetworkPolicyFinding, unackNetworkPolicyFinding, syncNetworkPolicyNPM | aucun | 0 | useHostsStore | non |
| `useNotificationHistory` | 158 | AlertsView | getNotifications, markNotificationsRead, resolveAlertIncident, acknowledgeAlertIncident | aucun | 0 | aucun | non |
| `useNotifications` | 271 | NotificationBell, AlertsView | resolveAlertIncident, markNotificationsRead, unsubscribePush, getPushVapidPublicKey, subscribePush, getNotifications | `/api/v1/ws/notifications` | 1 | aucun | oui |
| `usePagination` | 71 | ThreatsPanel, WebhookExecutionList, useDockerContainerList, useMonitoringOverview, useSslCertificates, useUptimeProbes | aucun | aucun | 0 | aucun | non |
| `usePendingCommand` | 55 | HostCustomTasksTab, HostSystemdPanel, HostTasksTab, useApt, useDocker, useGlobalScheduledTasks, useHostDetail | aucun | aucun | 0 | aucun | oui |
| `useProbeTargetHints` | 20 | MonitoringCreateForm, MonitoringProbeEditForm | aucun | aucun | 0 | aucun | oui |
| `useProxmox` | 168 | ProxmoxView | getProxmoxSummary, getProxmoxNodes, getProxmoxInstances | aucun | 0 | aucun | oui |
| `useProxmoxConsole` | 165 | ProxmoxConsole | aucun | `${protocol}://${window.location.host}/api/v1/ws/proxmox/console/${encodeURIComponent(guestId)}` | 0 | aucun | oui |
| `useProxmoxGuest` | 356 | ProxmoxGuestView | getProxmoxGuests, getProxmoxGuestLink, getProxmoxNodes, getProxmoxNodeGuestNetworks, updateProxmoxLink, deleteProxmoxLink, getProxmoxGuestMetrics, getProxmoxInstance | aucun | 1 | aucun | oui |
| `useProxmoxGuestActions` | 73 | ProxmoxNodeGuestsTab, useProxmoxGuest, useProxmoxNode | proxmoxGuestAction | aucun | 0 | aucun | oui |
| `useProxmoxHostDisks` | 33 | ProxmoxHostDiskHealthCard | getHostProxmoxDisks | aucun | 0 | aucun | non |
| `useProxmoxNode` | 665 | ProxmoxNodeView | getProxmoxNodeGuestNetworks, getProxmoxNodeGuestExposure, getProxmoxNode, getProxmoxNodeCpuTempHistory, getProxmoxNodeFanRPMHistory, getProxmoxNodeSensorSourceCandidates, setProxmoxNodeSensorSource, getProxmoxNodeRRD, getProxmoxNodeStatus, getProxmoxTaskLog, refreshProxmoxNodeApt, getProxmoxNodeServices, getProxmoxBackupJobs, getProxmoxBackupRuns, proxmoxNodeServiceAction, getProxmoxNodes, migrateProxmoxGuest | aucun | 1 | aucun | oui |
| `useProxmoxVnc` | 133 | ProxmoxVncConsole | aucun | `${protocol}://${window.location.host}/api/v1/ws/proxmox/vnc/${encodeURIComponent(guestId)}` | 0 | aucun | oui |
| `usePveFirewall` | 113 | PveFirewallFindingsPanel, SecurityFirewallView, SecurityPostureView | getPveFirewallOverview, getProxmoxGuests | aucun | 0 | aucun | oui |
| `usePveFirewallChanges` | 35 | PveFirewallHistoryPanel | getPveFirewallChanges | aucun | 0 | aucun | oui |
| `usePveFirewallEvaluate` | 34 | PveFirewallEvaluatePanel | evaluatePveFirewall | aucun | 0 | aucun | oui |
| `usePveFirewallForScope` | 54 | PveFirewallScopeCard | getPveFirewallScope, getPveFirewallOverview | aucun | 0 | aucun | oui |
| `usePveFirewallRuleEdit` | 60 | PveFirewallRuleSection | createPveFirewallRule, updatePveFirewallRule, deletePveFirewallRule | aucun | 0 | aucun | oui |
| `usePveFirewallScope` | 26 | SecurityFirewallView | getPveFirewallScope | aucun | 0 | aucun | oui |
| `usePveFirewallSuggestions` | 58 | PveFirewallScopeDetail | getPveFirewallMacros, getPveFirewallScope | aucun | 0 | aucun | non |
| `usePveFirewallWrite` | 47 | PveFirewallObjects, PveFirewallOptions | aucun | aucun | 0 | aucun | non |
| `useRelativeTime` | 40 | RelativeTime | aucun | aucun | 1 | aucun | non |
| `useReleaseTrackerDetail` | 281 | ReleaseTrackerDetailView | getReleaseTracker, getHostComposeProjects, getHostTasksYaml, getReleaseTrackerVersionHistory, getReleaseTrackerExecutions, runReleaseTracker, checkReleaseTrackerNow, updateReleaseTracker | aucun | 1 | useHostsStore | oui |
| `useRunbooks` | 309 | RunbooksView | getRunbooks, updateRunbook, createRunbook, deleteRunbook, getRunbookExecutions, runRunbook, getRunbookExecution | aucun | 1 | useHostsStore | oui |
| `useSSLCertificateDetail` | 126 | SslDetailSection | getSSLCertificate, getSSLCertificateHistory | aucun | 0 | aucun | non |
| `useSecurityPosture` | 110 | DashboardPosture, SecurityPostureView | getExposureSummary, getPveFirewallOverview, getNetworkPolicyCompliance, getNetworkPolicy, getWebLogsSummary | aucun | 0 | aucun | oui |
| `useSettings` | 401 | SettingsView | getSettings, updateSettings, testSmtp, testNtfy, cleanupMetrics, cleanupAudit | aucun | 0 | useAuthStore | oui |
| `useSslCertificates` | 243 | MonitoringCertEditForm, MonitoringCreateForm, MonitoringTrackerModal, ExposureDomainsPanel, useMonitoringCreateForm, useMonitoringOverview | getSSLCertificates, checkSSLCertificateNow, updateSSLCertificate, createSSLCertificate, updateProxyHost, deleteSSLCertificate | aucun | 0 | aucun | oui |
| `useStatusBadge` | 25 | AptHostCard, CommandLogPanel, ProxmoxConsole, ProxmoxVncConsole, useAccount, useAuditLogs | aucun | aucun | 0 | aucun | non |
| `useTableSort` | 37 | AccountApiKeysPanel, AlertReleaseSummary, AlertRuleTemplateList, MaintenanceWindowsPanel, DiskHealthCard, DiskMetricsCard, HostCustomTasksTab, HostDockerTab, HostSecurityTab, SystemdTable, InventoryAgentsPanel, ProxmoxNodeServicesTab, ProxmoxNodeStorageTab, ExposureDomainsPanel | aucun | aucun | 0 | aucun | oui |
| `useToast` | 41 | HostCustomTasksTab, HostTasksTab | aucun | aucun | 0 | aucun | non |
| `useTraffic` | 265 | TrafficOverviewPanel | getWebLogsLive, getWebLogsSummary, getWebLogsTimeseries, getIPTimeline | aucun | 2 | useHostsStore | non |
| `useUptimeProbeDetail` | 211 | UptimeDetailSection, MonitoringHostDetailView | getUptimeProbe, getUptimeHistory, getUptimeStats, getUptimeHistoryBuckets | aucun | 0 | aucun | non |
| `useUptimeProbes` | 324 | MonitoringCreateForm, MonitoringProbeEditForm, MonitoringTrackerModal, ExposureDomainsPanel, useMonitoringCreateForm, useMonitoringOverview, useProbeTargetHints | getUptimeProbes, getUptimeStats, getUptimeHistory, checkUptimeProbeNow, updateUptimeProbe, createUptimeProbe, updateProxyHost, deleteUptimeProbe | aucun | 0 | aucun | oui |
| `useUsers` | 209 | UsersView | getUsers, createUser, updateUserRole, setUserClaudeAccess, deleteUser | aucun | 0 | useAuthStore | oui |
| `useWebLogsFilters` | 65 | useBot, useTraffic | aucun | aucun | 0 | aucun | oui |
| `useWebSocket` | 240 | useApt, useDashboard, useDocker, useHostDetail, useNetwork, useNotifications | aucun | aucun | 0 | useAuthStore | oui |
| `useWebhookForm` | 518 | WebhookGitInstanceFields, WebhookModal, WebhookTrackerFields, useGitWebhookDetail, useGitWebhooksPage, useReleaseTrackerDetail | getHostCustomTasks, getRegistryCredentials, getPickableContainers | aucun | 0 | aucun | oui |

### Stores Pinia (4)

| Store | Lignes | API | Utilisé par |
|---|---|---|---|
| `alertRules` | 43 | getAlertRules | useAlertsPage, useCommandPalette, AlertsView |
| `auth` | 133 | aucun | App, client, NotificationBell, AccountApiKeysPanel, DashboardDockerVersions, HostExposureTab, MonitoringOverviewPanel, ProxmoxNodeGuestsTab, useAccount, useAccountSecurity, useAlertsPage, useApt, useAttentionCenter, useAuditLogs, useCommandPalette, useDashboard, useDocker, useGlobalScheduledTasks, useHostDetail, useLogin, useSettings, useUsers, useWebSocket, index, AlertsView, ClaudeAccessView, ConsentView, ExposureView, InventoryView, MonitoringView, NetworkPolicyView, ProxmoxGuestView, ProxmoxView, SecurityFirewallView |
| `dashboard` | 85 | aucun | DashboardKPIs, useDashboard |
| `hosts` | 57 | getHosts | App, DispatchStepEditor, MaintenanceWindowsPanel, LogViewer, TrafficThreatsFilterBar, SettingsHostGroupsCard, useAlertsPage, useBot, useCommandPalette, useDashboard, useGitWebhookDetail, useGitWebhooksPage, useGlobalScheduledTasks, useNetworkPolicy, useReleaseTrackerDetail, useRunbooks, useTraffic, dashboard |

### Utilitaires, configuration et routeur (49)

| Fichier | Lignes | Utilisé par | Test |
|---|---|---|---|
| `config/navigation.ts` | 173 | App, useCommandPalette | oui |
| `router/index.ts` | 332 | main | oui |
| `utils/agentInstall.ts` | 25 | HostEditForm, InventoryTokenDialog, useAddHost | oui |
| `utils/alertMetrics.ts` | 233 | AlertRuleList, AlertRuleModal, AlertRuleStepSource, useAlertRuleForm, useCommandPalette, incidentFormat | oui |
| `utils/alertRulePresets.ts` | 60 | AlertRuleModal | non |
| `utils/apexChartTheme.ts` | 272 | DiskHistoryChart, HostMetricsPanel, UptimeDetailSection, NetworkFlowsHistoryChart, ProxmoxNodeChartsPanel, RRDChartCard, TrafficRequestsChart, TrafficStatusChart, useDashboard, useProxmoxGuest, useProxmoxNode, DashboardView, ProxmoxGuestView | oui |
| `utils/aptConfirm.ts` | 24 | useApt, useHostDetail | oui |
| `utils/bulkActionHelpers.ts` | 20 | useApt, useDashboard, useDocker, useGlobalScheduledTasks | oui |
| `utils/categoryBadges.ts` | 33 | AlertRuleList, TrackerConfigCard, useGitWebhookDetail, useGitWebhooksPage, useReleaseTrackerDetail | oui |
| `utils/chartTimeAxis.ts` | 90 | DiskHistoryChart, HostMetricsPanel, NetworkFlowsHistoryChart, ProxmoxNodeChartsPanel, TrafficRequestsChart, useDashboard, useProxmoxGuest, useUptimeProbeDetail | oui |
| `utils/commandStatus.ts` | 14 | HostTasksTab, WebhookExecutionList, useAuditLogs, useGlobalScheduledTasks, AccountView, GitWebhooksView | oui |
| `utils/consoleOutput.ts` | 38 | CommandLogPanel | non |
| `utils/cron.ts` | 138 | CronBuilder, AptScheduleModal, HostTasksTab, useGlobalScheduledTasks | oui |
| `utils/cveSeverity.ts` | 38 | CVEBadge, CVEList | non |
| `utils/dayjs.ts` | 16 | TimeRangePicker, DiskHistoryChart, HostAptTab, HostBackupTab, HostMetricsPanel, NetworkFlowsHistoryChart, useDashboard, useDateFormatter, useInventoryChanges, useProxmoxGuest, useSSLCertificateDetail, useSslCertificates, useUsers, i18n | non |
| `utils/diskHealth.ts` | 14 | DiskHealthCard, ProxmoxHostDiskHealthCard | non |
| `utils/dispatchStep.ts` | 30 | DispatchStepEditor, AlertRuleCommandTrigger, useRunbooks, scheduledTaskDispatch | oui |
| `utils/docLinks.ts` | 5 | HostBackupTab, HostDiagnosticsBanner | non |
| `utils/dockerCompose.ts` | 37 | DockerComposeBadge, DockerContainerComposeModal, DockerContainerRow, useDockerContainerList | oui |
| `utils/dockerPorts.ts` | 248 | DockerPortBadges, DockerContainerRow, useDockerContainerPorts | non |
| `utils/exposure.ts` | 33 | DashboardPosture, ExposureFindingsTable, PveFirewallFindingsPanel, PveFirewallScopeCard, ExposureView, SecurityPostureView | oui |
| `utils/formatHostStatus.ts` | 21 | HostDetailHeader, NetworkNodeDetail, DashboardView | oui |
| `utils/formatters.ts` | 129 | PageRefreshBar, AlertIncidentList, AlertRuleList, AlertRuleStepConditions, AlertRuleStepNotifications, ConnectionsTable, DashboardKPIs, DiskHealthCard, DockerContainerInspectModal, DockerContainerRow, DiscoveryJobResult, HostBackupTab, HostMetricsPanel, HostOverviewTab, ProcessesTable, ResticBackupSummaryCard, InventoryChangesPanel, InventoryTargetPanel, LogViewer, MonitoringRowsTable, UptimeDetailSection, NetworkNodeDetail, NetworkPortList, NetworkFlowsHistoryChart, NetworkFlowsTable, ProxmoxClusterCard, ProxmoxHostDiskHealthCard, ProxmoxNodeBackupsTab, ProxmoxNodeDisksTab, ProxmoxNodeSecurityTab, ProxmoxNodeStorageTab, ProxmoxNodeTasksTab, ProxmoxNodeUpdatesTab, CountryMapRow, DomainDetailsModal, ExposureDomainsPanel, ThreatsPanel, ThreatsTodoCard, TrafficKpiCards, TrafficWorldMap, PveFirewallHistoryPanel, SettingsLogsCard, SettingsNPMCard, SettingsProxmoxCard, TrackerConfigCard, TrackerVersionHistoryCard, useAccount, useDashboard, useDateFormatter, useGitWebhookDetail, useGitWebhooksPage, useGlobalScheduledTasks, useHostDetail, useIpTimeline, useNPM, useNetwork, useReleaseTrackerDetail, useSettings, useTraffic, sort, NetworkPolicyView, ProxmoxGuestView, ProxmoxNodeView, ProxmoxView, RunbooksView | oui |
| `utils/gitRepoLinks.ts` | 49 | TrackerConfigCard, WebhookGitInstanceFields, useGitWebhooksPage, useWebhookForm | oui |
| `utils/highlightMatch.ts` | 30 | CommandPalette | oui |
| `utils/hostCapabilities.ts` | 206 | HostCapabilitiesTab, useHostTabs, HostDetailView | oui |
| `utils/hosts.ts` | 20 | DashboardView | oui |
| `utils/httpErrorBus.ts` | 45 | App, client | oui |
| `utils/incidentFormat.ts` | 150 | AlertIncidentList, WarRoomPanel, WarRoomSeverityColumn, useNotificationHistory, useNotifications, notificationBadges | oui |
| `utils/incidentRouting.ts` | 33 | incidentFormat | non |
| `utils/inventory.ts` | 76 | InventoryChangesPanel, InventoryOverviewCards, InventoryStatusBadge, InventoryTargetList, InventoryTargetPanel, useInventory, useInventoryText | oui |
| `utils/loginReturn.ts` | 15 | client, useLogin, index | oui |
| `utils/logs.ts` | 57 | AlertIncidentList, LogViewer, ExposureFindingsTable, IPTimelineModal, useLogs | oui |
| `utils/metricColor.ts` | 39 | DashboardKPIs, DiskMetricsCard, HostMetricsPanel, HostOverviewTab, HostProxmoxLinkPanel, ProxmoxClusterCard, ProxmoxHostDiskHealthCard, ProxmoxNodeDisksTab, ProxmoxNodeGuestsTab, ProxmoxNodeStorageTab, useDashboard, ProxmoxGuestView, ProxmoxNodeView, ProxmoxView | oui |
| `utils/moduleMeta.ts` | 62 | CommandLogPanel, HostTimelineTab, useAccount, useAuditLogs | oui |
| `utils/network.ts` | 15 | useBot, useTraffic | non |
| `utils/networkPorts.ts` | 110 | NetworkTopologyConfig, useNetwork | oui |
| `utils/notificationBadges.ts` | 56 | NotificationBell, AlertIncidentList | oui |
| `utils/parseUserAgent.ts` | 20 | ConnectionsTable | non |
| `utils/portServices.ts` | 163 | NetworkFlowsTable | oui |
| `utils/scheduledTaskDispatch.ts` | 82 | HostTasksTab, GlobalScheduledTasksView | oui |
| `utils/sla.ts` | 55 | MonitoringSlaPanel, StatusPageView | oui |
| `utils/sort.ts` | 18 | MonitoringSlaPanel, NetworkPortList, NetworkFlowsTable, ProxmoxNodeBackupsTab, ProxmoxNodeDisksTab, ProxmoxNodeGuestsTab, ProxmoxNodeTasksTab, ThreatsPanel, useTableSort, RunbooksView, UsersView | non |
| `utils/statusClasses.ts` | 181 | AlertIncidentList, AlertRuleStepSource, AptHostCard, DockerContainerInspectModal, DockerContainerRow, CommandLogPanel, HostBackupTab, HostDockerTab, HostTasksTab, HostTimelineTab, ResticBackupSummaryCard, ProxmoxNodeBackupsTab, ProxmoxNodeGuestsTab, DomainDetailsModal, WebhookExecutionList, useCommandPalette, useGitWebhooksPage, useGlobalScheduledTasks, useIpTimeline, useSSLCertificateDetail, useSslCertificates, useStatusBadge, useTraffic, useUptimeProbeDetail, useUptimeProbes, commandStatus, MonitoringHostDetailView, NPMView, ProxmoxGuestView, RunbooksView | oui |
| `utils/structuredCommandOutput.ts` | 65 | CommandLogPanel | oui |
| `utils/tags.ts` | 61 | AlertRuleStepSource, HostEditForm, SettingsHostGroupsCard, useAddHost | oui |
| `utils/threats.ts` | 20 | ThreatsTodoCard, useSecurityPosture | non |
| `utils/translateError.ts` | 75 | client, useDashboard | oui |
| `utils/webauthn.ts` | 166 | useAccountSecurity, useConsent, useLogin | oui |

## Annexe E. Méthodes d'API (318)

L'expression d'URL est celle du code. « ? » : l'extraction n'a pas reconnu l'appel HTTP, le fichier et la ligne permettent de le lire.

### `api/alerts.ts` (18)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getAgentAlertRuleCapabilities` | 9 | `GET /v1/alert-rules/capabilities/agent` | useAlertsPage |
| `getProxmoxAlertRuleCapabilities` | 10 | `GET /v1/alert-rules/capabilities/proxmox` | useAlertsPage |
| `getSyntheticAlertRuleCapabilities` | 11 | `GET /v1/alert-rules/capabilities/synthetic` | useAlertsPage |
| `getDockerAlertCapabilities` | 12 | `GET /v1/alert-rules/capabilities/docker` | AlertRuleModal, useAlertsPage |
| `getHostCapabilities` | 13 | `GET /v1/hosts/${hostId}/capabilities` | AlertRuleModal |
| `getAlertRules` | 14 | `GET /v1/alert-rules` | alertRules |
| `createAlertRule` | 15 | `POST /v1/alert-rules` | useAlertsPage |
| `updateAlertRule` | 16 | `PATCH /v1/alert-rules/${id}` | useAlertsPage |
| `deleteAlertRule` | 17 | `DELETE /v1/alert-rules/${id}` | useAlertsPage |
| `resolveAlertIncident` | 18 | `POST /v1/alerts/incidents/${id}/resolve` | useNotificationHistory, useNotifications |
| `acknowledgeAlertIncident` | 19 | `POST /v1/alerts/incidents/${id}/ack` | useNotificationHistory |
| `testAlertRule` | 20 | `POST /v1/alert-rules/test` | AlertRuleModal |
| `downloadAlertRuleTestLogs` | 21 | `POST /v1/alert-rules/test/logs` | AlertRuleModal |
| `getAlertRuleTemplates` | 23 | `GET /v1/alert-rule-templates` | useAlertRuleTemplates |
| `createAlertRuleTemplate` | 24 | `POST /v1/alert-rule-templates` | useAlertRuleTemplates |
| `updateAlertRuleTemplate` | 25 | `PATCH /v1/alert-rule-templates/${id}` | useAlertRuleTemplates |
| `deleteAlertRuleTemplate` | 27 | `DELETE /v1/alert-rule-templates/${id}` | useAlertRuleTemplates |
| `applyAlertRuleTemplate` | 28 | `POST /v1/alert-rule-templates/${id}/apply` | useAlertRuleTemplates |

### `api/apiKeys.ts` (3)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `listMyApiKeys` | 6 | `GET /v1/auth/api-keys` | useApiKeys |
| `createApiKey` | 7 | `POST /v1/auth/api-keys` | useApiKeys |
| `revokeApiKey` | 8 | `DELETE /v1/auth/api-keys/${id}` | useApiKeys |

### `api/apt.ts` (8)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getAptStatus` | 5 | `GET /v1/hosts/${hostId}/apt` | **personne** |
| `getAptCVESummary` | 6 | `GET /v1/apt/summary` | useDashboard |
| `sendAptCommand` | 7 | `POST /v1/apt/command` | useApt, useDashboard, useHostDetail |
| `getUUStatus` | 11 | `GET /v1/hosts/${hostId}/apt/unattended-upgrades` | useHostDetail |
| `updateUU` | 12 | `PUT /v1/hosts/${hostId}/apt/unattended-upgrades` | useHostDetail |
| `installUU` | 14 | `POST /v1/hosts/${hostId}/apt/unattended-upgrades/install` | useHostDetail |
| `runUUNow` | 15 | `POST /v1/hosts/${hostId}/apt/unattended-upgrades/run-now` | useHostDetail |
| `getUURuns` | 16 | `GET /v1/hosts/${hostId}/apt/unattended-upgrades/runs` | useHostDetail |

### `api/audit.ts` (9)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getAuditLogs` | 11 | `GET /v1/audit/logs` | useAuditLogs |
| `exportAuditLogs` | 13 | `GET /v1/audit/logs/export` | useAuditLogs |
| `getMyAuditLogs` | 15 | `GET /v1/audit/logs/me` | **personne** |
| `getAuditLogsByHost` | 16 | `GET /v1/audit/logs/host/${hostId}` | **personne** |
| `getAuditLogsByUser` | 18 | `GET /v1/audit/logs/user/${username}` | **personne** |
| `getCommandsHistory` | 20 | `GET /v1/audit/commands` | useAccount, useAuditLogs |
| `getCommandStatus` | 22 | `GET /v1/commands/${id}` | useAuditLogs, useCommandLogViewer |
| `cancelCommand` | 23 | `POST /v1/commands/${id}/cancel` | useAuditLogs |
| `getHostTimeline` | 24 | `GET /v1/hosts/${hostId}/timeline` | HostTimelineTab |

### `api/auth.ts` (31)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getOIDCStatus` | 9 | `GET /auth/oidc/status` | useLogin |
| `login` | 10 | `POST /auth/login` | useLogin |
| `getProfile` | 12 | `GET /v1/auth/profile` | useAccount |
| `changePassword` | 13 | `POST /v1/auth/change-password` | useAccount |
| `getLoginEvents` | 15 | `GET /v1/auth/login-events` | useAccountSecurity |
| `getLoginEventsAdmin` | 16 | `GET /v1/auth/login-events/admin` | useAuditLogs |
| `revokeAllSessions` | 20 | `POST /v1/auth/revoke-all-sessions` | useAccountSecurity |
| `logout` | 21 | `POST /auth/logout` | App |
| `refreshSession` | 22 | `POST /auth/refresh` | **personne** |
| `getSecuritySummary` | 23 | `GET /v1/auth/security` | useAuditLogs |
| `getWebLogsSummary` | 24 | `GET /v1/security/web-logs` | useBot, useSecurityPosture, useTraffic |
| `getWebLogsTimeseries` | 26 | `GET /v1/security/web-logs/timeseries` | useTraffic |
| `getWebLogsLive` | 30 | `GET /v1/security/web-logs/live` | useTraffic |
| `getIPTimeline` | 34 | `GET /v1/security/web-logs/ip/${encodeURIComponent(ip)}` | useBot, useTraffic |
| `getDomainDetails` | 38 | `GET /v1/security/web-logs/domain/${encodeURIComponent(domain)}` | useDomainDetails |
| `getCommand` | 55 | `GET /v1/commands/${id}` | useBot |
| `blockCrowdSecIP` | 56 | `POST /v1/security/web-logs/ip/${encodeURIComponent(ip)}/decisions` | useBot, useDomainDetails |
| `unblockCrowdSecIP` | 60 | `DELETE /v1/security/web-logs/ip/${encodeURIComponent(ip)}/decisions` | useBot |
| `unblockIP` | 64 | `DELETE /v1/auth/blocked-ips/${ip}` | useAuditLogs |
| `getMFAStatus` | 65 | `GET /v1/auth/mfa/status` | useAccountSecurity |
| `setupMFA` | 66 | `POST /v1/auth/mfa/setup` | useAccountSecurity |
| `verifyMFA` | 67 | `POST /v1/auth/mfa/verify` | useAccountSecurity |
| `disableMFA` | 69 | `POST /v1/auth/mfa/disable` | useAccountSecurity |
| `listWebAuthnCredentials` | 72 | `GET /v1/auth/webauthn/credentials` | useAccountSecurity |
| `beginWebAuthnRegistration` | 74 | `POST /v1/auth/webauthn/register/begin` | useAccountSecurity |
| `finishWebAuthnRegistration` | 76 | `POST /v1/auth/webauthn/register/finish` | useAccountSecurity |
| `deleteWebAuthnCredential` | 78 | `DELETE /v1/auth/webauthn/credentials/${id}` | useAccountSecurity |
| `beginWebAuthnLogin` | 79 | `POST /auth/webauthn/login/begin` | useLogin |
| `finishWebAuthnLogin` | 81 | `POST /auth/webauthn/login/finish` | useLogin |
| `beginDiscoverableWebAuthnLogin` | 86 | `POST /auth/webauthn/login/discoverable/begin` | useLogin |
| `finishDiscoverableWebAuthnLogin` | 88 | `POST /auth/webauthn/login/discoverable/finish` | useLogin |

### `api/backup.ts` (5)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getBackupStatus` | 4 | `GET /v1/hosts/${hostId}/backup` | useBackup |
| `getBackupRuns` | 5 | `GET /v1/hosts/${hostId}/backup/runs` | useBackup |
| `runBackup` | 7 | `POST /v1/hosts/${hostId}/backup/run` | useBackup |
| `getBackupProfiles` | 9 | `GET /v1/hosts/${hostId}/backup/profiles` | DispatchStepEditor, useBackup |
| `getBackupGroups` | 11 | `GET /v1/hosts/${hostId}/backup/groups` | DispatchStepEditor, useBackup |

### `api/claudeAccess.ts` (7)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getClaudeAccess` | 13 | `GET /v1/oauth/grants` | useClaudeAccess |
| `revokeClaudeAccess` | 14 | `DELETE /v1/oauth/grants/${encodeURIComponent(id)}` | useClaudeAccess |
| `getConsentRequest` | 15 | `GET request(id)` | useConsent |
| `beginConsentWebAuthn` | 16 | `POST ${request(id)}/webauthn` | useConsent |
| `approveConsent` | 17 | `POST ${request(id)}/approve` | useConsent |
| `denyConsent` | 18 | `POST ${request(id)}/deny` | useConsent |
| `setUserClaudeAccess` | 19 | `PUT /v1/users/${id}/mcp-access` | useUsers |

### `api/config.ts` (4)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getConfig` | 9 | `GET /v1/config` | SettingsAdvancedConfigCard |
| `updateParam` | 15 | `PUT /v1/config/${encodeURIComponent(key)}` | SettingsAdvancedConfigCard |
| `resetParam` | 20 | `DELETE /v1/config/${encodeURIComponent(key)}` | SettingsAdvancedConfigCard |
| `updateBulk` | 23 | `PUT /v1/config` | SettingsAdvancedConfigCard |

### `api/dashboard.ts` (2)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getAttention` | 5 | `GET /v1/dashboard/attention` | useAttentionCenter |
| `getDashboardInit` | 8 | `GET /v1/dashboard/init` | useDashboard |

### `api/discovery.ts` (6)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getDiscoveryLimits` | 14 | `GET /v1/discovery/limits` | useAgentDiscovery |
| `startArpDiscovery` | 15 | `POST /v1/discovery/arp` | useAgentDiscovery |
| `startPortScan` | 17 | `POST /v1/discovery/port-scan` | useAgentDiscovery |
| `startSnmpProbe` | 19 | `POST /v1/discovery/snmp` | useAgentDiscovery |
| `getDiscoveryJob` | 21 | `GET /v1/discovery/jobs/${id}` | useAgentDiscovery |
| `cancelDiscoveryJob` | 22 | `POST /v1/discovery/jobs/${id}/cancel` | useAgentDiscovery |

### `api/docker.ts` (8)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getContainers` | 5 | `GET /v1/hosts/${hostId}/containers` | **personne** |
| `getAllContainers` | 6 | `GET /v1/docker/containers` | useCommandPalette |
| `getComposeProjects` | 7 | `GET /v1/docker/compose` | **personne** |
| `sendDockerCommand` | 8 | `POST /v1/docker/command` | HostDockerTab, useDocker |
| `sendJournalCommand` | 10 | `POST /v1/system/journalctl` | HostSystemTab |
| `sendSystemdCommand` | 12 | `POST /v1/system/service` | HostSystemdPanel |
| `sendProcessesCommand` | 14 | `POST /v1/system/processes` | useHostProcesses |
| `getHostCommandHistory` | 16 | `GET /v1/hosts/${hostId}/commands/history` | useHostDetail |

### `api/exposure.ts` (6)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getHostExposureSurface` | 11 | `GET /v1/hosts/${hostId}/exposure/surface` | useExposureSurface |
| `getHostExposureFindings` | 13 | `GET /v1/hosts/${hostId}/exposure/findings` | useExposureFindings |
| `getExposureFindings` | 15 | `GET /v1/exposure/findings` | useExposureFindings |
| `getExposureSummary` | 17 | `GET /v1/exposure/summary` | useExposureFindings, useExposureSummary, useSecurityPosture |
| `ackExposureFinding` | 18 | `POST /v1/exposure/findings/${id}/ack` | useExposureFindings |
| `unackExposureFinding` | 20 | `DELETE /v1/exposure/findings/${id}/ack` | useExposureFindings |

### `api/hostGroups.ts` (4)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getHostGroups` | 5 | `GET /v1/host-groups` | SettingsHostGroupsCard, useAlertsPage |
| `createHostGroup` | 6 | `POST /v1/host-groups` | SettingsHostGroupsCard |
| `updateHostGroup` | 7 | `PUT /v1/host-groups/${id}` | SettingsHostGroupsCard |
| `deleteHostGroup` | 8 | `DELETE /v1/host-groups/${id}` | SettingsHostGroupsCard |

### `api/hosts.ts` (22)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getHosts` | 17 | `GET /v1/hosts` | useAgentDiscovery, hosts |
| `getHost` | 18 | `GET /v1/hosts/${id}` | useAddHost |
| `getHostComplete` | 19 | `GET /v1/hosts/${id}/complete` | useHostDetail |
| `getHostDashboard` | 20 | `GET /v1/hosts/${id}/dashboard` | **personne** |
| `getHostExposure` | 21 | `GET /v1/hosts/${id}/exposure` | HostExposureTab |
| `registerHost` | 23 | `POST /v1/hosts` | useAddHost |
| `registerHostsBulk` | 24 | `POST /v1/hosts/bulk` | useNetworkDiscovery |
| `discoverHosts` | 26 | `POST /v1/hosts/discover` | useNetworkDiscovery |
| `updateHost` | 28 | `PATCH /v1/hosts/${id}` | HostEditForm |
| `deleteHost` | 29 | `DELETE /v1/hosts/${id}` | useHostDetail |
| `rotateHostKey` | 30 | `POST /v1/hosts/${id}/rotate-key` | HostEditForm |
| `updateHostAgent` | 31 | `POST /v1/hosts/${id}/agent/update` | useApt, useHostDetail |
| `getDiskMetrics` | 34 | `GET /v1/hosts/${hostId}/disk/metrics` | useDiskMetrics |
| `getDiskHealth` | 35 | `GET /v1/hosts/${hostId}/disk/health` | useDiskHealth |
| `getDiskMetricsAggregated` | 36 | `GET /v1/hosts/${hostId}/disk/metrics/aggregated` | useDiskMetricsHistory |
| `getHostProxmoxDisks` | 39 | `GET /v1/hosts/${hostId}/proxmox-disks` | useProxmoxHostDisks |
| `getNetworkFlows` | 45 | `GET /v1/hosts/${hostId}/network/flows` | useNetworkFlows |
| `getNetworkFlowsHistory` | 46 | `GET /v1/hosts/${hostId}/network/flows/history` | useNetworkFlowsHistory |
| `getNetworkFlowsSummary` | 51 | `GET /v1/hosts/${hostId}/network/flows/summary` | useNetworkFlowsHistory |
| `getMetricsHistory` | 55 | `GET /v1/hosts/${hostId}/metrics/history` | useHostMetricsHistory |
| `getMetricsAggregated` | 57 | `GET /v1/hosts/${hostId}/metrics/aggregated` | useHostMetricsHistory |
| `getMetricsSummary` | 59 | `GET /v1/metrics/summary` | useDashboard |

### `api/inventory.ts` (9)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getInventoryTargets` | 25 | `GET /v1/inventory/targets` | useInventory |
| `getInventoryTarget` | 26 | `GET target(id)` | useInventoryTarget |
| `getInventoryComponents` | 27 | `GET ${target(id)}/components` | useInventoryTarget |
| `getInventoryChanges` | 29 | `GET /v1/inventory/changes` | useInventoryChanges |
| `getInventoryAgents` | 31 | `GET /v1/inventory/agents` | useInventoryAgents |
| `createInventoryAgent` | 32 | `POST /v1/inventory/agents` | useInventoryAgents |
| `renewInventoryToken` | 33 | `POST ${agent(id)}/token` | useInventoryAgents |
| `revokeInventoryToken` | 34 | `DELETE ${agent(id)}/token` | useInventoryAgents |
| `deleteInventoryAgent` | 35 | `DELETE agent(id))` | useInventoryAgents |

### `api/logs.ts` (8)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getHostLogs` | 6 | `GET /v1/hosts/${hostId}/logs` | useLogs |
| `searchLogs` | 8 | `GET /v1/logs/search` | useLogs |
| `getLogHits` | 9 | `GET /v1/logs/hits` | useLogs |
| `getLogDetectionRules` | 10 | `GET /v1/log-detection-rules` | useLogDetection |
| `createLogDetectionRule` | 11 | `POST /v1/log-detection-rules` | useLogDetection |
| `updateLogDetectionRule` | 12 | `PUT /v1/log-detection-rules/${encodeURIComponent(key)}` | useLogDetection |
| `deleteLogDetectionRule` | 14 | `DELETE /v1/log-detection-rules/${encodeURIComponent(key)}` | useLogDetection |
| `getLogsStatus` | 15 | `GET /v1/logs/status` | useLogDetection |

### `api/maintenance.ts` (5)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getAllMaintenanceWindows` | 5 | `GET /v1/maintenance-windows` | useMaintenanceWindows |
| `getMaintenanceWindowsForHost` | 6 | `GET /v1/hosts/${hostId}/maintenance-windows` | useMaintenanceWindows |
| `createMaintenanceWindow` | 8 | `POST /v1/hosts/${hostId}/maintenance-windows` | useMaintenanceWindows |
| `createGlobalMaintenanceWindow` | 10 | `POST /v1/maintenance-windows/global` | useMaintenanceWindows |
| `deleteMaintenanceWindow` | 12 | `DELETE /v1/maintenance-windows/${id}` | useMaintenanceWindows |

### `api/netpolicy.ts` (12)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getNetworkPolicy` | 15 | `GET base)` | useNetworkPolicy, useSecurityPosture |
| `getNetworkPolicyCompliance` | 16 | `GET ${base}/compliance` | useNetworkPolicy, useSecurityPosture |
| `getNetworkPolicyNPM` | 17 | `GET ${base}/npm` | useNetworkPolicy |
| `syncNetworkPolicyNPM` | 18 | `POST ${base}/npm/sync` | useNetworkPolicy |
| `addNetworkZoneMember` | 19 | `POST ${base}/zones/${zoneKey}/members` | useNetworkPolicy |
| `removeNetworkZoneMember` | 21 | `DELETE ${base}/zones/${zoneKey}/members/${memberId}` | useNetworkPolicy |
| `updateNetworkZone` | 23 | `PUT ${base}/zones/${key}` | **personne** |
| `createNetworkFlow` | 25 | `POST ${base}/flows` | useNetworkPolicy |
| `approveNetworkFlow` | 26 | `POST ${base}/flows/${id}/approve` | useNetworkPolicy |
| `deleteNetworkFlow` | 27 | `DELETE ${base}/flows/${id}` | useNetworkPolicy |
| `ackNetworkPolicyFinding` | 28 | `POST ${base}/compliance/ack` | useNetworkPolicy |
| `unackNetworkPolicyFinding` | 30 | `DELETE ${base}/compliance/ack` | useNetworkPolicy |

### `api/network.ts` (5)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getNetworkSnapshot` | 5 | `GET /v1/network` | useNetwork |
| `getTopologySnapshot` | 6 | `GET /v1/network/topology` | **personne** |
| `getTopologyConfig` | 7 | `GET /v1/network/config` | useNetwork |
| `saveTopologyConfig` | 8 | `PUT /v1/network/config` | useNetwork |
| `getIPInventory` | 9 | `GET /v1/network/ip-inventory` | useAddHost, useCommandPalette, useNetwork, useNetworkPolicy |

### `api/notifications.ts` (5)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getNotifications` | 13 | `GET /v1/notifications` | useCommandPalette, useHostDetail, useNotificationHistory, useNotifications |
| `markNotificationsRead` | 18 | `POST /v1/notifications/mark-read` | useNotificationHistory, useNotifications |
| `getPushVapidPublicKey` | 21 | `GET /v1/push/vapid-public-key` | useNotifications |
| `subscribePush` | 22 | `POST /v1/push/subscribe` | useNotifications |
| `unsubscribePush` | 23 | `DELETE /v1/push/subscribe` | App, useNotifications |

### `api/npm.ts` (10)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `listConnections` | 5 | `GET /v1/npm/connections` | SettingsNPMCard |
| `createConnection` | 8 | `POST /v1/npm/connections` | SettingsNPMCard |
| `updateConnection` | 11 | `PUT /v1/npm/connections/${id}` | SettingsNPMCard |
| `deleteConnection` | 14 | `DELETE /v1/npm/connections/${id}` | SettingsNPMCard |
| `testConnection` | 17 | `POST /v1/npm/connections/test` | SettingsNPMCard |
| `listProxyHosts` | 20 | `GET /v1/npm/connections/${id}/proxy-hosts` | **personne** |
| `refreshNow` | 23 | `POST /v1/npm/connections/${id}/refresh-now` | SettingsNPMCard |
| `listAllProxyHosts` | 26 | `GET /v1/npm/proxy-hosts` | useMonitoringHostDetail, useNPM |
| `updateProxyHost` | 29 | `PATCH /v1/npm/proxy-hosts/${id}` | useNPM, useSslCertificates, useUptimeProbes |
| `setNPMEnabled` | 32 | `PATCH /v1/npm/proxy-hosts/${id}/npm-enabled` | useNPM |

### `api/proxmox.ts` (54)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getProxmoxSummary` | 38 | `GET /v1/proxmox/summary` | useDashboard, useProxmox |
| `getProxmoxInstances` | 39 | `GET /v1/proxmox/instances` | SettingsProxmoxCard, useProxmox |
| `getProxmoxInstance` | 40 | `GET /v1/proxmox/instances/${id}` | useProxmoxGuest |
| `createProxmoxInstance` | 41 | `POST /v1/proxmox/instances` | SettingsProxmoxCard |
| `updateProxmoxInstance` | 43 | `PUT /v1/proxmox/instances/${id}` | SettingsProxmoxCard |
| `deleteProxmoxInstance` | 45 | `DELETE /v1/proxmox/instances/${id}` | SettingsProxmoxCard |
| `testProxmoxConnection` | 46 | `POST /v1/proxmox/instances/test` | SettingsProxmoxCard |
| `testProxmoxInstanceById` | 48 | `POST /v1/proxmox/instances/${id}/test` | SettingsProxmoxCard |
| `pollProxmoxNow` | 49 | `POST /v1/proxmox/instances/${id}/poll-now` | SettingsProxmoxCard |
| `getProxmoxNodes` | 50 | `GET /v1/proxmox/nodes` | useCommandPalette, useProxmox, useProxmoxGuest, useProxmoxNode |
| `getProxmoxNode` | 52 | `GET /v1/proxmox/nodes/${id}` | useProxmoxNode |
| `getProxmoxNodeCpuTempHistory` | 53 | `GET /v1/proxmox/nodes/${id}/cpu-temp/history` | useProxmoxNode |
| `getProxmoxNodeFanRPMHistory` | 55 | `GET /v1/proxmox/nodes/${id}/fan-rpm/history` | useProxmoxNode |
| `getProxmoxNodeSensorSourceCandidates` | 57 | `GET /v1/proxmox/nodes/${id}/sensor-source/candidates` | useProxmoxNode |
| `setProxmoxNodeSensorSource` | 58 | `PUT /v1/proxmox/nodes/${id}/sensor-source` | useProxmoxNode |
| `getProxmoxNodeMetrics` | 60 | `GET /v1/proxmox/nodes/metrics` | useDashboard |
| `getPveFirewallOverview` | 62 | `GET /v1/proxmox/firewall` | usePveFirewall, usePveFirewallForScope, useSecurityPosture |
| `getPveFirewallScope` | 64 | `GET /v1/proxmox/firewall/scope` | usePveFirewallForScope, usePveFirewallScope, usePveFirewallSuggestions |
| `getPveFirewallChanges` | 66 | `GET /v1/proxmox/firewall/changes` | usePveFirewallChanges |
| `createPveFirewallRule` | 68 | `POST /v1/proxmox/firewall/rules` | usePveFirewallRuleEdit |
| `updatePveFirewallRule` | 70 | `PUT /v1/proxmox/firewall/rules/${pos}` | usePveFirewallRuleEdit |
| `deletePveFirewallRule` | 72 | `DELETE /v1/proxmox/firewall/rules/${pos}` | usePveFirewallRuleEdit |
| `setPveFirewallOptions` | 74 | `PUT /v1/proxmox/firewall/options` | PveFirewallOptions |
| `writePveFirewallObject` | 77 | ? | PveFirewallObjects |
| `getPveFirewallMacros` | 79 | `GET /v1/proxmox/firewall/macros` | usePveFirewallSuggestions |
| `previewPveFirewallRule` | 81 | `POST /v1/proxmox/firewall/preview` | PveFirewallRulePreview |
| `evaluatePveFirewall` | 83 | `GET /v1/proxmox/firewall/evaluate` | usePveFirewallEvaluate |
| `getProxmoxGuests` | 85 | `GET /v1/proxmox/guests` | useProxmoxGuest, usePveFirewall |
| `getProxmoxGuestMetrics` | 86 | `GET /v1/proxmox/guests/${guestId}/metrics` | useHostMetricsHistory, useProxmoxGuest |
| `getProxmoxGuestLink` | 88 | `GET /v1/proxmox/guests/${guestId}/link` | useProxmoxGuest |
| `getProxmoxGuestExposure` | 89 | `GET /v1/proxmox/guests/${guestId}/exposure` | GuestExposureCard |
| `proxmoxGuestAction` | 91 | `POST /v1/proxmox/guests/${guestId}/action` | useProxmoxGuestActions |
| `getProxmoxLinks` | 95 | `GET /v1/proxmox/links` | **personne** |
| `getProxmoxLink` | 97 | `GET /v1/proxmox/links/${id}` | **personne** |
| `createProxmoxLink` | 98 | `POST /v1/proxmox/links` | useHostDetail |
| `updateProxmoxLink` | 99 | `PUT /v1/proxmox/links/${id}` | useHostDetail, useProxmoxGuest |
| `deleteProxmoxLink` | 101 | `DELETE /v1/proxmox/links/${id}` | useHostDetail, useProxmoxGuest |
| `getHostProxmoxLink` | 104 | `GET /v1/hosts/${hostId}/proxmox-link` | useHostDetail |
| `getHostProxmoxCandidates` | 105 | `GET /v1/hosts/${hostId}/proxmox-candidates` | useHostDetail |
| `getProxmoxTasks` | 108 | `GET /v1/proxmox/tasks` | **personne** |
| `getProxmoxNodeTasks` | 110 | `GET /v1/proxmox/nodes/${nodeId}/tasks` | **personne** |
| `getProxmoxNodeDisks` | 114 | `GET /v1/proxmox/nodes/${nodeId}/disks` | **personne** |
| `getProxmoxBackupJobs` | 117 | `GET /v1/proxmox/backup-jobs` | useProxmoxNode |
| `getProxmoxBackupRuns` | 119 | `GET /v1/proxmox/backup-runs` | useProxmoxNode |
| `getProxmoxNodeStatus` | 123 | `GET /v1/proxmox/nodes/${nodeId}/status` | useProxmoxNode |
| `getProxmoxTaskLog` | 124 | `GET /v1/proxmox/nodes/${nodeId}/tasks/${encodeURIComponent(upid)}/log` | useProxmoxNode |
| `getProxmoxNodeRRD` | 126 | `GET /v1/proxmox/nodes/${nodeId}/rrd` | useProxmoxNode |
| `getProxmoxNodeSyslog` | 128 | `GET /v1/proxmox/nodes/${nodeId}/syslog` | ProxmoxNodeSecurityTab |
| `getProxmoxNodeServices` | 132 | `GET /v1/proxmox/nodes/${nodeId}/services` | useProxmoxNode |
| `proxmoxNodeServiceAction` | 133 | `POST /v1/proxmox/nodes/${nodeId}/services/${encodeURIComponent(service)}/${action}` | useProxmoxNode |
| `getProxmoxNodeGuestNetworks` | 137 | `GET /v1/proxmox/nodes/${nodeId}/guest-networks` | useProxmoxGuest, useProxmoxNode |
| `getProxmoxNodeGuestExposure` | 141 | `GET /v1/proxmox/nodes/${nodeId}/guest-exposure` | useProxmoxNode |
| `refreshProxmoxNodeApt` | 145 | `POST /v1/proxmox/nodes/${nodeId}/apt-refresh` | useProxmoxNode |
| `migrateProxmoxGuest` | 146 | `POST /v1/proxmox/nodes/${nodeId}/guests/${vmid}/migrate` | useProxmoxNode |

### `api/runbooks.ts` (8)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getRunbooks` | 5 | `GET /v1/runbooks` | useCommandPalette, useRunbooks |
| `getRunbook` | 6 | `GET /v1/runbooks/${id}` | **personne** |
| `createRunbook` | 7 | `POST /v1/runbooks` | useRunbooks |
| `updateRunbook` | 8 | `PATCH /v1/runbooks/${id}` | useRunbooks |
| `deleteRunbook` | 9 | `DELETE /v1/runbooks/${id}` | useRunbooks |
| `runRunbook` | 10 | `POST /v1/runbooks/${id}/run` | useRunbooks |
| `getRunbookExecutions` | 11 | `GET /v1/runbooks/${id}/executions` | useRunbooks |
| `getRunbookExecution` | 13 | `GET /v1/runbooks/${id}/executions/${executionId}` | useRunbooks |

### `api/settings.ts` (7)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getSettings` | 5 | `GET /v1/settings` | useDashboard, useSettings |
| `updateSettings` | 6 | `PUT /v1/settings` | useChatWebhooks, useSettings |
| `testSmtp` | 7 | `POST /v1/settings/test-smtp` | useSettings |
| `testNtfy` | 8 | `POST /v1/settings/test-ntfy` | useSettings |
| `testWebhook` | 9 | `POST /v1/settings/test-webhook/${provider}` | useChatWebhooks |
| `cleanupMetrics` | 10 | `POST /v1/settings/cleanup-metrics` | useSettings |
| `cleanupAudit` | 11 | `POST /v1/settings/cleanup-audit` | useSettings |

### `api/ssl.ts` (7)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getSSLCertificates` | 5 | `GET /v1/ssl/certificates` | useCommandPalette, useSslCertificates |
| `getSSLCertificate` | 6 | `GET /v1/ssl/certificates/${id}` | useSSLCertificateDetail |
| `createSSLCertificate` | 7 | `POST /v1/ssl/certificates` | useSslCertificates |
| `updateSSLCertificate` | 8 | `PUT /v1/ssl/certificates/${id}` | useSslCertificates |
| `deleteSSLCertificate` | 9 | `DELETE /v1/ssl/certificates/${id}` | useSslCertificates |
| `checkSSLCertificateNow` | 10 | `POST /v1/ssl/certificates/${id}/check-now` | useSslCertificates |
| `getSSLCertificateHistory` | 11 | `GET /v1/ssl/certificates/${id}/history` | useSSLCertificateDetail |

### `api/statusPage.ts` (3)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getStatusPageConfig` | 5 | `GET /v1/status-page` | StatusPageSettingsModal |
| `updateStatusPageConfig` | 6 | `PUT /v1/status-page` | StatusPageSettingsModal |
| `getPublicStatus` | 8 | `GET /public/status` | StatusPageView |

### `api/tasks.ts` (11)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getAllScheduledTasks` | 6 | `GET /v1/scheduled-tasks` | useCommandPalette, useGlobalScheduledTasks |
| `getScheduledTasks` | 7 | `GET /v1/hosts/${hostId}/scheduled-tasks` | HostTasksTab |
| `createScheduledTask` | 8 | `POST /v1/hosts/${hostId}/scheduled-tasks` | AptScheduleModal, HostTasksTab, useGlobalScheduledTasks |
| `updateScheduledTask` | 10 | `PUT /v1/scheduled-tasks/${id}` | HostTasksTab, useGlobalScheduledTasks |
| `deleteScheduledTask` | 12 | `DELETE /v1/scheduled-tasks/${id}` | HostTasksTab, useGlobalScheduledTasks |
| `runScheduledTask` | 13 | `POST /v1/scheduled-tasks/${id}/run` | HostTasksTab, useGlobalScheduledTasks |
| `getScheduledTaskExecutions` | 14 | `GET /v1/scheduled-tasks/${id}/executions` | useGlobalScheduledTasks |
| `getHostCustomTasks` | 16 | `GET /v1/hosts/${hostId}/custom-tasks` | DispatchStepEditor, HostCustomTasksTab, useWebhookForm |
| `runCustomTask` | 17 | `POST /v1/hosts/${hostId}/custom-tasks/${taskId}/run` | HostCustomTasksTab |
| `getHostTasksYaml` | 19 | `GET /v1/hosts/${hostId}/tasks-yaml` | useReleaseTrackerDetail |
| `getHostComposeProjects` | 20 | `GET /v1/hosts/${hostId}/compose-projects` | useReleaseTrackerDetail |

### `api/trackers.ts` (16)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getReleaseTrackers` | 13 | `GET /v1/release-trackers` | useAlertsPage, useCommandPalette, useGitWebhooksPage |
| `getReleaseTracker` | 14 | `GET /v1/release-trackers/${id}` | useReleaseTrackerDetail |
| `createReleaseTracker` | 16 | `POST /v1/release-trackers` | useGitWebhooksPage |
| `createReleaseTrackersBulk` | 17 | `POST /v1/release-trackers/bulk` | TrackableContainersModal |
| `getTrackableContainers` | 20 | `GET /v1/release-trackers/trackable-containers` | TrackableContainersModal |
| `getPickableContainers` | 22 | `GET /v1/release-trackers/pickable-containers` | useWebhookForm |
| `updateReleaseTracker` | 23 | `PUT /v1/release-trackers/${id}` | useGitWebhooksPage, useReleaseTrackerDetail |
| `deleteReleaseTracker` | 25 | `DELETE /v1/release-trackers/${id}` | useGitWebhooksPage |
| `checkReleaseTrackerNow` | 26 | `POST /v1/release-trackers/${id}/check-now` | useGitWebhooksPage, useReleaseTrackerDetail |
| `runReleaseTracker` | 27 | `POST /v1/release-trackers/${id}/run` | DashboardDockerVersions, ComposeProjectsTab, useDockerContainerVersions, useReleaseTrackerDetail |
| `getReleaseTrackerExecutions` | 28 | `GET /v1/release-trackers/${id}/executions` | useReleaseTrackerDetail |
| `getReleaseTrackerVersionHistory` | 30 | `GET /v1/release-trackers/${id}/version-history` | useReleaseTrackerDetail |
| `getRegistryCredentials` | 32 | `GET /v1/registry-credentials` | SettingsRegistryCredentialsCard, useWebhookForm |
| `createRegistryCredential` | 33 | `POST /v1/registry-credentials` | SettingsRegistryCredentialsCard |
| `updateRegistryCredential` | 34 | `PUT /v1/registry-credentials/${id}` | SettingsRegistryCredentialsCard |
| `deleteRegistryCredential` | 36 | `DELETE /v1/registry-credentials/${id}` | SettingsRegistryCredentialsCard |

### `api/uptime.ts` (10)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getUptimeProbes` | 7 | `GET /v1/uptime/probes` | StatusPageSettingsModal, useCommandPalette, useUptimeProbes |
| `getUptimeProbe` | 8 | `GET /v1/uptime/probes/${id}` | useUptimeProbeDetail |
| `createUptimeProbe` | 9 | `POST /v1/uptime/probes` | useUptimeProbes |
| `updateUptimeProbe` | 10 | `PUT /v1/uptime/probes/${id}` | useUptimeProbes |
| `deleteUptimeProbe` | 11 | `DELETE /v1/uptime/probes/${id}` | useUptimeProbes |
| `checkUptimeProbeNow` | 12 | `POST /v1/uptime/probes/${id}/check-now` | useUptimeProbes |
| `getUptimeHistory` | 13 | `GET /v1/uptime/probes/${id}/history` | useUptimeProbeDetail, useUptimeProbes |
| `getUptimeHistoryBuckets` | 15 | `GET /v1/uptime/probes/${id}/history/buckets` | useUptimeProbeDetail |
| `getUptimeStats` | 17 | `GET /v1/uptime/probes/${id}/stats` | useUptimeProbeDetail, useUptimeProbes |
| `getUptimeSLA` | 19 | `GET /v1/uptime/sla` | MonitoringSlaPanel |

### `api/users.ts` (8)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getUsers` | 5 | `GET /v1/users` | useHostDetail, useUsers |
| `createUser` | 6 | `POST /v1/users` | useUsers |
| `updateUserRole` | 8 | `PATCH /v1/users/${id}/role` | useUsers |
| `deleteUser` | 9 | `DELETE /v1/users/${id}` | useUsers |
| `getHostPermissions` | 12 | `GET /v1/hosts/${hostId}/permissions` | useHostDetail |
| `setHostPermission` | 13 | `PUT /v1/hosts/${hostId}/permissions/${username}` | useHostDetail |
| `deleteHostPermission` | 15 | `DELETE /v1/hosts/${hostId}/permissions/${username}` | useHostDetail |
| `getMyHostPermissions` | 17 | `GET /v1/auth/host-permissions` | **personne** |

### `api/webhooks.ts` (7)

| Méthode | Ligne | HTTP | Appelée par |
|---|---|---|---|
| `getGitWebhooks` | 5 | `GET /v1/webhooks/git` | useCommandPalette, useGitWebhooksPage |
| `getGitWebhook` | 6 | `GET /v1/webhooks/git/${id}` | useGitWebhookDetail |
| `createGitWebhook` | 8 | `POST /v1/webhooks/git` | useGitWebhooksPage |
| `updateGitWebhook` | 9 | `PUT /v1/webhooks/git/${id}` | useGitWebhookDetail, useGitWebhooksPage |
| `deleteGitWebhook` | 11 | `DELETE /v1/webhooks/git/${id}` | useGitWebhooksPage |
| `regenerateWebhookSecret` | 12 | `POST /v1/webhooks/git/${id}/regenerate-secret` | WebhookUrlCard |
| `getWebhookExecutions` | 13 | `GET /v1/webhooks/git/${id}/executions` | useGitWebhookDetail |

