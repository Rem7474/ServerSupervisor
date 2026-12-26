# Audit frontend, étape 2 : architecture cible

Statut : **validée**. Base : `dev` au commit `0bd304d7`. Les numéros P1 à P23 renvoient à [l'état des lieux](01-etat-des-lieux.md), les lots à la [feuille de route](03-feuille-de-route.md).

## Synthèse

**On garde l'application, ses adresses et ses briques. On ajoute la structure qui manque, un module à la fois.**

| Sujet | Aujourd'hui | Cible |
|---|---|---|
| Menu | 24 entrées, 6 groupes | 11 entrées, 4 groupes ; les pages proches deviennent des onglets d'une même section |
| Hôtes | Cachés dans le Dashboard | Une page `/hosts`. L'accueil dit seulement ce qui demande attention |
| Adresses | 37 routes | Toutes conservées. 3 pages ajoutées, 2 vues déplacées avec redirection |
| Code | Rangé par type de fichier | Un dossier par module, avec un manifeste qui déclare tout |
| Ajouter un module | 20 fichiers existants modifiés pour Inventaire | 0 fichier d'un autre module |
| Données | Chaque écran fait à sa façon | Un cache commun ; le temps réel l'alimente |
| Droits | Décrits à quatre endroits | Une seule fonction `can()`, fondée sur ce que dit le serveur |
| Mobile | Bureau réduit | Barre du bas, listes en cartes, formulaires plein écran |

**Hypothèses retenues, faute de réponse.** Ce sont les réponses par défaut de l'étape 1 :

1. Plusieurs rôles existent, y compris des comptes limités à certains hôtes.
2. Sur mobile, on consulte et on agit partout. La configuration avancée reste utilisable, mais pensée pour le bureau.
3. Hôtes et accueil sont séparés.
4. Le menu est regroupé.
5. Les anciennes adresses marchent toujours.
6. Les prochains modules sont inconnus. Les points d'extension couvrent donc les besoins vus dans les modules actuels.
7. Les correctifs urgents passent en premier.

Une réponse différente à 1 réduit le lot 1B. À 4, elle ne change que la section 1.

## 1. Navigation

### 1.1 Menu

```mermaid
flowchart LR
  subgraph G1[Vue d'ensemble]
    A[Accueil] ~~~ B[Alertes]
  end
  subgraph G2[Parc]
    C[Hôtes] ~~~ D[Proxmox] ~~~ E[Conteneurs] ~~~ F[Mises à jour]
  end
  subgraph G3[Exploitation]
    G[Services] ~~~ H[Logs] ~~~ I[Sécurité] ~~~ J[Automatisation]
  end
  subgraph G4[Système]
    K[Administration]
  end
```

| Entrée | Onglets de section (adresse) |
|---|---|
| **Accueil** | `/` |
| **Alertes** | `/alerts` : Vue active, Règles, Historique, Silences, Modèles |
| **Hôtes** | Liste `/hosts` (nouvelle), Topologie `/network` |
| **Proxmox** | `/proxmox` |
| **Conteneurs** | `/docker` : Conteneurs, Projets Compose |
| **Mises à jour** | Système `/apt`, Applications `/release-trackers` (nouvelle liste), Versions installées `/inventory` |
| **Services** | Disponibilité `/monitoring`, Proxy NPM `/npm`, Trafic web `/traffic` |
| **Logs** | `/logs` |
| **Sécurité** | Posture `/security`, Exposition `/security/exposure`, Pare-feu Proxmox `/security/firewall`, Politique réseau `/security/policy`, Menaces web `/security/threats` |
| **Automatisation** | Tâches `/scheduled-tasks`, Runbooks `/runbooks`, Webhooks Git `/git-webhooks`, Commandes exécutées `/commands` (nouvelle) |
| **Administration** | Paramètres `/settings`, Utilisateurs `/users`, Journal `/audit?tab=…` |

Le menu du compte contient Mon compte (`/account`) et Accès de Claude (`/claude-access`), qui est un réglage personnel.

Un lecteur voit 10 entrées, sans Administration. Une section dont tous les onglets sont interdits disparaît.

**Règles**

- **Une section est une notion de menu, pas d'adresse.** Les onglets de section sont des liens entre pages existantes.
- **Un nom unique** par page sert à son onglet de section, au titre, à la recherche, au fil d'Ariane et à l'onglet du navigateur. L'entrée de menu porte le nom de la section : « Mises à jour » mène à la page « Système ».
- **Une fiche allume toujours son entrée** : `/hosts/:id` allume Hôtes, `/release-trackers/:id` allume Mises à jour.
- **« Maintenance » est réservé à la zone sensible des Paramètres.** Les fenêtres d'alerte s'appellent « Silences ». L'onglet APT d'un hôte s'appelle « Mises à jour ».

**Pourquoi garder les adresses ?** Des liens existent hors du frontend, dans des messages déjà envoyés et des raccourcis installés :

| Origine | Adresses |
|---|---|
| Notifications et courriels | `/alerts?tab=incidents` (`alerts/notify.go:138`, `:173`, `:245`), `/release-trackers/:id` (`releasetracker/service.go:462`, `poller.go:411`), `/git-webhooks/:id` (`gitwebhook/service.go:368`), `/hosts/:id?tab=backup` (`backup/service.go:432`), `/claude-access` (`oauth/notify.go:52`) |
| Points d'attention (`dashboard/service.go`) | `/monitoring?tab=ssl` (`:102`), `/` (`:121`), `/proxmox` (`:134`), `/npm` (`:152`), `/git-webhooks?tab=trackers` (`:177`, `:186`) |
| Application installée | `/alerts?tab=incidents`, `/`, `/hosts/new` (`public/manifest.json`), `/alerts?tab=incidents` par défaut (`public/service-worker.js:211`, `:227`) |

**Une adresse change de sens : `/`**, qui n'affiche plus la liste des hôtes. Le lot 3 corrige donc tous les liens qui la visaient :

- le point d'attention « jamais connecté » du serveur (`service.go:121`) mène à `/hosts` ;
- `/?status=…` (pastille « hors ligne », `App.vue:144`) redirige vers `/hosts?status=…` ;
- la suppression d'un hôte (`useHostDetail.ts:443`) et la fin d'un ajout (`useAddHost.ts:187`) mènent à `/hosts`.

**Écarté** : des adresses calquées sur le menu, comme `/security/…` partout. Elles casseraient les liens déjà envoyés pour un gain surtout esthétique.

### 1.2 Place de chaque route et de chaque écran

| Route actuelle | Module | Section | Accès cible | Devenir |
|---|---|---|---|---|
| `/login` | `auth` | hors menu | Public | Inchangée |
| `/status` | `status-page` | hors menu | Public | Inchangée, sans appel privé (P17) |
| `/` | `home` | Accueil | Tous | Attention, indicateurs, résumés fournis par les modules. La liste des hôtes part vers `/hosts` |
| `/hosts/:id` | `hosts` | Hôtes | Tous | Fiche assemblée à partir des modules (1.3) |
| `/hosts/new` | `hosts` | Hôtes | Admin | Manuel et Scan (ping, ARP, ports, SNMP). Administrateur seul, comme le serveur |
| `/docker` | `docker` | Conteneurs | Tous | 2 onglets conservés |
| `/network` | `topology` | Hôtes | Tous | Topologie et Configuration, avec un bouton Enregistrer |
| `/apt` | `apt` | Mises à jour | Tous | Conservée |
| `/inventory` | `inventory` | Mises à jour | Tous, onglet Agents admin | Machines, Changements, Agents |
| `/inventory/:id` | `inventory` | Mises à jour | Tous | Conservée |
| `/release-trackers/:id` | `releases` | Mises à jour | Tous en lecture, lancement dès opérateur, gestion admin | Conservée |
| `/proxmox` | `proxmox` | Proxmox | Tous | Conservée |
| `/proxmox/nodes/:id` | `proxmox` | Proxmox | Tous | 10 onglets regroupés en 5 : Machines (VM, LXC), Stockage (stockage, disques, sauvegardes), Activité (tâches, journaux), Système (mises à jour, services), Pare-feu |
| `/proxmox/guests/:id` | `proxmox` | Proxmox | Tous | Conservée |
| `/monitoring` | `monitoring` | Services | Tous | Conservée |
| `/monitoring/probes/:id` | `monitoring` | Services | Tous | Conservée |
| `/monitoring/ssl/:id` | `monitoring` | Services | Tous | Conservée |
| `/monitoring/host/:id` | `monitoring` | Services | Tous | Conservée. Le titre dit « Service publié » pour lever l'ambiguïté avec un hôte |
| `/npm` | `npm` | Services | Tous | Conservée |
| `/traffic` | `web-traffic` | Services | Admin | Titre « Trafic web » |
| `/security/threats` | `web-traffic` | Sécurité | Admin | Même module, autre section |
| `/logs` | `logs` | Logs | Tous | Avec pagination |
| `/security` | `security` | Sécurité | Tous | Résumés fournis par les modules |
| `/security/exposure` | `exposure` | Sécurité | Tous | Conservée |
| `/security/firewall` | `pve-firewall` | Sécurité | Tous | Constats, Règles, Historique, Évaluer |
| `/security/policy` | `network-policy` | Sécurité | Tous | Zones, Flux, Conformité |
| `/alerts` | `alerts` | Alertes | Tous | 5 onglets. L'onglet `releases` redirige vers `/release-trackers` |
| `/scheduled-tasks` | `tasks` | Automatisation | Tous | Conservée |
| `/runbooks` | `runbooks` | Automatisation | Admin | Conservée |
| `/git-webhooks` | `git-webhooks` | Automatisation | Admin | L'onglet `trackers` redirige vers `/release-trackers` |
| `/git-webhooks/:id` | `git-webhooks` | Automatisation | Admin | Conservée |
| `/audit` | `activity` | Administration | Admin | Journal et Connexions, chacun avec sa clé. Sans clé : `/commands` |
| `/users` | `users` | Administration | Admin | Conservée |
| `/settings` | `settings` | Administration | Admin | Général, Notifications, Rétention, Avancé, Maintenance. Les modules fournissent Intégrations (Proxmox, NPM, registres), Groupes d'hôtes, Logs et Menaces |
| `/account` | `account` | menu du compte | Tous | Profil, Commandes, Connexions, Clés API. Commandes est masqué pour un lecteur : le serveur le refuse (`handlers/audit.go:147`) |
| `/claude-access` | `claude-access` | menu du compte | Tous | Conservée |
| `/oauth/consent` | `claude-access` | hors menu | Tous | Conservée |
| autre adresse | coquille | | — | Page « introuvable » avec un lien de retour (P23) |

« Tous » : tout compte connecté, dans la limite de ses hôtes. Les actions suivent `can()` (3.3).

| Page ajoutée | Accès | Raison |
|---|---|---|
| `/hosts` | Tous | La liste vit aujourd'hui dans le Dashboard |
| `/release-trackers` | Comme sa fiche | La liste existe à 3 endroits. Aujourd'hui l'onglet des alertes est ouvert à tous et la fiche à l'administrateur seul |
| `/commands` | Dès opérateur | Une page de ce nom a déjà existé, puis a rejoint `/audit`. Elle revient parce que ses lecteurs diffèrent : le journal est réservé à l'administrateur, les commandes servent à l'opérateur |

Les modales suivent le module qui les ouvre. Les fiches IP et domaine, ouvertes depuis plusieurs modules, s'ouvrent par un paramètre d'adresse (`?ip=`, `?domain=`), donc un lien peut y mener.

**Anciens `?tab=`** : tous restent acceptés.

| Page | Clés actuelles | Destination |
|---|---|---|
| Nœud Proxmox | `vms`, `lxc` ; `storage`, `disks`, `backups` ; `tasks`, `security` ; `updates`, `services` ; `firewall` | Machines ; Stockage ; Activité ; Système ; Pare-feu |
| `/alerts` | `maintenance` ; `releases` | Silences ; `/release-trackers` |
| `/git-webhooks` | `trackers` | `/release-trackers` |
| `/audit` | `commands`, ou aucune clé | `/commands`, pour l'opérateur comme pour l'administrateur. Le menu ouvre le journal par sa propre clé |

### 1.3 Fiche hôte

La fiche garde l'en-tête et les onglets. Chaque module fournit le sien.

| Onglet cible | Fourni par | Remplace |
|---|---|---|
| Vue d'ensemble | `hosts`, avec des résumés des modules | Vue d'ensemble |
| Métriques | `hosts` | Métriques et disques |
| Conteneurs | `docker` | Services > Docker |
| Système | `hosts` | Services > Système, Processus |
| Mises à jour | `apt`, `inventory` | Maintenance > APT, Inventaire |
| Sauvegardes | `backups` | Maintenance > Sauvegardes |
| Réseau | `topology` (flux), `exposure` (constats, surface, domaines) | Réseau et exposition |
| Logs | `logs` | Logs |
| Activité | `tasks` (planifiées, personnalisées), `activity` (chronologie, commandes) | Automatisation et activité |
| Réglages | `hosts` | Permissions, Capacités |

**Proxmox** n'a pas d'onglet : il fournit le lien vers la machine virtuelle et la carte de santé des disques (`ProxmoxHostDiskHealthCard`), placée dans Métriques, par le point d'extension `hostPanels`.

**Anciennes clés**, toutes acceptées (liste dans `HostDetailView.vue:664`) :

| Clé actuelle | Onglet cible |
|---|---|
| `overview`, `metrics`, `logs` | Même nom |
| `services`, `docker` | Conteneurs |
| `systeme`, `processus` | Système |
| `maintenance`, `apt`, `inventory` | Mises à jour |
| `backup` | Sauvegardes |
| `network`, `reseau-flux`, `exposition` | Réseau |
| `automation`, `planifiees`, `taches-personnalisees`, `timeline` | Activité |
| `securite`, `capabilities` | Réglages |

## 2. Organisation du code

### 2.1 Arborescence

```text
frontend/src/
  app/                    coquille : démarrage, routeur, menu, recherche, session, erreurs
    registry.ts           lit les manifestes, aucune connaissance d'un module
  modules/
    docker/
      manifest.ts         routes, menu, droits, contributions
      api.ts              appels HTTP du module
      queries.ts          lectures et écritures, avec leurs clés de cache
      views/  components/  lib/
      locales/fr/*.json  locales/en/*.json
      public.ts           facultatif : ce que d'autres modules peuvent utiliser
  shared/
    ui/                   gabarits et composants sans métier
    data/                 cache, temps réel, client HTTP
    auth/                 can(), rôles, droits par hôte
    lib/                  formats, dates, tri
  types/generated.ts      inchangé, généré depuis Go
```

Les tests restent à côté du code.

**Traductions.** Les fichiers vivent dans leur module. Les deux points d'entrée `fr` et `en` les assemblent avec `import.meta.glob`, et il reste **un seul fichier chargé par langue** : le menu et la recherche ont besoin des noms de tous les modules dès le démarrage. **Écarté** : un chargement par module, car `ensureLocaleMessages` considère une langue chargée dès qu'elle contient une clé.

**Exception** : `errors.json` et `config.json` restent dans `src/locales/`. Deux tests Go les lisent à cet endroit (`config/registry_test.go:48`, `apperr/catalog_test.go:173`) et **se sautent sans échouer** si le fichier manque.

### 2.2 Le manifeste

```ts
// modules/docker/manifest.ts : exemple simplifié, noms indicatifs
export default defineModule({
  id: 'docker',
  routes: [{ path: '/docker', name: 'Docker', component: () => import('./views/DockerView.vue') }],
  nav: [{ section: 'containers', route: 'Docker', label: 'docker.title', order: 10 }],
  hostTabs: [{ key: 'docker', label: 'docker.title', order: 30,
    visible: (host) => host.collectors?.docker !== false,
    badges: () => import('./hostBadges'), lazy: true,
    component: () => import('./components/HostDockerTab.vue') }],
  homeCards: [{ order: 40, component: () => import('./components/DockerSummary.vue') }],
  search: () => import('./search'),
})
```

| Point d'extension | Utilisé aujourd'hui par |
|---|---|
| `routes`, `nav` (avec `badge` facultatif) | tous ; pastille : alertes |
| `hostTabs`, `nodeTabs` (avec `badges` et `lazy`), `hostPanels`, `guestPanels` | Docker, APT, inventaire, logs, exposition, tâches, pare-feu, Proxmox |
| `homeCards`, `securityCards` | hôtes, Proxmox, Docker, exposition, pare-feu, politique, menaces |
| `settingsSections` | Proxmox, NPM, registres, logs, groupes d'hôtes, menaces |
| `search` | 13 types d'objets, réunis dans un fichier de 746 lignes |
| `permissions` | tous |

Le registre trouve les manifestes avec `import.meta.glob('../modules/*/manifest.ts')`. Les pages restent chargées à la demande. **Ajouter un module revient à ajouter un dossier.**

Trois ajouts restent hors du dossier : le modèle Go et son type généré, la route du serveur, et une section de menu entièrement nouvelle. Les 11 sections sont définies dans `app/`.

### 2.3 Dépendances autorisées

```mermaid
flowchart TB
  app[app : coquille et registre] -->|manifestes| mod
  subgraph mod[modules]
    hosts[hosts]
    docker[docker]
    apt[apt]
    other[...]
  end
  mod --> shared[shared : ui, data, auth, lib]
  app --> shared
  docker -.->|"public.ts seulement"| hosts
```

- Un module importe `shared/` et lui-même.
- Il n'utilise un autre module que par son `public.ts`, sans cycle.
- `shared/` n'importe ni `app/` ni un module.
- Une règle ESLint locale le vérifie. Le dépôt en a déjà un greffon (`eslint-rules/design-system.js`).

**Liens à défaire.** Les imports de composants relient 7 paires de dossiers, dont 5 partent de la fiche hôte. Les composables (`useUptimeProbes`, `useSslCertificates`, `useDockerContainerPorts`) et l'API unique en ajoutent d'autres, non comptés. Les onglets fournis par les modules suppriment une partie des 5, pas toutes : les disques restent dans `hosts`, et Proxmox passe par `hostPanels`. Les liens qui demandent un choix :

| Lien | Solution |
|---|---|
| `CommandLogPanel` affiche des processus, services et sauvegardes | La console va dans `shared/` ; chaque module lui fournit son affichage (`ProcessesTable`, `SystemdTable`, `ResticBackupSummaryCard`) |
| `DispatchStepEditor`, utilisé par tâches, runbooks et alertes | `tasks/public.ts` |
| Domaines exposés vers `DomainDetailsModal` | `web-traffic/public.ts` |
| Disponibilité et certificats | Même module `monitoring` |
| Notifications et points d'attention, lus par la coquille et l'accueil | `shared/data` |

**Écarté** :

| Option | Raison |
|---|---|
| Réécriture ou nouveau dépôt | Jette 2 284 tests et des briques saines |
| Micro-frontends | Un seul mainteneur et un seul déploiement : du coût sans bénéfice |
| Ranger par type et découper seulement les gros fichiers | Ne supprime pas la cause C1 : chaque module toucherait encore les autres |

### 2.4 Où va le code actuel

| Module | Reprend |
|---|---|
| `home` | DashboardView, `components/dashboard` |
| `hosts` | HostDetailView, AddHostView, `components/host` (hors onglets d'autres modules), `disk`, `api/hosts`, `hostGroups`, `discovery` |
| `docker` | `components/docker`, `api/docker` |
| `apt`, `backups`, `inventory`, `logs` | Composants, API et vues du même nom |
| `releases` | Suivis de `components/webhooks`, `api/trackers`, blocs « versions » du Dashboard et des alertes, identifiants de registre |
| `proxmox`, `pve-firewall` | `components/proxmox` ; `components/security/firewall` et composables `usePveFirewall*` |
| `monitoring`, `status-page`, `npm` | `components/monitoring`, `api/uptime`, `ssl`, `statusPage`, `npm` |
| `web-traffic` | Composants Trafic et Menaces de `components/security`, `IPTimelineModal`, `DomainDetailsModal`, `useBot`, `useTraffic` |
| `security`, `exposure`, `network-policy` | Vues correspondantes, `api/exposure`, `netpolicy` |
| `topology` | `components/network`, `network-flows`, `api/network` |
| `alerts` | `components/alerts`, `api/alerts`, `maintenance` |
| `tasks`, `runbooks`, `git-webhooks` | Vues, `HostTasksTab`, `DispatchStepEditor`, `api/tasks`, `runbooks`, `webhooks` |
| `activity` | AuditLogsView, `AuditSecurityPanel`, chronologie d'hôte, `api/audit` |
| `users`, `settings`, `account`, `auth`, `claude-access` | Vues, `components/settings`, `components/account`, `api/users`, `settings`, `config`, `apiKeys`, `auth`, `claudeAccess` |
| `shared` | `components/common`, composants génériques de la racine, `api/client`, `useWebSocket`, `useCommandStream`, `CommandLogPanel` sans ses affichages métier, `api/notifications` et `api/dashboard`, formats |
| `app` | `App.vue`, routeur, menu, `CommandPalette`, `NotificationBell` |

La règle en cas de doute : un fichier utilisé par un seul module va dans ce module ; utilisé par plusieurs et sans métier, il va dans `shared/`.

## 3. Données et état

### 3.1 Une place pour chaque état

| Nature | Place | Exemples |
|---|---|---|
| Donnée du serveur | Cache de requêtes | Hôtes, conteneurs, alertes |
| Écran affiché | URL | Identifiant, onglet, filtres, page |
| Session et droits | Store Pinia `auth` | Utilisateur, droits |
| Préférence d'affichage | Navigateur, par un seul utilitaire | Vue graphe ou cartes |
| Saisie en cours | Composant du formulaire | Brouillon, enregistré par une action explicite |

**Une donnée du serveur n'est jamais recopiée dans un store.** `hosts`, `dashboard` et `alertRules` disparaissent progressivement au profit du cache.

### 3.2 Circuit

```mermaid
sequenceDiagram
  participant V as Écran
  participant Q as Cache commun
  participant A as API
  participant W as WebSocket
  V->>Q: useHost(id)
  alt donnée récente
    Q-->>V: affichage immédiat
  else absente ou ancienne
    Q->>A: une seule requête, même avec 4 demandeurs
    A-->>Q: réponse
    Q-->>V: affichage
  end
  W-->>Q: image de page, répartie par clé
  Q-->>V: mise à jour des écrans concernés
  V->>A: action confirmée
  A-->>Q: clés concernées rafraîchies
```

**Choix : TanStack Query pour Vue.** Il apporte la mise en commun des requêtes, le cache, l'actualisation, l'annulation et la relecture après écriture. L'identifiant fait partie de la clé et reste réactif : changer d'hôte charge le bon hôte, ce qui traite P1 à la racine.

**Écarté** :

- **Étendre les stores Pinia à la main** : il faudrait réécrire et tester ce que la bibliothèque fait déjà. C'est la situation actuelle, avec 54 méthodes à appelants multiples.
- **Tout passer en temps réel** : 5 canaux de page seulement existent, et le serveur devrait en créer pour chaque module.

Le poids ajouté n'est pas mesuré. Le pilote le mesure et a le droit de rejeter ce choix.

**Règles**

- Un composant n'appelle jamais `api` directement. Il passe par `queries.ts`.
- Aucun enregistrement depuis un `watch` (P2).
- Un seul mécanisme par donnée : WebSocket s'il existe, sinon actualisation du cache. Pas de `setInterval` dans un module.
- `useWebSocket` et sa reconnexion sont conservés.
- **À la déconnexion, les deux caches sont vidés.** Le service worker garde déjà les réponses `/api/` pour l'usage hors ligne (`public/service-worker.js:98-127`) et la déconnexion ne recharge pas la page (`App.vue:402`) : sans cela, le compte suivant sur le même appareil pourrait revoir des données du précédent. Point établi par lecture du code, non reproduit.

**Deux caches, deux rôles.** Le cache de requêtes vit en mémoire et décide de la fraîcheur. Celui du service worker ne répond qu'en cas de réseau absent.

### 3.3 Droits

```mermaid
flowchart LR
  S[Serveur : rôle et droits par hôte] -->|liste d'actions permises| P[Profil de session]
  P --> C["can(action, hôte)"]
  C --> M[Menu et recherche]
  C --> R[Routes]
  C --> B[Boutons]
  C --> L[Lectures lancées ou non]
```

- **Une seule fonction**, `can('proxmox.service.restart', { hostId })`. Aucun test de rôle dans un composant : ils occupent 123 lignes aujourd'hui (`auth.role`, `isAdmin`, `isOperator`, `canManage`), retirées module par module.
- **Le serveur est la référence.** Il renvoie la liste des actions permises et les droits par hôte. `/auth/host-permissions` existe déjà côté serveur, sans être utilisé.
- **Ce qui est interdit ne s'affiche pas.** Si le bouton est attendu, il est désactivé avec une explication.
- **Un écran ne lance pas une lecture interdite.** La bannière 403 est réservée aux actions de l'utilisateur.
- **Une page interdite le dit**, au lieu de renvoyer à l'accueil.
- **Côté serveur, les lectures sont limitées aux hôtes permis**, par l'API comme par les WebSocket.

**Écarté** : garder la table des droits dans le front. C'est elle qui accorde aujourd'hui `manage:hosts` à un opérateur que le serveur refuse.

## 4. Composants partagés

| Composant | Rôle | Problèmes traités |
|---|---|---|
| `PageLayout` | Titre, fil d'Ariane, actions, actualisation, titre du navigateur | P4, P15 |
| `SectionTabs` | Onglets de section, liés aux adresses | P4 |
| `EntityPage` | Fiche : en-tête, onglets fournis par les modules, onglet dans l'URL | P1, P8, P9 |
| `DataList` | Une définition de colonnes, un tableau en bureau, des cartes en mobile. Tri, pagination, états vide et chargement compris | P5, P15 |
| `FilterBar` | Filtres dans l'URL ; panneau en mobile | P5, P8 |
| `FormDialog` | Fenêtre sur `useModalChrome`, plein écran en mobile, boutons toujours visibles | P5 |
| `StatTile` | Carte d'indicateur | P15 |
| `SeverityBadge` | Une seule échelle : critique et élevée `danger`, moyenne `warning`, faible `secondary`. Critique se distingue par un fond plein | P14 |
| `ActionButton` | Droit, confirmation, cible nommée, attente et résultat | P3, P18 |

`EntityTabShell`, `SortableHeader`, `PaginationNav`, `EmptyState`, `LoadingSkeleton`, `PageRefreshBar`, `ConfirmDialog` et `getMetricColorClass` sont conservés et servent de base.

Toute confirmation **nomme la cible** : « Redémarrer pveproxy sur pve-node-01 ? ».

Les règles visuelles de `frontend/CLAUDE.md` restent valables, sauf deux que `FormDialog` et `ActionButton` remplacent (section 8). `FormDialog` sert aux nouvelles fenêtres et à celles qu'un lot reprend, sans conversion générale.

## 5. Règles mobile

```mermaid
flowchart TB
  subgraph Mobile[Téléphone, moins de 768 px]
    H[Barre du haut fixe : titre, recherche, cloche]
    Z[Contenu : une colonne, cartes]
    N[Barre du bas : Accueil, Alertes, Hôtes, Conteneurs, Menu]
    H --- Z --- N
  end
```

- **Navigation toujours visible** : une barre en haut de 56 px au plus, une barre en bas. « Menu » ouvre toutes les sections.
- **Aucun tableau à défilement latéral** sous 768 px. Seules exceptions : graphe de topologie, sortie de console et extraits de logs.
- **Une carte montre** le nom, l'état, deux ou trois valeurs et le menu d'actions. Le reste est dans la fiche.
- **Cibles de 44 px** pour les actions principales et la navigation, 32 px au minimum ailleurs.
- **50 éléments par page** au plus, puis pagination ou « Afficher plus ».
- **Formulaires en plein écran**, en étapes si nécessaire, boutons fixes en bas.
- **Rien ne recouvre le contenu** : la console s'ouvre depuis une barre, plus depuis un bouton flottant.
- **Seuils de Tabler uniquement** : 576, 768 et 992 px, plus 1200 px pour les grandes grilles.
- **Le défilement remonte en haut** à chaque nouvelle page et revient à sa place au retour arrière (P11).

**Écarté** : une application mobile séparée ou des pages dédiées. Il faudrait tout maintenir deux fois ; la PWA existe déjà.

## 6. Coquille

- `App.vue` ne garde que l'assemblage : barres, contenu, messages. Menu, session et état du réseau ont leur fichier.
- **Une erreur dans un bloc n'efface que ce bloc.** L'écran fatal est réservé au démarrage (P12).
- **La session se prolonge** par `/auth/refresh` avant de déconnecter (P13). Une seule demande à la fois, y compris entre onglets. Les limites de durée du serveur restent inchangées.
- **La pastille « hors ligne »** lit le cache commun, donc le même chiffre partout (P10).
- **La version affichée** est celle du produit (P19).

## 7. Ce que chaque problème devient

| Problème | Réponse | Section |
|---|---|---|
| P1 | Identifiant réactif, `EntityPage` | 3.2, 4 |
| P2 | Enregistrement explicite | 3.1, 3.2 |
| P3 | `can()` et droits du serveur | 3.3 |
| P4 | 11 entrées, un nom par page | 1 |
| P5 | `DataList`, `FormDialog`, barres | 4, 5 |
| P6 | Un module propriétaire par fonction | 1.2, 2.4 |
| P7 | Manifeste et registre ; le banc d'essai du lot 0 protège les déplacements | 2 |
| P8 | Cache commun, URL | 3 |
| P9 | Fiches assemblées, recherche répartie | 1.3, 2.2 |
| P10 à P13, P19, P23 | Coquille | 5, 6 |
| P14, P15, P18 | Composants partagés | 4 |
| P16 | Graphiques en chargement séparé, une seule copie | feuille de route, lot 11 |
| P17 | `/status` hors session | 1.2 |
| P20 à P22 | Nettoyage au passage de chaque module | feuille de route |

## 8. Règles proposées pour CLAUDE.md

Elles entrent dans `frontend/CLAUDE.md` avec le pilote (lot 2). Chaque règle vaut pour le code nouveau et pour les modules migrés.

```markdown
## Architecture des modules

Cible et raisons : docs/audit/02-architecture-cible.md.

- Une fonction = un dossier `src/modules/<id>/` avec un `manifest.ts`. Ne pas modifier
  le routeur, le menu ou la fiche hôte pour ajouter un module.
- Un module importe `shared/` et lui-même. Un autre module : par son `public.ts` seulement.
- Donnée du serveur : cache de requêtes, via `queries.ts`. Jamais dans un store,
  jamais d'appel `api` dans un composant.
- Identifiant, onglet et filtres vivent dans l'URL et restent réactifs.
- Ne jamais enregistrer depuis un `watch`.
- Droits : `can()` uniquement, pas de test de rôle. Interdit = ni affiché, ni demandé.
- Pages, listes, fiches et formulaires : `PageLayout`, `DataList`, `EntityPage`, `FormDialog`.
- Vérifier chaque écran à 390 px : pas de défilement latéral, cibles d'au moins 32 px.
- Une action risquée demande une confirmation qui nomme sa cible.
- Garder les adresses existantes : le serveur les écrit dans ses notifications.
```

Des règles en vigueur disent le contraire. Elles changent en même temps que le code :

| Règle actuelle | Devient | Lot |
|---|---|---|
| `frontend/CLAUDE.md` : un composable par vue | `queries.ts` pour les données, composable pour la logique d'écran | 2 |
| `frontend/CLAUDE.md` : un nouvel appel va dans `api/<domaine>.ts` | `modules/<id>/api.ts` | 2 |
| `frontend/CLAUDE.md` : quatre stores | `auth` seul à terme | 2, puis 12 |
| `frontend/CLAUDE.md` : textes dans `src/locales` | Textes dans le module, sauf `errors` et `config` | 2 |
| `frontend/CLAUDE.md` : pas de composant commun de fenêtre | `FormDialog`, sans conversion générale | 3 |
| `frontend/CLAUDE.md` : actions de cycle de vie par convention, sans composant | `ActionButton` porte droit, confirmation et attente ; chaque module garde ses actions | 4 |
| `ROADMAP.md:165`, point 9 : refonte de la navigation classée « à ne pas faire » | Point retiré, avec un renvoi vers cette cible | 3 |
