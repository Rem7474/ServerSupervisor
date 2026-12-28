package mcpserver

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/serversupervisor/server/internal/models"
)

// proxmoxFresh is how old a guest reading may be and still count as current,
// the same as for the measures of the agents.
const proxmoxFresh = 30 * time.Minute

// Proxmox reads the Proxmox clusters.
type Proxmox interface {
	ListProxmoxNodes(ctx context.Context) ([]models.ProxmoxNode, error)
	ListProxmoxStoragesByNode(ctx context.Context, connectionID, nodeName string) ([]models.ProxmoxStorage, error)
	ListProxmoxDisksByNode(ctx context.Context, connectionID, nodeName string) ([]models.ProxmoxDisk, error)
	ListProxmoxGuests(ctx context.Context, connectionID, guestType, status string) ([]models.ProxmoxGuest, error)
	ListProxmoxGuestLinks(ctx context.Context, status string) ([]models.ProxmoxGuestLink, error)
	ListProxmoxBackupRuns(ctx context.Context, connectionID string) ([]models.ProxmoxBackupRun, error)
	ListProxmoxBackupJobs(ctx context.Context, connectionID string) ([]models.ProxmoxBackupJob, error)
}

type proxmoxNodesIn struct{ pageIn }

type proxmoxStorage struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	SizeGB      *float64 `json:"size_gb"`
	UsedPercent *float64 `json:"used_percent"`
	Enabled     bool     `json:"enabled"`
	Active      bool     `json:"active"`
	Shared      bool     `json:"shared"`
}

type proxmoxDisk struct {
	Device string `json:"device"`
	Model  string `json:"model,omitempty"`
	Type   string `json:"type,omitempty"`
	Health string `json:"health,omitempty"`
	// LifeLeft is what remains of the life of an SSD.
	LifeLeft *int `json:"life_left_percent"`
}

type proxmoxNode struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Cluster         string           `json:"cluster,omitempty"`
	Status          string           `json:"status"`
	IP              string           `json:"ip,omitempty"`
	Version         string           `json:"version,omitempty"`
	CPUPercent      *float64         `json:"cpu_percent"`
	MemoryPercent   *float64         `json:"memory_percent"`
	UptimeSec       int64            `json:"uptime_sec,omitempty"`
	VMs             int              `json:"vms"`
	Containers      int              `json:"containers"`
	PendingUpdates  *int             `json:"pending_updates"`
	SecurityUpdates *int             `json:"security_updates"`
	Storages        []proxmoxStorage `json:"storages"`
	Disks           []proxmoxDisk    `json:"disks"`
	MeasuredAt      time.Time        `json:"measured_at"`
}

type proxmoxNodesOut struct {
	Nodes      []proxmoxNode `json:"nodes"`
	Total      int           `json:"total"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type proxmoxGuestsIn struct {
	Status string `json:"status,omitempty" jsonschema:"only guests in this state: running, stopped or paused"`
	Type   string `json:"type,omitempty" jsonschema:"only this type: vm or lxc"`
	pageIn
}

type proxmoxGuest struct {
	ID            string    `json:"id"`
	VMID          int       `json:"vmid"`
	Name          string    `json:"name"`
	Type          string    `json:"type"`
	Node          string    `json:"node"`
	Status        string    `json:"status"`
	HostID        string    `json:"host_id,omitempty"`
	CPUPercent    *float64  `json:"cpu_percent"`
	MemoryPercent *float64  `json:"memory_percent"`
	DiskPercent   *float64  `json:"disk_percent"`
	UptimeSec     int64     `json:"uptime_sec,omitempty"`
	Tags          string    `json:"tags,omitempty"`
	MeasuredAt    time.Time `json:"measured_at"`
}

type proxmoxGuestsOut struct {
	Guests     []proxmoxGuest `json:"guests"`
	Total      int            `json:"total"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

type proxmoxBackupsIn struct {
	WithoutBackupDays int `json:"without_backup_for_days,omitempty" jsonschema:"only guests whose last backup failed, is older than this number of days, or is not known"`
	pageIn
}

type proxmoxBackup struct {
	Guest   string     `json:"guest"`
	VMID    int        `json:"vmid"`
	Type    string     `json:"type"`
	Node    string     `json:"node"`
	Status  string     `json:"last_backup"`
	EndedAt *time.Time `json:"ended_at"`
	Error   string     `json:"error,omitempty"`
	key     string
}

type proxmoxBackupJob struct {
	ID       string `json:"id"`
	Enabled  bool   `json:"enabled"`
	Schedule string `json:"schedule"`
	Storage  string `json:"storage"`
	Mode     string `json:"mode,omitempty"`
	VMIDs    string `json:"vmids"`
}

type proxmoxBackupsOut struct {
	Guests     []proxmoxBackup    `json:"guests"`
	Total      int                `json:"total"`
	Jobs       []proxmoxBackupJob `json:"jobs,omitempty"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

func (t *tools) registerProxmox(s *mcp.Server) {
	const limited = "An account limited to some machines only sees the guests linked to them, and no node. "
	add(s, "list_proxmox_nodes", "List Proxmox nodes",
		"Proxmox VE nodes: state, CPU and memory use, pending updates, storages with their fill rate, physical disks with their health. "+limited, t.proxmoxNodes)
	add(s, "list_proxmox_guests", "List virtual machines",
		"Virtual machines (vm) and system containers (lxc) of Proxmox with their node, state, CPU and memory use. "+
			"host_id is the supervised machine it is, for the other tools. disk_percent is only known for a running lxc. "+limited, t.proxmoxGuests)
	add(s, "list_proxmox_backups", "List Proxmox backups",
		"Last known backup of every virtual machine: OK, warnings, failed, running, or none when no backup is known, which does not prove that there is none elsewhere. "+
			"jobs, on the first page only, are the scheduled backups. "+limited, t.proxmoxBackups)
}

func (t *tools) proxmoxNodes(ctx context.Context, in proxmoxNodesIn) (any, error) {
	out := []proxmoxNode{}
	if !t.viewer.All {
		return proxmoxNodesOut{Nodes: out}, nil
	}
	nodes, err := t.Proxmox.ListProxmoxNodes(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		node := proxmoxNode{
			ID: n.ID, Name: n.NodeName, Cluster: n.ClusterName, Status: n.Status, IP: n.IPAddress, Version: n.PVEVersion,
			VMs: n.VMCount, Containers: n.LXCCount, Storages: []proxmoxStorage{}, Disks: []proxmoxDisk{}, MeasuredAt: n.LastSeenAt,
		}
		if n.Status == "online" {
			node.CPUPercent, node.MemoryPercent, node.UptimeSec = percent(n.CPUUsage, 1), share(n.MemUsed, n.MemTotal), n.Uptime
		}
		if n.LastUpdateCheckAt != nil {
			node.PendingUpdates, node.SecurityUpdates = &n.PendingUpdates, &n.SecurityUpdates
		}
		storages, err := t.Proxmox.ListProxmoxStoragesByNode(ctx, n.ConnectionID, n.NodeName)
		if err != nil {
			return nil, err
		}
		for _, s := range storages {
			st := proxmoxStorage{Name: s.StorageName, Type: s.StorageType, UsedPercent: share(s.Used, s.Total), Enabled: s.Enabled, Active: s.Active, Shared: s.Shared}
			if s.Total > 0 {
				gb := float64(s.Total) / (1 << 30)
				st.SizeGB = &gb
			}
			node.Storages = append(node.Storages, st)
		}
		disks, err := t.Proxmox.ListProxmoxDisksByNode(ctx, n.ConnectionID, n.NodeName)
		if err != nil {
			return nil, err
		}
		for _, d := range disks {
			pd := proxmoxDisk{Device: d.DevPath, Model: d.Model, Type: d.DiskType, Health: d.Health}
			if d.Wearout >= 0 {
				pd.LifeLeft = &d.Wearout
			}
			node.Disks = append(node.Disks, pd)
		}
		out = append(out, node)
	}
	return paginate(out, in.pageIn, func(n proxmoxNode) string { return n.ID }, func(page []proxmoxNode, next string) any {
		return proxmoxNodesOut{Nodes: page, Total: len(out), NextCursor: next}
	})
}

// visibleGuests lists the guests with the machine each one is. A limited
// account only gets those that are one of its machines.
func (t *tools) visibleGuests(ctx context.Context) (guests []models.ProxmoxGuest, hostOf map[string]string, err error) {
	links, err := t.Proxmox.ListProxmoxGuestLinks(ctx, "confirmed")
	if err != nil {
		return nil, nil, err
	}
	hostOf = make(map[string]string, len(links))
	for _, l := range t.scope.ProxmoxLinks(links) {
		hostOf[l.GuestID] = l.HostID
	}
	all, err := t.Proxmox.ListProxmoxGuests(ctx, "", "", "")
	if err != nil {
		return nil, nil, err
	}
	for _, g := range all {
		if t.viewer.All || hostOf[g.ID] != "" {
			guests = append(guests, g)
		}
	}
	return guests, hostOf, nil
}

func (t *tools) proxmoxGuests(ctx context.Context, in proxmoxGuestsIn) (any, error) {
	if err := oneOf("status", in.Status, "running", "stopped", "paused"); err != nil {
		return nil, err
	}
	if err := oneOf("type", in.Type, "vm", "lxc"); err != nil {
		return nil, err
	}
	guests, hostOf, err := t.visibleGuests(ctx)
	if err != nil {
		return nil, err
	}
	out := []proxmoxGuest{}
	for _, g := range guests {
		if (in.Status != "" && g.Status != in.Status) || (in.Type != "" && g.GuestType != in.Type) {
			continue
		}
		pg := proxmoxGuest{
			ID: g.ID, VMID: g.VMID, Name: g.Name, Type: g.GuestType, Node: g.NodeName, Status: g.Status, HostID: hostOf[g.ID], Tags: g.Tags, MeasuredAt: g.LastSeenAt,
		}
		if measured(g) {
			pg.CPUPercent, pg.MemoryPercent, pg.UptimeSec = percent(g.CPUUsage, 1), share(g.MemUsage, g.MemAlloc), g.Uptime
			// Proxmox does not see inside the disk of a virtual machine.
			if g.GuestType == "lxc" {
				pg.DiskPercent = share(g.DiskUsage, g.DiskAlloc)
			}
		}
		out = append(out, pg)
	}
	return paginate(out, in.pageIn, func(g proxmoxGuest) string { return g.ID }, func(page []proxmoxGuest, next string) any {
		return proxmoxGuestsOut{Guests: page, Total: len(out), NextCursor: next}
	})
}

func (t *tools) proxmoxBackups(ctx context.Context, in proxmoxBackupsIn) (any, error) {
	guests, _, err := t.visibleGuests(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := t.Proxmox.ListProxmoxBackupRuns(ctx, "")
	if err != nil {
		return nil, err
	}
	// A guest number is only unique within its cluster.
	key := func(connection string, vmid int) string { return fmt.Sprintf("%s:%09d", connection, vmid) }
	last := make(map[string]models.ProxmoxBackupRun, len(runs))
	for _, r := range runs {
		last[key(r.ConnectionID, r.VMID)] = r
	}
	limit := time.Now().AddDate(0, 0, -in.WithoutBackupDays)
	out := []proxmoxBackup{}
	for _, g := range guests {
		b := proxmoxBackup{Guest: g.Name, VMID: g.VMID, Type: g.GuestType, Node: g.NodeName, Status: "none", key: key(g.ConnectionID, g.VMID)}
		if r, ok := last[b.key]; ok {
			b.Status, b.EndedAt = r.Status, r.EndTime
			if r.Status == "failed" {
				b.Error = r.ExitStatus
			}
		}
		good := (b.Status == "OK" || b.Status == "warnings") && b.EndedAt != nil && b.EndedAt.After(limit)
		if in.WithoutBackupDays > 0 && good {
			continue
		}
		out = append(out, b)
	}
	var jobs []proxmoxBackupJob
	if t.viewer.All && in.Cursor == "" {
		list, err := t.Proxmox.ListProxmoxBackupJobs(ctx, "")
		if err != nil {
			return nil, err
		}
		for _, j := range list {
			jobs = append(jobs, proxmoxBackupJob{ID: j.JobID, Enabled: j.Enabled, Schedule: j.Schedule, Storage: j.Storage, Mode: j.Mode, VMIDs: j.VMIDs})
		}
	}
	return paginate(out, in.pageIn, func(b proxmoxBackup) string { return b.key }, func(page []proxmoxBackup, next string) any {
		return proxmoxBackupsOut{Guests: page, Total: len(out), Jobs: jobs, NextCursor: next}
	})
}

// measured tells whether the use of a guest is a current measure: Proxmox gives
// zeros for a guest that does not run.
func measured(g models.ProxmoxGuest) bool {
	return g.Status == "running" && g.MemAlloc > 0 && time.Since(g.LastSeenAt) < proxmoxFresh
}

func percent(used, total float64) *float64 {
	if total <= 0 {
		return nil
	}
	p := used / total * 100
	return &p
}

func share(used, total int64) *float64 { return percent(float64(used), float64(total)) }
