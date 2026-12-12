//go:build linux

package collector

import (
	"fmt"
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
