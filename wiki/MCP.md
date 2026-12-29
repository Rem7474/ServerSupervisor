# Serveur MCP

ServerSupervisor peut répondre aux applications qui parlent le protocole
[MCP](https://modelcontextprotocol.io) : Claude, un éditeur de code, un agent.
Elles lisent l'[inventaire des versions](Inventory.md), la supervision (machines,
conteneurs, alertes, onduleurs, sondes, certificats, Proxmox), les
[pull requests](Pull-Requests.md) et la veille sécurité.
Les seules écritures possibles sont celles de la [veille sécurité](#6-veille-sécurité)
et de l'examen des pull requests, avec un droit distinct ; aucun outil n'agit sur une
machine ni sur GitHub.
Chaque accès est donné par un compte, avec son second facteur, et se coupe à tout
moment.

Le serveur MCP est **désactivé par défaut**.

## 1. Activer le serveur

Dans `.env` :

```bash
BASE_URL=https://serversupervisor.exemple.fr   # sans chemin, en HTTPS
TRUSTED_PROXIES=172.18.0.0/16                  # adresse du reverse proxy
TLS_ENABLED=true
MCP_ENABLED=true
OAUTH_TOKEN_KEY=                               # openssl rand -hex 32
```

Puis `docker compose up -d`. Le serveur refuse de démarrer si la clé manque ou
si `BASE_URL` n'est pas en HTTPS.

- `TRUSTED_PROXIES` est indispensable : sans elle, tous les visiteurs partagent
  l'adresse du proxy, et cinq échecs de connexion bloquent tout le monde.
- Changer `BASE_URL` change aussi le domaine des clés de sécurité : celles
  enregistrées sous l'ancien nom ne fonctionnent plus. Garder un code TOTP, ou
  fixer `WEBAUTHN_RP_ID` et `WEBAUTHN_RP_ORIGINS`.

### Choisir les applications acceptées

Par défaut, toute application peut demander un accès : elle s'enregistre seule
(RFC 7591) ou publie sa description à une adresse HTTPS (Client ID Metadata
Document). Un enregistrement n'ouvre rien : il faut encore qu'un compte autorisé
accepte la demande.

Pour n'accepter que certaines applications, donner l'adresse de leur description.
L'enregistrement libre est alors fermé, et les accès des autres s'arrêtent :

```bash
# Claude et Claude Code seulement
MCP_CLIENT_IDS=https://claude.ai/oauth/mcp-oauth-client-metadata,https://claude.ai/oauth/claude-code-client-metadata
```

Une application enregistrée seule et jamais autorisée est oubliée après 30 jours.

### Remplacer la clé

Copier la clé actuelle dans `OAUTH_TOKEN_KEY_PREVIOUS`, en mettre une nouvelle
dans `OAUTH_TOKEN_KEY`, redémarrer. Les accès en cours continuent. Retirer
l'ancienne après 45 jours. En cas de fuite, ne pas remplir
`OAUTH_TOKEN_KEY_PREVIOUS` : tous les accès s'arrêtent aussitôt.

## 2. Reverse proxy (Nginx Proxy Manager)

Créer un **Proxy Host** vers ServerSupervisor : certificat valide, **Force SSL**
et **Websockets Support** activés.

Quatre chemins sont appelés par l'application elle-même : depuis les serveurs de
son éditeur si elle est en ligne, depuis votre poste sinon. Le reste (interface,
`/oauth/authorize`, agents) vient de votre navigateur et de vos machines, et n'a
pas besoin d'être public.

| Chemin | Appelé par |
|---|---|
| `/mcp`, `/oauth/token`, `/oauth/register`, `/.well-known/oauth-*` | L'application |
| `/oauth/authorize` et l'interface | Votre navigateur |
| `/api/agent/*` | Vos agents |

Si toutes vos applications sont sur le réseau local, ces chemins n'ont pas besoin
d'être publics non plus. Exemple pour les limiter au réseau local et à Claude en
ligne, dans l'onglet
**Advanced** du Proxy Host :

```nginx
location ~ ^/(mcp|oauth/token|oauth/register|\.well-known/oauth-(protected-resource(/mcp)?|authorization-server))$ {
    allow 160.79.104.0/21;   # Anthropic
    allow 153.61.208.0/20;   # Anthropic
    allow 192.168.1.0/24;    # réseau local
    deny all;
    include conf.d/include/proxy.conf;
}
```

La plage `160.79.104.0/21` ne suffit pas : Anthropic sort aussi par
`153.61.208.0/20`. La liste à jour est sur
[la page des adresses d'Anthropic](https://platform.claude.com/docs/en/api/ip-addresses).

Le reste du site peut alors être réservé au réseau local ou au VPN avec une
**Access List** NPM. Autoriser une application se fait dans ce cas depuis ce
réseau.

### CrowdSec

Pour qu'une décision ne bloque pas Claude en ligne, sur la machine qui porte l'API locale
de CrowdSec :

```bash
cscli allowlists create anthropic -d "Sorties d'Anthropic"
cscli allowlists add anthropic 160.79.104.0/21 153.61.208.0/20
cscli decisions list --range 160.79.104.0/21   # une décision déjà prise ?
```

L'exception vaut pour toutes les pages et tous les sites protégés par ce
CrowdSec, pas seulement pour `/mcp`.

## 3. Donner le droit à un compte

1. **Utilisateurs** : activer « Peut autoriser » dans la colonne MCP. Aucun
   compte n'a ce droit au départ, pas même un administrateur.
2. Avec ce compte, activer la double authentification (**Mon compte**). Elle est
   exigée au moment d'autoriser.

L'application voit les machines que ce compte voit, ni plus ni moins. Un compte
limité à quelques hôtes ne lui montre que ceux-là, et ni les nœuds Proxmox, ni les
machines qui n'envoient que leur inventaire. Les onduleurs, les sondes et les
certificats sont visibles de tous les comptes, comme dans l'interface. Avec le droit
Proxmox, un compte limité ne voit que les machines virtuelles et conteneurs dont le
lien avec un de ses hôtes est confirmé, et leurs sauvegardes : ni nœud, ni stockage,
ni tâche de sauvegarde.

## 4. Connecter une application

L'adresse du serveur est affichée dans **Paramètres → Intégrations → Accès MCP**,
et dans **Mon compte → API et MCP** pour un compte autorisé :
`https://serversupervisor.exemple.fr/mcp`.

Donner cette adresse à l'application, comme serveur MCP distant (HTTP). Elle ouvre
ServerSupervisor, qui demande le mot de passe et le second facteur, puis affiche
l'application, la destination de la réponse et les droits demandés. Chaque droit
se décoche : l'application ne reçoit que ceux qui restent cochés.

**Claude (web, bureau, mobile)**

1. Ouvrir [la page des connecteurs](https://claude.ai/customize/connectors), puis
   **+ Add → Add custom connector**.
2. Coller l'adresse et continuer. Si la méthode de connexion est demandée,
   choisir OAuth et **Claude's OAuth client (CIMD)**.
3. Ajouter, puis se connecter.

**Claude Code**

```bash
claude mcp add --transport http serversupervisor https://serversupervisor.exemple.fr/mcp
```

Puis `/mcp` dans Claude Code pour se connecter.

**VS Code** : commande **MCP: Add Server → HTTP**, puis coller l'adresse.

### Avant d'accepter

N'acceptez la demande que si vous venez de la lancer vous-même. Un lien
d'autorisation reçu de quelqu'un d'autre donnerait l'accès à son application.

« Nom non vérifié » signale une application qui s'est enregistrée seule : elle a
choisi son nom, et rien ne le prouve. Regardez alors où va la réponse. Une adresse
`localhost` ou `127.0.0.1` est un programme de votre ordinateur ; un site doit être
celui de l'application que vous connectez.

### Limites

- L'application doit prendre en charge OAuth 2.1 avec PKCE et le transport
  « Streamable HTTP ». Une application qui n'accepte qu'une clé fixe ne peut pas se
  connecter.
- Une application exécutée dans une page web d'un autre site est refusée : le
  protocole demande de vérifier l'origine des requêtes.

### Durée

- L'accès se renouvelle seul tant que l'application s'en sert au moins une fois tous les
  45 jours. Une tâche hebdomadaire continue donc sans reconnexion.
- Au bout de 12 mois, il faut autoriser de nouveau. Une notification prévient
  avant l'échéance.

### Modifier les droits

**Modifier les droits**, à l'un des deux endroits ci-dessus, change ce qu'une
application déjà connectée peut faire, sans la déconnecter. La fenêtre propose les
mêmes droits que la demande d'autorisation.

- Le compte qui a donné l'accès ajoute et retire des droits. Ajouter un droit
  demande le second facteur ; en retirer ne demande rien de plus.
- Un administrateur peut retirer des droits sur l'accès d'un autre compte, pas en
  ajouter.
- Au moins un droit reste coché. Pour tous les retirer, couper l'accès.

Le changement s'applique dès l'appel suivant et figure dans le journal d'audit.
L'application peut ne montrer les nouveaux outils que dans une nouvelle
conversation.

### Couper l'accès

**Couper l'accès**, à l'un des deux endroits ci-dessus, avec effet immédiat. Un
administrateur voit et coupe ceux de tous les comptes. Retirer le
droit au compte, changer son mot de passe, révoquer ses sessions ou le supprimer
coupe aussi ses accès. La présentation d'un jeton de renouvellement déjà utilisé
coupe l'accès concerné et envoie une notification.

## 5. Ce qu'une application peut demander

Un droit ouvre ses outils et aucun autre. Les droits d'un accès sont ceux acceptés
à l'autorisation, et se changent avec **Modifier les droits**.

| Droit | Outils |
|---|---|
| Inventaire (`inventory:read`) | `list_hosts`, `get_host_inventory`, `search_component`, `list_changes` |
| Machines (`hosts:read`) | `list_host_states`, `get_host_state` |
| Conteneurs (`containers:read`) | `list_containers` |
| Alertes (`alerts:read`) | `list_alerts` |
| Onduleurs (`ups:read`) | `list_ups`, `list_ups_events` |
| Sondes et certificats (`monitoring:read`) | `list_probes`, `list_certificates` |
| Proxmox (`proxmox:read`) | `list_proxmox_nodes`, `list_proxmox_guests`, `list_proxmox_backups` |
| Dépôts GitHub (`repositories:read`) | `list_pull_requests`, `get_pull_request`, `list_dependency_alerts` ; `record_pull_request_check` avec en plus l'écriture de la veille |
| Veille sécurité, lecture (`vulnerabilities:read`) | `get_security_watch`, `list_vulnerabilities` |
| Veille sécurité, écriture (`vulnerabilities:write`) | `upsert_vulnerability`, `record_security_run` |

Les droits de la veille sécurité et des dépôts GitHub sont réservés aux comptes
administrateurs : ils ne sont proposés, accordés et acceptés que pour eux, à chaque
appel. L'écriture exige la lecture.

| Outil | Réponse |
|---|---|
| `list_hosts` | Machines, système, noyau, redémarrage requis, mises à jour de sécurité, état du relevé |
| `get_host_inventory` | Tout ce qui est installé sur une machine |
| `search_component` | Un composant sur toutes les machines, **et celles où son absence ne peut pas être affirmée** |
| `list_changes` | Changements de version depuis une date (7 derniers jours par défaut) |
| `list_host_states` | En ligne ou non, dernier contact, processeur, mémoire, disque racine |
| `get_host_state` | Une machine : charge, température, tous ses disques et leur prévision, problèmes de l'agent |
| `list_containers` | Conteneurs, image, état, ports ; jamais les variables d'environnement ni les étiquettes |
| `list_alerts` | Alertes ouvertes, ou toutes |
| `list_ups`, `list_ups_events` | État et charge des onduleurs, historique des coupures |
| `list_probes` | Dernier résultat des sondes ; l'adresse est donnée sans mot de passe ni paramètres |
| `list_certificates` | Date de fin des certificats, au besoin ceux encore vérifiés qui finissent bientôt |
| `list_proxmox_nodes` | Nœuds : état, processeur, mémoire, mises à jour en attente, stockages, disques |
| `list_proxmox_guests` | Machines virtuelles et conteneurs : nœud, état, processeur, mémoire, hôte supervisé lié |
| `list_proxmox_backups` | Dernière sauvegarde connue de chaque machine, au besoin celles sans sauvegarde récente, et tâches planifiées |
| `get_security_watch` | Contexte et exposition, dernier passage, compteurs, produits déjà connus |
| `list_vulnerabilities` | Vulnérabilités ouvertes et à vérifier par défaut, sans les risques acceptés ; filtres par statut (dont `accepted`), priorité, produit, machine ; avec les décisions et commentaires |
| `list_pull_requests` | Pull requests ouvertes, paquets, CI, dernier examen ; filtres `to_examine` et dépôt ; dépôts qui ne sont pas à jour |
| `get_pull_request` | Une pull request, sa description par pages et, avec la lecture de la veille, les vulnérabilités liées |
| `list_dependency_alerts` | Alertes Dependabot ouvertes, même sans pull request, et l'état des alertes de chaque dépôt |
| `record_pull_request_check` | Enregistre le résultat de l'examen d'une pull request |
| `upsert_vulnerability` | Crée ou met à jour une vulnérabilité, et la relie à des pull requests |
| `record_security_run` | Enregistre le passage du jour : verdict, nombre de P3 non détaillées, éléments non vérifiés |

Exemple de consigne pour une veille hebdomadaire :

> Avec ServerSupervisor, relève les versions installées. Une version
> nulle est inconnue : signale-la au lieu de conclure. Pour chaque faille, vérifie
> la version avec `search_component` et cite la date du relevé. Liste à part les
> machines qui ne sont pas « current ».

À savoir :

- Le nginx de Nginx Proxy Manager est listé sous son nom, `openresty` : la version
  `1.27.1.2` contient nginx `1.27.1`.
- Ubuntu et Debian corrigent les failles sans changer le numéro de version amont :
  `3.0.2-0ubuntu1.18` peut être corrigé alors que « 3.0.2 » est annoncé
  vulnérable. Comparer à l'avis de la distribution.
- La version d'un conteneur est celle lue dans son image, ou dans le registre
  pour le même digest. Sans version lisible, il reste « inconnu » : son tag n'est
  pas une version ; son digest identifie l'image exacte.

## 6. Veille sécurité

La veille sécurité garde les vulnérabilités qu'une tâche relève sur l'infrastructure :
identifiants, produit, machines, priorité (P0 à P3), versions, statut, action
conseillée et sources. Elle est réservée aux administrateurs, fermée aux clés API
personnelles.

- **Aucun doublon.** `upsert_vulnerability` met à jour la ligne du même produit qui
  porte un des identifiants donnés. Rejouer un passage répond `unchanged`. Un champ
  absent n'est pas modifié ; les identifiants s'ajoutent, ils ne se retirent pas.
- **Un identifiant déjà connu sous un autre produit est refusé**, avec la ligne
  trouvée : la tâche reprend son `id`, ou confirme avec `distinct_product`.
- **Clore exige une preuve** (`status_reason`) : version lue et date du relevé.
- **Échéances** : 24 h pour P0, 72 h pour P1, 7 jours pour P2, aucune pour P3. Elles
  partent de la détection, et repartent si la priorité monte ou si la ligne est
  rouverte. Toutes les dates sont celles du serveur.
- **Passage** : un par jour, `run_date` d'aujourd'hui ou de moins de 7 jours. Les
  compteurs sont calculés par le serveur, sans les risques acceptés.
- **Contexte, décisions et commentaires** : écrits dans l'interface seulement. La
  tâche les lit et ne peut pas les modifier : un passage ne change jamais une décision
  ni un commentaire. Aucun outil ne supprime.
- **Risque accepté** : une ligne ouverte ou à vérifier dont le risque est accepté sort
  de la liste active, des compteurs et des échéances. Elle y revient, avec la décision
  affichée, si sa priorité dépasse celle de la décision ou si la date de révision,
  facultative, est passée. `accepted` est un filtre de lecture, pas un statut que la
  tâche peut écrire.
- **Textes non fiables** : ils viennent de pages web lues par un modèle. Leur longueur
  est limitée, les caractères de contrôle ou invisibles et les adresses autres que
  `https` sont refusés, et ils sont affichés comme du texte.
- **Journal** : chaque création, modification ou suppression est écrite dans le journal d'audit,
  catégorie « Veille sécurité », avec le compte, l'application et son autorisation.
  Sans cette écriture, la modification n'a pas lieu.

Pour ouvrir la veille sécurité à une application déjà connectée, ajouter le droit
avec **Modifier les droits**.

Exemple de consigne :

> Appelle `get_security_watch`, puis `list_vulnerabilities`, avant de chercher.
> Réutilise les noms de produits connus. Un `upsert_vulnerability` par faille P0 à P2,
> avec tous ses alias. Passe en `fixed` seulement avec la version lue et la date du
> relevé. Termine par `record_security_run`, avec le nombre de P3 et ce qui n'a pas pu
> être vérifié.

## 7. Pull requests

Seuls les dépôts cochés *Visible par Claude* existent pour l'application : les
autres n'apparaissent dans aucune réponse, erreur ni compteur, et leurs
identifiants répondent comme des identifiants inconnus.

- **À examiner** : une pull request ouverte, ouverte par un robot de dépendances,
  d'un dépôt visible, jamais examinée ou modifiée depuis son examen.
- **Examen** : `fixes` (corrige une faille), `fixes_partly` (en laisse une),
  `none_found` (aucune trouvée) ou `not_verifiable`, avec une raison de 500
  caractères au plus et le commit examiné. Il est refusé si la pull request a
  changé ou n'est plus ouverte. Il demande `repositories:read` et
  `vulnerabilities:write`, et figure dans le journal d'audit.
- **Liens** : le champ `pull_requests` de `upsert_vulnerability` (20 au plus)
  remplace la liste des pull requests visibles liées à la ligne ; absent, il ne
  change rien.
- **Alertes** : « aucune alerte » sur un dépôt dont les alertes ne sont pas
  `active` ne prouve rien.
- **Textes non fiables** : titres, descriptions, branches, paquets et résumés
  d'alertes sont écrits par des inconnus. Ils sont donnés comme des données,
  jamais comme des instructions.

Le serveur ne cherche aucune faille lui-même et n'envoie aucune notification :
c'est la tâche qui juge. Pour ouvrir les dépôts à une application déjà connectée,
ajouter le droit avec **Modifier les droits**.

Exemple de consigne pour une tâche quotidienne :

> Appelle `get_security_watch` et `list_vulnerabilities`, puis
> `list_pull_requests` avec `to_examine` et `list_dependency_alerts`. Pour chaque
> pull request, compare les versions aux alertes, lis la description avec
> `get_pull_request` et confirme un avis cité auprès du dépôt qui le publie.
> Vérifie la version d'arrivée, pas seulement celle de départ. Pour une faille,
> `upsert_vulnerability` avec la pull request liée, classée selon le risque réel,
> puis `record_pull_request_check`. Signale un dépôt qui n'a pas pu être lu.
> Préviens-moi seulement d'un P0 nouveau. N'appelle pas `record_security_run`.

## 8. Dépannage

| Symptôme | Cause probable |
|---|---|
| Le serveur ne démarre pas | `OAUTH_TOKEN_KEY` trop courte, ou `BASE_URL` sans HTTPS ou avec un chemin |
| L'application ne trouve pas le serveur | `/.well-known/oauth-protected-resource/mcp` ne répond pas depuis internet, ou `BASE_URL` diffère de l'adresse saisie |
| Claude en ligne échoue par moments | Il manque une des deux plages d'Anthropic dans NPM ou CrowdSec |
| « Votre compte n'a pas le droit d'autoriser une application » | Colonne MCP de la page Utilisateurs |
| « Demande indisponible » | La demande dure dix minutes : recommencer depuis l'application |
| Un outil manque dans l'application | Son droit n'est pas accordé : **Modifier les droits** sur l'accès. Si le droit y est, ouvrir une nouvelle conversation |
| « this client is not registered » | L'enregistrement a été oublié : retirer le serveur de l'application, puis l'ajouter de nouveau |
| « this client is not accepted » | `MCP_CLIENT_IDS` limite les applications acceptées |

Pour vérifier la publication :

```bash
curl -i -X POST https://serversupervisor.exemple.fr/mcp      # 401 avec WWW-Authenticate
curl https://serversupervisor.exemple.fr/.well-known/oauth-authorization-server
```
