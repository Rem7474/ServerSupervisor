# Authentification à deux facteurs (TOTP & clés de sécurité/passkeys)

Second facteur optionnel, par compte, géré depuis l'onglet Connexions de `/account`. Deux méthodes
indépendantes, cumulables : un compte peut avoir l'une, l'autre, les deux, ou aucune.
L'une ou l'autre suffit pour se connecter, même si les deux sont enregistrées.

## 1. TOTP (application d'authentification)

1. Depuis l'onglet Connexions de `/account`, lancer l'activation TOTP : le serveur génère un secret + un QR
   code (`data:image/png` encodé côté serveur, rien à installer) + **10 codes de secours** à usage
   unique (chaînes de 10 caractères).
2. Scanner le QR code avec une app TOTP standard (Google Authenticator, Aegis, 1Password…).
3. Saisir le code à 6 chiffres affiché pour confirmer — tant que cette étape n'est pas validée,
   le TOTP n'est pas activé.
4. **Conserver les 10 codes de secours hors ligne.** Chacun n'est utilisable qu'une fois et
   remplace un code TOTP en cas de perte de l'appareil — ils sont hashés (bcrypt) en base, donc
   impossibles à récupérer après coup si perdus.

Désactiver TOTP redemande le mot de passe du compte — un attaquant qui aurait
volé une session active ne peut pas désactiver le second facteur sans connaître aussi le mot de
passe.

## 2. Clés de sécurité / passkeys (WebAuthn)

Alternative ou complément au TOTP : une clé de sécurité physique (YubiKey…) ou un passkey
plateforme (Touch ID, Windows Hello, gestionnaire de mots de passe compatible WebAuthn).

- `GET /api/v1/auth/webauthn/credentials` liste les clés déjà enregistrées sur le compte.
- `POST /api/v1/auth/webauthn/register/begin` puis `.../finish` enregistrent une nouvelle clé
  (cérémonie WebAuthn standard, gérée par le navigateur).

Une clé enregistrée sert de deux façons sur la page de connexion :

- **En second facteur** : après le nom d'utilisateur et le mot de passe, le bouton **Utiliser une
  clé de sécurité / passkey** remplace la saisie du code TOTP
  (`POST /api/auth/webauthn/login/begin` puis `finish`).
- **Sans mot de passe** : le navigateur propose les passkeys du site dans le champ du nom
  d'utilisateur. En choisir un connecte directement, sans mot de passe ni code TOTP
  (`POST /api/auth/webauthn/login/discoverable/begin` puis `finish`). Il faut un navigateur qui
  gère cette suggestion et une clé qui enregistre l'identité du compte, ce que font les passkeys
  de plateforme ; une ancienne clé physique peut ne servir qu'en second facteur.

Un passkey donne donc à lui seul accès au compte : supprimez de la liste celui d'un appareil perdu
ou cédé.

### `WEBAUTHN_RP_ID` / `WEBAUTHN_RP_ORIGINS`

Par défaut, le Relying Party ID et les origines autorisées sont déduits de `BASE_URL` /
`ALLOWED_ORIGINS` — rien à renseigner dans le cas courant où le frontend est servi depuis
l'origine même de l'API. Ne définissez `WEBAUTHN_RP_ID`/`WEBAUTHN_RP_ORIGINS` explicitement que
si ce n'est *pas* le cas (frontend et API sur des domaines réellement différents) — voir
`.env.example`. Un déploiement multi-domaine mal configuré ici se traduit par un échec
silencieux de la cérémonie côté navigateur (le domaine du challenge ne correspond pas au
domaine visité), pas par une erreur explicite.

## 3. Second facteur perdu

Dans l'ordre :

1. Se connecter avec un **code de secours**, ou avec un passkey enregistré.
2. Une fois connecté, désactiver puis réactiver le TOTP (le mot de passe est demandé).
3. Sans aucun de ces moyens, une personne ayant accès au serveur retire le second facteur en base.
   Vérifiez d'abord l'identité du demandeur : le mot de passe seul suffira ensuite.

```bash
# Retirer le TOTP et ses codes de secours
docker compose exec postgres psql -U supervisor -d serversupervisor -c \
  "UPDATE users SET mfa_enabled = FALSE, totp_secret = '', backup_codes = '[]' WHERE username = 'alice';"

# Retirer aussi les clés de sécurité et passkeys du compte, s'ils sont perdus
docker compose exec postgres psql -U supervisor -d serversupervisor -c \
  "DELETE FROM webauthn_credentials WHERE user_id = (SELECT id FROM users WHERE username = 'alice');"
```

La personne se connecte alors avec son mot de passe et réenregistre un second facteur.

## Dépannage

| Symptôme | Cause probable |
|---|---|
| Code TOTP toujours refusé alors qu'il semble correct | Horloge de l'appareil ou du serveur désynchronisée — TOTP est sensible au décalage de temps (±quelques dizaines de secondes de tolérance seulement) |
| Perte de l'appareil TOTP et des codes de secours | L'interface ne permet pas de contourner le second facteur : voir [§3](#3-second-facteur-perdu) |
| Cérémonie WebAuthn échoue systématiquement en environnement multi-domaine | Vérifiez `WEBAUTHN_RP_ID`/`WEBAUTHN_RP_ORIGINS` (§2) — la déduction automatique depuis `BASE_URL` suppose frontend et API sur la même origine |
| « La connexion avec la clé d'accès n'a pas abouti » | Le serveur a refusé la clé : la raison figure dans ses journaux, ligne `webauthn sign-in refused` (origine non déclarée, clé inconnue…) |
| Bouton clé de sécurité grisé ou absent | Navigateur sans support WebAuthn, ou contexte non sécurisé (HTTPS requis, comme pour le Web Push — voir [Notifications](Notifications.md#activer-côté-navigateur)) |

## Pour aller plus loin

Voir aussi la section [RBAC](https://github.com/Rem7474/ServerSupervisor/blob/main/README.md#rbac)
du README pour les rôles/permissions, distincts du MFA (l'un authentifie *qui* vous êtes, l'autre
autorise *ce que* vous pouvez faire une fois connecté).
