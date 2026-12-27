# Superviser un cluster Proxmox VE

Ce guide détaille comment connecter ServerSupervisor à un ou plusieurs
clusters/nœuds [Proxmox VE](https://www.proxmox.com/en/proxmox-virtual-environment)
via son API REST — **sans agent installé sur l'hyperviseur**. La collecte
(nœuds, VMs, LXC, stockage, disques, tâches, sauvegardes) se fait entièrement
par polling HTTP authentifié par token API.

Une seule fonctionnalité échappe à ce modèle : les **consoles interactives**
(terminal LXC et écran VNC des VM QEMU, [§8](#8-consoles-interactives)), pour
lesquelles l'API Proxmox n'accepte pas l'authentification par token et exige un
vrai compte utilisateur PVE.

---

## 1. Prérequis côté Proxmox : créer un token API

Toute la collecte repose sur un rôle en lecture seule et un token API dédié
(ne réutilisez pas `root@pam` ni un compte personnel) :

```bash
# Rôle lecture seule (nœuds, VMs, LXC, stockage, disques, journaux)
pveum role add SSAuditor -privs "Datastore.Audit Sys.Audit Sys.Syslog VM.Audit"
pveum user add supervision@pve
pveum aclmod / -user supervision@pve -role SSAuditor
pveum user token add supervision@pve monitoring --privsep 0
```

| Privilège | Ce qu'il permet de lire |
|---|---|
| `Sys.Audit` | Nœuds, disques, tâches, services, pare-feu du cluster et des nœuds |
| `Datastore.Audit` | Stockages et leur contenu |
| `VM.Audit` | VMs, conteneurs et leur pare-feu |
| `Sys.Syslog` | Onglet **Journaux sécurité** et métrique d'alerte sur les échecs d'authentification |

Pour relever aussi les adresses IP des VM QEMU par leur agent invité, ajoutez
le privilège correspondant à votre version de PVE :

```bash
pveum role modify SSAuditor -privs "VM.GuestAgent.Audit" -append 1   # PVE 9 et suivants
pveum role modify SSAuditor -privs "VM.Monitor" -append 1            # PVE 8
```

Copiez le `token ID` affiché (ex : `supervision@pve!monitoring`) et le
`secret` — le secret n'est montré qu'une seule fois par Proxmox.

> **Important** : si le token a "Privilege Separation" activé (coché par
> défaut à la création avec `--privsep` omis ou `1`), les permissions
> doivent être assignées **au token lui-même**, pas seulement à
> l'utilisateur :
> ```bash
> pveum aclmod / -token supervision@pve!monitoring -role SSAuditor
> ```
> C'est la cause la plus fréquente d'un token qui s'authentifie mais dont
> tous les appels renvoient une erreur de permission.

### Identifiants console PVE (optionnel, pour les consoles)

Le token API ne suffit **pas** pour ouvrir une console interactive sur un
conteneur ou une VM : l'endpoint d'upgrade WebSocket de Proxmox (`vncwebsocket`,
partagé par termproxy et VNC) refuse l'authentification `PVEAPIToken` et
n'accepte qu'un ticket utilisateur. Si vous voulez la console
([§8](#8-consoles-interactives)), il faut donc fournir en plus un couple
**utilisateur PVE + mot de passe** ayant le privilège `VM.Console` :

```bash
# Option 1 : réutiliser le compte de supervision créé plus haut
pveum role modify SSAuditor -privs "VM.Console" -append 1
pveum passwd supervision@pve      # le compte doit avoir un mot de passe utilisable
```

Le privilège s'assigne ici à **l'utilisateur**, pas au token — c'est
l'utilisateur qui ouvre la session console (terminal `termproxy` pour un
LXC, `vncproxy` pour une VM QEMU). Un compte `root@pam` fonctionne
aussi, mais lui donne évidemment bien plus que `VM.Console`.

> **`-append 1` est indispensable** : sans cette option, `pveum role modify`
> **remplace** la liste des privilèges du rôle au lieu de la compléter.

Ces identifiants sont facultatifs : sans eux, toute la collecte et toutes les
autres actions fonctionnent normalement, seul le bouton **Console** reste
indisponible.

### Étendre les droits pour les actions en écriture (optionnel)

Le rôle ci-dessus ne permet que la lecture. Chaque action déclenchable depuis
ServerSupervisor demande son propre privilège sur le token ; n'ajoutez que
ceux dont vous avez besoin :

| Privilège | Action débloquée |
|---|---|
| `VM.PowerMgmt` | Démarrer, arrêter, redémarrer une VM ou un conteneur |
| `VM.Migrate` | Migrer une VM ou un conteneur vers un autre nœud |
| `Sys.Modify` | Rafraîchir le cache apt d'un nœud, agir sur ses services, modifier le pare-feu du cluster ou d'un nœud |
| `VM.Config.Network` | Modifier le pare-feu d'une VM ou d'un conteneur |

```bash
# Exemple : alimentation et migration des guests uniquement
pveum role modify SSAuditor -privs "VM.PowerMgmt VM.Migrate" -append 1
# + si privilege separation activé et rôle pas encore assigné au token :
pveum aclmod / -token supervision@pve!monitoring -role SSAuditor
```

Côté ServerSupervisor, toutes ces actions sont réservées aux administrateurs :
voir [§6](#6-actions-en-écriture--posture-de-permissions).

## 2. Ajouter la connexion dans ServerSupervisor

Dans **Paramètres** → onglet **Intégrations** → carte **Proxmox VE** → **Ajouter une connexion** :

| Champ | Valeur |
|---|---|
| Nom | Label interne libre (ex : `Cluster prod`) |
| URL API | `https://pve.example.com:8006/api2/json` |
| Token ID | `supervision@pve!monitoring` |
| Token secret | Le secret copié à l'étape 1 (masqué après création — laisser vide en édition = inchangé) |
| Intervalle de collecte (s) | Défaut `60`, minimum `10` |
| Ignorer TLS (self-signed) | À cocher uniquement si le certificat de l'API Proxmox est auto-signé |
| Activé | Décoché = connexion conservée en base mais jamais pollée |
| Utilisateur PVE | *Optionnel* — uniquement pour les consoles LXC et VNC (ex : `supervision@pve`, `root@pam`). Voir [§1](#identifiants-console-pve-optionnel-pour-les-consoles) |
| Mot de passe PVE | *Optionnel* — idem (masqué après création — laisser vide en édition = inchangé, même règle que le token secret) |

La colonne **Console** de la liste des connexions indique si ces identifiants
sont renseignés. **Tester la connexion** vérifie les deux couches séparément et
le dit explicitement : « Console non configurée », « identifiants console
valides », ou l'erreur de login PVE rencontrée. Le test ne peut pas confirmer
le privilège `VM.Console` lui-même — il n'est vérifiable qu'à l'ouverture
d'une console sur un guest précis.

Cliquez **Tester la connexion** (utilise directement les champs du
formulaire, sans rien sauvegarder) avant de cliquer **Créer**. Chaque
connexion existante a aussi ses propres boutons **Tester** et **Collecter
maintenant** dans la liste, pour revalider ou forcer un cycle sans attendre
le prochain poll.

## 3. Ce qui est collecté, et à quelle fréquence

Le poller interne tourne toutes les 30s et respecte, par connexion,
l'`poll_interval_sec` configuré (donc une connexion à `120` n'est repollée
que toutes les deux minutes, même si le poller global tourne plus souvent).
À chaque cycle réussi :

- **Nœuds** : CPU, RAM, uptime, version PVE, compteur de mises à jour apt en attente
- **Guests** : VMs QEMU et conteneurs LXC (statut, ressources allouées)
- **Stockage** : pools et leur usage
- **Disques physiques** : modèle, type (SSD/HDD/NVMe), santé S.M.A.R.T., usure SSD (nécessite `Sys.Audit`)
- **Tâches et sauvegardes** : nécessite `Sys.Audit` sur `/nodes/{nœud}`. Sans ce privilège PVE ne renvoie pas d'erreur — il renvoie uniquement les tâches du token lui-même, donc une liste vide et, par ricochet, aucun résultat de sauvegarde
- **Tâches** : 50 dernières tâches par nœud (vzdump, migration, création VM…)
- **Sauvegardes** : jobs vzdump configurés + dernier résultat par VM

Tout est en **UPSERT** — une ressource qui disparaît de Proxmox (VM
supprimée, nœud retiré du cluster) est automatiquement nettoyée en base au
cycle suivant, pas de résidu à purger manuellement.

Deux vues consomment ces données :
- `/proxmox` : cartes de synthèse (connexions, nœuds, VMs, LXC, stockage) + alertes de santé + tableau des nœuds
- `/proxmox/nodes/:id` : stats du nœud + onglets **VMs / LXC / Stockage / Disques / Tâches / Sauvegardes / Mises à jour / Services / Journaux sécurité / Pare-feu**

## 4. Lier un guest à un hôte supervisé par agent

Si une VM/LXC Proxmox est *aussi* supervisée classiquement (agent
ServerSupervisor installé dedans), les deux identités peuvent être liées :

- Détection automatique par correspondance de nom → statut `suggested`
- Confirmation ou rejet manuel dans l'UI → statut `confirmed` / `ignored`
- Sélection de la **source de métriques** par guest : `auto` / `agent` / `proxmox`. Quand la source est `proxmox` et que la donnée est fraîche, le serveur indique à l'agent de ne plus envoyer CPU/RAM (`skip_metrics: true`) pour éviter la double collecte — les hôtes qui fournissent une donnée que Proxmox n'a pas (température CPU, RPM ventilateurs) continuent d'envoyer ces métriques quoi qu'il arrive

### Source capteurs nœud (température / ventilateurs)

L'API Proxmox n'expose pas de façon fiable la température CPU ni le RPM des
ventilateurs physiques d'un nœud. Si ce même serveur physique est par
ailleurs supervisé par un agent ServerSupervisor (installé directement sur
l'hôte Proxmox ou sur une VM qui a accès aux capteurs), le sélecteur
**Source capteurs nœud (CPU + ventilateurs)** en haut de la page détail du
nœud permet de le désigner comme source — les graphiques Température CPU /
RPM Ventilateurs du nœud utilisent alors les métriques déjà collectées par
cet agent.

## 5. Mises à jour apt du nœud

L'onglet **Mises à jour** d'un nœud est **en lecture seule par design** —
« pour appliquer les mises à jour, connectez-vous directement au nœud » — il
affiche uniquement le compteur de paquets en attente (issu du cache apt de
Proxmox, rafraîchi à chaque poll) et un bouton `apt update` qui déclenche un
rafraîchissement de ce cache côté PVE (`POST
/api/v1/proxmox/nodes/:id/apt-refresh`), pas une mise à jour réelle des
paquets. Ce bouton nécessite `Sys.Modify` sur le token (voir [§1](#étendre-les-droits-pour-les-actions-en-écriture-optionnel)) ; sans ce privilège, Proxmox
renvoie une erreur de permission que ServerSupervisor remonte telle quelle.

## 6. Actions en écriture : posture de permissions

Toutes les actions qui modifient Proxmox sont soumises à deux contrôles :
le compte ServerSupervisor doit être **administrateur**, et le token PVE (ou
le compte PVE, pour les consoles) doit avoir le privilège requis.

| Action | Endpoint | Privilège PVE |
|---|---|---|
| Rafraîchir le cache apt d'un nœud | `POST /proxmox/nodes/:id/apt-refresh` | `Sys.Modify` |
| Agir sur un service du nœud (start/stop/restart/reload) | `POST /proxmox/nodes/:id/services/:service/:action` | `Sys.Modify` |
| Migrer un guest | `POST /proxmox/nodes/:id/guests/:vmid/migrate` | `VM.Migrate` |
| Démarrer / arrêter (ACPI) / redémarrer un guest | `POST /proxmox/guests/:id/action` | `VM.PowerMgmt` |
| Modifier le pare-feu (règles, options, alias, ensembles d'IP, groupes) | `/proxmox/firewall/…` | `Sys.Modify` (cluster, nœud) ou `VM.Config.Network` (guest) |
| Ouvrir une console LXC | `GET /ws/proxmox/console/:guest_id` (WebSocket) | `VM.Console` sur le **compte** PVE |
| Ouvrir la console VNC d'une VM QEMU | `GET /ws/proxmox/vnc/:guest_id` (WebSocket) | `VM.Console` sur le **compte** PVE |

L'arrêt « dur » (coupure immédiate, sans ACPI) est volontairement absent :
seuls `start`, `shutdown` (ACPI) et `reboot` sont proposés.

Chacune de ces actions écrit une ligne dans le journal d'audit, avec
l'utilisateur et la cible : `proxmox_node_apt_refresh`,
`proxmox_node_service_action`, `proxmox_guest_migrate`,
`proxmox_guest_action`, `proxmox_firewall_*`, `proxmox_console_open` et
`proxmox_vnc_open`. La création, la modification et la suppression d'un lien
guest ↔ hôte y figurent aussi (`proxmox_link_*`).

## 7. Sécurité

- `token_secret` est stocké en base et **jamais renvoyé au frontend**, y
  compris pour un admin qui rouvre le formulaire d'édition (le champ reste
  vide ; laisser vide = ne pas changer le secret existant)
- `pve_password` (identifiant console, [§1](#identifiants-console-pve-optionnel-pour-les-consoles))
  suit la même règle : jamais renvoyé au frontend, qui ne reçoit qu'un
  booléen « console configurée ». Il est en revanche stocké **en clair** en
  base, comme `token_secret` — ServerSupervisor n'a pas de coffre applicatif,
  la protection repose entièrement sur l'accès à PostgreSQL. Donnez à ce
  compte le strict `VM.Console` plutôt que de réutiliser `root@pam` si votre
  posture le demande
- `insecure_skip_verify` (ignorer les erreurs TLS) est **désactivé par
  défaut** — à n'activer que pour un certificat auto-signé connu, jamais en
  routine
- Aucune session console n'est persistée : le relais est un simple tuyau
  bidirectionnel, fermer le panneau termine le shell distant côté PVE
- Les connexions vers PVE (login, `termproxy`, `vncproxy`, `vncwebsocket`)
  suivent la configuration TLS de la connexion, `insecure_skip_verify`
  compris

## 8. Consoles interactives

### Terminal LXC

Un shell interactif dans un conteneur LXC, directement depuis la fiche guest
(`/proxmox/guests/:id`, bouton **Console**), sans passer par l'interface web
de Proxmox ni par SSH.

#### Portée

- **Conteneurs LXC.** Sur une VM QEMU, le même bouton ouvre la console VNC
  décrite plus bas : QEMU n'expose pas `termproxy` mais du VNC/RFB.
- **Admin uniquement**, et uniquement si les identifiants console PVE sont
  renseignés sur la connexion ([§1](#identifiants-console-pve-optionnel-pour-les-consoles)).
  Un triangle d'avertissement s'affiche à côté du bouton quand ils manquent.

#### Fonctionnement

Le navigateur ouvre un WebSocket vers ServerSupervisor
(`GET /api/v1/ws/proxmox/console/:guest_id`), qui relaie vers `termproxy` sur
le nœud PVE. **Aucun ticket PVE n'est jamais exposé au navigateur** : le
serveur obtient lui-même un `PVEAuthCookie` via `POST /access/ticket` juste
avant d'ouvrir la socket, avec les identifiants de la connexion.

- Pas de reconnexion automatique : une session interrompue ne se rebranche
  jamais toute seule (un shell qui se rebranche silencieusement au milieu
  d'une commande serait pire que l'inverse). Un bouton **Rouvrir** ouvre une
  session neuve.
- Fermer le panneau (**✕**) termine réellement le shell distant, il ne se
  contente pas de masquer l'affichage. Le tampon d'écran reste visible à la
  réouverture, mais avec un nouveau shell dessous — même comportement que la
  console web de Proxmox.
- Le redimensionnement de la fenêtre est propagé au PTY distant.
- L'ouverture est tracée dans `audit_logs` (`proxmox_console_open`).

#### Sur mobile

Le panneau passe en plein écran et une barre de touches apparaît sous le
terminal (`Ctrl`, `^C`, `Échap`, `Tab`, flèches) : un clavier virtuel ne
produit aucune de ces touches, sans quoi il serait impossible d'interrompre
une commande ou d'utiliser la complétion. `Ctrl` est un modificateur collant,
appliqué au caractère tapé juste après.

### Console VNC des VM QEMU

L'écran, le clavier et la souris d'une VM QEMU, depuis la fiche guest
(`/proxmox/guests/:id`, bouton **Console**) ou l'onglet **Console** de l'hôte
lié à la VM. Le client est [noVNC](https://github.com/novnc/noVNC), chargé
seulement à l'ouverture d'une console.

#### Portée

- **VM QEMU.** Un conteneur LXC est refusé sur cet endpoint (code
  `PROXMOX_VNC_QEMU_ONLY`) : il passe par le terminal ci-dessus.
- **Admin uniquement**, avec les mêmes identifiants console PVE que le
  terminal LXC ([§1](#identifiants-console-pve-optionnel-pour-les-consoles))
  et le privilège `VM.Console` sur la VM.

#### Fonctionnement

Le navigateur ouvre un WebSocket vers ServerSupervisor
(`GET /api/v1/ws/proxmox/vnc/:guest_id`). Le serveur :

1. vérifie le rôle admin et résout la VM ;
2. obtient un `PVEAuthCookie` via `POST /access/ticket` avec les identifiants
   de la connexion ;
3. appelle `POST /nodes/{node}/qemu/{vmid}/vncproxy` (`websocket=1`,
   `generate-password=1`), qui renvoie un port, un ticket VNC et un mot de
   passe à usage unique ;
4. ouvre `vncwebsocket` sur le nœud et répond lui-même au défi
   d'authentification VNC avec ce mot de passe ;
5. propose ensuite au navigateur une session RFB sans authentification
   (type de sécurité « None ») et relaie les messages dans les deux sens.

**Ni le ticket PVE, ni le ticket VNC, ni le mot de passe VNC n'atteignent le
navigateur** : ils restent dans le processus serveur le temps de la poignée de
main. L'origine du WebSocket est vérifiée comme pour les autres flux
(`BASE_URL` / `ALLOWED_ORIGINS`).

- Barre d'outils : **Ctrl+Alt+Suppr** (actif une fois connecté), **Plein
  écran**, **Reconnecter** après une déconnexion ou une erreur.
- L'image est mise à l'échelle de la fenêtre ; la résolution de la VM n'est
  jamais modifiée (d'autres personnes peuvent regarder le même écran depuis
  l'interface Proxmox).
- `Échap` et `Tab` sont envoyées à la VM : la fenêtre se ferme avec **✕**.
- Pas de reconnexion automatique. Fermer la fenêtre termine la session
  `vncproxy` côté PVE.
- Une erreur côté serveur ferme le WebSocket avec un code 4400 (requête
  invalide, guest non QEMU, console non configurée), 4403 (non admin), 4404
  (guest inconnu), 4500 ou 4502 (échec PVE) ; la raison est affichée dans la
  fenêtre, traduite quand c'est un code du catalogue d'erreurs.
- L'ouverture est tracée dans `audit_logs` (`proxmox_vnc_open`), en succès
  comme en échec dès que la VM est identifiée.

#### Limites

- L'écran attendu est un affichage graphique VNC (défaut des VM QEMU). Une VM
  configurée avec un affichage série (`vga: serial0`) n'est pas prise en
  charge.
- Le presse-papiers, l'envoi de fichiers et le contrôle de l'alimentation ne
  passent pas par cette fenêtre : ils restent dans l'interface Proxmox.

## Dépannage

| Symptôme | Cause probable |
|---|---|
| **Tester la connexion** échoue avec une erreur réseau | URL API incorrecte (doit inclure `/api2/json`), pare-feu entre ServerSupervisor et Proxmox, ou certificat TLS invalide (voir `insecure_skip_verify`) |
| Connexion créée mais badge **Erreur** dans la liste | Survolez le badge pour voir `last_error` — le plus souvent un token qui s'authentifie mais dont le rôle n'est pas assigné **au token** (privilege separation, voir [§1](#1-prérequis-côté-proxmox--créer-un-token-api)) |
| Nœuds/VMs/LXC visibles sur Proxmox mais absents du dashboard | Attendre le prochain cycle de poll (`poll_interval_sec`), ou cliquer **Collecter maintenant** sur la connexion pour forcer un cycle immédiat |
| Une action (alimentation, migration, `apt update`, service de nœud, pare-feu) échoue avec une erreur de permission PVE | Le token n'a pas le privilège de cette action (voir le tableau du [§1](#étendre-les-droits-pour-les-actions-en-écriture-optionnel)) — contrairement aux erreurs de lecture, celle-ci n'apparaît qu'au moment du clic, pas sur le badge de connexion |
| Une action est refusée alors que le token a le bon privilège | Toutes les actions en écriture sont réservées aux administrateurs de ServerSupervisor (voir [§6](#6-actions-en-écriture--posture-de-permissions)) — vérifiez le rôle du compte connecté |
| L'onglet **Journaux sécurité** est vide ou en erreur | Le rôle du token n'inclut pas `Sys.Syslog` (voir [§1](#1-prérequis-côté-proxmox--créer-un-token-api)) |
| Pas de courbe Température CPU / RPM Ventilateurs sur un nœud | Aucune source capteurs configurée (voir [§4](#source-capteurs-nœud-température--ventilateurs)) — l'API Proxmox seule n'expose pas ces valeurs de façon fiable |
| Disques physiques ou usure SSD absents d'un nœud | Le rôle du token n'inclut pas `Sys.Audit`, ou le nœud n'expose pas encore de données S.M.A.R.T. au moment du poll |
| Bouton **Console** actif mais triangle d'avertissement à côté | Identifiants console PVE absents sur cette connexion — Paramètres → Intégrations → Proxmox VE (voir [§1](#identifiants-console-pve-optionnel-pour-les-consoles)) |
| La console renvoie « admin only » | L'ouverture de console est admin-only côté ServerSupervisor, indépendamment des droits PVE (voir [§6](#6-actions-en-écriture--posture-de-permissions)) |
| La console se connecte puis se ferme immédiatement | Le compte PVE s'authentifie mais n'a pas `VM.Console` sur ce conteneur — **Tester la connexion** ne peut pas le détecter, il ne valide que le login |
| La console VNC affiche une erreur `create vncproxy: HTTP 403` | Même cause côté VM : le compte PVE n'a pas `VM.Console` sur cette VM |
| La console VNC reste noire | La VM est arrêtée ou n'a pas d'affichage graphique (voir les limites en [§8](#8-consoles-interactives)) |
| Sauvegardes : "Dernier résultat par VM" vide alors que des vzdump tournent | Aucun cycle de poll n'a encore eu lieu depuis la création de la connexion. Le résultat vient des tâches vzdump qui nomment une VM, complété par les fichiers présents sur les stockages de type `backup` — un job couvrant plusieurs VMs s'exécute comme une tâche unique sans VMID, ce sont alors les fichiers qui font foi |
| Un onglet est vide et un bandeau « Collecte partielle » s'affiche | Un appel à l'API PVE a échoué au dernier cycle ; le bandeau donne l'endpoint et l'erreur. Le plus souvent un privilège manquant sur le token — comparer avec le rôle décrit en [§1](#1-prérequis-côté-proxmox--créer-un-token-api) |

## Pour aller plus loin

Voir aussi la section [Proxmox VE](https://github.com/Rem7474/ServerSupervisor/blob/main/README.md#proxmox-ve-supervision-sans-agent)
du README pour la vue d'ensemble des fonctionnalités et le tableau complet
des routes API.
