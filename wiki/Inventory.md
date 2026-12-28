# Inventaire des versions

Les agents relèvent les versions installées (système, paquets, Docker,
conteneurs, quelques applications). ServerSupervisor les affiche dans
**Parc → Inventaire**. Une application peut aussi les lire par le
[serveur MCP](MCP.md).

## Agents

| Machine | Réglage dans `agent.yaml` |
|---|---|
| Hôte ou LXC Ubuntu/Debian | Rien à faire : `collect_inventory: true` est la valeur par défaut |
| Hôte de Nginx Proxy Manager ou de Nextcloud | `inventory_app_probes: true`, pour lire la version de nginx et des applications Nextcloud dans leurs conteneurs |
| Machine qui n'envoie que son inventaire (Proxmox Backup Server) | `inventory_only: true` et `inventory_token` |
| Nœud Proxmox VE | Aucun agent : les versions viennent de la connexion Proxmox existante |

Un agent plus ancien continue de fonctionner, mais sa machine reste
« jamais relevée » : il faut le mettre à jour (page de l'hôte, ou script
d'installation, voir [Agent](Agent)).

Pour Proxmox Backup Server :

1. **Inventaire → Agents → Ajouter une machine**, puis copier le jeton, affiché
   une seule fois.
2. Sur la machine, installer le binaire et le service (voir
   [Agent](Agent)), puis écrire `/etc/serversupervisor/agent.yaml` :

   ```yaml
   server_url: "https://serversupervisor.exemple.fr"
   inventory_only: true
   inventory_token: "ssi_…"
   ```

3. Démarrer le service : `sudo systemctl enable --now serversupervisor-agent`.

L'agent envoie un relevé au démarrage puis toutes les six heures. Son jeton ne
permet que cela, et se révoque dans **Inventaire → Agents**.

Le premier relevé part dans les minutes qui suivent le démarrage ; quand
`collect_apt` est actif, il attend la fin de l'`apt-get update` lancé au
démarrage. Une partie dont la lecture dépasse son délai est relue après 5 puis
15 minutes. Toute partie non lue est notée dans le journal de l'agent
(`journalctl -u serversupervisor-agent`).

**Ce qui n'est jamais lu** : variables d'environnement, fichiers `.env`,
fichiers compose, secrets.

## Lire les états

| État | Signification |
|---|---|
| À jour | Tout a été relevé depuis moins de 24 h |
| Incomplet | Une partie n'a pas pu être lue : sa version est « inconnue » |
| Périmé | Un relevé a plus de 24 h |
| Muet | Aucun contact depuis 24 h |
| Jamais relevé | Aucun relevé reçu |

« À jour » parle du relevé, pas de la machine : les mises à jour de sécurité en
attente sont affichées à part.

Une machine reste « jamais relevée » quand son agent est trop ancien, ou son jeton
révoqué dans **Inventaire → Agents**.
