package proxmox

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
)

const (
	inventoryPollInterval  = 6 * time.Hour
	inventoryRetryInterval = 30 * time.Minute
	inventorySource        = "Proxmox API /apt/versions"
)

// InventorySink stores what is installed on a node.
type InventorySink interface {
	IngestProxmoxNode(ctx context.Context, nodeID, nodeName string, sections []models.InventorySectionReport) error
}

// SetInventorySink enables the reading of the nodes' package versions.
func (s *Service) SetInventorySink(sink InventorySink) { s.poller.inventory = sink }

type versionsReader interface {
	GetNodePackageVersions(node string) ([]proxmoxclient.PVEInstalledPackage, error)
}

// inventoryDue reports whether a node's packages are due for a read and stamps
// the attempt; pollInventory brings the next one forward when it fails.
func (s *Poller) inventoryDue(nodeID string, now time.Time) bool {
	s.invMu.Lock()
	defer s.invMu.Unlock()
	if s.invNext == nil {
		s.invNext = map[string]time.Time{}
	}
	if now.Before(s.invNext[nodeID]) {
		return false
	}
	s.invNext[nodeID] = now.Add(inventoryPollInterval)
	return true
}

func (s *Poller) pollInventory(ctx context.Context, r versionsReader, nodeID, node string) {
	now := time.Now()
	if s.inventory == nil || !s.inventoryDue(nodeID, now) {
		return
	}
	pkgs, err := r.GetNodePackageVersions(node)
	if err != nil {
		slog.WarnContext(ctx, "proxmox poller: package versions not read", "node", node, "err", err)
	}
	storeErr := s.inventory.IngestProxmoxNode(ctx, nodeID, node, nodeSections(pkgs, err, now))
	if storeErr != nil {
		slog.ErrorContext(ctx, "proxmox poller: package versions not stored", "node", node, "err", storeErr)
	}
	if err != nil || storeErr != nil {
		s.invMu.Lock()
		s.invNext[nodeID] = now.Add(inventoryRetryInterval)
		s.invMu.Unlock()
	}
}

// nodeSections turns the API answer into inventory sections. The API lists the
// packages that matter to Proxmox VE, not every Debian package of the node.
func nodeSections(pkgs []proxmoxclient.PVEInstalledPackage, err error, now time.Time) []models.InventorySectionReport {
	packages := models.InventorySectionReport{Name: models.InventorySectionPackages, Source: inventorySource, CollectedAt: now, Status: models.InventoryOK}
	kernel := packages
	kernel.Name = models.InventorySectionKernel

	seen := map[string]bool{}
	for _, p := range pkgs {
		if p.RunningKernel != "" {
			// "6.8.12-4-pve", sometimes preceded by the system name.
			f := strings.Fields(p.RunningKernel)
			kernel.Components = []models.InventoryComponentReport{{Kind: models.InventoryKindKernel, Name: "linux", Version: f[len(f)-1]}}
		}
		if p.InstalledVersion == "" || seen[p.Package+"/"+p.Arch] {
			continue // known to apt but not installed
		}
		seen[p.Package+"/"+p.Arch] = true
		packages.Components = append(packages.Components, models.InventoryComponentReport{
			Kind: models.InventoryKindPackage, Name: p.Package, Arch: p.Arch, Version: p.InstalledVersion,
		})
	}
	fail := func(s *models.InventorySectionReport, reason string) {
		s.Status, s.Reason, s.Components = models.InventoryUnknown, reason, nil
	}
	switch {
	case proxmoxclient.IsPermissionDenied(err):
		fail(&packages, "the Proxmox API token lacks Sys.Audit on this node")
		fail(&kernel, packages.Reason)
	case err != nil:
		fail(&packages, "the Proxmox API did not answer")
		fail(&kernel, packages.Reason)
	default:
		if len(packages.Components) == 0 {
			fail(&packages, "the Proxmox API listed no installed package")
		}
		if len(kernel.Components) == 0 {
			fail(&kernel, "the Proxmox API did not give the running kernel")
		}
	}
	return []models.InventorySectionReport{kernel, packages}
}
