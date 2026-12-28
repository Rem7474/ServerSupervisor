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

*Visible par Claude* indique les dépôts que l'assistant est autorisé à lire ; il
est décoché par défaut pour un dépôt privé. Aucun outil [MCP](MCP.md) n'expose
les pull requests.

## Secrets et sauvegardes

Les jetons et la clé privée des applications ne sont jamais renvoyés par l'API
ni écrits dans les journaux. Ils sont enregistrés dans la base de données : une
sauvegarde de la base les contient, protégez-la en conséquence. Supprimer un
compte dans ServerSupervisor ne supprime ni l'application ni le jeton sur GitHub.
