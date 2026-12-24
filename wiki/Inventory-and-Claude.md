# Inventaire des versions et accès de Claude

Les agents relèvent les versions installées (système, paquets, Docker,
conteneurs, quelques applications). ServerSupervisor les affiche dans
**Parc → Inventaire** et peut les donner à Claude, en lecture seule, par un
connecteur protégé par OAuth.

L'inventaire est toujours actif. L'accès de Claude est **désactivé par défaut**.

## 1. Agents

| Machine | Réglage dans `agent.yaml` |
|---|---|
| Hôte ou LXC Ubuntu/Debian | Rien à faire : `collect_inventory: true` est la valeur par défaut |
| Hôte de Nginx Proxy Manager ou de Nextcloud | `inventory_app_probes: true`, pour lire la version de nginx et des applications Nextcloud dans leurs conteneurs |
| Machine qui n'envoie que son inventaire (Proxmox Backup Server) | `inventory_only: true` et `inventory_token` |
| Nœud Proxmox VE | Aucun agent : les versions viennent de la connexion Proxmox existante |

Un agent plus ancien continue de fonctionner, mais sa machine reste
« jamais relevée » : il faut le mettre à jour (page de l'hôte, ou script
d'installation).

Pour Proxmox Backup Server :

1. **Inventaire → Agents → Ajouter une machine**, puis copier le jeton, affiché
   une seule fois.
2. Sur la machine, installer le binaire et écrire
   `/etc/serversupervisor/agent.yaml` :

   ```yaml
   server_url: "https://serversupervisor.exemple.fr"
   inventory_only: true
   inventory_token: "ssi_…"
   ```

3. Démarrer le service : `sudo systemctl enable --now serversupervisor-agent`.

L'agent envoie un relevé au démarrage puis toutes les six heures. Son jeton ne
permet que cela, et se révoque dans **Inventaire → Agents**.

**Ce qui n'est jamais lu** : variables d'environnement, fichiers `.env`,
fichiers compose, secrets.

### Lire les états

| État | Signification |
|---|---|
| À jour | Tout a été relevé depuis moins de 24 h |
| Incomplet | Une partie n'a pas pu être lue : sa version est « inconnue » |
| Périmé | Un relevé a plus de 24 h |
| Muet | Aucun contact depuis 24 h |
| Jamais relevé | Aucun relevé reçu |

« À jour » parle du relevé, pas de la machine : les mises à jour de sécurité en
attente sont affichées à part.

## 2. Activer l'accès de Claude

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

### Remplacer la clé

Copier la clé actuelle dans `OAUTH_TOKEN_KEY_PREVIOUS`, en mettre une nouvelle
dans `OAUTH_TOKEN_KEY`, redémarrer. Les accès en cours continuent. Retirer
l'ancienne après 45 jours. En cas de fuite, ne pas remplir
`OAUTH_TOKEN_KEY_PREVIOUS` : tous les accès s'arrêtent aussitôt.

## 3. Reverse proxy (Nginx Proxy Manager)

Créer un **Proxy Host** vers ServerSupervisor : certificat valide, **Force SSL**
et **Websockets Support** activés.

Trois chemins sont appelés par les serveurs d'Anthropic. Le reste (interface,
`/oauth/authorize`, agents) vient de votre navigateur et de vos machines, et n'a
pas besoin d'être public.

| Chemin | Appelé par |
|---|---|
| `/mcp`, `/oauth/token`, `/.well-known/oauth-*` | Anthropic ; votre poste avec Claude Code |
| `/oauth/authorize` et l'interface | Votre navigateur |
| `/api/agent/*` | Vos agents |

Pour limiter ces chemins à Anthropic et au réseau local, dans l'onglet
**Advanced** du Proxy Host :

```nginx
location ~ ^/(mcp|oauth/token|\.well-known/oauth-(protected-resource(/mcp)?|authorization-server))$ {
    allow 160.79.104.0/21;   # Anthropic
    allow 153.61.208.0/20;   # Anthropic
    allow 192.168.1.0/24;    # réseau local, pour Claude Code
    deny all;
    include conf.d/include/proxy.conf;
}
```

La plage `160.79.104.0/21` ne suffit pas : Anthropic sort aussi par
`153.61.208.0/20`. La liste à jour est sur
[la page des adresses d'Anthropic](https://platform.claude.com/docs/en/api/ip-addresses).

Le reste du site peut alors être réservé au réseau local ou au VPN avec une
**Access List** NPM. Autoriser Claude se fait dans ce cas depuis ce réseau.

### CrowdSec

Pour qu'une décision ne bloque pas Claude, sur la machine qui porte l'API locale
de CrowdSec :

```bash
cscli allowlists create anthropic -d "Sorties d'Anthropic"
cscli allowlists add anthropic 160.79.104.0/21 153.61.208.0/20
cscli decisions list --range 160.79.104.0/21   # une décision déjà prise ?
```

L'exception vaut pour toutes les pages et tous les sites protégés par ce
CrowdSec, pas seulement pour `/mcp`.

## 4. Donner le droit à un compte

1. **Utilisateurs** : activer « Peut autoriser » dans la colonne Claude. Aucun
   compte n'a ce droit au départ, pas même un administrateur.
2. Avec ce compte, activer la double authentification (**Mon compte**). Elle est
   exigée au moment d'autoriser.

Claude voit les machines que ce compte voit, ni plus ni moins. Un compte limité
à quelques hôtes ne lui montre que ceux-là, et ni les nœuds Proxmox, ni les
machines qui n'envoient que leur inventaire.

## 5. Connecter Claude

L'adresse du connecteur est affichée dans **Sécurité → Accès de Claude** :
`https://serversupervisor.exemple.fr/mcp`.

**Claude (web, bureau, mobile)**

1. Ouvrir [la page des connecteurs](https://claude.ai/customize/connectors), puis
   **+ Add → Add custom connector**.
2. Coller l'adresse et continuer. Si la méthode de connexion est demandée,
   choisir OAuth et **Claude's OAuth client (CIMD)**.
3. Ajouter, puis se connecter : ServerSupervisor demande le mot de passe et le
   second facteur, puis affiche le client, la destination de la réponse et le
   droit demandé.

**Claude Code**

```bash
claude mcp add --transport http serversupervisor https://serversupervisor.exemple.fr/mcp
```

Puis `/mcp` dans Claude Code pour se connecter.

N'acceptez la demande que si vous venez de la lancer vous-même. Un lien
d'autorisation reçu de quelqu'un d'autre donnerait l'accès à son Claude.

### Durée

- L'accès se renouvelle seul tant que Claude s'en sert au moins une fois tous les
  45 jours. Une tâche hebdomadaire continue donc sans reconnexion.
- Au bout de 12 mois, il faut autoriser de nouveau. Une notification prévient
  avant l'échéance.

### Couper l'accès

**Sécurité → Accès de Claude → Couper l'accès**, avec effet immédiat. Retirer le
droit au compte, changer son mot de passe, révoquer ses sessions ou le supprimer
coupe aussi ses accès. La présentation d'un jeton de renouvellement déjà utilisé
coupe l'accès concerné et envoie une notification.

## 6. Ce que Claude peut demander

| Outil | Réponse |
|---|---|
| `list_hosts` | Machines, système, noyau, redémarrage requis, mises à jour de sécurité, état du relevé |
| `get_host_inventory` | Tout ce qui est installé sur une machine |
| `search_component` | Un composant sur toutes les machines, **et celles où son absence ne peut pas être affirmée** |
| `list_changes` | Changements de version depuis une date (7 derniers jours par défaut) |

Exemple de consigne pour une veille hebdomadaire :

> Avec le connecteur ServerSupervisor, relève les versions installées. Une version
> nulle est inconnue : signale-la au lieu de conclure. Pour chaque faille, vérifie
> la version avec `search_component` et cite la date du relevé. Liste à part les
> machines qui ne sont pas « current ».

À savoir :

- Le nginx de Nginx Proxy Manager est listé sous son nom, `openresty` : la version
  `1.27.1.2` contient nginx `1.27.1`.
- Ubuntu et Debian corrigent les failles sans changer le numéro de version amont :
  `3.0.2-0ubuntu1.18` peut être corrigé alors que « 3.0.2 » est annoncé
  vulnérable. Comparer à l'avis de la distribution.
- Un conteneur sans version lisible reste « inconnu ». Son tag n'est pas une
  version ; son digest identifie l'image exacte.

## 7. Dépannage

| Symptôme | Cause probable |
|---|---|
| Le serveur ne démarre pas | `OAUTH_TOKEN_KEY` trop courte, ou `BASE_URL` sans HTTPS ou avec un chemin |
| Claude ne trouve pas le serveur | `/.well-known/oauth-protected-resource/mcp` ne répond pas depuis internet, ou `BASE_URL` diffère de l'adresse saisie |
| Le connecteur échoue par moments | Il manque une des deux plages d'Anthropic dans NPM ou CrowdSec |
| « Votre compte n'a pas le droit d'autoriser Claude » | Colonne Claude de la page Utilisateurs |
| « Demande indisponible » | La demande dure dix minutes : recommencer depuis Claude |
| Une machine reste « jamais relevée » | Agent trop ancien, ou jeton révoqué dans Inventaire → Agents |

Pour vérifier la publication :

```bash
curl -i -X POST https://serversupervisor.exemple.fr/mcp      # 401 avec WWW-Authenticate
curl https://serversupervisor.exemple.fr/.well-known/oauth-authorization-server
```
