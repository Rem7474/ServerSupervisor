package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	maxTagPages = 30
	maxHubPages = 3
)

// Image is what a registry states about the image behind a digest.
type Image struct {
	Digest  string
	Labels  map[string]string
	Env     map[string]string
	Created time.Time
	// Annotations are those of the index, completed by the manifest's.
	Annotations map[string]string
	// PlatformDigests are the manifests an index points to; empty when the
	// digest names a single manifest.
	PlatformDigests []string
}

func manifestURL(ref Ref, reference string) string {
	return "https://" + ref.Registry + "/v2/" + ref.Repository + "/manifests/" + reference
}

// Digest returns the digest published under a tag. It asks with HEAD, which
// does not count against the Docker Hub pull quota, and falls back to GET.
func (c *Client) Digest(ctx context.Context, ref Ref, tag string, creds Credentials) (string, error) {
	if !validReference(tag) {
		return "", fmt.Errorf("%w: invalid tag %q", ErrNotFound, tag)
	}
	what := ref.String() + ":" + tag
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		resp, err := c.request(ctx, ref, creds, method, manifestURL(ref, tag), manifestAccept)
		if err != nil {
			return "", err
		}
		if resp.status == http.StatusOK {
			if digest := resp.header.Get("Docker-Content-Digest"); digestPattern.MatchString(digest) {
				return digest, nil
			}
			continue
		}
		// Only an answer about HEAD itself is worth a GET.
		if method == http.MethodHead && (resp.status == http.StatusMethodNotAllowed || resp.status == http.StatusNotImplemented) {
			continue
		}
		return "", statusError(resp.status, what)
	}
	return "", unavailable("no digest for %s", what)
}

type descriptor struct {
	Digest      string            `json:"digest"`
	Annotations map[string]string `json:"annotations"`
	Platform    struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
	} `json:"platform"`
}

type manifest struct {
	Config      descriptor        `json:"config"`
	Manifests   []descriptor      `json:"manifests"`
	Annotations map[string]string `json:"annotations"`
}

// Image reads the configuration of the image behind a digest. For a multi
// platform index, linux/amd64 is read, or else the first Linux platform.
func (c *Client) Image(ctx context.Context, ref Ref, digest string, creds Credentials) (Image, error) {
	digest = NormalizeDigest(digest)
	if !digestPattern.MatchString(digest) {
		return Image{}, fmt.Errorf("%w: invalid digest %q", ErrNotFound, digest)
	}
	out := Image{Digest: digest, Labels: map[string]string{}, Env: map[string]string{}, Annotations: map[string]string{}}

	var m manifest
	if err := c.getJSON(ctx, ref, creds, manifestURL(ref, digest), manifestAccept, &m); err != nil {
		return Image{}, err
	}
	index := m.Annotations
	if len(m.Manifests) > 0 {
		chosen := ""
		for _, d := range m.Manifests {
			// Attestations are listed as unknown/unknown.
			if d.Platform.OS == "unknown" || d.Annotations["vnd.docker.reference.type"] != "" {
				continue
			}
			out.PlatformDigests = append(out.PlatformDigests, d.Digest)
			if d.Platform.OS != "linux" {
				continue
			}
			if chosen == "" || d.Platform.Architecture == "amd64" {
				chosen = d.Digest
			}
		}
		sort.Strings(out.PlatformDigests)
		if !digestPattern.MatchString(chosen) {
			return Image{}, fmt.Errorf("%w: no Linux image in %s@%s", ErrNotFound, ref.String(), digest)
		}
		m = manifest{}
		if err := c.getJSON(ctx, ref, creds, manifestURL(ref, chosen), manifestAccept, &m); err != nil {
			return Image{}, err
		}
	}
	for _, annotations := range []map[string]string{m.Annotations, index} {
		for k, v := range annotations {
			out.Annotations[k] = v
		}
	}

	if !digestPattern.MatchString(m.Config.Digest) {
		return Image{}, unavailable("manifest of %s@%s has no configuration", ref.String(), digest)
	}
	var config struct {
		Created string `json:"created"`
		Config  struct {
			Labels map[string]string `json:"Labels"`
			Env    []string          `json:"Env"`
		} `json:"config"`
	}
	blob := "https://" + ref.Registry + "/v2/" + ref.Repository + "/blobs/" + m.Config.Digest
	if err := c.getJSON(ctx, ref, creds, blob, "", &config); err != nil {
		return Image{}, err
	}
	if t, err := time.Parse(time.RFC3339Nano, config.Created); err == nil && t.Year() > 1980 {
		// Reproducible builds write the epoch: that is no build date.
		out.Created = t
	}
	for k, v := range config.Config.Labels {
		out.Labels[k] = v
	}
	for _, line := range config.Config.Env {
		if k, v, ok := strings.Cut(line, "="); ok {
			out.Env[k] = v
		}
	}
	return out, nil
}

func (c *Client) getJSON(ctx context.Context, ref Ref, creds Credentials, target, accept string, into any) error {
	resp, err := c.request(ctx, ref, creds, http.MethodGet, target, accept)
	if err != nil {
		return err
	}
	if resp.status != http.StatusOK {
		return statusError(resp.status, ref.String())
	}
	if err := json.Unmarshal(resp.body, into); err != nil {
		return unavailable("unreadable answer of %s: %v", ref.Registry, err)
	}
	return nil
}

// Tags lists the tags of a repository, in the order the registry gives them.
// At most 30 pages are followed.
func (c *Client) Tags(ctx context.Context, ref Ref, creds Credentials) ([]string, error) {
	next := "https://" + ref.Registry + "/v2/" + ref.Repository + "/tags/list?n=1000"
	var tags []string
	for page := 0; next != "" && page < maxTagPages; page++ {
		resp, err := c.request(ctx, ref, creds, http.MethodGet, next, "application/json")
		if err != nil {
			return nil, err
		}
		if resp.status != http.StatusOK {
			return nil, statusError(resp.status, "the tags of "+ref.String())
		}
		var body struct {
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(resp.body, &body); err != nil {
			return nil, unavailable("unreadable tag list of %s: %v", ref.Registry, err)
		}
		tags = append(tags, body.Tags...)
		if next, err = nextPage(next, resp.header.Get("Link")); err != nil {
			return nil, err
		}
	}
	return tags, nil
}

// nextPage resolves a `<url>; rel="next"` header against the page it came from.
func nextPage(current, link string) (string, error) {
	for _, part := range strings.Split(link, ",<") {
		if !strings.Contains(part, `rel="next"`) && !strings.Contains(part, "rel=next") {
			continue
		}
		target, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(part), "<"), ">")
		if !ok {
			break
		}
		return sameHost(current, target)
	}
	return "", nil
}

func sameHost(current, target string) (string, error) {
	base, err := url.Parse(current)
	if err != nil {
		return "", unavailable("%v", err)
	}
	u, err := base.Parse(target)
	if err != nil || u.Scheme != "https" || u.Host != base.Host {
		return "", unavailable("next page of %s points elsewhere", base.Host)
	}
	return u.String(), nil
}

// HubTag is a Docker Hub tag with the digest it names.
type HubTag struct {
	Name   string
	Digest string
}

// HubTags reads the most recently pushed tags of a Docker Hub repository with
// their digests (3 pages of 100), through the public Hub API.
func (c *Client) HubTags(ctx context.Context, ref Ref) ([]HubTag, error) {
	if ref.Registry != DockerHub {
		return nil, errors.New("not a Docker Hub repository")
	}
	next := "https://hub.docker.com/v2/repositories/" + ref.Repository + "/tags?page_size=100&ordering=last_updated"
	var tags []HubTag
	for page := 0; next != "" && page < maxHubPages; page++ {
		resp, err := c.send(ctx, http.MethodGet, next, "application/json", "")
		if err != nil {
			return nil, err
		}
		if resp.status != http.StatusOK {
			return nil, statusError(resp.status, "the Docker Hub tags of "+ref.Repository)
		}
		var body struct {
			Next    string `json:"next"`
			Results []struct {
				Name   string `json:"name"`
				Digest string `json:"digest"`
			} `json:"results"`
		}
		if err := json.Unmarshal(resp.body, &body); err != nil {
			return nil, unavailable("unreadable Docker Hub answer: %v", err)
		}
		for _, t := range body.Results {
			tags = append(tags, HubTag{Name: t.Name, Digest: t.Digest})
		}
		if body.Next == "" {
			break
		}
		if next, err = sameHost(next, body.Next); err != nil {
			return nil, err
		}
	}
	return tags, nil
}
