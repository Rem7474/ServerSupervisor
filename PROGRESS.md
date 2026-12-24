# Inventaire des versions et serveur MCP : avancement

Branche `feat/inventory-mcp`, empilée sur la PR #592 (`feat/security-follow-ups`). Un commit par lot.

## Fait

- **Lot 0, sécurité** : proxys de confiance réellement appliqués (`TRUSTED_PROXIES`), corps des requêtes borné (413), variables des tâches limitées à `SS_*` côté serveur et agent, projet et dossier compose contrôlés par l'agent, sorties de commandes bornées, identifiants masqués dans les URL et arguments déjà collectés.
- **Lot 1, réception** : migration 113, jetons `ssi_` (hachés, un actif par machine, blocage après révocation), `POST /api/agent/inventory` et `/token`, historique des changements (400 jours), états, lecture sous `/api/v1/inventory` limitée aux hôtes visibles et fermée aux clés API personnelles.
- **Lot 2, collecte** : `agent/internal/inventory` (système, noyau, paquets, mises à jour de sécurité, Docker, conteneurs, NPM, Nextcloud), mode `inventory_only`, paquets des nœuds Proxmox par l'API. Vérifié dans Ubuntu 22.04 et 24.04 avec Docker : mêmes nombres que `apt` et `dpkg`, aucune variable d'environnement en base.
- **Lot 3, interface** : page `/inventory` (onglets Machines, Changements, Agents), page d'une machine sans fiche hôte `/inventory/:id`, onglet Inventaire de la fiche hôte. Captures ordinateur et téléphone vérifiées ; un nom contenant du HTML s'affiche en texte.

## Reste

- Lot 4 : OAuth (prototype zitadel/oidc d'abord, migration 114).
- Lot 5 : `/mcp` et ses quatre outils.
- Lot 6 : essais de bout en bout et README.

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
| Activation | `/mcp` et `/oauth` désactivés par défaut. |

## Signalé, non corrigé

- Une session reste valable jusqu'à 24 h après un changement de rôle.
- La connexion SSO ne demande pas la MFA locale.
- `X-Request-ID` est repris tel quel de l'appelant.
- Le masquage repose sur des formes reconnaissables : un secret sans forme particulière (`redis-cli -a motdepasse`) reste visible.
