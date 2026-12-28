# Dépôts apt à corriger

Un dépôt prévu pour une autre version du système, refusé par apt ou devenu muet fausse le nombre de mises à jour : « 0 correctif de sécurité » peut vouloir dire « la liste est figée ». L'agent signale ces dépôts, et l'interface les affiche sur l'hôte (onglet APT et bandeau), dans la vue APT, dans l'inventaire et dans le serveur MCP, avec la mention que la liste des mises à jour est incomplète.

Il n'y a pas de liste de dépôts connus : tout se déduit du type de problème.

## Ce qui est signalé

| Problème | Détection | Correction en un clic |
|---|---|---|
| Version différente de celle de la machine | nom de code Ubuntu ou Debian de la source différent de celui du système | passer sur la version de la machine si le dépôt la publie avec les mêmes composants et architectures ; désactiver s'il ne la publie pas (ou si elle est déjà déclarée) |
| Informations modifiées (`Label`, `Origin`, `Suite`, `Codename`, `Version`) | dernier `apt-get update` | accepter les seuls changements affichés, pour ce seul dépôt |
| Dépôt introuvable | réponse 404 confirmée | désactiver |
| Signature, réseau, autre refus | dernier `apt-get update` | aucune : message et action à mener |
| Composant absent du dépôt | dernier `apt-get update` | aucune : corriger la source sur la machine |
| Liste de plus de 7 jours | date de la dernière vérification par apt | aucune : lancer `apt update` |

Un avertissement d'apt sur un dépôt qu'il utilise (clé dans l'ancien trousseau `trusted.gpg`, algorithme faible) n'est pas signalé.

`stable`, `testing`, les dépôts « à plat » et les noms inconnus ne sont pas signalés. Sur une distribution dérivée, le nom de code de la base (`UBUNTU_CODENAME`, `DEBIAN_CODENAME`) fait foi.

## Ce que fait une correction

La correction demande le même droit qu'une commande apt et une confirmation qui montre l'avant et l'après ; elle apparaît dans la chronologie de l'hôte. Elle n'est jamais automatique ni planifiable.

Le serveur n'envoie que l'identifiant du problème et le type de correction. L'agent relance `apt-get update`, détecte à nouveau le problème et refuse si la situation a changé. Il modifie uniquement des fichiers ordinaires de `/etc/apt` (`.list` et `.sources`), en garde une copie dans `/var/lib/serversupervisor/apt-backup/`, vérifie avec `apt-get update` et restaure si le dépôt corrigé échoue ou si un dépôt qui fonctionnait cesse de fonctionner. Un composant qui manquait déjà avant la correction ne l'annule pas. Aucun paquet n'est installé, mis à jour ou supprimé, aucune clé n'est importée et aucune vérification de signature n'est désactivée. La sortie liste ensuite les mises à jour devenues disponibles et signale les changements de version majeure.

Désactiver commente la ligne (`.list`) ou ajoute `Enabled: no` (`.sources`). Pour revenir en arrière, enlever cette marque puis lancer `apt update`.

## Limites

- Un éditeur qui déplace son dépôt vers une autre adresse ne peut pas être suivi : ajoutez la nouvelle adresse sur la machine.
- Un dépôt qui utilise volontairement un nom de code ancien est signalé comme prévu pour une autre version.
- Pas de correction en un clic pour une entrée `.sources` à plusieurs `URIs`, ni pour une adresse qui contient un mot de passe (utilisez `/etc/apt/auth.conf.d/`).
- Une adresse qui répond 403 à la place de 404 (certains PPA supprimés) est signalée sans correction.

## Alerte

La métrique d'alerte « Dépôts apt en erreur » compte les dépôts signalés d'un hôte. Un agent qui ne les rapporte pas n'est pas évalué.
