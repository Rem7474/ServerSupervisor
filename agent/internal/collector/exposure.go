//go:build linux

// exposure.go collects this host's network attack surface: every listening
// TCP/UDP socket (with the owning process), how the Docker daemon is exposed
// and the effective sshd policy. Passive only — /proc reads, one file read and
// one bounded `sshd -T`. Socket/PID attribution reuses network_flows.go's
// /proc helpers (hexToIP, buildInodeToPID, processCommName).
package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ExposureReport mirrors server/internal/models.ExposureReport (kept in sync
// via the protocol golden fixture, not shared code).
type ExposureReport struct {
	Listeners    []Listener            `json:"listeners"`
	Truncated    bool                  `json:"truncated,omitempty"`
	DockerDaemon *DockerDaemonExposure `json:"docker_daemon,omitempty"`
	SSHD         *SSHDExposure         `json:"sshd,omitempty"`
	HostFirewall *HostFirewall         `json:"host_firewall,omitempty"`
	CollectedAt  time.Time             `json:"collected_at"`
}

// Listener is one listening socket. Scope is loopback | any | specific.
type Listener struct {
	Proto   string `json:"proto"` // tcp | udp
	BindIP  string `json:"bind_ip"`
	Port    int    `json:"port"`
	PID     int    `json:"pid,omitempty"`
	Process string `json:"process,omitempty"`
	Scope   string `json:"scope"`
}

// DockerDaemonExposure describes how dockerd listens beyond its unix socket.
type DockerDaemonExposure struct {
	TCPHosts  []string `json:"tcp_hosts"`
	TLSVerify bool     `json:"tls_verify"`
	Version   string   `json:"version,omitempty"` // engine version, "" when the daemon did not answer
}

// SSHDExposure is the effective sshd policy (`sshd -T`).
type SSHDExposure struct {
	PasswordAuth       bool   `json:"password_auth"`
	PermitRootLogin    string `json:"permit_root_login"` // yes | no | prohibit-password | forced-commands-only
	X11Forwarding      bool   `json:"x11_forwarding"`
	AllowTCPForwarding string `json:"allow_tcp_forwarding"` // yes | no | local | remote
}

const (
	// MaxExposureListeners bounds the report size; extra listeners set Truncated.
	MaxExposureListeners = 512
	exposureTimeout      = 8 * time.Second
	sshdTimeout          = 5 * time.Second

	ScopeLoopback = "loopback"
	ScopeAny      = "any"
	ScopeSpecific = "specific"
)

var (
	dockerDaemonJSONPath = "/etc/docker/daemon.json"
	sshdConfigPath       = "/etc/ssh/sshd_config"

	sshdErrMu   sync.Mutex
	lastSSHDErr string
	// lastSSHDStopped says the failure comes from a service that is not running.
	lastSSHDStopped bool
)

// sshdLastError returns the last `sshd -T` failure ("" when it works or sshd
// is absent); read by CheckConfig.
func sshdLastError() string {
	sshdErrMu.Lock()
	defer sshdErrMu.Unlock()
	return lastSSHDErr
}

// sshdStopped reports whether the last failure is only that of a stopped SSH
// service, whose /run/sshd does not exist.
func sshdStopped() bool {
	sshdErrMu.Lock()
	defer sshdErrMu.Unlock()
	return lastSSHDStopped
}

func setSSHDError(s string) {
	sshdErrMu.Lock()
	lastSSHDErr, lastSSHDStopped = s, false
	sshdErrMu.Unlock()
}

func setSSHDStopped(s string) {
	sshdErrMu.Lock()
	lastSSHDErr, lastSSHDStopped = s, true
	sshdErrMu.Unlock()
}

// sshServiceStopped is true only when systemd says that no SSH service runs:
// without an answer the failure stays a warning. A listening socket counts as
// running: SSH is then reachable while its service is inactive. The unit is
// named ssh on Debian and sshd elsewhere.
func sshServiceStopped(ctx context.Context) bool {
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, sshdTimeout)
	defer cancel()
	// is-active exits non-zero unless every unit runs: only its lines count.
	out, _ := exec.CommandContext(ctx, systemctl, "is-active", "ssh.service", "sshd.service", "ssh.socket", "sshd.socket").Output()
	states := strings.Fields(string(out))
	if len(states) == 0 {
		return false
	}
	for _, s := range states {
		if s != "inactive" && s != "failed" && s != "unknown" {
			return false
		}
	}
	return true
}

// CollectExposure never fails the report cycle: each part degrades alone.
func CollectExposure(ctx context.Context) (*ExposureReport, error) {
	ctx, cancel := context.WithTimeout(ctx, exposureTimeout)
	defer cancel()

	rep := &ExposureReport{CollectedAt: time.Now()}

	var raw []rawListener
	for _, t := range []struct {
		path, proto string
	}{
		{"/proc/net/tcp", "tcp"}, {"/proc/net/tcp6", "tcp"},
		{"/proc/net/udp", "udp"}, {"/proc/net/udp6", "udp"},
	} {
		if data, err := os.ReadFile(t.path); err == nil {
			raw = append(raw, parseListenTable(string(data), t.proto)...)
		}
	}
	inodePID := buildInodeToPID(ctx)
	rep.Listeners, rep.Truncated = finalizeListeners(raw, inodePID, processCommName)

	rep.DockerDaemon = collectDockerDaemonExposure(ctx)
	rep.SSHD = collectSSHD(ctx)
	rep.HostFirewall = collectHostFirewall(ctx)
	return rep, nil
}

type rawListener struct {
	Listener
	inode uint64
}

// parseListenTable extracts LISTEN sockets from a /proc/net/{tcp,udp}[6] dump.
// TCP: state 0A. UDP has no LISTEN: an unconnected bound socket is state 07
// with a zero remote port.
func parseListenTable(content, proto string) []rawListener {
	var out []rawListener
	for i, line := range strings.Split(content, "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		localIP, localPort, ok := parseHexAddr(f[1])
		if !ok {
			continue
		}
		_, remotePort, ok := parseHexAddr(f[2])
		if !ok {
			continue
		}
		switch proto {
		case "tcp":
			if f[3] != "0A" {
				continue
			}
		case "udp":
			if f[3] != "07" || remotePort != 0 {
				continue
			}
		}
		inode, _ := strconv.ParseUint(f[9], 10, 64)
		out = append(out, rawListener{
			Listener: Listener{Proto: proto, BindIP: localIP, Port: localPort, Scope: listenScope(localIP)},
			inode:    inode,
		})
	}
	return out
}

// listenScope classifies a bind address. IPv4-mapped IPv6 is handled by net.IP.
func listenScope(bindIP string) string {
	ip := net.ParseIP(bindIP)
	switch {
	case ip == nil:
		return ScopeSpecific
	case ip.IsUnspecified():
		return ScopeAny
	case ip.IsLoopback():
		return ScopeLoopback
	default:
		return ScopeSpecific
	}
}

// finalizeListeners attributes processes, orders (widest exposure first so a
// truncation drops loopback sockets, never "any" ones) and bounds the list.
func finalizeListeners(raw []rawListener, inodePID map[uint64]int, comm func(int) string) ([]Listener, bool) {
	out := make([]Listener, 0, len(raw))
	seen := map[string]struct{}{}
	for _, r := range raw {
		key := r.Proto + "|" + r.BindIP + "|" + strconv.Itoa(r.Port)
		if _, dup := seen[key]; dup {
			continue // SO_REUSEPORT workers: one row per bind
		}
		seen[key] = struct{}{}
		l := r.Listener
		if pid, ok := inodePID[r.inode]; ok {
			l.PID = pid
			l.Process = comm(pid)
		}
		out = append(out, l)
	}
	rank := map[string]int{ScopeAny: 0, ScopeSpecific: 1, ScopeLoopback: 2}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Scope] != rank[out[j].Scope] {
			return rank[out[i].Scope] < rank[out[j].Scope]
		}
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		if out[i].Proto != out[j].Proto {
			return out[i].Proto < out[j].Proto
		}
		return out[i].BindIP < out[j].BindIP
	})
	if len(out) > MaxExposureListeners {
		return out[:MaxExposureListeners], true
	}
	return out, false
}

// collectDockerDaemonExposure merges daemon.json and the running dockerd
// command line. Returns nil when no daemon is detected at all.
func collectDockerDaemonExposure(ctx context.Context) *DockerDaemonExposure {
	var hosts []string
	tlsVerify := false
	found := false

	if data, err := os.ReadFile(dockerDaemonJSONPath); err == nil {
		found = true
		h, tv := parseDaemonJSON(data)
		hosts = append(hosts, h...)
		tlsVerify = tlsVerify || tv
	}
	if args := findDockerdArgs(ctx); args != nil {
		found = true
		h, tv := parseDockerdArgs(args)
		hosts = append(hosts, h...)
		tlsVerify = tlsVerify || tv
	}
	if !found {
		return nil
	}
	return &DockerDaemonExposure{TCPHosts: dedupStrings(hosts), TLSVerify: tlsVerify, Version: dockerEngineVersion(ctx)}
}

// dockerEngineVersion asks the daemon for its version; a variable so tests run
// without one.
var dockerEngineVersion = func(ctx context.Context) string {
	client, err := newDockerClient()
	if err != nil {
		return ""
	}
	env, err := client.VersionWithContext(ctx)
	if err != nil {
		return ""
	}
	return env.Get("Version")
}

func parseDaemonJSON(data []byte) (tcpHosts []string, tlsVerify bool) {
	var c struct {
		Hosts     []string `json:"hosts"`
		TLSVerify bool     `json:"tlsverify"`
	}
	if json.Unmarshal(data, &c) != nil {
		return nil, false
	}
	for _, h := range c.Hosts {
		if strings.HasPrefix(h, "tcp://") {
			tcpHosts = append(tcpHosts, h)
		}
	}
	return tcpHosts, c.TLSVerify
}

// parseDockerdArgs reads -H/--host tcp://… and --tlsverify[=bool].
func parseDockerdArgs(args []string) (tcpHosts []string, tlsVerify bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		var val string
		switch {
		case a == "-H" || a == "--host":
			if i+1 < len(args) {
				val = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "-H="):
			val = strings.TrimPrefix(a, "-H=")
		case strings.HasPrefix(a, "--host="):
			val = strings.TrimPrefix(a, "--host=")
		case a == "--tlsverify":
			tlsVerify = true
		case strings.HasPrefix(a, "--tlsverify="):
			tlsVerify = strings.TrimPrefix(a, "--tlsverify=") == "true"
		}
		if strings.HasPrefix(val, "tcp://") {
			tcpHosts = append(tcpHosts, val)
		}
	}
	return tcpHosts, tlsVerify
}

// findDockerdArgs returns the argv of the dockerd process, or nil.
func findDockerdArgs(ctx context.Context) []string {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	for i, e := range entries {
		if i%50 == 0 && ctx.Err() != nil {
			return nil
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || processCommName(pid) != "dockerd" {
			continue
		}
		data, err := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
	}
	return nil
}

func dedupStrings(in []string) []string {
	out := []string{}
	seen := map[string]struct{}{}
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

// findSSHD locates the sshd binary ("" when absent). /usr/sbin is often not in
// a service's PATH.
func findSSHD() string {
	if p, err := exec.LookPath("sshd"); err == nil {
		return p
	}
	for _, p := range []string{"/usr/sbin/sshd", "/sbin/sshd", "/usr/local/sbin/sshd"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// runSSHD executes `sshd <flag>` within sshdTimeout and returns stdout or the
// trimmed stderr (falling back to err.Error()).
func runSSHD(ctx context.Context, bin, flag string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, sshdTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, flag)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", msg, err
	}
	return string(out), "", nil
}

// collectSSHD returns nil when sshd is absent or its effective config cannot be
// read (the failure is surfaced by CheckConfig, never as a fake "safe" policy).
// Prefer `sshd -G` (OpenSSH 9.3+): it prints the same effective config as
// `sshd -T` without requiring /run/sshd (absent on socket-activated ssh.socket
// hosts before the first connection) or private host keys. Fall back to
// `sshd -T` on older OpenSSH where -G does not exist, and if that fails solely
// because /run/sshd is missing while SSH is active (e.g. OpenSSH 8.9 under
// ssh.socket), passively parse /etc/ssh/sshd_config and its Includes.
func collectSSHD(ctx context.Context) *SSHDExposure {
	bin := findSSHD()
	if bin == "" {
		setSSHDError("")
		return nil
	}
	if out, _, err := runSSHD(ctx, bin, "-G"); err == nil {
		setSSHDError("")
		return parseSSHDConfig(out)
	}
	out, msg, err := runSSHD(ctx, bin, "-T")
	if err != nil {
		if strings.Contains(msg, "/run/sshd") {
			if sshServiceStopped(ctx) {
				setSSHDStopped(msg)
				return nil
			}
			if pol, parseErr := parseSSHDConfigFile(sshdConfigPath); parseErr == nil {
				setSSHDError("")
				return pol
			}
		}
		setSSHDError(msg)
		return nil
	}
	setSSHDError("")
	return parseSSHDConfig(out)
}

const maxSSHDIncludeDepth = 8

type sshdConfigAcc struct {
	policy              SSHDExposure
	seenPasswordAuth    bool
	seenPermitRootLogin bool
	seenX11Forwarding   bool
	seenAllowTCPFwd     bool
}

// parseSSHDConfigFile reads sshd_config (following Include directives in place)
// using OpenSSH's first-match-wins semantics and defaults.
func parseSSHDConfigFile(path string) (*SSHDExposure, error) {
	acc := sshdConfigAcc{
		policy: SSHDExposure{
			PasswordAuth:       true,
			PermitRootLogin:    "prohibit-password",
			X11Forwarding:      false,
			AllowTCPForwarding: "yes",
		},
	}
	if err := acc.readFile(path, filepath.Dir(path), 0); err != nil {
		return nil, err
	}
	return &acc.policy, nil
}

func (a *sshdConfigAcc) readFile(path, baseDir string, depth int) error {
	if depth > maxSSHDIncludeDepth {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	inNonMatchingBlock := false
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := splitSSHDDirective(line)
		if !ok {
			continue
		}
		if k == "match" {
			inNonMatchingBlock = !strings.EqualFold(strings.TrimSpace(v), "all")
			continue
		}
		if inNonMatchingBlock {
			continue
		}
		if k == "include" {
			for _, pat := range strings.Fields(v) {
				pat = strings.Trim(pat, `"`)
				if pat == "" {
					continue
				}
				if !filepath.IsAbs(pat) {
					pat = filepath.Join(baseDir, pat)
				}
				matches, _ := filepath.Glob(pat)
				for _, m := range matches {
					if err := a.readFile(m, baseDir, depth+1); err != nil {
						return err
					}
				}
			}
			continue
		}
		lv := strings.ToLower(v)
		switch k {
		case "passwordauthentication":
			if !a.seenPasswordAuth {
				a.policy.PasswordAuth = lv == "yes"
				a.seenPasswordAuth = true
			}
		case "permitrootlogin":
			if !a.seenPermitRootLogin {
				a.policy.PermitRootLogin = lv
				a.seenPermitRootLogin = true
			}
		case "x11forwarding":
			if !a.seenX11Forwarding {
				a.policy.X11Forwarding = lv == "yes"
				a.seenX11Forwarding = true
			}
		case "allowtcpforwarding":
			if !a.seenAllowTCPFwd {
				a.policy.AllowTCPForwarding = lv
				a.seenAllowTCPFwd = true
			}
		}
	}
	return nil
}

// splitSSHDDirective splits a non-comment sshd_config line into its lowercased
// keyword and trimmed value. OpenSSH accepts whitespace and/or a single '='.
func splitSSHDDirective(line string) (key, val string, ok bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", "", false
	}
	sep := strings.IndexAny(s, " \t=")
	if sep <= 0 {
		return "", "", false
	}
	key = strings.ToLower(s[:sep])
	rest := strings.TrimSpace(s[sep:])
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "="))
	if rest == "" {
		return "", "", false
	}
	if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
		rest = rest[1 : len(rest)-1]
	}
	return key, rest, true
}

// parseSSHDConfig parses `sshd -T` output (lowercase "keyword value" lines).
func parseSSHDConfig(out string) *SSHDExposure {
	s := &SSHDExposure{}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "passwordauthentication":
			s.PasswordAuth = v == "yes"
		case "permitrootlogin":
			s.PermitRootLogin = v
		case "x11forwarding":
			s.X11Forwarding = v == "yes"
		case "allowtcpforwarding":
			s.AllowTCPForwarding = v
		}
	}
	return s
}
