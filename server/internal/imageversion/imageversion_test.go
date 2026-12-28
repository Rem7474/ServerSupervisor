package imageversion

import (
	"strings"
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

func labels(title, source, version string) map[string]string {
	out := map[string]string{}
	for k, v := range map[string]string{labelTitle: title, labelSource: source, labelVersion: version} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

// The facts below are those the public registries stated on 2026-12-28.
func TestResolveRealImages(t *testing.T) {
	for name, c := range map[string]struct {
		facts  Facts
		want   string
		source string
	}{
		"npm": {Facts{Repository: "jc21/nginx-proxy-manager", Tag: "latest",
			Env: map[string]string{"NPM_BUILD_VERSION": "2.17.1", "OPENRESTY_VERSION": "1.31.9.1"}}, "2.17.1", SourceVariable},
		"barassistant server": {Facts{Repository: "registry-1.docker.io/barassistant/server", Tag: "v6",
			Env:    map[string]string{"BAR_ASSISTANT_VERSION": "v6.17.1", "PHP_VERSION": "8.4.29"},
			Labels: labels("serversideup/php (fpm-nginx)", "https://github.com/karlomikus/bar-assistant", "v5.2.9-50183233667")}, "6.17.1", SourceVariable},
		"salt-rim": {Facts{Repository: "barassistant/salt-rim", Tag: "v5",
			Env:        map[string]string{"NGINX_VERSION": "1.30.9", "NJS_VERSION": "1.0.2"},
			Labels:     labels("docker-nginx-unprivileged", "https://github.com/karlomikus/vue-salt-rim", "1.30.9"),
			DigestTags: []string{"v5", "5.15.1", "latest"}}, "5.15.1", SourceDigestTag},
		"autoledger": {Facts{Repository: "ghcr.io/rem7474/autoledger", Tag: "latest",
			Labels:     labels("AutoLedger", "https://github.com/Rem7474/AutoLedger", "1.87.0"),
			DigestTags: []string{"1"}}, "1.87.0", SourceLabel},
		"immich": {Facts{Repository: "ghcr.io/immich-app/immich-server", Tag: "release",
			Env: map[string]string{"NODE_VERSION": "26.15.1"}, Annotations: map[string]string{labelVersion: "v4.0.1"},
			Labels: labels("immich", "https://github.com/immich-app/immich", "v4.0.1")}, "4.0.1", SourceLabel},
		"valkey": {Facts{Repository: "docker.io/valkey/valkey", Tag: "9",
			Env: map[string]string{"VALKEY_VERSION": "9.2.2"}}, "9.2.2", SourceVariable},
		"postgres": {Facts{Repository: "docker.io/library/postgres", Tag: "16-alpine",
			Env: map[string]string{"PG_VERSION": "16.16", "GOSU_VERSION": "1.20"}}, "16.16", SourceVariable},
		"postgres debian": {Facts{Repository: "postgres", Tag: "16",
			Env: map[string]string{"PG_VERSION": "16.6-1.pgdg120+1"}}, "16.6", SourceVariable},
		"teslamate grafana": {Facts{Repository: "teslamate/grafana", Tag: "latest",
			Labels: labels("teslamate", "https://github.com/teslamate-org/teslamate", "refs/tags/v4.6.0")}, "4.6.0", SourceLabel},
		"mosquitto": {Facts{Repository: "library/eclipse-mosquitto", Tag: "2", Env: map[string]string{"VERSION": "2.1.4"},
			Labels: labels("eclipse-mosquitto", "https://github.com/eclipse-mosquitto/mosquitto", "2.1.4")}, "2.1.4", SourceLabel},
		"aio nextcloud": {Facts{Repository: "ghcr.io/nextcloud-releases/aio-nextcloud",
			Env: map[string]string{"NEXTCLOUD_VERSION": "35.0.3", "PHP_VERSION": "8.4.28"}}, "35.0.3", SourceVariable},
		"affine": {Facts{Repository: "ghcr.io/toeverything/affine", Tag: "stable",
			Env: map[string]string{"NODE_VERSION": "22.24.0", "YARN_VERSION": "1.22.22"}}, "", ""},
		"open-webui": {Facts{Repository: "ghcr.io/open-webui/open-webui", Tag: "main",
			Env:    map[string]string{"PYTHON_VERSION": "3.12.16"},
			Labels: labels("open-webui", "https://github.com/open-webui/open-webui", "main")}, "", ""},
		// A component's version is not the image's.
		"pgvector":    {Facts{Repository: "pgvector/pgvector", Tag: "pg16", Env: map[string]string{"PG_VERSION": "16.4"}}, "", ""},
		"php app":     {Facts{Repository: "org/shop", Tag: "latest", Env: map[string]string{"PHP_VERSION": "8.4.1"}}, "", ""},
		"php itself":  {Facts{Repository: "php", Tag: "8", Env: map[string]string{"PHP_VERSION": "8.4.1"}}, "8.4.1", SourceVariable},
		"app version": {Facts{Repository: "org/shop", Env: map[string]string{"APP_VERSION": "v3.1.0"}}, "3.1.0", SourceVariable},
		"fixed tag":   {Facts{Repository: "org/shop", Tag: "v1.2.3-alpine"}, "1.2.3", SourceTag},
		"channel tag": {Facts{Repository: "org/shop", Tag: "1.2"}, "", ""},
	} {
		got := Resolve(c.facts)
		if got.Version != c.want || got.Source != c.source {
			t.Errorf("%s: %+v, want %q from %q", name, got, c.want, c.source)
		}
		if got.Version == "" && got.Reason == "" {
			t.Errorf("%s: unknown without a reason", name)
		}
	}
}

func TestInheritedLabel(t *testing.T) {
	for name, c := range map[string]struct {
		facts Facts
		want  string
	}{
		"base title":                 {Facts{Repository: "barassistant/salt-rim", Labels: labels("docker-nginx-unprivileged", "https://github.com/karlomikus/vue-salt-rim", "1.30.9")}, ""},
		"base title and base source": {Facts{Repository: "org/shop", Labels: labels("serversideup/php", "https://github.com/serversideup/docker-php", "5.2.9")}, ""},
		"base ref.name":              {Facts{Repository: "org/shop", Labels: map[string]string{labelRefName: "ubuntu", labelVersion: "24.04"}}, ""},
		"ubuntu itself":              {Facts{Repository: "library/ubuntu", Labels: map[string]string{labelRefName: "ubuntu", labelVersion: "24.04"}}, "24.04"},
		"no title":                   {Facts{Repository: "org/shop", Labels: labels("", "", "2.0.0")}, "2.0.0"},
		"branch as ref.name":         {Facts{Repository: "org/shop", Labels: map[string]string{labelRefName: "main", labelVersion: "2.0.0"}}, "2.0.0"},
		"display name":               {Facts{Repository: "barassistant/server", Labels: labels("Bar Assistant", "", "6.0.0")}, "6.0.0"},
		"generic repository":         {Facts{Repository: "library/nginx", Labels: labels("nginx", "", "1.30.9")}, "1.30.9"},
		"foreign title confirmed by a tag of the same image": {Facts{Repository: "org/shop", Labels: labels("other", "", "3.0.0"), DigestTags: []string{"v3.0.0"}}, "3.0.0"},
	} {
		if got := Resolve(c.facts); got.Version != c.want {
			t.Errorf("%s: %+v, want %q", name, got, c.want)
		} else if c.want == "" && got.Reason != ReasonBaseVersion {
			t.Errorf("%s: reason = %q", name, got.Reason)
		}
	}
}

func TestBestTagVersion(t *testing.T) {
	for _, c := range []struct {
		tags []string
		want string
	}{
		{[]string{"1", "latest"}, ""},
		{[]string{"v5", "v5.13", "v5.13.2"}, "5.13.2"},
		{[]string{"9", "9.2.2-trixie", "9.2", "9.2.2"}, "9.2.2"},
		{[]string{"16.16-alpine3.25", "16-alpine"}, "16.16"},
		{[]string{"2.0.0-rc.1"}, "2.0.0-rc.1"},
		{[]string{"4f8e2a1", "release", "pg16"}, ""},
	} {
		if got := BestTagVersion(c.tags); got != c.want {
			t.Errorf("%v: %q, want %q", c.tags, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for raw, want := range map[string]string{
		"refs/tags/v4.6.0": "4.6.0", "v1.2": "1.2", "main": "", "latest": "", "": "", "3f9a2bc": "",
		"20240101": "20240101", "2.1.4-alpine": "2.1.4", "5.2.9-50183233667": "5.2.9-50183233667", "22.04 LTS": "",
	} {
		if got := Normalize(raw); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestVerdict(t *testing.T) {
	latest := Published{Digest: "aaa", PlatformDigests: []string{"sha256:ppp"}, Version: "4.0.1"}
	installed := func(tag, version, source string, digests ...string) Installed {
		return Installed{Tag: tag, Version: version, Source: source, Digests: digests}
	}
	for name, c := range map[string]struct {
		installed Installed
		latest    Published
		want      string
	}{
		"same digest":                  {installed("release", "", "", "sha256:aaa"), latest, models.VersionStatusUpToDate},
		"one of several digests":       {installed("release", "", "", "sha256:zzz", "sha256:aaa"), latest, models.VersionStatusUpToDate},
		"platform digest of the index": {installed("release", "", "", "sha256:ppp"), latest, models.VersionStatusUpToDate},
		"same tag name, other digest":  {installed("release", "4.0.0", SourceLabel, "bbb"), latest, models.VersionStatusUpdateAvailable},
		"same version republished":     {installed("release", "4.0.1", SourceLabel, "bbb"), latest, models.VersionStatusRebuilt},
		"fixed tag republished":        {installed("4.0.1", "", "", "bbb"), Published{Digest: "aaa"}, models.VersionStatusRebuilt},
		"moving tag, unknown versions": {installed("18-alpine", "", "", "bbb"), Published{Digest: "aaa"}, models.VersionStatusUpdateAvailable},
		"fixed tag, other version":     {installed("4.0.0", "4.0.0", SourceTag, "bbb"), latest, models.VersionStatusUpdateAvailable},
		"no digest, older":             {installed("latest", "4.0.0", SourceLabel), latest, models.VersionStatusUpdateAvailable},
		"no digest, equal":             {installed("latest", "v4.0.1", SourceLabel), latest, models.VersionStatusUpToDate},
		"no digest, only the tag name": {installed("4.0.1", "4.0.1", SourceTag), latest, models.VersionStatusUnknown},
		"no digest, newer":             {installed("latest", "5.0.0", SourceLabel), latest, models.VersionStatusUnknown},
		"no digest, no version":        {installed("latest", "", ""), latest, models.VersionStatusUnknown},
		"nothing published":            {installed("latest", "4.0.1", SourceLabel, "aaa"), Published{}, models.VersionStatusUnknown},
	} {
		if got := Verdict(c.installed, c.latest); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestSearchOrder(t *testing.T) {
	tags := []string{"latest", "1", "4.17.0", "v5.15.1", "5.15.0", "5.15", "6.0.0", "5.15.1-alpine", "pg16", "2.27.2-pg16", "2.27.1-pg16"}
	for _, c := range []struct {
		tag  string
		want string
	}{
		{"v5", "v5.15.1 5.15.0 5.15 5.15.1-alpine"},
		{"latest", "6.0.0 v5.15.1 5.15.0"},
		{"5-alpine", "5.15.1-alpine v5.15.1 5.15.0"},
		{"pg16", "2.27.2-pg16 2.27.1-pg16"},
	} {
		limit := len(strings.Fields(c.want))
		if got := strings.Join(SearchOrder(tags, c.tag, limit), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.tag, got, c.want)
		}
	}
}

func TestTagFor(t *testing.T) {
	if got := TagFor("2.1.4", []string{"2.1.4-alpine", "2.1.4", "2"}); got != "2.1.4" {
		t.Errorf("bare tag not preferred: %q", got)
	}
	if got := TagFor("4.0.1", []string{"v4.0.1"}); got != "v4.0.1" {
		t.Errorf("v tag: %q", got)
	}
	if got := TagFor("4.0.1", []string{"4.0.0"}); got != "" {
		t.Errorf("another version: %q", got)
	}
}
