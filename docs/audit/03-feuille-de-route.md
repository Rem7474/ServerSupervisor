# Audit frontend, étape 2 : feuille de route

Statut : **validée**. Elle applique [l'architecture cible](02-architecture-cible.md) et traite les problèmes de [l'état des lieux](01-etat-des-lieux.md).

## Synthèse

**13 lots, numérotés de 0 à 12 ; le lot 1 se fait en deux parties. L'application est livrable après chacun.** Le plan peut s'arrêter à tout moment sans laisser l'application cassée.

| Lot | Contenu | Priorité | Taille | Risque | Problèmes |
|---|---|---|---|---|---|
| 0 | Correctifs urgents et banc d'essai | Immédiate | M | Faible | P1, P2, P11, P17, P18, P19 |
| 1A | Droits : contrat du serveur et `can()` | Haute | M | Moyen | P3 |
| 1B | Cloisonnement des lectures par hôte, côté serveur | Immédiate si des comptes sont limités par hôte, haute sinon | L | Élevé | P3 |
| 2 | **Pilote : socle et module Inventaire** | Haute | M | Moyen | P7, P8 |
| 3 | Menu, coquille et page Hôtes | Haute | L | Moyen | P4, P5, P8, P9, P10, P12, P13, P15, P21, P23 |
| 4 | Conteneurs | Haute | M | Moyen | P5, P6, P8, P14, P18 |
| 5 | Fiche hôte | Haute | L | Élevé | P5, P6, P8, P9, P21, P22 |
| 6 | Mises à jour et suivi de versions | Moyenne | M | Moyen | P5, P6 |
| 7 | Automatisation | Moyenne | L | Moyen | P5, P6, P9 |
| 8 | Proxmox | Moyenne | L | Élevé | P5, P6, P9, P18 |
| 9 | Services : disponibilité, NPM, trafic | Moyenne | M | Moyen | P5, P6, P9 |
| 10 | Sécurité et topologie | Moyenne | L | Moyen | P5, P6, P9, P14 |
| 11 | Alertes, logs, administration, compte, graphiques | Moyenne | L | Moyen | P5, P6, P9, P16 |
| 12 | Clôture | Basse | S | Faible | P3, P5, P6, P7, P8, P15, P20 |

P7, P8, P15 et P20 avancent aussi à chaque module repris (lots 3 à 11) ; le tableau de couverture, plus bas, dit quel lot ferme chaque problème.

**Taille** : S, 1 à 2 PR ; M, 3 à 5 ; L, 6 ou plus. C'est un ordre de grandeur relatif, pas une durée.

```mermaid
flowchart LR
  L0[0 Correctifs et banc d'essai] --> L1A[1A Droits et can]
  L0 --> L1B[1B Cloisonnement serveur]
  L1A --> L2[2 Pilote Inventaire]
  L2 --> L3[3 Menu et Hôtes]
  L3 --> L4[4 Conteneurs]
  L4 --> L5[5 Fiche hôte]
  L4 --> L6[6 Mises à jour]
  L4 --> L7[7 Automatisation]
  L4 --> L8[8 Proxmox]
  L4 --> L9[9 Services]
  L4 --> L10[10 Sécurité]
  L4 --> L11[11 Alertes et reste]
  L5 & L6 & L7 & L8 & L9 & L10 & L11 & L1B --> L12[12 Clôture]
```

Les lots 6 à 11 sont indépendants entre eux : leur ordre peut suivre vos besoins. Le lot 1B ne touche que le serveur : il avance en parallèle de tout le reste.

## Règles communes

- **Cohabitation.** Le registre accepte les routes et menus actuels tels quels. Un module non migré continue de fonctionner sans changement.
- **Une PR déplace ou modifie, jamais les deux.** Le déplacement se relit vite, le changement se relit vraiment.
- **Un déplacement met à jour les listes de chemins** : exceptions `any` d'`eslint.config.js`, 12 fichiers de `.stylelintrc.js`, `.github/labeler.yml:54-55` (déjà faux en partie). Sinon une règle cesse de s'appliquer sans prévenir.
- **Les PR visent `dev`**, avec des captures avant et après en 1440 et 390 px pour tout changement visible.
- **Un lot est fini quand** ses critères sont remplis et que typecheck, lints, tests unitaires, tests navigateur et build passent.
- **Retour arrière** : annuler la PR. Aucun lot frontend ne change la base de données.
- **Mesure de référence** : l'annexe B de l'état des lieux.

## Lot 0. Correctifs urgents

**Contenu**

1. Recréer la page quand l'identifiant de la route change, sans la recréer pour un simple changement d'onglet. Corriger le titre de la fiche inventaire.
2. Topologie : n'enregistrer qu'après une modification de l'utilisateur, et jamais si la lecture a échoué.
3. Confirmer le redémarrage et le rechargement d'un service Proxmox, en nommant le service et le nœud.
4. Ouvrir les pages en haut, avec retour à la position précédente.
5. Ne lancer ni notifications ni temps réel privé sur `/status`.
6. Afficher la version du produit en pied de page. `release.yml` et le Dockerfile doivent la transmettre à la construction du frontend.
7. **Banc d'essai de bout en bout** : `docker-compose.demo.yml`, les données de démonstration et Playwright, sur le modèle de `frontend/scripts/capture-screenshots.mjs`. Les tests navigateur actuels sont 6 fichiers sur les graphiques : aucun ne parcourt l'application. Les critères des lots suivants en dépendent.

**Risque** : la recréation de page peut fermer une console ouverte ou relancer des requêtes. À vérifier sur les fiches hôte et Proxmox.

**Fini quand**

- Un test navigateur passe d'une fiche à une autre pour les 9 types de fiches. Titre, contenu et cible de l'action correspondent à l'URL.
- Ouvrir `/network` 3 fois n'envoie aucun `PUT` et n'ajoute aucune ligne d'audit.
- Après une lecture en échec, aucune configuration n'est envoyée.
- `/status` envoie 1 requête, connecté ou non.
- Le banc d'essai tourne en CI et ouvre les 37 routes en administrateur, opérateur et lecteur.

## Lot 1. Droits et cloisonnement

Deux parties indépendantes. **1A précède le pilote**, car tous les modules utilisent `can()`. **1B** est un travail de serveur, sans effet sur la structure du frontend.

### 1A. Contrat et `can()`

**Contenu**

1. **Serveur** : renvoyer avec le profil la liste des actions permises et les droits par hôte.
2. **Front** : `shared/auth` avec `can()`, page « accès refusé », bannière 403 réservée aux actions.
3. **Écrans fautifs de P3** : commandes interdites masquées, lectures interdites non lancées.
4. **Déconnexion** : vider le cache du service worker.
5. Règle ESLint contre `auth.role`, `isAdmin`, `isOperator` et `canManage`. Elle s'applique à tout le code, sans exception (123 lignes avant le lot).

**Risque** : un droit mal déclaré cache un bouton utile. Le serveur reste seul juge ; un test compare sa liste d'actions à ses propres refus.

**Fini quand**

- Le parcours en lecteur et en opérateur ne produit **aucune réponse 403** ni bannière.
- Aucune commande réservée à l'administrateur n'est active en lecteur : 0 interrupteur sur `/npm` (19 aujourd'hui), 0 champ dans la configuration réseau (356).
- Après une déconnexion, le cache du navigateur ne contient aucune réponse `/api/`.

### 1B. Cloisonnement par hôte

**Contenu**

1. **Lectures** : limiter aux hôtes permis `/hosts`, `/docker/containers`, `/scheduled-tasks` et les sous-routes d'hôte listées en P3.
2. **Temps réel** : refuser `ws/hosts/:id` pour un hôte interdit. Filtrer `dashboard`, `docker`, `apt` et `network` selon le compte.
3. **Classer les autres routes qui peuvent porter des données d'hôte.** Leur filtrage interne n'a pas été vérifié :
   - parc : `/docker/compose`, `/apt/summary`, `/metrics/summary`, `/dashboard/init`, `/network`, `/network/topology`, `/network/ip-inventory` ;
   - hôte : `/hosts/:id/custom-tasks`, `/tasks-yaml`, `/hosts/:id/proxmox-*`, `/backup/runs/:runId`, `/audit/logs/host/:host_id` ;
   - alertes et suivi : `/alerts/incidents`, `/maintenance-windows`, `/release-trackers/*-containers` ;
   - temps réel : `ws/commands/stream/:id`, `ws/notifications`.

**Risques** : le Dashboard et ses compteurs sont calculés pour tout le parc et mis en cache. Un filtre oublié laisse fuir des données ; un filtre trop large vide des écrans. Les écritures n'ont pas été auditées : elles sont à tester aussi.

**Fini quand** : un test serveur parcourt toutes les routes et tous les canaux avec un compte limité à un hôte, et aucun ne renvoie les données d'un autre. Une nouvelle route non classée le fait échouer, comme le test existant sur les clés d'API.

**Limite retenue** : un compte limité à certains hôtes garde l'accès aux données communes de l'infrastructure, qui ne sont pas rattachées à un hôte supervisé : cluster Proxmox, NPM, sondes, certificats, politique réseau. Les fermer est un choix de produit, pas une fuite. Le plan du réseau décrit tout le parc et s'enregistre d'un bloc : ces comptes le lisent filtré et ne peuvent pas l'enregistrer.

## Lot 2. Pilote : socle et module Inventaire

**Pourquoi Inventaire ?** Il est récent, petit et peu risqué, surtout en lecture. Il couvre pourtant presque tout le modèle : liste, fiche, onglet d'hôte, onglet réservé à l'administrateur, traductions. **Il ne couvre ni le temps réel ni la recherche**, où il n'a que son entrée de menu : le lot 4 essaie le premier, le pilote ajoute la seconde. On dispose aussi d'une mesure de départ : 20 fichiers modifiés.

**Écarté comme pilote** : Docker, plus utile mais trop risqué pour tester en même temps la structure, le temps réel et les actions. Il vient juste après.

**Contenu**

1. Registre, manifeste, règle ESLint de dépendances. Traductions dans le module, assemblées dans un seul fichier par langue. À adapter : `test/setup.ts`, `locales.spec.ts`, le contrôle i18n, `wiki/Internationalization.md` et `CONTRIBUTING.md:26`.
2. Cache commun, avec mesure du poids ajouté, vidé à la déconnexion.
3. Déplacement d'Inventaire dans `modules/inventory`, sans changement visible.
4. Passage au cache, à `PageLayout`, puis premier onglet d'hôte fourni par un module et recherche des machines inventoriées.
5. Ajout des règles à `frontend/CLAUDE.md` et remplacement de celles qu'elles contredisent (cible, section 8).

**Risques** : modèle trop abstrait, ou bibliothèque de cache trop lourde. On n'écrit que les points d'extension qu'Inventaire utilise ; les autres arrivent avec le module qui en a besoin.

**Fini quand**

- Supprimer le dossier `modules/inventory` laisse un typecheck et un build réussis, et l'application démarre sans cette fonction.
- Un module d'essai ajouté dans un test apparaît dans le menu, les routes et la fiche hôte **sans modifier un autre fichier**.
- `/inventory`, sa fiche et son onglet d'hôte gardent le même contenu et les mêmes actions que les captures de référence. La PR de déplacement seule n'y change rien.
- Naviguer entre liste et fiche ne refait pas une requête encore récente. Changer de compte ne montre aucune donnée du précédent.
- Les deux tests Go qui lisent les traductions s'exécutent, sans être sautés.
- **Mesures du pilote.**
  - Cache commun : +8,7 Ko compressés au démarrage (207,9 → 216,6 Ko), TanStack Query compris. Registre et traductions assemblées : +1 Ko.
  - Aller-retour entre liste et fiche : aucune requête répétée. La recherche réutilise la liste déjà lue.
  - Fichiers modifiés hors du dossier pour retirer ou ajouter Inventaire : aucun.
  - La déconnexion recharge la page : les stores non migrés gardaient eux aussi les données du compte précédent.
  - Restent dans `components/`, `composables/` et `utils/` : les composants génériques qu'Inventaire utilise. Ils rejoignent `shared/` au fil des lots.
- **Point d'arrêt : vous jugez le pilote avant la suite.** Le modèle ou le cache peut encore être changé à faible coût.

## Lot 3. Menu, coquille et page Hôtes

**Contenu**

1. 11 entrées, onglets de section, noms uniques, titre du navigateur, page « introuvable ».
2. Page `/hosts` : liste, filtres et actions groupées, sorties du Dashboard. L'accueil garde l'attention et les résumés. Les liens qui visaient la liste sur `/` mènent à `/hosts` : point d'attention du serveur (avec son test), `/?status=`, suppression et ajout d'hôte.
3. `/release-trackers` et `/commands`, avec redirection des anciens onglets et les accès prévus par la cible.
4. Mobile : barres haute et basse fixes. `DataList`, essayé sur la liste des hôtes.
5. `App.vue` découpé, erreurs isolées, session prolongée, pastille « hors ligne » alimentée partout.
6. Le script des captures de version couvre `/hosts` et `/commands`. Le point 9 des exclusions de `ROADMAP.md` est retiré.

**Risques** : habitudes bousculées, liens cassés, boucle de renouvellement de session. Les liens produits par le serveur sont listés dans un test.

**Fini quand**

- Le menu a 11 entrées au plus et tient sans défiler en 1440 × 900.
- Un test ouvre les 37 adresses d'origine, celles écrites par le serveur et par l'application installée, et les anciens `?tab=` de `/alerts`, `/git-webhooks` et `/audit`, dans chaque rôle. Chacune mène au bon écran.
- Chaque page allume son entrée et porte le même nom dans son onglet de section, son titre, la recherche et l'onglet du navigateur.
- À 390 px, le menu et la recherche sont accessibles après défilement, et la liste des hôtes ne défile pas latéralement.
- Un jeton expiré se renouvelle sans déconnexion ; une session révoquée déconnecte.

## Lot 4. Conteneurs

**Contenu** : module `docker`, premier canal temps réel branché sur le cache, `ActionButton`, `SeverityBadge`, `FormDialog`, même liste pour `/docker` et l'onglet d'hôte.

**Risque** : 52 conteneurs mis à jour en direct, avec des actions en cours. Les tests actuels sont conservés.

**Fini quand** : une seule implémentation de la liste ; aucun défilement latéral à 390 px (1 241 aujourd'hui) ; aucune cible de moins de 32 px (47) ; onglet et filtres dans l'URL ; une coupure puis reprise du réseau remet l'écran à jour.

## Lot 5. Fiche hôte

**Contenu** : `EntityPage` et 10 onglets fournis par les modules, alias des anciennes clés, sauvegardes et activité. Les modules non migrés fournissent leur onglet actuel tel quel.

**Risque** : l'écran le plus riche de l'application. Une PR par onglet.

**Fini quand** : `HostDetailView` et son composable font moins de 300 lignes chacun (906 et 744) ; ouvrir la fiche lance 10 requêtes au plus (20), les autres partant à l'ouverture de l'onglet ; tous les anciens `?tab=` fonctionnent ; aucun `any` ; 0 débordement à 390 px (482 et 412).

## Lot 6. Mises à jour et suivi de versions

**Contenu** : modules `apt` et `releases`. Une seule liste de suivis, à la place des versions de `/alerts`, `/git-webhooks` et du Dashboard.

**Risque** : un suivi peut déclencher un déploiement. Le lancement reste testé avant et après.

**Fini quand** : un seul composant de liste et un seul formulaire de suivi ; APT utilisable à 390 px avec 50 éléments au plus par page ; même tâche APT possible depuis la section et depuis l'hôte, avec le même code.

## Lot 7. Automatisation

**Contenu** : modules `tasks`, `runbooks`, `git-webhooks`, page Commandes. Une seule liste et un seul formulaire de tâches, avec l'hôte comme filtre.

**Risque** : une tâche modifiée par erreur s'exécute sans témoin. Le contenu envoyé au serveur est comparé avant et après.

**Fini quand** : `HostTasksTab` et `GlobalScheduledTasksView` partagent liste et formulaire ; un seul historique des commandes, filtré par hôte ou par compte ; aucun fichier de plus de 400 lignes.

## Lot 8. Proxmox

**Contenu** : module `proxmox`, 5 onglets de nœud, fiches sur `EntityPage`, onglets de pare-feu fournis par leur module.

**Risque** : actions sur de vraies machines, non testables sans nœud. **Il faut un nœud de test ou votre vérification manuelle** des consoles VNC et terminal, des services et de la migration.

**Fini quand** : toute action nomme sa cible et vise l'identifiant affiché ; `ProxmoxNodeView` et son composable font moins de 300 lignes chacun (812 et 665) ; les 10 anciens `?tab=` de nœud fonctionnent ; liste sans défilement latéral à 390 px (1 072).

## Lot 9. Services

**Contenu** : modules `monitoring`, `status-page`, `npm`, `web-traffic`. Un service publié a une fiche de référence, `/monitoring/host/:id` ; NPM et l'exposition y renvoient.

**Risque** : `/traffic` et `/security/threats` partagent leur cadre et leurs filtres.

**Fini quand** : aucun défilement latéral à 390 px (1 177 et 725) ; les fenêtres IP et domaine s'ouvrent par un paramètre d'adresse, en plein écran sur mobile ; aucune cible de moins de 32 px dans NPM (27 sur 34).

## Lot 10. Sécurité et topologie

**Contenu** : modules `security`, `exposure`, `pve-firewall`, `network-policy`, `topology`. Une seule échelle de gravité. Configuration réseau par hôte plutôt qu'un formulaire de 414 éléments.

**Risque** : la configuration réseau est un seul objet envoyé en entier. Deux personnes peuvent s'écraser. Le détecter demande une modification du serveur.

**Fini quand** : une même gravité a la même couleur sur les 5 écrans ; un enregistrement concurrent est détecté ou le risque est explicitement accepté ; la légende ne couvre plus le graphe à 390 px ; les onglets sont dans l'URL.

## Lot 11. Alertes, logs, administration, compte et graphiques

**Contenu** : modules restants. Paramètres avancés en sections repliées avec recherche. Logs paginés. Formulaire d'alerte par source. Bibliothèque de graphiques chargée une seule fois, après le contenu.

**Risque** : un réglage mal transmis peut toucher le serveur. Les valeurs envoyées sont comparées avant et après.

**Fini quand** : `/logs` et Paramètres avancés font moins de 5 000 px à 390 px (72 967 et 13 072), ce qui impose 30 lignes de journal par page environ, une ligne occupant 146 px aujourd'hui ; boutons du formulaire d'alerte toujours visibles ; 0,9 Mo de JavaScript au plus avant l'affichage des graphiques (1,5 à 1,8).

## Lot 12. Clôture

**Contenu** : suppression de `api/index.ts`, des stores remplacés et du code inutilisé. Règles de dépendances et de droits appliquées partout. Tests automatiques à 390 px. Documentation à jour.

**Fini quand** : plus de code applicatif dans les anciens dossiers ; plus aucun test de rôle hors de `shared/auth` ; 0 méthode d'API sans appelant (18) ; un parcours automatique de toutes les routes vérifie l'absence de défilement latéral, de 403 et d'erreur ; chaque nom de page est unique.

## Couverture des problèmes

| Problème | Gravité | Lot qui le ferme | Contributions |
|---|---|---|---|
| P1 Mauvaise fiche | Critique | 0 | 5, 8 |
| P2 Écriture à l'ouverture | Majeure | 0 | 10 |
| P3 Droits | Majeure | 12 | 1A et 1B pour l'essentiel, puis chaque module |
| P4 Navigation | Majeure | 3 | |
| P5 Mobile | Majeure | 12 | 3 à 11, un module à la fois |
| P6 Doublons | Majeure | 12 | 4 à 11 |
| P7 Ajout d'un module | Majeure | 12 | 2 pour le modèle, 3 à 11 |
| P8 Données | Majeure | 12 | 2 à 11 |
| P9 Gros fichiers | Majeure | 11 | 3, 5, 7 à 10 |
| P10, P12, P13, P23 | Moyenne ou mineure | 3 | |
| P11, P17, P19 | Moyenne ou mineure | 0 | |
| P14 Gravités | Moyenne | 10 | 4 |
| P15 Cadre des pages | Moyenne | 12 | 2 à 11 |
| P16 Poids | Moyenne | 11 | |
| P18 Confirmation | Moyenne | 0 | 4, 8 |
| P20 Code inutilisé | Mineure | 12 | chaque lot |
| P21, P22 | Mineure | 5 | 3 pour P21 |

## Hors sujet à planifier à part

- `DEMO_MODE` laisse passer un appel vers GitHub.
- Deux serveurs démarrés ensemble sur une base vide échouent à migrer.

## Décisions

1. **Ordre** : lot 0, puis 1A et le pilote. Le lot 1B passe en premier si un compte est limité par hôte.
2. **Menu** : 11 entrées, avec le suivi de versions dans Mises à jour et la topologie dans Hôtes.
3. **Cache commun** : TanStack Query, à confirmer au pilote.
4. **Proxmox** : sans nœud de test, les actions du lot 8 se vérifient à la main.
