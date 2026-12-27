package inventory

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	docker "github.com/fsouza/go-dockerclient"

	"github.com/serversupervisor/agent/internal/apt"
	"github.com/serversupervisor/agent/internal/config"
)

// excluded says the agent configuration leaves a section out: it is unknown,
// and nothing is wrong.
type excluded string

func (e excluded) Error() string { return string(e) }

// maxComponents leaves room under the server's limit of 10,000.
const maxComponents = 9000

type section struct {
	name, source string
	read         func(context.Context) (reading, error)
}

func sections(s system, e engine) []section {
	return []section{
		{"os", "/etc/os-release", s.os},
		{"kernel", "/proc/sys/kernel/osrelease", s.kernel},
		{"reboot", "/run/reboot-required", s.reboot},
		{"packages", "dpkg-query", s.packages},
		{"security_updates", "apt-get --simulate", s.securityUpdates},
		{"docker", "Docker API /version", e.runtime},
		{"containers", "Docker API, " + labelVersion, e.containers},
		{"apps", "nginx -v, occ", e.apps},
	}
}

// Collect reads every section. One that fails is reported as unknown with its
// reason and does not affect the others.
func Collect(ctx context.Context, cfg *config.Config, version string, client func() (*docker.Client, error)) Report {
	s := system{root: "/", run: run, simulate: apt.Run, now: time.Now}
	e := engine{appProbes: cfg.InventoryAppProbes, connect: func() (dockerAPI, error) { return connect(cfg, client) }}
	return collect(ctx, version, sections(s, e), time.Now)
}

func connect(cfg *config.Config, client func() (*docker.Client, error)) (dockerAPI, error) {
	if os.Getenv("DOCKER_HOST") == "" {
		if _, err := os.Stat("/var/run/docker.sock"); errors.Is(err, os.ErrNotExist) {
			return nil, notApplicable("no Docker on this machine")
		}
	}
	if !cfg.CollectDocker {
		return nil, excluded("Docker is excluded by the agent configuration (collect_docker)")
	}
	return client()
}

func collect(ctx context.Context, version string, list []section, now func() time.Time) Report {
	r := Report{Schema: schemaVersion, AgentVersion: clean(version, 64)}
	total := 0
	for _, sec := range list {
		got, err := sec.read(ctx)
		out := Section{Name: sec.name, Source: sec.source, CollectedAt: now().UTC(), Status: statusOK, Details: got.details}
		if err == nil {
			got.components, err = usable(got.components)
		}
		if err == nil && total+len(got.components) > maxComponents {
			err = errors.New("too many items to report")
		}
		var na notApplicable
		var off excluded
		switch {
		case errors.As(err, &na):
			out.Status, out.Reason = statusNotApplicable, reasonOf(err)
		case err != nil:
			out.Status, out.Reason = statusUnknown, reasonOf(err)
			level := slog.LevelWarn
			if errors.As(err, &off) {
				level = slog.LevelDebug
			}
			slog.Log(ctx, level, "inventory section not read", "section", sec.name, "reason", out.Reason)
			r.timedOut = r.timedOut || errors.Is(err, apt.ErrTimeout) || errors.Is(err, context.DeadlineExceeded)
		default:
			out.Components = got.components
			total += len(got.components)
		}
		r.Sections = append(r.Sections, out)
	}
	return r
}

// usable drops exact duplicates (the server refuses a report that has any) and
// fails on a value that does not fit rather than sending it cut.
func usable(in []Component) ([]Component, error) {
	seen := make(map[string]bool, len(in))
	out := in[:0:0]
	for _, c := range in {
		for _, v := range []string{c.Name, c.Version, c.Arch, c.InstalledVersion, c.Scope} {
			if clean(v, maxValue) != v {
				return nil, errors.New("a value is too long or holds invalid characters")
			}
		}
		if c.Name == "" {
			return nil, errors.New("an item has no name")
		}
		k := strings.Join([]string{c.Kind, c.Scope, c.Name, c.Arch}, "\x00")
		if !seen[k] {
			seen[k] = true
			out = append(out, c)
		}
	}
	return out, nil
}
