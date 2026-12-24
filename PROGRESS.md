# Inventaire des versions et serveur MCP : avancement

Branche `feat/inventory-mcp`, empilée sur la PR #592 (`feat/security-follow-ups`). Un commit par lot.

## Fait

- **Lot 0, sécurité** : proxys de confiance réellement appliqués (`TRUSTED_PROXIES`), corps des requêtes borné (413), variables des tâches limitées à `SS_*` côté serveur et agent, projet et dossier compose contrôlés par l'agent, sorties de commandes bornées, identifiants masqués dans les URL et arguments déjà collectés.
- **Lot 1, réception** : migration 113, jetons `ssi_` (hachés, un actif par machine, blocage après révocation), `POST /api/agent/inventory` et `/token`, historique des changements (400 jours), états, lecture sous `/api/v1/inventory` limitée aux hôtes visibles et fermée aux clés API personnelles.
- **Lot 2, collecte** : `agent/internal/inventory` (système, noyau, paquets, mises à jour de sécurité, Docker, conteneurs, NPM, Nextcloud), mode `inventory_only`, paquets des nœuds Proxmox par l'API. Vérifié dans Ubuntu 22.04 et 24.04 avec Docker : mêmes nombres que `apt` et `dpkg`, aucune variable d'environnement en base.
- **Lot 3, interface** : page `/inventory` (onglets Machines, Changements, Agents), page d'une machine sans fiche hôte `/inventory/:id`, onglet Inventaire de la fiche hôte. Captures ordinateur et téléphone vérifiées ; un nom contenant du HTML s'affiche en texte.
- **Lot 4, OAuth** : migration 114, `internal/services/oauth` (métadonnées, `/oauth/authorize`, `/oauth/token`, documents des clients, rotation), droit par compte (`PUT /users/:id/mcp-access`), page de consentement `/oauth/consent`, page `/claude-access`, colonne « Claude » des utilisateurs. Vérifié dans un navigateur avec le document publié par Claude Code : connexion, second facteur, consentement, échange du code (74 ms).
- **Lot 5, MCP** : `internal/mcpserver`, `/mcp` sans état avec le SDK officiel v1.9.1 et quatre outils en lecture seule. Tous les jetons qui ne sont pas ceux de Claude y sont refusés, et le sien n'ouvre rien d'autre. Relevés réels d'Ubuntu 22.04 et 24.04 lus par les outils.

- **Lot 6, bout en bout et documentation** : guide `wiki/Inventory-and-Claude.md`, README, `CLAUDE.md`. Parcours OAuth complet avec MCP Inspector 2.20 (mode terminal, document publié de Claude Code), appel d'outil, révocation immédiate. Restriction de `/mcp` essayée dans un vrai Nginx Proxy Manager. Relevés Ubuntu 22.04 et 24.04 visibles dans l'interface et par les outils.

## Reste

- Fusion de la PR #592, sur laquelle cette branche est empilée, puis PR de cette branche vers `dev`.
- Mise en service : mise à jour du serveur et des agents, `TRUSTED_PROXIES`, `MCP_ENABLED`, connecteur dans Claude.

## Non testé

- Le vrai Claude (web, bureau, mobile, Claude Code) : il faut l'adresse publique.
- Une tâche Claude planifiée avec ce connecteur, et le renouvellement d'une semaine sur l'autre avec Claude.
- L'exception CrowdSec : commandes reprises de la documentation, non exécutées.
- Un vrai Proxmox VE et un vrai Proxmox Backup Server ; Nextcloud AIO (l'essai utilise l'image officielle `nextcloud`).
- La clé de sécurité au consentement dans un navigateur (tests automatiques seulement).

## Décisions

| Sujet | Décision |
|---|---|
| Bibliothèque OAuth | `github.com/zitadel/oidc/v3` ; CIMD, `resource`, PKCE strict, redirection stricte, rotation et réutilisation sont écrits ici. Si le prototype échoue, demander avant d'en changer. |
| Cibles | Table `inventory_targets` plutôt qu'une colonne `hosts.inventory_only` : une machine qui n'envoie que son inventaire (PBS) ne déclenche pas d'alerte « hors ligne ». |
| Jetons de rafraîchissement | 45 jours glissants, 12 mois au plus, tolérance de 30 s si le jeton suivant n'a pas servi. |
| Restriction réseau | Gérée par le proxy de l'exploitant ; le README la décrit. |
| Label OCI hérité | Une image construite sur `ubuntu` hérite de son label de version : dans ce cas la version est « inconnue », pas celle d'Ubuntu. |
| Redémarrage requis | Sans outil qui crée `/run/reboot-required`, la section est « sans objet », pas « non ». |
| Clés API personnelles | L'inventaire leur est fermé, comme les règles de pare-feu. |
| Jetons | Opaques et enregistrés sous forme d'empreinte HMAC-SHA256 avec `OAUTH_TOKEN_KEY`, hors base et hors dépôt. Il n'y a donc pas de clé de signature. `OAUTH_TOKEN_KEY_PREVIOUS` reste acceptée pendant un remplacement. |
| Paramètre `resource` | Exigé sur `/oauth/authorize` ; facultatif sur `/oauth/token`, mais il doit alors correspondre. |
| Code mal utilisé | Un mauvais PKCE, client ou redirection consomme le code. Un code rejoué coupe l'accès. |
| Redirections | Même hôte que le document du client, ou boucle locale (port libre). Comparaison exacte. Avant qu'une redirection soit validée, une erreur s'affiche et ne redirige jamais. |
| Fin d'un accès | Droit retiré, mot de passe changé, sessions révoquées ou compte supprimé : les accès sont coupés. |
| Second facteur | Redemandé au consentement. Un refus donne 400 ou 429, pas 401, qui déconnecterait l'interface. |
| Retour après connexion | Seule la page de consentement est acceptée comme destination. |
| Serveur MCP | Un serveur par requête, construit avec les hôtes visibles du compte : aucun outil ne peut répondre avec les droits d'un autre. |
| Réponses MCP | JSON compact, donné une seule fois (pas de `structuredContent`). Au-delà de 40 000 caractères, la page est raccourcie et le curseur reprend où elle s'arrête. |
| Lots JSON-RPC | Refusés : un seul appel contournerait la limite de débit. |
| nginx de NPM | Listé sous son vrai nom, `openresty` ; la description de l'outil dit de chercher les deux. |
| Mises à jour en attente | Pour Claude, `version` est toujours la version installée ; celle du correctif est dans `available_version`. |
| Plages d'Anthropic | `160.79.104.0/21` et `153.61.208.0/20`, d'après la page publiée par Anthropic. |
| Activation | `/mcp` et `/oauth` désactivés par défaut. |

## Signalé, non corrigé

- Une session reste valable jusqu'à 24 h après un changement de rôle.
- La connexion SSO ne demande pas la MFA locale.
- `X-Request-ID` est repris tel quel de l'appelant.
- Le masquage repose sur des formes reconnaissables : un secret sans forme particulière (`redis-cli -a motdepasse`) reste visible.
- Une session ouverte suffit pour ajouter un second facteur à un compte qui n'en a pas.
- Rien ne peut empêcher techniquement quelqu'un d'envoyer son propre lien d'autorisation : la page de consentement le dit.
