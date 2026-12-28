# Pull requests

GitHub se connecte dans **Paramètres → Intégrations**, carte *GitHub*. La page
**Pull requests** (menu *Automatisation*, `/pull-requests`, affiché dès qu'un
compte ou un dépôt est enregistré) rassemble les pull requests ouvertes des dépôts GitHub que vous suivez et les alertes
Dependabot de ces dépôts. L'accès à GitHub est en **lecture seule** : rien n'est
fusionné, commenté ni modifié depuis ServerSupervisor. La page est réservée aux
administrateurs, comme la carte, et n'est pas accessible avec une clé API
personnelle.

## Connecter un compte GitHub

*Connecter GitHub* crée une application GitHub privée, propre à votre instance :

1. GitHub affiche l'application à créer ; validez.
2. Choisissez sur GitHub les dépôts auxquels l'installer.
3. De retour dans la carte, cochez les dépôts à suivre.

L'application n'a ni webhook ni événement, et ne demande que des droits de
lecture : `metadata`, `contents`, `pull_requests`, `checks`, `statuses`,
`vulnerability_alerts`. Elle est créée sur votre compte personnel GitHub.

`BASE_URL` doit être l'adresse à laquelle vous ouvrez ServerSupervisor : GitHub
y renvoie le navigateur. L'adresse n'a pas besoin d'être joignable depuis
Internet. La demande de création est valable 10 minutes et pour le seul
administrateur qui l'a lancée.

## Suivre un dépôt par son adresse

*Ajouter par adresse* accepte `https://github.com/propriétaire/dépôt`, avec au
choix :

- un compte déjà connecté ;
- un nouveau jeton, enregistré comme compte réutilisable. Pour un dépôt privé,
  un jeton *fine-grained* avec les droits de lecture *Contents*, *Pull
  requests*, *Commit statuses*, *Checks* et *Dependabot alerts* ;
- aucun jeton, pour un dépôt public. La CI, les conflits et les alertes ne sont
  alors pas lus, et la lecture a lieu au plus une fois par heure.

Seul `github.com` est pris en charge. Le réglage `GITHUB_TOKEN` du suivi de
releases est indépendant et n'est pas utilisé ici.

## Ce qui est lu

Toutes les 15 minutes, et avec *Actualiser* :

- les pull requests ouvertes : titre, description (64 Ko au plus), auteur,
  brouillon, conflit, état de la CI ;
- pour les pull requests de Dependabot, les paquets mis à jour avec leurs
  versions, et leur portée (production, développement, indirecte) quand GitHub
  l'indique. *Paquets non lus* signale une pull request dont la liste ne peut pas
  être établie entièrement, par exemple une description tronquée ;
- les alertes Dependabot ouvertes. Leur état est affiché par dépôt : actives,
  désactivées (avec le lien pour les activer sur GitHub), accès refusé ou
  inconnu.

Une lecture en échec conserve les données précédentes et affiche l'erreur sur le
dépôt et le compte. Une pull request fermée ou fusionnée quitte la liste et ses
données sont supprimées après 90 jours. Retirer un dépôt ou un compte supprime
immédiatement ce qui en a été lu.

## Examen par Claude

*Visible par Claude* indique les dépôts que l'assistant est autorisé à lire par le
[serveur MCP](MCP.md#7-pull-requests) ; il est décoché par défaut pour un dépôt
privé. ServerSupervisor ne juge pas lui-même si une mise à jour corrige une
faille : c'est la tâche de Claude qui l'écrit.

Dès qu'un dépôt est visible, la page propose les filtres *Corrigent une faille*,
*À examiner* et *Toutes*, et deux colonnes :

- **Priorité** : la plus haute des lignes de la veille sécurité liées, encore
  ouvertes ou à vérifier et dont le risque n'est pas accepté. Les plus urgentes
  sont en tête ;
- **Examen** : *Corrige une faille*, *Corrige en partie*, *Aucune faille
  trouvée*, *Non vérifiable* ou *Pas encore examinée*. *Modifiée depuis l'examen*
  signale un commit arrivé après lui. Aucune de ces mentions ne garantit que la
  pull request est sûre.

La fiche donne la raison, la date et les vulnérabilités liées ; la veille
sécurité affiche en retour les pull requests de chaque ligne. Une pull request
fusionnée ne clôt pas la faille : elle est corrigée une fois la version
déployée.

Un avertissement signale les pull requests qui attendent un examen depuis plus de
2 jours, dès qu'au moins un examen a été enregistré.

## Secrets et sauvegardes

Les jetons et la clé privée des applications ne sont jamais renvoyés par l'API
ni écrits dans les journaux. Ils sont enregistrés dans la base de données : une
sauvegarde de la base les contient, protégez-la en conséquence. Supprimer un
compte dans ServerSupervisor ne supprime ni l'application ni le jeton sur GitHub.
