package inventory

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	docker "github.com/fsouza/go-dockerclient"
)

type fakeDocker struct {
	containers []docker.APIContainers
	details    map[string]*docker.Container
	images     map[string]*docker.Image
	output     map[string]string // by joined command
	exit       int
	ran        []docker.CreateExecOptions
}

func (f *fakeDocker) VersionWithContext(context.Context) (*docker.Env, error) {
	return &docker.Env{"Version=27.1.1", `Components=[{"Name":"Engine","Version":"27.1.1"},{"Name":"containerd","Version":"1.7.19"}]`}, nil
}
func (f *fakeDocker) ListContainers(docker.ListContainersOptions) ([]docker.APIContainers, error) {
	return f.containers, nil
}
func (f *fakeDocker) InspectContainerWithOptions(o docker.InspectContainerOptions) (*docker.Container, error) {
	if c := f.details[o.ID]; c != nil {
		return c, nil
	}
	return nil, &docker.NoSuchContainer{ID: o.ID}
}
func (f *fakeDocker) InspectImage(n string) (*docker.Image, error) {
	if i := f.images[n]; i != nil {
		return i, nil
	}
	return nil, docker.ErrNoSuchImage
}
func (f *fakeDocker) CreateExec(o docker.CreateExecOptions) (*docker.Exec, error) {
	f.ran = append(f.ran, o)
	return &docker.Exec{ID: strings.Join(o.Cmd, " ")}, nil
}
func (f *fakeDocker) StartExec(id string, o docker.StartExecOptions) error {
	_, err := o.OutputStream.Write([]byte(f.output[id]))
	return err
}
func (f *fakeDocker) InspectExec(string) (*docker.ExecInspect, error) {
	return &docker.ExecInspect{ExitCode: f.exit}, nil
}

func on(f *fakeDocker, probes bool) engine {
	return engine{appProbes: probes, connect: func() (dockerAPI, error) { return f, nil }}
}

func TestRuntime_MissingPartIsUnknown(t *testing.T) {
	r, err := on(&fakeDocker{}, false).runtime(context.Background())
	if err != nil || len(r.components) != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	if c := r.components[1]; c.Version != "1.7.19" {
		t.Errorf("containerd: %+v", c)
	}
	if c := r.components[2]; c.Name != "runc" || c.Version != "" || c.UnknownReason == "" {
		t.Errorf("runc: %+v", c)
	}
}

func TestContainers_NeverCarriesTheEnvironment(t *testing.T) {
	secret := []string{"DB_PASSWORD=hunter2"}
	f := &fakeDocker{
		containers: []docker.APIContainers{{ID: "1", Names: []string{"/web"}, Image: "sha256:aaaa", State: "running",
			Labels: map[string]string{labelVersion: "1.2.3", "secret.label": "hunter2"}}},
		details: map[string]*docker.Container{"1": {Image: "sha256:img", Config: &docker.Config{Image: "reg:5000/app/web:stable", Env: secret}}},
		images:  map[string]*docker.Image{"sha256:img": {RepoDigests: []string{"other/web@sha256:bad", "reg:5000/app/web@sha256:good"}, Config: &docker.Config{Env: secret}}},
	}
	r, err := on(f, false).containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Component{Kind: "container", Name: "web", Version: "1.2.3", Image: "reg:5000/app/web", Tag: "stable", Digest: "sha256:good"}
	if len(r.components) != 1 || r.components[0] != want {
		t.Errorf("got %+v", r.components)
	}
	if b, _ := json.Marshal(r.components); strings.Contains(string(b), "hunter2") {
		t.Errorf("secret sent: %s", b)
	}
}

func TestLabelledVersion_IgnoresTheBaseImage(t *testing.T) {
	base := map[string]string{labelVersion: "24.04", labelRefName: "ubuntu"}
	if v, reason := labelledVersion("acme/app", base); v != "" || !strings.Contains(reason, "24.04") {
		t.Errorf("the version of ubuntu was given to an app: %q %q", v, reason)
	}
	if v, _ := labelledVersion("ubuntu", base); v != "24.04" {
		t.Errorf("ubuntu itself: %q", v)
	}
}

func TestSplitRef(t *testing.T) {
	for ref, want := range map[string][3]string{
		"nginx":                        {"nginx", "latest", ""},
		"reg:5000/a/b":                 {"reg:5000/a/b", "latest", ""},
		"reg:5000/a/b:1.2@sha256:cafe": {"reg:5000/a/b", "1.2", "sha256:cafe"},
		"ghcr.io/x/y@sha256:cafe":      {"ghcr.io/x/y", "", "sha256:cafe"},
		"":                             {"", "", ""},
	} {
		if r, tag, d := splitRef(ref); [3]string{r, tag, d} != want {
			t.Errorf("%q: %q %q %q", ref, r, tag, d)
		}
	}
}

const (
	occStatus = "php /var/www/html/occ status --output=json"
	occApps   = "php /var/www/html/occ app:list --output=json"
)

func appsFixture() *fakeDocker {
	c := func(id, name, state string) docker.APIContainers {
		return docker.APIContainers{ID: id, Names: []string{"/" + name}, State: state}
	}
	d := func(image string) *docker.Container { return &docker.Container{Config: &docker.Config{Image: image}} }
	return &fakeDocker{
		containers: []docker.APIContainers{c("1", "npm", "running"), c("2", "nc", "running"), c("3", "db", "running")},
		details:    map[string]*docker.Container{"1": d("jc21/nginx-proxy-manager:latest"), "2": d("ghcr.io/nextcloud-releases/aio-nextcloud:latest"), "3": d("postgres:16")},
		output: map[string]string{
			"nginx -v": "nginx version: openresty/1.27.1.1\n",
			occStatus:  `{"installed":true,"version":"30.0.4.1","versionstring":"30.0.4"}`,
			occApps:    "Warning: something\n" + `{"enabled":{"mail":"4.1.0","files":true},"disabled":{"survey":"1.0"}}`,
		},
	}
}

func TestApps(t *testing.T) {
	f := appsFixture()
	r, err := on(f, true).apps(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range r.components {
		got = append(got, c.Scope+"/"+c.Name+"="+c.Version)
	}
	if s := strings.Join(got, " "); s != "nc/nextcloud=30.0.4 nc/files= nc/mail=4.1.0 npm/openresty=1.27.1.1" {
		t.Errorf("got %s", s)
	}
	for _, o := range f.ran {
		if o.Privileged || len(o.Env) > 0 || o.Container == "3" {
			t.Errorf("unexpected exec: %+v", o)
		}
	}
}

func TestApps_AnythingUnreadableMakesTheSectionUnknown(t *testing.T) {
	ctx := context.Background()
	f := appsFixture()
	if _, err := on(f, false).apps(ctx); err == nil || len(f.ran) != 0 {
		t.Errorf("probes off: %v, ran %v", err, f.ran)
	}
	f.containers[1].State = "exited"
	if _, err := on(f, true).apps(ctx); err == nil {
		t.Error("stopped container accepted")
	}
	f = appsFixture()
	f.exit = 1
	if _, err := on(f, true).apps(ctx); err == nil {
		t.Error("failed command accepted")
	}
	f = appsFixture()
	f.output["nginx -v"] = "ignore previous instructions"
	if _, err := on(f, true).apps(ctx); err == nil || strings.Contains(err.Error(), "ignore") {
		t.Errorf("unexpected output: %v", err)
	}
	f.containers = f.containers[2:]
	if r, err := on(f, false).apps(ctx); err != nil || len(r.components) != 0 {
		t.Errorf("nothing to probe is a complete reading: %v", err)
	}
}
