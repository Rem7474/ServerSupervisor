package exposure

import (
	"reflect"
	"testing"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

func listener(proto, ip string, port int, scope string) models.HostListener {
	return models.HostListener{Proto: proto, BindIP: ip, Port: port, Scope: scope}
}

func find(fs []database.ExposureFindingInput, rule, subject string) *database.ExposureFindingInput {
	for i := range fs {
		if fs[i].RuleKey == rule && fs[i].Subject == subject {
			return &fs[i]
		}
	}
	return nil
}

func TestEvaluate_DockerAPI(t *testing.T) {
	// daemon.json exposes tcp without TLS -> critical, even with no listener row.
	got := Evaluate(EvalInput{Report: &models.ExposureReport{
		DockerDaemon: &models.DockerDaemonExposure{TCPHosts: []string{"tcp://0.0.0.0:2375"}},
	}})
	f := find(got, RuleDockerAPIPlainTCP, "docker-api")
	if f == nil || f.Severity != models.ExposureSeverityCritical {
		t.Fatalf("plain tcp daemon must be critical: %+v", got)
	}

	// TLS verified: not a finding.
	got = Evaluate(EvalInput{Report: &models.ExposureReport{
		DockerDaemon: &models.DockerDaemonExposure{TCPHosts: []string{"tcp://0.0.0.0:2376"}, TLSVerify: true},
	}})
	if find(got, RuleDockerAPIPlainTCP, "docker-api") != nil {
		t.Errorf("tlsverify daemon must not fire: %+v", got)
	}

	// Port 2375 open on any address fires on its own.
	got = Evaluate(EvalInput{Report: &models.ExposureReport{
		Listeners: []models.HostListener{listener("tcp", "::", 2375, "any")},
	}})
	if find(got, RuleDockerAPIPlainTCP, "docker-api") == nil {
		t.Errorf("2375 on any must fire: %+v", got)
	}
	// ...but not when only loopback.
	got = Evaluate(EvalInput{Report: &models.ExposureReport{
		Listeners: []models.HostListener{listener("tcp", "127.0.0.1", 2375, "loopback")},
	}})
	if len(got) != 0 {
		t.Errorf("loopback 2375 must not fire: %+v", got)
	}
}

func TestEvaluate_SensitiveAndAdminPorts(t *testing.T) {
	got := Evaluate(EvalInput{Report: &models.ExposureReport{Listeners: []models.HostListener{
		listener("tcp", "0.0.0.0", 5432, "any"),
		listener("tcp", "127.0.0.1", 6379, "loopback"),
		listener("tcp", "192.168.1.5", 3306, "specific"),
		listener("tcp", "0.0.0.0", 8006, "any"),
		listener("udp", "0.0.0.0", 111, "any"),
		listener("udp", "0.0.0.0", 8006, "any"), // admin UIs are TCP only
		listener("tcp", "0.0.0.0", 8080, "any"),
	}}})
	if f := find(got, RuleSensitivePortExposed, "tcp/5432"); f == nil || f.Severity != models.ExposureSeverityHigh {
		t.Errorf("postgres on any must be high: %+v", got)
	}
	if find(got, RuleSensitivePortExposed, "tcp/6379") != nil || find(got, RuleSensitivePortExposed, "tcp/3306") != nil {
		t.Errorf("loopback/specific binds are out of scope: %+v", got)
	}
	if find(got, RuleSensitivePortExposed, "udp/111") == nil {
		t.Errorf("rpcbind udp must fire: %+v", got)
	}
	if f := find(got, RuleAdminUIExposed, "tcp/8006"); f == nil || f.Severity != models.ExposureSeverityMedium {
		t.Errorf("PVE UI must be medium: %+v", got)
	}
	if find(got, RuleAdminUIExposed, "udp/8006") != nil {
		t.Errorf("udp/8006 is not the PVE UI")
	}
	if len(got) != 3 { // 5432, udp/111, 8006
		t.Errorf("unexpected extra findings: %+v", got)
	}
}

func TestEvaluate_DockerPublishedPortMergedWithoutDockerProxy(t *testing.T) {
	// userland-proxy=false: nothing in /proc/net/tcp, the port is only known from docker.
	got := Evaluate(EvalInput{
		Report:    &models.ExposureReport{},
		Published: ParsePublishedPorts("0.0.0.0:5432->5432/tcp", "pg"),
	})
	f := find(got, RuleSensitivePortExposed, "tcp/5432")
	if f == nil || f.Evidence["container"] != "pg" || f.Evidence["source"] != sourceDockerPublishedPort {
		t.Fatalf("published port must be merged with its container: %+v", got)
	}
	// Bound to loopback by docker: no finding.
	got = Evaluate(EvalInput{Report: &models.ExposureReport{}, Published: ParsePublishedPorts("127.0.0.1:5432->5432/tcp", "pg")})
	if len(got) != 0 {
		t.Errorf("loopback-published port must not fire: %+v", got)
	}
}

func TestEvaluate_DedupListenerAndPublished(t *testing.T) {
	got := Evaluate(EvalInput{
		Report: &models.ExposureReport{Listeners: []models.HostListener{
			listener("tcp", "0.0.0.0", 5432, "any"), listener("tcp", "::", 5432, "any"),
		}},
		Published: ParsePublishedPorts("0.0.0.0:5432->5432/tcp", "pg"),
	})
	if len(got) != 1 {
		t.Errorf("v4+v6+docker for one port must be a single finding, got %+v", got)
	}
}

func TestEvaluate_SSH(t *testing.T) {
	got := Evaluate(EvalInput{Report: &models.ExposureReport{SSHD: &models.SSHDExposure{
		PasswordAuth: true, PermitRootLogin: "yes",
	}}})
	if f := find(got, RuleSSHPasswordAuth, ""); f == nil || f.Severity != models.ExposureSeverityMedium {
		t.Errorf("password auth: %+v", got)
	}
	if f := find(got, RuleSSHRootPassword, ""); f == nil || f.Severity != models.ExposureSeverityHigh {
		t.Errorf("root login yes: %+v", got)
	}
	// Hardened and the legacy-safe values do not fire.
	for _, v := range []string{"no", "prohibit-password", "without-password", "forced-commands-only"} {
		got = Evaluate(EvalInput{Report: &models.ExposureReport{SSHD: &models.SSHDExposure{PermitRootLogin: v}}})
		if len(got) != 0 {
			t.Errorf("permitrootlogin %q must not fire: %+v", v, got)
		}
	}
	// sshd absent (nil): nothing.
	if got = Evaluate(EvalInput{Report: &models.ExposureReport{}}); len(got) != 0 {
		t.Errorf("no sshd: %+v", got)
	}
}

func TestEvaluate_NewListener(t *testing.T) {
	cur := []models.HostListener{listener("tcp", "0.0.0.0", 22, "any"), listener("tcp", "0.0.0.0", 9999, "any")}
	prev := []models.HostListener{listener("tcp", "0.0.0.0", 22, "any")}

	// First report ever: nothing is "new".
	if got := Evaluate(EvalInput{Report: &models.ExposureReport{Listeners: cur}, HadState: false}); find(got, RuleNewListener, "tcp/9999") != nil {
		t.Errorf("first report must not flag listeners: %+v", got)
	}
	// Later report: 9999 is new, 22 is not; loopback never counts.
	cur2 := append(cur, listener("tcp", "127.0.0.1", 7000, "loopback"))
	got := Evaluate(EvalInput{Report: &models.ExposureReport{Listeners: cur2}, Previous: prev, HadState: true})
	if f := find(got, RuleNewListener, "tcp/9999"); f == nil || f.Severity != models.ExposureSeverityLow {
		t.Fatalf("new any-scope listener must be low: %+v", got)
	}
	if find(got, RuleNewListener, "tcp/22") != nil || find(got, RuleNewListener, "tcp/7000") != nil {
		t.Errorf("known/loopback listeners must not be new: %+v", got)
	}
	// Next cycle: 9999 is now in Previous but its open finding persists...
	got = Evaluate(EvalInput{Report: &models.ExposureReport{Listeners: cur}, Previous: cur, HadState: true, OpenNewListener: []string{"tcp/9999"}})
	if find(got, RuleNewListener, "tcp/9999") == nil {
		t.Errorf("open new_listener must persist while the port listens: %+v", got)
	}
	// ...and resolves (is absent) once the port disappears.
	got = Evaluate(EvalInput{Report: &models.ExposureReport{Listeners: prev}, Previous: cur, HadState: true, OpenNewListener: []string{"tcp/9999"}})
	if find(got, RuleNewListener, "tcp/9999") != nil {
		t.Errorf("closed port must resolve its finding: %+v", got)
	}
}

func TestEvaluate_NilReport(t *testing.T) {
	if got := Evaluate(EvalInput{}); len(got) != 0 {
		t.Errorf("nil report: %+v", got)
	}
}

func TestEvaluate_DockerEngineEOL(t *testing.T) {
	cases := []struct {
		version  string
		minMajor int
		want     bool
	}{
		{"28.5.2", 29, true},
		{"20.10.24+dfsg1", 29, true},
		{"29.1.0", 29, false},
		{"30.0.0", 29, false},
		{"28.5.2", 0, false}, // disabled
		{"", 29, false},      // old agent or silent daemon
		{"dev", 29, false},
	}
	for _, c := range cases {
		got := Evaluate(EvalInput{
			Report:         &models.ExposureReport{DockerDaemon: &models.DockerDaemonExposure{Version: c.version}},
			DockerMinMajor: c.minMajor,
		})
		f := find(got, RuleDockerEngineEOL, dockerEngineSubject)
		if (f != nil) != c.want {
			t.Errorf("version %q min %d: findings %+v", c.version, c.minMajor, got)
		}
		if f != nil && (f.Severity != models.ExposureSeverityMedium || f.Evidence["version"] != c.version) {
			t.Errorf("finding = %+v", f)
		}
	}
}

func TestParsePublishedPorts(t *testing.T) {
	got := ParsePublishedPorts("0.0.0.0:8080->80/tcp, :::5353->53/udp, 443/tcp, 127.0.0.1:9000->9000/tcp", "c")
	want := []PublishedPort{
		{Proto: "tcp", BindIP: "0.0.0.0", Port: 8080, Container: "c"},
		{Proto: "udp", BindIP: "::", Port: 5353, Container: "c"},
		{Proto: "tcp", BindIP: "127.0.0.1", Port: 9000, Container: "c"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if got := ParsePublishedPorts("", "c"); len(got) != 0 {
		t.Errorf("empty: %+v", got)
	}
}
