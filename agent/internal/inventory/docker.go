package inventory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	docker "github.com/fsouza/go-dockerclient"

	"github.com/serversupervisor/agent/internal/apt"
	"github.com/serversupervisor/agent/internal/boundedbuf"
)

const (
	labelVersion = "org.opencontainers.image.version"
	labelRefName = "org.opencontainers.image.ref.name"
)

// dockerAPI is the part of the Docker client the inventory uses.
type dockerAPI interface {
	VersionWithContext(ctx context.Context) (*docker.Env, error)
	ListContainers(docker.ListContainersOptions) ([]docker.APIContainers, error)
	InspectContainerWithOptions(docker.InspectContainerOptions) (*docker.Container, error)
	InspectImage(name string) (*docker.Image, error)
	CreateExec(docker.CreateExecOptions) (*docker.Exec, error)
	StartExec(id string, opts docker.StartExecOptions) error
	InspectExec(id string) (*docker.ExecInspect, error)
}

// engine reads one Docker daemon. connect returns notApplicable when the
// machine has none.
type engine struct {
	connect   func() (dockerAPI, error)
	appProbes bool
}

func (e engine) runtime(ctx context.Context) (reading, error) {
	api, err := e.connect()
	if err != nil {
		return reading{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	env, err := api.VersionWithContext(ctx)
	if err != nil {
		return reading{}, fmt.Errorf("Docker does not answer: %w", err) //nolint:staticcheck // Docker is a name
	}
	var parts []struct{ Name, Version string }
	if err := json.Unmarshal([]byte(env.Get("Components")), &parts); err != nil {
		parts = nil
	}
	got := map[string]string{"engine": env.Get("Version")}
	for _, p := range parts {
		if n := strings.ToLower(p.Name); n != "engine" || got[n] == "" {
			got[n] = p.Version
		}
	}
	var comps []Component
	for _, n := range []string{"engine", "containerd", "runc"} {
		name := n
		if n == "engine" {
			name = "docker-engine"
		}
		comps = append(comps, known("runtime", name, clean(got[n], maxValue), "not given by the Docker API"))
	}
	return reading{components: comps}, nil
}

// container is all that is kept of what Docker says about a container.
type container struct {
	id, name, image, tag, digest string
	running                      bool
	version, unknownReason       string
}

func (e engine) list(ctx context.Context) (dockerAPI, []container, error) {
	api, err := e.connect()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	raw, err := api.ListContainers(docker.ListContainersOptions{All: true, Context: ctx})
	if err != nil {
		return nil, nil, fmt.Errorf("Docker does not list its containers: %w", err) //nolint:staticcheck // Docker is a name
	}
	out := make([]container, 0, len(raw))
	for _, r := range raw {
		if len(r.Names) == 0 {
			continue
		}
		c := container{id: r.ID, name: clean(strings.TrimPrefix(r.Names[0], "/"), maxValue), running: r.State == "running"}
		// The list names a container's image by a bare id once its tag moved to
		// a newer one, and never gives that id otherwise. Of the inspection,
		// which also holds the environment, only these two values are read.
		ref, imageID := r.Image, ""
		if full, err := api.InspectContainerWithOptions(docker.InspectContainerOptions{ID: r.ID, Context: ctx}); err == nil {
			imageID = full.Image
			if full.Config != nil && full.Config.Image != "" {
				ref = full.Config.Image
			}
		}
		if strings.HasPrefix(ref, "sha256:") || bareID.MatchString(ref) {
			ref = ""
		}
		repo, tag, digest := splitRef(ref)
		if digest == "" && imageID != "" {
			if img, err := api.InspectImage(imageID); err == nil {
				digest = repoDigest(repo, img.RepoDigests)
			}
		}
		c.image, c.tag, c.digest = clean(repo, maxImage), clean(tag, maxValue), clean(digest, maxValue)
		c.version, c.unknownReason = labelledVersion(repo, r.Labels)
		out = append(out, c)
	}
	if ctx.Err() != nil {
		return nil, nil, apt.TimeoutError("Docker answers too slowly")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return api, out, nil
}

var bareID = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

// splitRef splits "registry:5000/repo:tag@sha256:…".
func splitRef(ref string) (repo, tag, digest string) {
	repo, digest, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(repo, ":"); i > strings.LastIndex(repo, "/") {
		repo, tag = repo[:i], repo[i+1:]
	}
	if repo != "" && tag == "" && digest == "" {
		tag = "latest"
	}
	return repo, tag, digest
}

// repoDigest picks the digest under which this repository published the image;
// an image pulled from one repository only has a single one.
func repoDigest(repo string, digests []string) string {
	for _, d := range digests {
		if r, sum, ok := strings.Cut(d, "@"); ok && r == repo {
			return sum
		}
	}
	if len(digests) == 1 {
		_, sum, _ := strings.Cut(digests[0], "@")
		return sum
	}
	return ""
}

// labelledVersion reads the OCI version label. An image inherits the labels of
// the image it is built on: when the label names another image, it is that
// one's version, not this one's.
func labelledVersion(repo string, labels map[string]string) (version, reason string) {
	v := clean(labels[labelVersion], maxValue)
	if v == "" {
		return "", "the image states no version"
	}
	if ref := labels[labelRefName]; ref == "ubuntu" && path.Base(repo) != "ubuntu" {
		return "", "the image only states the version of its base (ubuntu " + clean(v, 32) + ")"
	}
	return v, ""
}

func (e engine) containers(ctx context.Context) (reading, error) {
	_, list, err := e.list(ctx)
	if err != nil {
		return reading{}, err
	}
	comps := make([]Component, 0, len(list))
	for _, c := range list {
		comps = append(comps, Component{
			Kind: "container", Name: c.name, Version: c.version, UnknownReason: c.unknownReason,
			Image: c.image, Tag: c.tag, Digest: c.digest,
		})
	}
	return reading{components: comps}, nil
}

// probe reads, inside a container, versions its image does not state.
type probe struct {
	match func(repo string) bool
	read  func(ctx context.Context, exec execFunc) ([]Component, error)
}

type execFunc func(ctx context.Context, user string, cmd ...string) (string, error)

var probes = []probe{
	{match: isNPM, read: readNPM},
	{match: isNextcloud, read: readNextcloud},
}

func isNPM(repo string) bool { return strings.HasSuffix(repo, "jc21/nginx-proxy-manager") }

func isNextcloud(repo string) bool {
	repo = strings.TrimPrefix(strings.TrimPrefix(repo, "docker.io/"), "library/")
	return repo == "nextcloud" || path.Base(repo) == "aio-nextcloud"
}

// apps runs the probes. They read inside containers, so they are opt-in: when
// they are off and would have something to read, the versions are unknown.
func (e engine) apps(ctx context.Context) (reading, error) {
	api, list, err := e.list(ctx)
	if err != nil {
		return reading{}, err
	}
	comps := []Component{}
	for _, c := range list {
		for _, p := range probes {
			if !p.match(c.image) {
				continue
			}
			if !e.appProbes {
				return reading{}, excluded("reading inside containers is off (inventory_app_probes)")
			}
			if !c.running {
				return reading{}, fmt.Errorf("container %s is not running", c.name)
			}
			found, err := p.read(ctx, execIn(api, c.id))
			if err != nil {
				return reading{}, fmt.Errorf("container %s: %w", c.name, err)
			}
			for _, f := range found {
				f.Kind, f.Scope = "app", c.name
				comps = append(comps, f)
			}
		}
	}
	return reading{components: comps}, nil
}

func execIn(api dockerAPI, id string) execFunc {
	return func(ctx context.Context, user string, cmd ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, commandTimeout)
		defer cancel()
		ex, err := api.CreateExec(docker.CreateExecOptions{
			Container: id, User: user, Cmd: cmd, AttachStdout: true, AttachStderr: true, Context: ctx,
		})
		if err != nil {
			return "", fmt.Errorf("%s could not be started", cmd[0])
		}
		out := boundedbuf.New(commandOutput)
		err = api.StartExec(ex.ID, docker.StartExecOptions{OutputStream: out, ErrorStream: out, Context: ctx})
		if ctx.Err() != nil {
			return "", apt.TimeoutError(cmd[0] + " timed out")
		}
		if err != nil {
			return "", fmt.Errorf("%s failed", cmd[0])
		}
		// The output is not quoted in errors: it comes from the container.
		if st, err := api.InspectExec(ex.ID); err != nil || st.ExitCode != 0 {
			return "", fmt.Errorf("%s failed", cmd[0])
		}
		if out.Truncated() {
			return "", fmt.Errorf("%s output is too large", cmd[0])
		}
		return out.String(), nil
	}
}

// "nginx version: openresty/1.27.1.1" is reported under the name it gives
// itself: the nginx release inside OpenResty is not inferred.
var nginxVersion = regexp.MustCompile(`(?m)^nginx version: ([A-Za-z0-9_-]+)/([0-9][^\s]*)`)

func readNPM(ctx context.Context, exec execFunc) ([]Component, error) {
	out, err := exec(ctx, "", "nginx", "-v")
	if err != nil {
		return nil, err
	}
	m := nginxVersion.FindStringSubmatch(out)
	if m == nil {
		return nil, errors.New("nginx -v output was not understood")
	}
	return []Component{{Name: m[1], Version: clean(m[2], maxValue)}}, nil
}

const occ = "/var/www/html/occ"

// readNextcloud lists the server and its enabled apps: a disabled one runs no
// code.
func readNextcloud(ctx context.Context, exec execFunc) ([]Component, error) {
	out, err := exec(ctx, "www-data", "php", occ, "status", "--output=json")
	if err != nil {
		return nil, err
	}
	var status struct {
		VersionString string `json:"versionstring"`
	}
	if err := decodeOCC(out, &status); err != nil || status.VersionString == "" {
		return nil, errors.New("occ status output was not understood")
	}
	out, err = exec(ctx, "www-data", "php", occ, "app:list", "--output=json")
	if err != nil {
		return nil, err
	}
	var apps struct {
		Enabled map[string]json.RawMessage `json:"enabled"`
	}
	if err := decodeOCC(out, &apps); err != nil || len(apps.Enabled) == 0 {
		return nil, errors.New("occ app:list output was not understood")
	}
	comps := []Component{{Name: "nextcloud", Version: clean(status.VersionString, maxValue)}}
	for name, raw := range apps.Enabled {
		var v string
		_ = json.Unmarshal(raw, &v) // not a string: unknown
		if name = clean(name, maxValue); name == "" || name == "nextcloud" {
			continue
		}
		comps = append(comps, known("", name, clean(v, maxValue), "occ app:list gives no version"))
	}
	sort.Slice(comps[1:], func(i, j int) bool { return comps[i+1].Name < comps[j+1].Name })
	return comps, nil
}

// decodeOCC skips the warnings PHP may print before the JSON object.
func decodeOCC(out string, v any) error {
	i := bytes.IndexByte([]byte(out), '{')
	if i < 0 {
		return errors.New("no JSON")
	}
	return json.NewDecoder(strings.NewReader(out[i:])).Decode(v)
}
