package main

import (
	"context"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/vulnwatch"
)

// seedVulnWatch empties the security watch and records one pass, through the
// service so that the sample obeys its rules. Products and advisories are made
// up.
func seedVulnWatch(ctx context.Context, db *database.DB) error {
	for _, q := range []string{
		`DELETE FROM vulnwatch_items`, `DELETE FROM vulnwatch_runs`, `DELETE FROM vulnwatch_context`,
		`DELETE FROM audit_logs WHERE action LIKE 'vulnwatch\_%'`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			return err
		}
	}
	svc := vulnwatch.NewService(db)
	owner := vulnwatch.Actor{Username: demoAuditActor}
	watch := vulnwatch.Actor{Username: demoAuditActor, Client: "Claude", GrantID: "demo"}
	str := func(s string) *string { return &s }
	machines := func(m ...vulnwatch.MachineInput) *[]vulnwatch.MachineInput { return &m }
	links := func(s ...string) *[]string { return &s }

	if _, err := svc.SetContext(ctx, owner, models.VulnContextUpdate{
		Body: "Exposed to the Internet: the reverse proxy and the public website, nothing else.\n" +
			"The databases only answer the internal network. Administration goes through the VPN.",
	}); err != nil {
		return err
	}

	items := []struct {
		in vulnwatch.ItemInput
		// age is how long ago the watch first saw it.
		age time.Duration
	}{
		{age: 5 * 24 * time.Hour, in: vulnwatch.ItemInput{
			Identifiers: []string{"CVE-2026-31337", "GHSA-demo-7xk2-q9wf", "USN-9001-1"},
			Product:     str("Lumen Proxy"), Priority: str("P1"), Status: str("open"),
			InstalledVersion: str("3.4.1"), FixedVersion: str("3.4.4"),
			Action:  str("Update the lumen-proxy package, then restart the service.\nUntil then, limit the management port to the VPN."),
			Sources: links("https://advisories.example.com/lumen/2026-31337", "https://example.org/blog/lumen-3-4-4"),
			Machines: machines(vulnwatch.MachineInput{HostID: "demo-web-01", InstalledVersion: "3.4.1"},
				vulnwatch.MachineInput{HostID: "demo-db-01", InstalledVersion: "3.4.0"}),
		}},
		{age: 2 * 24 * time.Hour, in: vulnwatch.ItemInput{
			Identifiers: []string{"GHSA-demo-4mpd-8rvc"}, Product: str("Orbit CMS"), Priority: str("P2"), Status: str("to_check"),
			Location: str("www.example.com (hosted outside supervision)"), FixedVersion: str("8.2.0"),
			Action:  str("Read the version shown in the administration page of the site."),
			Sources: links("https://advisories.example.com/orbit/4mpd"),
		}},
		{age: 9 * 24 * time.Hour, in: vulnwatch.ItemInput{
			Identifiers: []string{"CVE-2026-20417"}, Product: str("Quartz DB"), Priority: str("P3"), Status: str("open"),
			InstalledVersion: str("15.6"), FixedVersion: str("15.7"), Action: str("Include in the next maintenance window."),
			Machines: machines(vulnwatch.MachineInput{HostID: "demo-db-01", InstalledVersion: "15.6"}),
		}},
		{age: 12 * 24 * time.Hour, in: vulnwatch.ItemInput{
			Identifiers: []string{"CVE-2026-11805"}, Product: str("Beacon SSH"), Priority: str("P1"), Status: str("fixed"),
			StatusReason:     str("Version 9.8p3 read in the inventory."),
			InstalledVersion: str("9.8p3"), FixedVersion: str("9.8p2"),
			Machines: machines(vulnwatch.MachineInput{HostID: "demo-web-01", InstalledVersion: "9.8p3"}),
		}},
	}
	for _, item := range items {
		out, err := svc.Upsert(ctx, watch, item.in)
		if err != nil {
			return err
		}
		// The service dates everything from now: age the line so that one is
		// overdue.
		seen := anchor.Add(-item.age)
		if _, err := db.Exec(ctx, `UPDATE vulnwatch_items SET first_seen_at = $2, updated_at = $2, due_from = $2,
			closed_at = CASE WHEN closed_at IS NOT NULL THEN $3::timestamptz END WHERE id = $1`,
			out.Item.ID, seen, anchor.Add(-24*time.Hour)); err != nil {
			return err
		}
	}

	_, err := svc.RecordRun(ctx, watch, vulnwatch.RunInput{
		RunDate:      anchor.Format(time.DateOnly),
		Verdict:      "No P0. Lumen Proxy is overdue on two machines and Orbit CMS remains to be checked.",
		UndetailedP3: 3,
		NotVerified:  []string{"The version of the Orbit CMS site", "The firmware of the network equipment"},
	})
	return err
}
