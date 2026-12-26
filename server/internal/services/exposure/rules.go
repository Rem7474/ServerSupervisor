package exposure

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// Rule keys. The catalog is code, not data: each rule is a small function of
// the host's reported state.
const (
	RuleDockerAPIPlainTCP    = "docker_api_plain_tcp"
	RuleSensitivePortExposed = "sensitive_port_exposed"
	RuleAdminUIExposed       = "admin_ui_exposed"
	RuleSSHPasswordAuth      = "ssh_password_auth"
	RuleSSHRootPassword      = "ssh_root_password"
	RuleNewListener          = "new_listener"
	RuleDockerEngineEOL      = "docker_engine_eol"
)

const (
	dockerAPIPlainPort        = 2375
	dockerAPISubject          = "docker-api"
	dockerEngineSubject       = "docker-engine"
	scopeAny                  = "any"
	protoTCP                  = "tcp"
	sourceListener            = "listener"
	sourceDockerPublishedPort = "docker_published_port"
)

// sensitivePorts are services that should never face a network they don't
// have to (databases, brokers, file shares, orchestration APIs).
var sensitivePorts = map[int]string{
	5432: "PostgreSQL", 3306: "MySQL/MariaDB", 6379: "Redis", 27017: "MongoDB",
	9200: "Elasticsearch", 11211: "Memcached", 1883: "MQTT", 2049: "NFS",
	111: "rpcbind", 445: "SMB", 5900: "VNC", 3389: "RDP", 10250: "kubelet",
	8500: "Consul", 8200: "Vault",
}

// adminUIPorts are management interfaces; exposing them is often intentional,
// hence a lower severity (acknowledge with a reason when it is).
var adminUIPorts = map[int]string{
	8006: "Proxmox VE", 8007: "Proxmox Backup Server", 9000: "Portainer",
	9443: "Portainer (TLS)", 81: "Nginx Proxy Manager admin",
}

// PublishedPort is a host port published by a running Docker container. With
// userland-proxy disabled no docker-proxy socket shows up in /proc/net/tcp, so
// these are merged into the listener view.
type PublishedPort struct {
	Proto     string
	BindIP    string
	Port      int
	Container string
}

// EvalInput is everything Evaluate needs; it performs no I/O.
type EvalInput struct {
	Report    *models.ExposureReport
	Published []PublishedPort
	// Previous is the listener set stored before this report. HadState is false
	// for a host's very first report, so its initial listeners are not "new".
	Previous []models.HostListener
	HadState bool
	// OpenNewListener holds the subjects of currently-open new_listener
	// findings: they stay open while their port is still listening.
	OpenNewListener []string
	// DockerMinMajor is the oldest engine major version still considered
	// maintained; 0 disables docker_engine_eol.
	DockerMinMajor int
}

// Evaluate returns the findings that are true right now.
func Evaluate(in EvalInput) []database.ExposureFindingInput {
	var out []database.ExposureFindingInput
	r := in.Report
	if r == nil {
		return out
	}

	type exposed struct {
		proto, bindIP, process, source, container string
		port                                      int
	}
	var anyScope []exposed
	for _, l := range r.Listeners {
		if l.Scope == scopeAny {
			anyScope = append(anyScope, exposed{l.Proto, l.BindIP, l.Process, sourceListener, "", l.Port})
		}
	}
	for _, p := range in.Published {
		if isAnyAddr(p.BindIP) {
			anyScope = append(anyScope, exposed{p.Proto, p.BindIP, "", sourceDockerPublishedPort, p.Container, p.Port})
		}
	}

	// Docker API: daemon configuration and/or an any-scope 2375.
	dockerEvidence := map[string]any{}
	if d := r.DockerDaemon; d != nil && len(d.TCPHosts) > 0 && !d.TLSVerify {
		dockerEvidence["tcp_hosts"] = d.TCPHosts
		dockerEvidence["tls_verify"] = false
	}
	for _, e := range anyScope {
		if e.proto == protoTCP && e.port == dockerAPIPlainPort {
			dockerEvidence["listener"] = fmt.Sprintf("%s:%d", e.bindIP, e.port)
		}
	}
	if len(dockerEvidence) > 0 {
		out = append(out, database.ExposureFindingInput{
			RuleKey: RuleDockerAPIPlainTCP, Subject: dockerAPISubject,
			Severity: models.ExposureSeverityCritical, Evidence: dockerEvidence,
		})
	}

	if d := r.DockerDaemon; d != nil {
		if major, ok := engineMajor(d.Version); ok && major < in.DockerMinMajor {
			out = append(out, database.ExposureFindingInput{
				RuleKey: RuleDockerEngineEOL, Subject: dockerEngineSubject, Severity: models.ExposureSeverityMedium,
				Evidence: map[string]any{"version": d.Version, "min_major": in.DockerMinMajor},
			})
		}
	}

	seen := map[string]bool{}
	for _, e := range anyScope {
		subject := e.proto + "/" + strconv.Itoa(e.port)
		if seen[subject] {
			continue
		}
		ev := map[string]any{"proto": e.proto, "port": e.port, "bind_ip": e.bindIP, "source": e.source}
		if e.process != "" {
			ev["process"] = e.process
		}
		if e.container != "" {
			ev["container"] = e.container
		}
		if name, ok := sensitivePorts[e.port]; ok {
			seen[subject] = true
			ev["service"] = name
			out = append(out, database.ExposureFindingInput{
				RuleKey: RuleSensitivePortExposed, Subject: subject, Severity: models.ExposureSeverityHigh, Evidence: ev,
			})
		} else if name, ok := adminUIPorts[e.port]; ok && e.proto == protoTCP {
			seen[subject] = true
			ev["service"] = name
			out = append(out, database.ExposureFindingInput{
				RuleKey: RuleAdminUIExposed, Subject: subject, Severity: models.ExposureSeverityMedium, Evidence: ev,
			})
		}
	}

	if s := r.SSHD; s != nil {
		if s.PasswordAuth {
			out = append(out, database.ExposureFindingInput{
				RuleKey: RuleSSHPasswordAuth, Severity: models.ExposureSeverityMedium,
				Evidence: map[string]any{"password_authentication": true},
			})
		}
		if s.PermitRootLogin == "yes" {
			out = append(out, database.ExposureFindingInput{
				RuleKey: RuleSSHRootPassword, Severity: models.ExposureSeverityHigh,
				Evidence: map[string]any{"permit_root_login": s.PermitRootLogin},
			})
		}
	}

	out = append(out, newListenerFindings(in, anyListenersByKey(r.Listeners))...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RuleKey != out[j].RuleKey {
			return out[i].RuleKey < out[j].RuleKey
		}
		return out[i].Subject < out[j].Subject
	})
	return out
}

// anyListenersByKey returns the any-scope listeners keyed "proto/port".
func anyListenersByKey(ls []models.HostListener) map[string]models.HostListener {
	m := map[string]models.HostListener{}
	for _, l := range ls {
		if l.Scope == scopeAny {
			m[l.Proto+"/"+strconv.Itoa(l.Port)] = l
		}
	}
	return m
}

// newListenerFindings keeps already-open new_listener findings while their
// port still listens on any address, and opens one for each any-scope port
// absent from the previous state. A host's first report opens nothing.
func newListenerFindings(in EvalInput, current map[string]models.HostListener) []database.ExposureFindingInput {
	keep := map[string]bool{}
	for _, s := range in.OpenNewListener {
		if _, still := current[s]; still {
			keep[s] = true
		}
	}
	if in.HadState {
		prev := map[string]bool{}
		for _, l := range in.Previous {
			prev[l.Proto+"/"+strconv.Itoa(l.Port)] = true
		}
		for s := range current {
			if !prev[s] {
				keep[s] = true
			}
		}
	}
	var out []database.ExposureFindingInput
	for s := range keep {
		l := current[s]
		ev := map[string]any{"proto": l.Proto, "port": l.Port, "bind_ip": l.BindIP}
		if l.Process != "" {
			ev["process"] = l.Process
		}
		out = append(out, database.ExposureFindingInput{
			RuleKey: RuleNewListener, Subject: s, Severity: models.ExposureSeverityLow, Evidence: ev,
		})
	}
	return out
}

// engineMajor reads the major number of a Docker version ("29.1.3",
// "20.10.24+dfsg1"); ok is false for an empty or unrecognised string.
func engineMajor(version string) (int, bool) {
	head, _, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(head)
	return major, err == nil && major > 0
}

func isAnyAddr(ip string) bool {
	return ip == "0.0.0.0" || ip == "::" || ip == "[::]" || ip == "*"
}

// ParsePublishedPorts parses the agent's formatted Docker "ports" string
// ("0.0.0.0:8080->80/tcp, :::5353->53/udp"). Unpublished ports ("80/tcp") are skipped.
func ParsePublishedPorts(ports, container string) []PublishedPort {
	var out []PublishedPort
	for _, part := range strings.Split(ports, ",") {
		part = strings.TrimSpace(part)
		host, _, ok := strings.Cut(part, "->")
		if !ok {
			continue
		}
		i := strings.LastIndex(host, ":")
		if i < 0 {
			continue
		}
		port, err := strconv.Atoi(host[i+1:])
		if err != nil {
			continue
		}
		proto := protoTCP
		if _, p, ok := strings.Cut(part, "/"); ok {
			proto = strings.TrimSpace(p)
		}
		out = append(out, PublishedPort{Proto: proto, BindIP: strings.Trim(host[:i], "[]"), Port: port, Container: container})
	}
	return out
}
