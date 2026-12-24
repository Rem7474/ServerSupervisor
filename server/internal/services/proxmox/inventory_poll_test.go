package proxmox

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
)

type sink struct {
	calls    int
	sections []models.InventorySectionReport
}

func (s *sink) IngestProxmoxNode(_ context.Context, _, _ string, sections []models.InventorySectionReport) error {
	s.calls++
	s.sections = sections
	return nil
}

// PVE puts the candidate in Version and the installed one in OldVersion.
const versionsBody = `{"data":[
	{"Package":"proxmox-ve","Version":"8.4.0","OldVersion":"8.3.0","Arch":"all","CurrentState":"Installed","RunningKernel":"6.8.12-4-pve"},
	{"Package":"pve-manager","Version":"8.3.5","OldVersion":"8.3.5","Arch":"all","CurrentState":"Installed"},
	{"Package":"ceph","Version":"19.2","Arch":"amd64","CurrentState":"NotInstalled"}]}`

func TestPollInventory_ReadsInstalledVersions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/nodes/pve1/apt/versions" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(versionsBody))
	}))
	defer srv.Close()
	out := &sink{}
	p := &Poller{inventory: out}
	client := proxmoxclient.New(srv.URL, "u@pve!t", "s", false)
	p.pollInventory(context.Background(), client, "id", "pve1")
	p.pollInventory(context.Background(), client, "id", "pve1")
	if out.calls != 1 {
		t.Errorf("read %d times within the interval", out.calls)
	}
	kernel, pkgs := out.sections[0], out.sections[1]
	if kernel.Status != models.InventoryOK || kernel.Components[0].Version != "6.8.12-4-pve" {
		t.Errorf("kernel: %+v", kernel)
	}
	if len(pkgs.Components) != 2 || pkgs.Components[0].Version != "8.3.0" {
		t.Errorf("the installed version is expected, and installed packages only: %+v", pkgs.Components)
	}
}

type failing struct{ err error }

func (f failing) GetNodePackageVersions(string) ([]proxmoxclient.PVEInstalledPackage, error) {
	return nil, f.err
}

func TestPollInventory_FailureIsUnknownAndRetriedSooner(t *testing.T) {
	out := &sink{}
	p := &Poller{inventory: out}
	p.pollInventory(context.Background(), failing{errors.New("dial tcp 10.0.0.1: refused")}, "id", "pve1")
	for _, s := range out.sections {
		if s.Status != models.InventoryUnknown || s.Reason != "the Proxmox API did not answer" {
			t.Errorf("%+v", s)
		}
	}
	if next := p.invNext["id"]; time.Until(next) > inventoryRetryInterval {
		t.Errorf("next attempt in %s", time.Until(next))
	}
}
