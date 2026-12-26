package logship

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path"
	"strings"
	"sync"
	"time"

	docker "github.com/fsouza/go-dockerclient"
)

// SourceDockerPrefix prefixes the per-container cursor key ("docker:<name>").
// The cursor is the RFC 3339 timestamp of the last shipped line; the key is
// the container name so a recreated container keeps its place.
const SourceDockerPrefix = "docker:"

// ContainerInfo is what the source needs to know about a running container.
type ContainerInfo struct {
	Name      string
	ID        string
	Image     string
	LogDriver string
	TTY       bool
	StartedAt time.Time
	Labels    map[string]string
}

// DockerAPI is the slice of the Docker client the source uses.
type DockerAPI interface {
	Running(ctx context.Context) ([]ContainerInfo, error)
	// Follow streams a container's log lines (timestamped, one per Write to
	// stdout/stderr) since the given time until ctx ends or the stream closes.
	Follow(ctx context.Context, c ContainerInfo, since time.Time, stdout, stderr io.Writer) error
}

// shippableDriver reports whether the Docker API can serve the container's
// logs *and* shipping them does not duplicate another source: journald is
// already followed by the journald source; none/syslog/gelf/... keep no local
// copy to read.
func shippableDriver(driver string) bool {
	return driver == "" || driver == "json-file" || driver == "local"
}

// DockerOptions configures the Docker logs source.
type DockerOptions struct {
	Exclude      []string      // container names, exact or path.Match glob
	PollInterval time.Duration // reconcile interval (default 15 s)
	Now          func() time.Time
}

// Docker ships container logs read through the Docker API.
type Docker struct {
	api DockerAPI
	opt DockerOptions
}

func NewDocker(api DockerAPI, opt DockerOptions) *Docker {
	if opt.PollInterval <= 0 {
		opt.PollInterval = 15 * time.Second
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	return &Docker{api: api, opt: opt}
}

func (d *Docker) excluded(name string) bool {
	for _, pat := range d.opt.Exclude {
		if ok, _ := path.Match(pat, name); ok {
			return true
		}
	}
	return false
}

// Run reconciles one tailer per eligible running container until ctx ends.
// resume maps a source key ("docker:<name>") to its durable cursor.
func (d *Docker) Run(ctx context.Context, resume func(source string) string, out chan<- Line) {
	started := d.opt.Now()
	tailers := map[string]context.CancelFunc{}
	var wg sync.WaitGroup
	defer func() {
		for _, cancel := range tailers {
			cancel()
		}
		wg.Wait()
	}()
	lastErr := ""
	skipped := map[string]bool{} // containers already reported as not shippable
	tick := time.NewTicker(d.opt.PollInterval)
	defer tick.Stop()
	for {
		containers, err := d.api.Running(ctx)
		if err != nil {
			if err.Error() != lastErr { // once per distinct failure, not every poll
				slog.Warn("docker log source: listing containers failed", "err", err)
			}
			lastErr = err.Error()
			setDockerError(lastErr)
		} else {
			lastErr = ""
			setDockerError("")
			live := map[string]bool{}
			for _, c := range containers {
				if c.Name == "" || d.excluded(c.Name) {
					continue
				}
				if !shippableDriver(c.LogDriver) {
					if !skipped[c.Name] { // once per container, not every poll
						skipped[c.Name] = true
						slog.Info("docker log source: container skipped, its log driver keeps no readable copy", "container", c.Name, "log_driver", c.LogDriver)
					}
					continue
				}
				live[c.Name] = true
				if _, ok := tailers[c.Name]; ok {
					continue
				}
				tctx, cancel := context.WithCancel(ctx)
				tailers[c.Name] = cancel
				since := d.startPoint(c, started, resume(SourceDockerPrefix+c.Name))
				wg.Add(1)
				spawn("log-docker-"+c.Name, func() {
					defer wg.Done()
					d.tail(tctx, c, since, out)
				})
			}
			for name := range skipped {
				if !stillRunning(containers, name) {
					delete(skipped, name)
				}
			}
			for name, cancel := range tailers {
				if !live[name] {
					cancel()
					delete(tailers, name)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func stillRunning(containers []ContainerInfo, name string) bool {
	for _, c := range containers {
		if c.Name == name {
			return true
		}
	}
	return false
}

// startPoint decides where a container's tailer begins: after its durable
// cursor; else from the container's start when it started after the agent did
// (nothing to miss); else from now (never replay a container's whole history
// on first sight).
func (d *Docker) startPoint(c ContainerInfo, agentStarted time.Time, cursor string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, cursor); err == nil {
		return t
	}
	if c.StartedAt.After(agentStarted) {
		return c.StartedAt
	}
	return d.opt.Now()
}

func (d *Docker) tail(ctx context.Context, c ContainerInfo, since time.Time, out chan<- Line) {
	last := since
	source := SourceDockerPrefix + c.Name
	emit := func(stream string) func(line []byte) {
		return func(raw []byte) {
			ts, msg, ok := splitDockerTimestamp(raw)
			if !ok || !ts.After(last) || strings.TrimSpace(msg) == "" {
				return
			}
			last = ts
			rec := map[string]string{
				"_time":     ts.UTC().Format(time.RFC3339Nano),
				"_msg":      Mask(msg),
				"source":    "docker",
				"unit":      c.Name,
				"container": c.Name,
				"image":     c.Image,
				"stream":    stream,
			}
			if v := c.Labels["com.docker.compose.project"]; v != "" {
				rec["compose_project"] = v
			}
			if v := c.Labels["com.docker.compose.service"]; v != "" {
				rec["compose_service"] = v
			}
			b, err := json.Marshal(rec)
			if err != nil {
				return
			}
			select {
			case out <- Line{JSON: b, Source: source, Cursor: ts.UTC().Format(time.RFC3339Nano)}:
			case <-ctx.Done():
			}
		}
	}
	for ctx.Err() == nil {
		so, se := &lineWriter{fn: emit("stdout")}, &lineWriter{fn: emit("stderr")}
		err := d.api.Follow(ctx, c, last, so, se)
		so.flush()
		se.flush()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Debug("docker log stream ended", "container", c.Name, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// splitDockerTimestamp parses "<RFC3339Nano> <message>" as produced with
// Timestamps=true.
func splitDockerTimestamp(raw []byte) (time.Time, string, bool) {
	s := strings.TrimRight(string(raw), "\r\n")
	i := strings.IndexByte(s, ' ')
	if i <= 0 {
		return time.Time{}, "", false
	}
	ts, err := time.Parse(time.RFC3339Nano, s[:i])
	if err != nil {
		return time.Time{}, "", false
	}
	return ts, s[i+1:], true
}

// lineWriter turns a byte stream into complete lines.
type lineWriter struct {
	buf bytes.Buffer
	fn  func([]byte)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf.Write(p)
	for {
		b := w.buf.Bytes()
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			if w.buf.Len() > 1<<20 { // a never-ending line: cut it
				w.fn(append([]byte(nil), b...))
				w.buf.Reset()
			}
			return len(p), nil
		}
		w.fn(append([]byte(nil), b[:i]...))
		w.buf.Next(i + 1)
	}
}

func (w *lineWriter) flush() {
	if w.buf.Len() > 0 {
		w.fn(append([]byte(nil), w.buf.Bytes()...))
		w.buf.Reset()
	}
}

// NewDockerAPI adapts a go-dockerclient client.
func NewDockerAPI(newClient func() (*docker.Client, error)) DockerAPI {
	return &dockerClientAPI{newClient: newClient}
}

type dockerClientAPI struct {
	newClient func() (*docker.Client, error)
}

func (a *dockerClientAPI) Running(ctx context.Context) ([]ContainerInfo, error) {
	cl, err := a.newClient()
	if err != nil {
		return nil, err
	}
	list, err := cl.ListContainers(docker.ListContainersOptions{Context: ctx})
	if err != nil {
		return nil, err
	}
	out := make([]ContainerInfo, 0, len(list))
	for _, l := range list {
		c, err := cl.InspectContainerWithOptions(docker.InspectContainerOptions{ID: l.ID, Context: ctx})
		if err != nil || c.HostConfig == nil || c.Config == nil {
			continue
		}
		out = append(out, ContainerInfo{
			Name: strings.TrimPrefix(c.Name, "/"), ID: c.ID, Image: c.Config.Image,
			LogDriver: c.HostConfig.LogConfig.Type, TTY: c.Config.Tty,
			StartedAt: c.State.StartedAt, Labels: c.Config.Labels,
		})
	}
	return out, nil
}

func (a *dockerClientAPI) Follow(ctx context.Context, c ContainerInfo, since time.Time, stdout, stderr io.Writer) error {
	cl, err := a.newClient()
	if err != nil {
		return err
	}
	// The API's Since has one-second resolution; the tailer drops the lines it
	// has already shipped by timestamp.
	return cl.Logs(docker.LogsOptions{
		Context: ctx, Container: c.ID, OutputStream: stdout, ErrorStream: stderr,
		Follow: true, Stdout: true, Stderr: true, Timestamps: true,
		Since: since.Unix(), Tail: "all", RawTerminal: c.TTY,
	})
}
