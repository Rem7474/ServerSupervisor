package main

import (
	"context"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/vulnwatch"
)

// seedVulnWatch empties the security watch and fills it again through the
// service, so that the sample obeys its rules; only the past is written
// directly. Products and advisories are made up.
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
		{age: 6 * 24 * time.Hour, in: vulnwatch.ItemInput{
			Identifiers: []string{"CVE-2026-22090"}, Product: str("Harbor Mail"), Priority: str("P2"), Status: str("open"),
			InstalledVersion: str("2.8.0"), FixedVersion: str("2.8.3"), Action: str("Update the mail relay."),
			Machines: machines(vulnwatch.MachineInput{HostID: "demo-db-01", InstalledVersion: "2.8.0"}),
		}},
		{age: 8 * 24 * time.Hour, in: vulnwatch.ItemInput{
			Identifiers: []string{"GHSA-demo-9vcw-3hft"}, Product: str("Ferry VPN"), Priority: str("P2"), Status: str("open"),
			InstalledVersion: str("1.12.4"), FixedVersion: str("1.13.0"), Action: str("Update the VPN server."),
			Sources:  links("https://advisories.example.com/ferry/9vcw"),
			Machines: machines(vulnwatch.MachineInput{HostID: "demo-web-01", InstalledVersion: "1.12.4"}),
		}},
	}
	ids := map[string]int64{}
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
		ids[out.Item.Product] = out.Item.ID
	}

	// An accepted risk, and another whose priority rose after the decision.
	review := anchor.AddDate(0, 3, 0).Format(time.DateOnly)
	for _, d := range []struct {
		product, reason string
		reviewOn        *string
	}{
		{"Harbor Mail", "The relay only accepts messages from the internal network.", &review},
		{"Ferry VPN", "The affected option is disabled.", nil},
	} {
		if _, err := svc.Accept(ctx, owner, ids[d.product], models.VulnDecisionUpdate{Reason: d.reason, Priority: "P2", ReviewOn: d.reviewOn}); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `UPDATE vulnwatch_items SET risk_accepted_at = $2, owner_updated_at = $2 WHERE id = $1`,
			ids[d.product], anchor.Add(-5*24*time.Hour)); err != nil {
			return err
		}
	}
	ferry := ids["Ferry VPN"]
	if _, err := svc.Upsert(ctx, watch, vulnwatch.ItemInput{ID: &ferry, Priority: str("P1")}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE vulnwatch_items SET updated_at = $2, due_from = $2 WHERE id = $1`,
		ferry, anchor.Add(-24*time.Hour)); err != nil {
		return err
	}
	if _, err := svc.SetComment(ctx, owner, ids["Orbit CMS"], models.VulnCommentUpdate{
		Comment: "The site is maintained by a provider.\nAsked them for the installed version.",
	}); err != nil {
		return err
	}

	// Earlier passes: the service only records recent days.
	for i, run := range []struct {
		verdict    string
		p1, p2, p3 int
	}{
		{"No P0 nor P1. Two P2 to plan.", 0, 2, 2},
		{"One P1 on Beacon SSH, to update this week.", 1, 2, 3},
		{"Beacon SSH is still to update. Lumen Proxy to watch.", 1, 3, 3},
	} {
		at := anchor.AddDate(0, 0, -7*(3-i))
		if _, err := db.Exec(ctx, `INSERT INTO vulnwatch_runs (run_date, verdict, count_p0, count_p1, count_p2, count_p3, recorded_at, recorded_by)
			VALUES ($1, $2, 0, $3, $4, $5, $6, $7)`,
			at.Format(time.DateOnly), run.verdict, run.p1, run.p2, run.p3, at, demoAuditActor); err != nil {
			return err
		}
	}

	_, err := svc.RecordRun(ctx, watch, vulnwatch.RunInput{
		RunDate:      anchor.Format(time.DateOnly),
		Verdict:      "No P0. Lumen Proxy is overdue on two machines, Ferry VPN rose to P1 and Orbit CMS remains to be checked.",
		UndetailedP3: 3,
		NotVerified:  []string{"The version of the Orbit CMS site", "The firmware of the network equipment"},
	})
	return err
}
