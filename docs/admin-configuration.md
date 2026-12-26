# Architecture et Interface d'Administration de la Configuration (Docker & Système)

Ce document décrit l'architecture, le fonctionnement et l'utilisation du système de configuration centralisé de **ServerSupervisor**. Il permet de configurer l'ensemble des paramètres applicatifs depuis une interface d'administration dédiée dans l'UI web, tout en garantissant une compatibilité totale avec les variables d'environnement Docker.

### Emplacement dans l'UI et coexistence avec `/settings`

Le catalogue déclaratif (`registry.go`) n'a **pas** sa propre page : il est intégré comme l'onglet **« Configuration avancée »** de `/settings` (`SettingsAdvancedConfigCard.vue`), aux côtés des onglets Général/Notifications/Intégrations/Rétention/Détection de menaces déjà en place. C'est un choix délibéré, pas une limitation temporaire : `/settings` a des cartes dédiées et déjà éprouvées pour les catégories `notifications` (SMTP, ntfy, webhooks Slack/Teams/Discord), `retention` (dont une répartition par catégorie d'audit que le catalogue ne peut pas représenter — c'est une map, pas une valeur scalaire) et `threats` (15 poids/seuils, tous déclarés dans `registry.go`). Plutôt que de dupliquer ces trois domaines dans le catalogue générique, l'onglet « Configuration avancée » **n'affiche que les catégories sans carte dédiée** : `server`, `logging`, `network`, `database`, `auth`, `oidc`, `integrations`. Un paramètre n'est donc jamais éditable depuis deux écrans à la fois. Les anciennes routes `/admin/configuration` et `/admin/config` redirigent vers `/settings?tab=advanced` pour tout lien ou favori existant.

Si un paramètre `notifications`/`retention`/`threats` est ajouté à `registry.go` à l'avenir, il restera invisible dans cet onglet tant qu'il n'est pas explicitement ajouté à `RELEVANT_CATEGORIES` (`SettingsAdvancedConfigCard.vue`) — un garde-fou volontaire contre la réapparition d'un doublon, pas un oubli.

---

## 1. Vue d'Ensemble de l'Architecture

Le système résout la configuration selon un modèle hiérarchique à trois sources :

```
┌─────────────────────────────────────────────────────────┐
│                    PRIORITÉ 1 (ENV)                     │
│         Variables d'environnement du conteneur          │
│          (docker-compose.yml / Docker run -e)           │
└────────────────────────────┬────────────────────────────┘
                             │ (Si non défini)
                             ▼
┌─────────────────────────────────────────────────────────┐
│                   PRIORITÉ 2 (UI / DB)                  │
│       Valeurs personnalisées enregistrées en base       │
│           (Page admin UI -> table settings)             │
└────────────────────────────┬────────────────────────────┘
                             │ (Si non défini)
                             ▼
┌─────────────────────────────────────────────────────────┐
│                   PRIORITÉ 3 (DÉFAUT)                   │
│          Valeurs de repli codées en dur                 │
│         (Registre applicatif internal/config)           │
└─────────────────────────────────────────────────────────┘
```

### Règles de Priorité et Comportement en Cas de Conflit

Le schéma ci-dessus décrit la résolution par défaut, celle qui s'applique à la
majorité des paramètres du registre (`server`, `logging`, `network`,
`database`, la plupart de `auth`, ...). Elle **ne s'applique pas** à un
sous-ensemble de clés historiques que `config.OverrideFromDB` (dans
`server/internal/config/config.go`, antérieur à cette page d'administration)
laisse la base de données écraser sans condition dès qu'une valeur y est
enregistrée — SMTP, ntfy, les URL de webhook Slack/Teams/Discord, le token GitHub, toutes les rétentions en jours,
les durées JWT/refresh token, et l'intégralité des paramètres `oidc_*` et
`threat_*`. Pour ces clés-là, une valeur enregistrée via cette UI est
**immédiatement active et prend le pas sur une variable d'environnement**
Docker déjà définie, pas l'inverse.

1. **Priorité 1 — Variable d'Environnement Docker (`ENV`)** :
   - Pour un paramètre **hors du sous-ensemble ci-dessus** (ex : `SERVER_PORT`, `TZ`, `TLS_ENABLED`), une variable d'environnement définie explicitement par l'opérateur Docker est **autoritaire et prioritaire**.
   - Dans l'interface utilisateur, le paramètre arbore le badge **`ENV Docker`**.

2. **Priorité 2 — Interface Utilisateur (`UI / DB`)** :
   - Si aucune variable d'environnement n'est injectée dans le conteneur, toute valeur configurée et sauvegardée par un administrateur dans la table `settings` prend effet immédiatement.
   - C'est également le badge affiché pour une clé du sous-ensemble historique décrit plus haut (ex : `SMTP_HOST`) dès qu'une valeur est enregistrée en base — **y compris si une variable d'environnement différente reste définie sur le conteneur**.
   - Dans l'interface, le paramètre affiche le badge **`Base de données (UI)`**.

3. **Priorité 3 — Valeur par Défaut (`Défaut`)** :
   - En l'absence de variable d'environnement et d'enregistrement en base, la valeur par défaut définie dans le registre applicatif est utilisée.
   - Dans l'interface, le paramètre affiche le badge neutre **`Défaut`**.

4. **Détection et Signalement des Conflits** :
   - Un **conflit** survient lorsqu'un administrateur a enregistré une valeur via l'UI en base, mais que l'opérateur a également défini la variable d'environnement dans Docker avec une valeur distincte — quel que soit celui des deux qui gagne réellement.
   - L'UI affiche un badge rouge **`Conflit ENV vs UI`** et une alerte explicite, dont le sens dépend de la clé :
     - Hors du sous-ensemble historique : *« La valeur a été enregistrée en base, mais la variable d'environnement Docker X reste active et prioritaire. »* — la variable d'environnement Docker continue de primer.
     - Dans le sous-ensemble historique : *« La valeur enregistrée est active, mais diffère de la variable d'environnement Docker X toujours définie sur le conteneur. »* — la valeur UI est ce qui tourne réellement ; la variable d'environnement, elle, ne sera relue que si l'enregistrement en base est supprimé (`DELETE /api/v1/config/:key`).
     - Le compteur de conflits de la vue admin s'incrémente dans les deux cas pour attirer l'attention de l'administrateur.

---

## 2. Tableau Récapitulatif des Paramètres Configurables

| Clé Technique | Variable d'Environnement | Catégorie | Type | Défaut | Secret ? | Redémarrage requis ? | Description |
| :--- | :--- | :--- | :--- | :--- | :---: | :---: | :--- |
| `SERVER_PORT` | `SERVER_PORT` | Serveur | int | `8080` | Non | Oui | Port TCP d'écoute HTTP du serveur |
| `BASE_URL` | `BASE_URL` | Serveur | string | `http://localhost:8080` | Non | Non | URL racine pour liens et redirections SSO |
| `TLS_ENABLED` | `TLS_ENABLED` | Serveur | bool | `false` | Non | Non | Force le flag `Secure` sur les cookies de session (le serveur n'écoute qu'en HTTP ; à activer derrière un reverse proxy HTTPS) |
| `DEMO_MODE` | `DEMO_MODE` | Serveur | bool | `false` | Non | Oui | Coupe les appels réseau sortants (ENV-only) |
| `METRICS_ENABLED` | `METRICS_ENABLED` | Serveur | bool | `false` | Non | Oui | Expose `GET /metrics` au format Prometheus (ENV-only, exige `METRICS_TOKEN`) |
| `METRICS_TOKEN` | `METRICS_TOKEN` | Serveur | string | `""` | Oui | Oui | Jeton Bearer exigé pour scraper `/metrics` (ENV-only ; sans jeton l'endpoint reste désactivé) |
| `MCP_ENABLED` | `MCP_ENABLED` | Serveur | bool | `false` | Non | Oui | Active `/mcp` et le parcours d'autorisation (ENV-only ; exige `OAUTH_TOKEN_KEY` et une `BASE_URL` en HTTPS) |
| `OAUTH_TOKEN_KEY` | `OAUTH_TOKEN_KEY` | Serveur | string | `""` | Oui | Oui | Clé des empreintes de codes et de jetons, 32 caractères au moins (ENV-only) |
| `OAUTH_TOKEN_KEY_PREVIOUS` | `OAUTH_TOKEN_KEY_PREVIOUS` | Serveur | string | `""` | Oui | Oui | Clé encore acceptée pendant un remplacement de `OAUTH_TOKEN_KEY` (ENV-only) |
| `MCP_CLIENT_IDS` | `MCP_CLIENT_IDS` | Serveur | string | `""` | Non | Oui | Adresses des documents décrivant les seuls clients autorisables ; vide, tout client peut demander un accès (ENV-only) |
| `TZ` | `TZ` | Serveur | string | `UTC` | Non | Oui | Fuseau horaire pour crons et affichage |
| `LOGS_ENABLED` | `LOGS_ENABLED` | Logging | bool | `false` | Non | Oui | Active la réception et la consultation des logs centralisés (ENV-only ; exige VictoriaLogs) |
| `VICTORIALOGS_URL` | `VICTORIALOGS_URL` | Logging | string | `http://victorialogs:9428` | Non | Oui | Adresse interne de VictoriaLogs (ENV-only) |
| `LOGS_MAX_BATCH_BYTES` | `LOGS_MAX_BATCH_BYTES` | Logging | int | `5242880` | Non | Oui | Taille décompressée maximale d'un envoi de logs ; au-delà, 413 (ENV-only) |
| `LOGS_HOST_RATE` | `LOGS_HOST_RATE` | Logging | int | `500` | Non | Oui | Lignes par seconde acceptées par hôte ; au-delà, 429 (ENV-only) |
| `LOG_LEVEL` | `LOG_LEVEL` | Logging | select | `info` | Non | Non | Niveau des logs (debug, info, warn, error) |
| `LOG_FORMAT` | `LOG_FORMAT` | Logging | select | `json` | Non | Oui | Format des logs (json, text) |
| `TRUSTED_PROXIES` | `TRUSTED_PROXIES` | Réseau | csv | `""` | Non | Non | CIDRs des reverse proxies autorisés |
| `ALLOWED_ORIGINS` | `ALLOWED_ORIGINS` | Réseau | csv | `""` | Non | Non | Origines autorisées pour WebSocket CORS |
| `DISCOVERY_ALLOWED_SUBNETS` | `DISCOVERY_ALLOWED_SUBNETS` | Réseau | csv | `""` | Non | Non | Plages IPv4 privées (CIDR) que les scans de ports et sondes SNMP lancés depuis un agent peuvent cibler ; vide = toute plage RFC 1918 |
| `DISCOVERY_PORT_SCAN_MAX_PORTS` | `DISCOVERY_PORT_SCAN_MAX_PORTS` | Réseau | int | `1024` | Non | Non | Nombre maximal de ports par scan de ports (1 à 4096) |
| `DB_HOST` | `DB_HOST` | Base | string | `localhost` | Non | Oui | Hôte PostgreSQL / TimescaleDB |
| `DB_PORT` | `DB_PORT` | Base | int | `5432` | Non | Oui | Port TCP PostgreSQL |
| `DB_USER` | `DB_USER` | Base | string | `supervisor` | Non | Oui | Utilisateur PostgreSQL |
| `DB_PASSWORD` | `DB_PASSWORD` | Base | string | `supervisor` | Oui | Oui | Mot de passe PostgreSQL |
| `DB_NAME` | `DB_NAME` | Base | string | `serversupervisor` | Non | Oui | Nom de la base de données |
| `DB_SSLMODE` | `DB_SSLMODE` | Base | select | `disable` | Non | Oui | Mode SSL PostgreSQL (disable, require...) |
| `JWT_SECRET` | `JWT_SECRET` | Auth | string | `""` (auto-gen) | Oui | Non | Clé secrète de signature des tokens |
| `JWT_EXPIRATION` | `JWT_EXPIRATION` | Auth | duration | `24h` | Non | Non | Durée de validité d'une session JWT |
| `REFRESH_TOKEN_EXPIRATION` | `REFRESH_TOKEN_EXPIRATION` | Auth | duration | `168h` | Non | Non | Durée max du token de rafraîchissement |
| `ADMIN_USER` | `ADMIN_USER` | Auth | string | `admin` | Non | Oui | Utilisateur admin initial |
| `ADMIN_PASSWORD` | `ADMIN_PASSWORD` | Auth | string | `""` | Oui | Oui | Mot de passe admin initial (bootstrap) |
| `RATE_LIMIT_RPS` | `RATE_LIMIT_RPS` | Auth | int | `100` | Non | Oui | Requêtes par seconde max par IP |
| `RATE_LIMIT_BURST` | `RATE_LIMIT_BURST` | Auth | int | `200` | Non | Oui | Capacité de rafale de requêtes |
| `OIDC_ENABLED` | `OIDC_ENABLED` | OIDC | bool | `false` | Non | Non | Activation d'OpenID Connect / SSO |
| `OIDC_DISPLAY_NAME` | `OIDC_DISPLAY_NAME` | OIDC | string | `SSO / OpenID Connect` | Non | Non | Libellé sur le bouton de connexion |
| `OIDC_ISSUER_URL` | `OIDC_ISSUER_URL` | OIDC | string | `""` | Non | Non | URL du fournisseur OIDC |
| `OIDC_CLIENT_ID` | `OIDC_CLIENT_ID` | OIDC | string | `""` | Non | Non | Client ID OIDC |
| `OIDC_CLIENT_SECRET` | `OIDC_CLIENT_SECRET` | OIDC | string | `""` | Oui | Non | Client Secret OIDC |
| `OIDC_REDIRECT_URL` | `OIDC_REDIRECT_URL` | OIDC | string | `""` | Non | Non | URL de callback OIDC |
| `OIDC_SCOPES` | `OIDC_SCOPES` | OIDC | csv | `openid, profile, email, groups` | Non | Non | Portées demandées au fournisseur |
| `OIDC_USERNAME_CLAIM` | `OIDC_USERNAME_CLAIM` | OIDC | string | `preferred_username` | Non | Non | Claim utilisé comme nom d'utilisateur |
| `OIDC_EMAIL_CLAIM` | `OIDC_EMAIL_CLAIM` | OIDC | string | `email` | Non | Non | Claim contenant l'email |
| `OIDC_GROUPS_CLAIM` | `OIDC_GROUPS_CLAIM` | OIDC | string | `groups` | Non | Non | Claim contenant les groupes |
| `OIDC_ADMIN_GROUP` | `OIDC_ADMIN_GROUP` | OIDC | string | `serversupervisor-admins` | Non | Non | Groupe mappé au rôle `admin` |
| `OIDC_OPERATOR_GROUP` | `OIDC_OPERATOR_GROUP` | OIDC | string | `serversupervisor-operators` | Non | Non | Groupe mappé au rôle `operator` |
| `OIDC_VIEWER_GROUP` | `OIDC_VIEWER_GROUP` | OIDC | string | `serversupervisor-viewers` | Non | Non | Groupe mappé au rôle `viewer` |
| `OIDC_DEFAULT_ROLE` | `OIDC_DEFAULT_ROLE` | OIDC | select | `viewer` | Non | Non | Rôle par défaut (viewer, operator, admin) |
| `OIDC_AUTO_CREATE_USER` | `OIDC_AUTO_CREATE_USER` | OIDC | bool | `true` | Non | Non | Création auto des comptes à la connexion |
| `OIDC_ALLOW_LOCAL_LOGIN`| `OIDC_ALLOW_LOCAL_LOGIN`| OIDC | bool | `true` | Non | Non | Maintien du formulaire de login local |
| `OIDC_INSECURE_SKIP_VERIFY` | `OIDC_INSECURE_SKIP_VERIFY` | OIDC | bool | `false` | Non | Oui | Désactive la vérification TLS OIDC |
| `NOTIFY_URL` | `NOTIFY_URL` | Notifications | string | `""` | Non | Non | URL du topic ntfy.sh |
| `NTFY_AUTH_TOKEN` | `NTFY_AUTH_TOKEN` | Notifications | string | `""` | Oui | Non | Token d'accès topic ntfy privé |
| `SLACK_WEBHOOK_URL` | `SLACK_WEBHOOK_URL` | Notifications | string | `""` | Oui | Non | URL du webhook entrant Slack (canal `slack`) |
| `TEAMS_WEBHOOK_URL` | `TEAMS_WEBHOOK_URL` | Notifications | string | `""` | Oui | Non | URL du webhook entrant Microsoft Teams (canal `teams`) |
| `DISCORD_WEBHOOK_URL` | `DISCORD_WEBHOOK_URL` | Notifications | string | `""` | Oui | Non | URL du webhook Discord (canal `discord`) |
| `SMTP_HOST` | `SMTP_HOST` | Notifications | string | `""` | Non | Non | Hôte du serveur SMTP sortant |
| `SMTP_PORT` | `SMTP_PORT` | Notifications | int | `587` | Non | Non | Port SMTP (587 STARTTLS, 465 SMTPS) |
| `SMTP_USER` | `SMTP_USER` | Notifications | string | `""` | Non | Non | Identifiant SMTP |
| `SMTP_PASS` | `SMTP_PASS` | Notifications | string | `""` | Oui | Non | Mot de passe SMTP |
| `SMTP_FROM` | `SMTP_FROM` | Notifications | string | `""` | Non | Non | Adresse expéditeur des emails |
| `SMTP_TO` | `SMTP_TO` | Notifications | string | `""` | Non | Non | Destinataire par défaut des alertes |
| `SMTP_TLS` | `SMTP_TLS` | Notifications | bool | `true` | Non | Non | Activation du chiffrement TLS |
| `GITHUB_TOKEN` | `GITHUB_TOKEN` | Intégrations | string | `""` | Oui | Non | Jeton d'accès GitHub pour les releases |
| `GITHUB_POLL_INTERVAL` | `GITHUB_POLL_INTERVAL` | Intégrations | duration | `15m` | Non | Oui | Fréquence de vérification GitHub |
| `DOCKER_IMAGE_POLL_INTERVAL` | `DOCKER_IMAGE_POLL_INTERVAL` | Intégrations | duration | `6h` | Non | Oui | Fréquence de vérification images Docker |
| `METRICS_RETENTION_DAYS` | `METRICS_RETENTION_DAYS` | Rétention | int | `30` | Non | Non | Rétention des métriques (jours) |
| `AUDIT_RETENTION_DAYS` | `AUDIT_RETENTION_DAYS` | Rétention | int | `90` | Non | Non | Rétention des logs d'audit (jours) |
| `WEB_LOGS_RETENTION_DAYS`| `WEB_LOGS_RETENTION_DAYS`| Rétention | int | `30` | Non | Non | Rétention des logs HTTP (jours) |
| `NETWORK_FLOWS_RETENTION_DAYS` | `NETWORK_FLOWS_RETENTION_DAYS` | Rétention | int | `14` | Non | Non | Rétention des flux réseau (jours) |
| `THREAT_WEIGHT_WORDPRESS` | `THREAT_WEIGHT_WORDPRESS` | Menaces | float | `2` | Non | Non | Scans WordPress |
| `THREAT_WEIGHT_ADMIN_PANEL` | `THREAT_WEIGHT_ADMIN_PANEL` | Menaces | float | `3` | Non | Non | Panneaux d'admin |
| `THREAT_WEIGHT_PATH_TRAVERSAL` | `THREAT_WEIGHT_PATH_TRAVERSAL` | Menaces | float | `5` | Non | Non | Traversée de répertoires |
| `THREAT_WEIGHT_KNOWN_SCANNER` | `THREAT_WEIGHT_KNOWN_SCANNER` | Menaces | float | `4` | Non | Non | Scanners connus |
| `THREAT_WEIGHT_SUSPICIOUS_METHOD` | `THREAT_WEIGHT_SUSPICIOUS_METHOD` | Menaces | float | `2` | Non | Non | Méthodes HTTP suspectes |
| `THREAT_WEIGHT_STATUS_2XX` | `THREAT_WEIGHT_STATUS_2XX` | Menaces | float | `0.1` | Non | Non | Réponses 2xx |
| `THREAT_WEIGHT_STATUS_3XX` | `THREAT_WEIGHT_STATUS_3XX` | Menaces | float | `1` | Non | Non | Réponses 3xx |
| `THREAT_WEIGHT_STATUS_404` | `THREAT_WEIGHT_STATUS_404` | Menaces | float | `2` | Non | Non | Réponses 404 |
| `THREAT_WEIGHT_STATUS_4XX` | `THREAT_WEIGHT_STATUS_4XX` | Menaces | float | `1.5` | Non | Non | Autres réponses 4xx |
| `THREAT_WEIGHT_STATUS_5XX` | `THREAT_WEIGHT_STATUS_5XX` | Menaces | float | `3` | Non | Non | Réponses 5xx |
| `THREAT_WEIGHT_BREADTH` | `THREAT_WEIGHT_BREADTH` | Menaces | float | `3` | Non | Non | Étendue du ciblage |
| `THREAT_WEIGHT_HITS` | `THREAT_WEIGHT_HITS` | Menaces | float | `2` | Non | Non | Volume de requêtes |
| `THREAT_THRESHOLD_MEDIUM` | `THREAT_THRESHOLD_MEDIUM` | Menaces | float | `15` | Non | Non | Seuil Modéré |
| `THREAT_THRESHOLD_HIGH` | `THREAT_THRESHOLD_HIGH` | Menaces | float | `50` | Non | Non | Seuil Élevé |
| `THREAT_THRESHOLD_CRITICAL` | `THREAT_THRESHOLD_CRITICAL` | Menaces | float | `150` | Non | Non | Seuil Critique |

---

## 3. Endpoints de l'API Backend (Go)

Tous les endpoints sont sécurisés et strictement réservés au rôle `admin` :

### `GET /api/v1/config`
- **Query Params** : `reveal=true` (optionnel, pour renvoyer les secrets en clair au lieu du caviardage `••••••••`).
- **Réponse** :
  ```json
  {
    "entries": [
      {
        "key": "SMTP_PORT",
        "setting_key": "smtp_port",
        "env_var": "SMTP_PORT",
        "label": "Port SMTP",
        "description": "Port de connexion SMTP",
        "category": "notifications",
        "type": "int",
        "default_value": "587",
        "effective_value": "587",
        "source": "env",
        "is_secret": false,
        "is_editable": true,
        "requires_restart": false,
        "has_env_override": true,
        "has_conflict": false
      }
    ],
    "total_params": 85,
    "env_count": 12,
    "ui_count": 4,
    "default_count": 38,
    "conflict_count": 0,
    "categories": ["server", "logging", "network", "database", "auth", "oidc", "notifications", "integrations", "retention", "threats"]
  }
  ```

### `PUT /api/v1/config/:key`
- **Body** :
  ```json
  { "value": "465" }
  ```
- **Validation** : Vérification de type, options, ports (1-65535), durées Go (`15m`, `24h`), URLs valides.
- **Réponse** — `warning` n'est présent qu'en cas de conflit ENV/UI, et sa formulation dépend de qui gagne réellement (voir la section 1 ci-dessus) :
  ```json
  {
    "success": true,
    "entry": { ... },
    "warning": "La valeur enregistrée est active, mais diffère de la variable d'environnement Docker SMTP_PORT toujours définie sur le conteneur.",
    "message": "Paramètre mis à jour"
  }
  ```

### `DELETE /api/v1/config/:key`
- Supprime la surcharge UI stockée dans la table `settings`. Pour la majorité des paramètres, la valeur ENV Docker (si présente) ou par défaut est active immédiatement.
- **Exception** : pour une clé du sous-ensemble historique décrit plus haut, la suppression est bien immédiate en base, mais le processus actuellement en cours d'exécution continue d'utiliser l'ancienne valeur jusqu'à son prochain redémarrage — `config.OverrideFromDB` ne fait qu'appliquer une valeur DB par-dessus la précédente, il ne sait pas la « retirer » a posteriori. La réponse porte alors un champ `"warning"` explicite.

### `PUT /api/v1/config` (Mise à jour groupée)
- **Body** :
  ```json
  {
    "settings": {
      "SMTP_HOST": "mail.example.com",
      "SMTP_PORT": "587",
      "SMTP_TLS": "true"
    }
  }
  ```

---

## 4. Sécurité & Traçabilité (Audit Logs)

1. **Masquage des Secrets** :
   - Par défaut, les champs secrets (`IsSecret: true`) tels que `SMTP_PASS`, `DB_PASSWORD`, `JWT_SECRET`, `OIDC_CLIENT_SECRET`, `GITHUB_TOKEN` sont renvoyés sous forme de masque `••••••••`.
   - L'interface d'administration propose un commutateur sécurisé pour afficher/masquer les secrets à la demande.
2. **Protection du Journal d'Audit** :
   - Lors de la modification d'un secret, le journal d'audit enregistre automatiquement la mention caviardée `[REDACTED]`. Aucun mot de passe ou jeton en clair n'est écrit dans la table `audit_logs`.
3. **Contrôle d'Accès** :
   - Seuls les utilisateurs disposant du rôle `admin` peuvent accéder à l'API ou à l'onglet « Configuration avancée » de `/settings`. Les rôles `operator` ou `viewer` reçoivent une réponse HTTP `403 Forbidden`.

---

## 5. Guide Développeur : Comment Ajouter un Nouveau Paramètre Configurable

L'architecture est entièrement déclarative et extensible. Pour ajouter un nouveau paramètre (ex: `OPSGENIE_API_URL`) :

1. Ouvrez [`server/internal/config/registry.go`](../server/internal/config/registry.go).
2. Ajoutez l'entrée dans le tableau `AllParams` :
   ```go
   {
       Key:             "OPSGENIE_API_URL",
       SettingKey:      "opsgenie_api_url",
       EnvVar:          "OPSGENIE_API_URL",
       Type:            TypeString,
       DefaultValue:    "",
       Category:        "notifications",
       Label:           "URL du Webhook Slack",
       Description:     "URL entrante du webhook Slack pour les alertes.",
       IsSecret:        true,
       IsEditable:      true,
       RequiresRestart: false,
       Validate:        validateURL,
   },
   ```
3. Si le paramètre doit être mappé directement sur le struct `Config` de l'application :
   - Ajoutez le champ dans le struct `Config` (`server/internal/config/config.go`).
   - Dans `Load()`, lisez la variable : `SlackWebhookURL: getEnv("OPSGENIE_API_URL", "")`.
   - Dans `OverrideFromDB()`, appliquez la surcharge DB :
     ```go
     if v, ok := settings["opsgenie_api_url"]; ok && v != "" {
         c.SlackWebhookURL = v
     }
     ```
4. Ajoutez sa traduction dans `frontend/src/locales/{fr,en}/config.json`, sous `params.OPSGENIE_API_URL.label`/`.description` — sans ça, `TestEveryParamHasAFrontendTranslation` (`server/internal/config/registry_test.go`) échoue, et l'UI n'a que le texte français brut envoyé par le backend en repli.
5. Si la catégorie choisie est `notifications`, `retention` ou `threats`, le paramètre est géré par la carte Settings dédiée (`SettingsSmtpCard`/`SettingsNotificationsCard`/`SettingsRetentionCard`/`SettingsThreatDetectionCard`), pas par le catalogue générique — étendez cette carte plutôt que `SettingsAdvancedConfigCard.vue`, pour ne pas recréer le doublon que ce document décrit plus haut. Pour toute autre catégorie, il apparaît automatiquement dans :
   - L'API `GET /api/v1/config`.
   - L'onglet « Configuration avancée » de `/settings`, avec champ adapté, validation et gestion des secrets.

---

## 6. Exemple `docker-compose.yml`

Voici un exemple montrant comment un opérateur peut forcer certains paramètres d'infrastructure via variables d'environnement, tout en laissant les paramètres fonctionnels (SMTP, notifications, rétention) être gérés par les administrateurs via l'UI :

```yaml
services:
  server:
    image: ghcr.io/rem7474/serversupervisor:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      # Paramètres d'infrastructure forcés par l'opérateur (Priorité 1 - ENV)
      SERVER_PORT: "8080"
      BASE_URL: "https://supervisor.example.com"
      DB_HOST: "postgres"
      DB_PORT: "5432"
      DB_NAME: "serversupervisor"
      DB_USER: "supervisor"
      DB_PASSWORD: "StrongDbPasswordHere!"
      TZ: "Europe/Paris"
      
      # Tous les autres paramètres (SMTP, OIDC, GitHub Token, seuils d'alertes)
      # sont laissés non définis ici afin d'être configurables directement
      # depuis l'interface d'administration UI / DB !
    depends_on:
      postgres:
        condition: service_healthy
```

---

## 7. Description Visuelle de l'Onglet « Configuration avancée » (`/settings?tab=advanced`)

```
+-----------------------------------------------------------------------------------------------+
| [Sidebar Paramètres]        | Configuration Docker & Système    [Afficher secrets] [Actualiser]|
| Général                     | Gestion centralisée des paramètres conteneurisés et variables    |
| Notifications               | d'environnement                                                  |
| Intégrations                +-------------------------------------------------------------------+
| Rétention                   | [ 42 Paramètres ] [ 8 via ENV ] [ 3 via UI (DB) ] [ 31 Défaut ] [ 0 Conflit(s) ] |
| Détection de menaces        +-------------------------------------------------------------------+
| > Configuration avancée <   | (i) Règle de priorité : 1. ENV Docker (Prioritaire) > 2. UI / Base > 3. Défaut |
| ------ Zone sensible ------ +-------------------------------------------------------------------+
| Maintenance                 | [ Rechercher... ] [ Catégorie: Toutes v ] [ Source: Toutes v ]   |
|                             +-------------------------------------------------------------------+
|                             |                                                                   |
|                             | [Icon] Base de données (6 éléments)          [Enregistrer section]|
|                             | +-------------------------+------------+---------------+---------+ |
|                             | | Paramètre               | Source     | Valeur        | Actions | |
|                             | +-------------------------+------------+---------------+---------+ |
|                             | | Hôte de la base de      | [ENV       | [ postgres  ] | [Enreg.]| |
|                             | | données / DB_HOST       |  Docker]   |               |         | |
|                             | +-------------------------+------------+---------------+---------+ |
|                             | | Mot de passe de la base | [Défaut]   | [ •••••• [Eye]] | [Enreg]| |
|                             | | de données / DB_PASSWORD|            |               |         | |
|                             | +-------------------------+------------+---------------+---------+ |
+-----------------------------------------------------------------------------------------------+
```

Les catégories `notifications`/`retention`/`threats` — et leurs paramètres (SMTP, rétentions, poids de menace) — n'apparaissent **jamais** dans cet onglet ni dans son sélecteur de catégorie : ils restent exclusivement sur les onglets « Notifications », « Rétention » et « Détection de menaces » à gauche.
