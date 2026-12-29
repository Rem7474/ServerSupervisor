//go:build linux

package collector

import (
	"context"
	"net"
	"os"
	"path/filepath"

	"fmt"
	"github.com/serversupervisor/agent/internal/config"
	"strings"
	"testing"
)

const tcpHeader = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"

func tcpLine(sl int, local, remote, state string, inode int) string {
	return fmt.Sprintf("   %d: %s %s %s 00000000:00000000 00:00000000 00000000     0        0 %d 1 0000000000000000 100 0 0 10 0\n",
		sl, local, remote, state, inode)
}

func TestParseListenTable_TCPScopes(t *testing.T) {
	zero4 := "00000000:0000"
	content := tcpHeader +
		tcpLine(0, "00000000:1F90", zero4, "0A", 100) + // 0.0.0.0:8080
		tcpLine(1, "0100007F:1538", zero4, "0A", 101) + // 127.0.0.1:5432
		tcpLine(2, "0A01A8C0:0016", zero4, "0A", 102) + // 192.168.1.10:22
		tcpLine(3, "0A01A8C0:C350", "0A01A8C0:0016", "01", 103) + // ESTABLISHED: ignored
		tcpLine(4, "0000000000000000FFFF00000100007F:1538", "00000000000000000000000000000000:0000", "0A", 104) + // ::ffff:127.0.0.1
		tcpLine(5, "0000000000000000FFFF000000000000:0BB8", "00000000000000000000000000000000:0000", "0A", 105) // ::ffff:0.0.0.0

	got := parseListenTable(content, "tcp")
	if len(got) != 5 {
		t.Fatalf("want 5 listeners (ESTABLISHED excluded), got %d: %+v", len(got), got)
	}
	want := []struct {
		ip    string
		port  int
		scope string
	}{
		{"0.0.0.0", 8080, ScopeAny},
		{"127.0.0.1", 5432, ScopeLoopback},
		{"192.168.1.10", 22, ScopeSpecific},
		{"127.0.0.1", 5432, ScopeLoopback}, // v4-mapped loopback
		{"0.0.0.0", 3000, ScopeAny},        // v4-mapped any
	}
	for i, w := range want {
		g := got[i]
		if g.BindIP != w.ip || g.Port != w.port || g.Scope != w.scope {
			t.Errorf("listener %d = %s:%d %s, want %s:%d %s", i, g.BindIP, g.Port, g.Scope, w.ip, w.port, w.scope)
		}
	}
	if got[0].inode != 100 {
		t.Errorf("inode not captured: %d", got[0].inode)
	}
}

func TestParseListenTable_IPv6(t *testing.T) {
	z6 := "00000000000000000000000000000000:0000"
	content := tcpHeader +
		tcpLine(0, "00000000000000000000000000000000:0947", z6, "0A", 1) + // [::]:2375
		tcpLine(1, "00000000000000000000000001000000:0016", z6, "0A", 2) // [::1]:22
	got := parseListenTable(content, "tcp")
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].BindIP != "::" || got[0].Port != 2375 || got[0].Scope != ScopeAny {
		t.Errorf("[::]:2375 = %+v", got[0])
	}
	if got[1].BindIP != "::1" || got[1].Scope != ScopeLoopback {
		t.Errorf("[::1] = %+v", got[1])
	}
}

func TestParseListenTable_UDPOnlyUnconnected(t *testing.T) {
	content := tcpHeader +
		tcpLine(0, "00000000:006F", "00000000:0000", "07", 1) + // 0.0.0.0:111 bound
		tcpLine(1, "0A01A8C0:CC00", "08080808:0035", "01", 2) + // connected UDP: ignored
		tcpLine(2, "0100007F:0035", "00000000:0000", "07", 3)
	got := parseListenTable(content, "udp")
	if len(got) != 2 || got[0].Port != 111 || got[0].Proto != "udp" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseListenTable_Malformed(t *testing.T) {
	content := tcpHeader + "garbage line\n   0: ZZZZ:1F90 00000000:0000 0A x x x x x x 1\n"
	if got := parseListenTable(content, "tcp"); len(got) != 0 {
		t.Fatalf("malformed lines must be skipped, got %+v", got)
	}
}

func TestFinalizeListeners_TruncationKeepsWidestScope(t *testing.T) {
	var raw []rawListener
	for p := 1; p <= MaxExposureListeners; p++ { // fill with loopback
		raw = append(raw, rawListener{Listener: Listener{Proto: "tcp", BindIP: "127.0.0.1", Port: p, Scope: ScopeLoopback}})
	}
	raw = append(raw, rawListener{Listener: Listener{Proto: "tcp", BindIP: "0.0.0.0", Port: 2375, Scope: ScopeAny}, inode: 9})
	got, trunc := finalizeListeners(raw, map[uint64]int{9: 42}, func(int) string { return "dockerd" })
	if !trunc || len(got) != MaxExposureListeners {
		t.Fatalf("trunc=%v len=%d", trunc, len(got))
	}
	if got[0].Port != 2375 || got[0].Scope != ScopeAny || got[0].PID != 42 || got[0].Process != "dockerd" {
		t.Errorf("the any-scope listener must survive truncation and be attributed: %+v", got[0])
	}
}

func TestFinalizeListeners_DedupAndNoTruncation(t *testing.T) {
	l := Listener{Proto: "tcp", BindIP: "0.0.0.0", Port: 80, Scope: ScopeAny}
	got, trunc := finalizeListeners([]rawListener{{Listener: l}, {Listener: l}}, nil, nil)
	if trunc || len(got) != 1 {
		t.Fatalf("dup SO_REUSEPORT rows must collapse: trunc=%v %+v", trunc, got)
	}
}

func TestParseDaemonJSON(t *testing.T) {
	h, tv := parseDaemonJSON([]byte(`{"hosts":["unix:///var/run/docker.sock","tcp://0.0.0.0:2375"],"tlsverify":false}`))
	if len(h) != 1 || h[0] != "tcp://0.0.0.0:2375" || tv {
		t.Errorf("plain TCP: %v %v", h, tv)
	}
	h, tv = parseDaemonJSON([]byte(`{"hosts":["tcp://0.0.0.0:2376"],"tlsverify":true,"tlscert":"/c"}`))
	if len(h) != 1 || !tv {
		t.Errorf("TLS: %v %v", h, tv)
	}
	h, tv = parseDaemonJSON([]byte(`{"log-driver":"json-file"}`))
	if len(h) != 0 || tv {
		t.Errorf("no hosts: %v %v", h, tv)
	}
	if h, tv = parseDaemonJSON([]byte(`not json`)); h != nil || tv {
		t.Errorf("invalid JSON must be ignored")
	}
}

func TestParseDockerdArgs(t *testing.T) {
	args := strings.Fields("/usr/bin/dockerd -H fd:// -H tcp://0.0.0.0:2375 --containerd=/run/containerd/containerd.sock")
	h, tv := parseDockerdArgs(args)
	if len(h) != 1 || h[0] != "tcp://0.0.0.0:2375" || tv {
		t.Errorf("space form: %v %v", h, tv)
	}
	h, tv = parseDockerdArgs(strings.Fields("dockerd --host=tcp://10.0.0.1:2376 --tlsverify"))
	if len(h) != 1 || !tv {
		t.Errorf("equals form + tlsverify: %v %v", h, tv)
	}
	_, tv = parseDockerdArgs(strings.Fields("dockerd --tlsverify=false -H tcp://0.0.0.0:2375"))
	if tv {
		t.Error("--tlsverify=false must not count as verified")
	}
	if h, _ = parseDockerdArgs(strings.Fields("dockerd -H fd://")); len(h) != 0 {
		t.Errorf("fd:// is not TCP: %v", h)
	}
}

// Real `sshd -T` excerpt (OpenSSH 9.6, Ubuntu 24.04).
const sshdTOutput = `port 22
addressfamily any
listenaddress 0.0.0.0:22
logingracetime 120
permitrootlogin without-password
x11forwarding yes
allowtcpforwarding yes
passwordauthentication yes
pubkeyauthentication yes
`

func TestParseSSHDConfig(t *testing.T) {
	s := parseSSHDConfig(sshdTOutput)
	if !s.PasswordAuth || !s.X11Forwarding || s.PermitRootLogin != "without-password" || s.AllowTCPForwarding != "yes" {
		t.Errorf("got %+v", s)
	}
	s = parseSSHDConfig("permitrootlogin no\npasswordauthentication no\nx11forwarding no\nallowtcpforwarding local\n")
	if s.PasswordAuth || s.X11Forwarding || s.PermitRootLogin != "no" || s.AllowTCPForwarding != "local" {
		t.Errorf("hardened: %+v", s)
	}
}

func writeFakeSSHD(t *testing.T, script string) {
	t.Helper()
	writeFakeCommand(t, "sshd", script)
}

func writeFakeCommand(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestCollectSSHD_ParsesPolicyAndClearsError(t *testing.T) {
	setSSHDError("stale")
	writeFakeSSHD(t, `printf 'passwordauthentication yes\npermitrootlogin yes\nx11forwarding no\nallowtcpforwarding local\n'`)
	got := collectSSHD(context.Background())
	if got == nil || !got.PasswordAuth || got.PermitRootLogin != "yes" || got.X11Forwarding || got.AllowTCPForwarding != "local" {
		t.Fatalf("sshd policy = %+v", got)
	}
	if e := sshdLastError(); e != "" {
		t.Fatalf("error should be cleared on success, got %q", e)
	}
}

func TestCollectSSHD_PrefersGOverT(t *testing.T) {
	setSSHDError("stale")
	// Ubuntu 24.04 with ssh.socket active before any connection: /run/sshd is
	// absent so `sshd -T` fails, while `sshd -G` (OpenSSH 9.3+) prints the
	// effective config without checking /run/sshd.
	writeFakeSSHD(t, `case "$1" in
-G) printf 'passwordauthentication no\npermitrootlogin prohibit-password\nx11forwarding no\nallowtcpforwarding yes\n' ;;
-T) echo "Missing privilege separation directory: /run/sshd" >&2; exit 255 ;;
*) exit 2 ;;
esac`)
	got := collectSSHD(context.Background())
	if got == nil || got.PasswordAuth || got.PermitRootLogin != "prohibit-password" || got.X11Forwarding || got.AllowTCPForwarding != "yes" {
		t.Fatalf("sshd policy = %+v", got)
	}
	if e := sshdLastError(); e != "" {
		t.Fatalf("error should be cleared on -G success, got %q", e)
	}
}

func TestCollectSSHD_FallsBackToTWhenGUnsupported(t *testing.T) {
	setSSHDError("stale")
	// OpenSSH < 9.3 rejects -G; collectSSHD must fall back to -T.
	writeFakeSSHD(t, `case "$1" in
-G) echo "sshd: illegal option -- G" >&2; exit 1 ;;
-T) printf 'passwordauthentication yes\npermitrootlogin no\nx11forwarding no\nallowtcpforwarding no\n' ;;
*) exit 2 ;;
esac`)
	got := collectSSHD(context.Background())
	if got == nil || !got.PasswordAuth || got.PermitRootLogin != "no" || got.X11Forwarding || got.AllowTCPForwarding != "no" {
		t.Fatalf("sshd policy = %+v", got)
	}
	if e := sshdLastError(); e != "" {
		t.Fatalf("error should be cleared on -T fallback success, got %q", e)
	}
}

func TestCollectSSHD_FailureIsNotASafePolicy(t *testing.T) {
	writeFakeSSHD(t, `echo "no hostkeys available" >&2; exit 1`)
	if got := collectSSHD(context.Background()); got != nil {
		t.Fatalf("failed sshd -T must report nothing, got %+v", got)
	}
	if e := sshdLastError(); !strings.Contains(e, "no hostkeys") {
		t.Fatalf("stderr not kept for diagnostics: %q", e)
	}
}

func TestCollectSSHD_FailureWithoutStderrUsesErr(t *testing.T) {
	writeFakeSSHD(t, `exit 3`)
	if collectSSHD(context.Background()) != nil || !strings.Contains(sshdLastError(), "exit status 3") {
		t.Fatalf("expected exit error recorded, got %q", sshdLastError())
	}
}

func TestCheckConfig_WarnsWhenSSHDFails(t *testing.T) {
	setSSHDError("boom")
	t.Cleanup(func() { setSSHDError("") })
	issues := CheckConfig(&config.Config{CollectExposure: true})
	found := false
	for _, i := range issues {
		if i.Collector == "exposure" && i.Severity == DiagnosticWarning && strings.Contains(i.Message, "boom") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no exposure warning in %+v", issues)
	}
	for _, i := range CheckConfig(&config.Config{CollectExposure: false}) {
		if i.Collector == "exposure" {
			t.Fatalf("disabled collector must not warn: %+v", i)
		}
	}
}

func TestCollectSSHD_StoppedServiceIsInformation(t *testing.T) {
	oldCfg := sshdConfigPath
	sshdConfigPath = filepath.Join(t.TempDir(), "nonexistent-sshd_config")
	t.Cleanup(func() { sshdConfigPath = oldCfg })

	const missing = `echo "Missing privilege separation directory: /run/sshd" >&2; exit 255`
	for _, c := range []struct {
		name, sshd, systemctl string
		want                  DiagnosticSeverity
	}{
		{"service stopped", missing, `printf 'inactive\ninactive\n'; exit 3`, DiagnosticInfo},
		{"service failed", missing, `printf 'failed\nunknown\n'; exit 3`, DiagnosticInfo},
		{"service running", missing, `printf 'active\ninactive\n'; exit 3`, DiagnosticWarning},
		{"started on demand by its socket", missing,
			`for u in "$@"; do case $u in is-active) ;; ssh.socket) echo active ;; *) echo inactive ;; esac; done; exit 3`, DiagnosticWarning},
		{"systemd does not answer", missing, `exit 1`, DiagnosticWarning},
		{"other failure, service stopped", `echo "no hostkeys available" >&2; exit 1`, `printf 'inactive\n'; exit 3`, DiagnosticWarning},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Cleanup(func() { setSSHDError("") })
			writeFakeSSHD(t, c.sshd)
			writeFakeCommand(t, "systemctl", c.systemctl)
			if collectSSHD(context.Background()) != nil {
				t.Fatal("a failed sshd -T must report no policy")
			}
			var got []DiagnosticSeverity
			for _, i := range CheckConfig(&config.Config{CollectExposure: true}) {
				if i.Collector == "exposure" {
					got = append(got, i.Severity)
				}
			}
			if len(got) != 1 || got[0] != c.want {
				t.Errorf("severities = %v, want %s", got, c.want)
			}
		})
	}
}

func TestCollectSSHD_FallbackToConfigFileOnSocketActivation(t *testing.T) {
	// Ubuntu 22.04 (OpenSSH 8.9) with ssh.socket active before any connection:
	// -G is unsupported and -T fails on missing /run/sshd. collectSSHD must
	// passively parse sshd_config + Include drop-ins with first-match-wins.
	dir := t.TempDir()
	dropInDir := filepath.Join(dir, "sshd_config.d")
	if err := os.MkdirAll(dropInDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropInDir, "50-cloud-init.conf"), []byte("PasswordAuthentication no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(dir, "sshd_config")
	mainCfg := strings.Join([]string{
		"# comment",
		"Include sshd_config.d/*.conf",
		"PasswordAuthentication yes", // must lose to 50-cloud-init.conf
		`PermitRootLogin = "yes"`,
		"X11Forwarding yes",
		"Match User alice",
		"  AllowTcpForwarding no", // conditional Match block ignored
		"Match all",
		"  AllowTcpForwarding local",
	}, "\n")
	if err := os.WriteFile(cfgFile, []byte(mainCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	oldCfg := sshdConfigPath
	sshdConfigPath = cfgFile
	t.Cleanup(func() {
		sshdConfigPath = oldCfg
		setSSHDError("")
	})

	writeFakeSSHD(t, `case "$1" in
-G) echo "unknown option -- G" >&2; exit 1 ;;
-T) echo "Missing privilege separation directory: /run/sshd" >&2; exit 255 ;;
*) exit 2 ;;
esac`)
	writeFakeCommand(t, "systemctl", `for u in "$@"; do case $u in is-active) ;; ssh.socket) echo active ;; *) echo inactive ;; esac; done; exit 3`)

	got := collectSSHD(context.Background())
	if got == nil {
		t.Fatalf("expected policy from sshd_config fallback, got nil (err=%q)", sshdLastError())
	}
	if got.PasswordAuth || got.PermitRootLogin != "yes" || !got.X11Forwarding || got.AllowTCPForwarding != "local" {
		t.Fatalf("unexpected policy: %+v", got)
	}
	if e := sshdLastError(); e != "" {
		t.Fatalf("error should be cleared on fallback success, got %q", e)
	}
}

func TestParseSSHDConfigFile_Defaults(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "sshd_config")
	if err := os.WriteFile(cfgFile, []byte("# empty config\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := parseSSHDConfigFile(cfgFile)
	if err != nil {
		t.Fatalf("parseSSHDConfigFile: %v", err)
	}
	if !got.PasswordAuth || got.PermitRootLogin != "prohibit-password" || got.X11Forwarding || got.AllowTCPForwarding != "yes" {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestCollectDockerDaemonExposure_FromDaemonJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "daemon.json")
	if err := os.WriteFile(p, []byte(`{"hosts":["unix:///var/run/docker.sock","tcp://0.0.0.0:2375"],"tlsverify":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old := dockerDaemonJSONPath
	dockerDaemonJSONPath = p
	t.Cleanup(func() { dockerDaemonJSONPath = old })
	oldVersion := dockerEngineVersion
	dockerEngineVersion = func(context.Context) string { return "29.1.0" }
	t.Cleanup(func() { dockerEngineVersion = oldVersion })
	got := collectDockerDaemonExposure(context.Background())
	if got != nil && got.Version != "29.1.0" {
		t.Errorf("version = %q", got.Version)
	}
	if got == nil || len(got.TCPHosts) != 1 || got.TCPHosts[0] != "tcp://0.0.0.0:2375" || got.TLSVerify {
		t.Fatalf("daemon exposure = %+v", got)
	}
}

func TestDedupStrings(t *testing.T) {
	got := dedupStrings([]string{"a", "b", "a", "c", "b"})
	if strings.Join(got, ",") != "a,b,c" {
		t.Fatalf("dedup = %v", got)
	}
	if got := dedupStrings(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil input must yield empty non-nil slice, got %#v", got)
	}
}

func TestCollectExposure_LiveListener(t *testing.T) {
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	rep, err := CollectExposure(context.Background())
	if err != nil || rep == nil || rep.CollectedAt.IsZero() {
		t.Fatalf("report = %+v, err = %v", rep, err)
	}
	for _, l := range rep.Listeners {
		if l.Proto == "tcp" && l.Port == port {
			if l.Scope != ScopeAny {
				t.Fatalf("0.0.0.0 listener scope = %q, want any", l.Scope)
			}
			return
		}
	}
	t.Fatalf("our listener on %d not found among %d listeners", port, len(rep.Listeners))
}
