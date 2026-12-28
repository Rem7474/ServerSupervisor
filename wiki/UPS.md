# Onduleurs (NUT)

ServerSupervisor lit l'état des onduleurs auprès de
[Network UPS Tools](https://networkupstools.org/) (NUT). Le serveur interroge
directement `upsd` en TCP (port 3493 par défaut) : rien à installer sur les
agents. Un onduleur déjà déclaré dans `ups.conf` est détecté automatiquement.

L'extinction des machines reste le travail d'`upsmon` : ServerSupervisor
observe, alerte et envoie quelques commandes sans danger, mais n'éteint rien.

---

## 1. Préparer upsd

### Écouter sur le réseau

Par défaut, `upsd` n'écoute que sur la machine locale. Dans
`/etc/nut/upsd.conf`, ajoutez l'adresse de la machine sur le réseau de confiance :

```
LISTEN 127.0.0.1 3493
LISTEN 192.168.1.10 3493
```

`LISTEN` n'est lu qu'au démarrage : **redémarrez** `upsd`, un simple
rechargement ne suffit pas.

```bash
sudo systemctl restart nut-server   # Debian / Ubuntu
```

Dans `/etc/nut/nut.conf`, `MODE` doit valoir `netserver` pour servir d'autres
machines.

> **Le protocole NUT circule en clair, mot de passe compris**, et
> ServerSupervisor ne prend pas en charge `STARTTLS`. Gardez `upsd` sur un
> réseau de confiance ou un VPN, et n'ouvrez le port 3493 qu'au serveur
> ServerSupervisor :
>
> ```bash
> sudo ufw allow from 192.168.1.20 to any port 3493 proto tcp
> ```

### Créer un utilisateur

**La lecture n'en demande pas** : sans utilisateur, la connexion est en lecture
seule et tout fonctionne sauf l'onglet Commandes.

Pour envoyer des commandes ou modifier des réglages, ajoutez un utilisateur
dédié dans `/etc/nut/upsd.users`, avec les seuls droits nécessaires :

```
[serversupervisor]
    password = un-mot-de-passe-long-et-unique
    instcmds = beeper.enable
    instcmds = beeper.disable
    instcmds = beeper.mute
    instcmds = test.battery.start.quick
    instcmds = test.battery.stop
    actions = SET
```

- Une ligne `instcmds` par commande autorisée. Ajoutez
  `test.battery.start.deep` seulement si vous voulez lancer des tests complets.
- `actions = SET` autorise la modification des variables. Retirez-la si vous
  n'en avez pas besoin.
- **N'utilisez pas `instcmds = ALL`**, qui donne aussi le droit de couper la
  sortie, ni `actions = FSD`, qui déclenche l'arrêt général.
- **N'ajoutez pas de ligne `upsmon`** : ServerSupervisor n'est pas un client
  d'extinction.

Protégez le fichier, puis redémarrez `upsd` :

```bash
sudo chown root:nut /etc/nut/upsd.users
sudo chmod 640 /etc/nut/upsd.users
sudo systemctl restart nut-server
```

### Vérifier

Depuis une machine qui a accès au port, avec le paquet `nut-client` :

```bash
upsc -l 192.168.1.10          # les onduleurs déclarés
upsc rack@192.168.1.10        # toutes les variables de « rack »
upscmd -l rack@192.168.1.10   # les commandes prises en charge
upsrw rack@192.168.1.10       # les variables modifiables
```

## 2. Ajouter la connexion

**Paramètres → Intégrations → Onduleurs (NUT) → Ajouter une connexion** (admin) : nom, adresse, port,
et si besoin l'utilisateur et son mot de passe.

- **Tester** vérifie que le serveur répond et liste ses onduleurs. L'utilisateur
  et le mot de passe **ne sont pas vérifiés** : `upsd` ne les contrôle qu'à la
  première commande.
- L'intervalle de lecture va de 5 à 300 secondes (10 par défaut). Une coupure
  plus courte que l'intervalle peut passer inaperçue.
- Le mot de passe n'est jamais renvoyé par l'API, ni écrit dans les logs ou
  l'audit. Il est stocké en clair dans la base, comme les autres secrets
  d'intégration : protégez la base et ses sauvegardes. Il est redemandé si
  l'adresse change.

Un onduleur retiré de `ups.conf` garde son historique jusqu'à ce qu'un
administrateur choisisse **Oublier**.

## 3. Lire l'état

| État | Sens |
|---|---|
| Sur secteur | L'alimentation est normale |
| Sur batterie | Coupure en cours |
| Batterie faible | Sur batterie, et le seuil bas de l'onduleur est atteint |
| Injoignable | Pas de lecture récente ; les dernières valeurs connues restent affichées avec leur date |
| Sortie coupée, Bypass, Inconnu | Ce que rapporte l'onduleur, ou rien d'exploitable |
| En pause | La connexion est désactivée |

Une mesure que l'onduleur ne fournit pas est affichée « — », jamais 0. L'onglet
**Variables** montre tout ce qu'`upsd` expose.

Associez un onduleur à ses machines dans **Hôtes alimentés** : l'onduleur
apparaît sur la fiche de l'hôte, et les machines concernées sont rappelées avant
chaque commande risquée. Cette liaison est informative.

Les courbes couvrent jusqu'à 30 jours, les événements 400 jours.

## 4. Alertes

**Alertes → Nouvelle alerte → Onduleurs** propose quatre conditions, pour un
onduleur ou pour tous :

| Métrique | Condition |
|---|---|
| `ups_on_battery` | L'onduleur est sur batterie |
| `ups_low_battery` | Sa batterie est faible |
| `ups_replace_battery` | Sa batterie est à remplacer |
| `ups_comm_lost` | La communication est perdue : `upsd` injoignable, pilote arrêté, données périmées ou onduleur retiré |

- Les règles sont évaluées dès qu'un onduleur change d'état, et toutes les 60 secondes.
- Au démarrage du serveur, un onduleur n'est évalué qu'après sa première lecture : une
  coupure terminée pendant l'arrêt ne déclenche rien.
- **Créez aussi une règle « Communication perdue »** : quand l'onduleur ne
  répond plus, son alimentation est inconnue. Une alerte « sur batterie » déjà
  ouverte le reste, mais aucune nouvelle ne peut s'ouvrir.
- Le silence d'une règle vaut pour **tous** ses onduleurs. Il est à 0 par défaut
  ici, pour ne pas cacher une seconde coupure.
- Seule une fenêtre de maintenance **globale** couvre un onduleur.
- Désactiver la connexion referme ses incidents sans notification.
- Une règle dont l'onduleur a été supprimé ne surveille plus rien.
- Une règle d'onduleur ne peut pas lancer de commande.

Pensez au trajet de l'alerte : si la box ou le serveur de mail n'est pas
secouru, la notification d'une coupure ne partira pas.

## 5. Commandes et réglages

L'onglet **Commandes** d'un onduleur est réservé aux administrateurs, et fermé
aux clés API personnelles. Il montre ce que l'onduleur accepte réellement.

**Commandes.** Seules celles-ci peuvent être envoyées, le serveur refuse toutes
les autres :

- bip : `beeper.enable`, `beeper.disable`, `beeper.mute`, `beeper.toggle` ;
- batterie : `test.battery.start`, `.quick`, `.deep` et `test.battery.stop`.

`load.*`, `shutdown.*`, `outlet.*`, `bypass.*` et toute commande inconnue sont
bloquées, même si l'utilisateur NUT y a droit. `test.battery.start.low` l'est
aussi : elle décharge la batterie jusqu'au seuil bas, ce qui fait éteindre les
machines par `upsmon`.

**Test complet** (`.start`, `.deep`) : si l'onduleur annonce une batterie faible
pendant la décharge, `upsmon` peut éteindre les machines. Selon le pilote, un test
peut aussi apparaître comme une coupure de courant et déclencher l'alerte
« sur batterie ».

**Variables.** Celles qui commutent une prise (`*.switch`), lancent un compte à
rebours (`*.timer.*`), éteignent des prises selon la charge (`*.ecocontrol`) ou
reconfigurent le pilote (`driver.*`) sont bloquées. Pour les autres, la valeur est
vérifiée auprès d'`upsd` (liste, intervalle, longueur) avant l'envoi. Les guillemets
et les antislashs sont refusés : NUT les perd en chemin.

**Confirmation.** Chaque envoi se confirme. Ce qui peut couper les machines
demande de taper le nom de l'onduleur. Un test de batterie est refusé si
l'onduleur n'est pas sur secteur ou si sa batterie est faible.

**« Transmis » ne veut pas dire « exécuté »** : `upsd` confirme avoir passé la
demande au pilote, pas que l'onduleur l'a suivie. Vérifiez l'état ensuite. Sans
réponse d'`upsd`, ServerSupervisor indique que le résultat est inconnu et
ne renvoie jamais la demande.

Chaque tentative, refusée ou non, figure dans **Audit → Journal**
(`ups_command`, `ups_variable_set`).

## 6. Dépannage

| Message | À vérifier |
|---|---|
| Connexion refusée | `LISTEN` dans `upsd.conf`, puis redémarrage d'`upsd` |
| Délai dépassé | Pare-feu, adresse. Depuis Docker, `localhost` désigne le conteneur : indiquez l'adresse de la machine |
| Ne répond pas comme upsd | Mauvais port |
| Le pilote n'est pas démarré | `sudo upsdrvctl start` ou le service `nut-driver` de l'onduleur |
| Données périmées | Câble USB, pilote bloqué |
| Accès refusé à l'envoi | Nom, mot de passe, lignes `instcmds` et `actions` d'`upsd.users`, puis redémarrage d'`upsd` |
