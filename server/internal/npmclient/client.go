// Package npmclient provides a minimal HTTP client for the Nginx Proxy Manager
// REST API. A fresh token is requested on every call; NPM tokens last 1 day so
// there is no need to cache them between syncs.
package npmclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ProxyHost is the subset of an NPM proxy-host record that ServerSupervisor uses.
type ProxyHost struct {
	ID            int      `json:"id"`
	DomainNames   []string `json:"domain_names"`
	ForwardScheme string   `json:"forward_scheme"` // "http" | "https"
	ForwardHost   string   `json:"forward_host"`
	ForwardPort   int      `json:"forward_port"`
	// CertificateID can be 0 (no cert), a positive int, or the string "0".
	// We decode it separately; SSLEnabled is derived below.
	SSLForced bool `json:"ssl_forced"`
	Enabled   bool `json:"enabled"`
	// certificate_id handled via raw map — see sslEnabled()
	Meta map[string]any `json:"meta"`
	// Nginx configuration added by hand, to the host or to one of its locations.
	AdvancedConfig string     `json:"advanced_config"`
	Locations      []Location `json:"locations"`
	// The access list guarding the whole host; 0 when it has none.
	AccessListID int `json:"access_list_id"`
}

// Location is a custom location of a proxy host.
type Location struct {
	Path           string `json:"path"`
	AdvancedConfig string `json:"advanced_config"`
}

// SSLEnabled returns true when the proxy host has an active SSL certificate.
func (p *ProxyHost) SSLEnabled() bool {
	return p.SSLForced
}

var (
	nginxComment  = regexp.MustCompile(`(?m)#.*$`)
	authRequest   = regexp.MustCompile(`(?:^|[;{}\s])auth_request\s+([^;\s]+)\s*;`)
	authInclusion = regexp.MustCompile(`(?i)(?:^|[;{}\s])include\s+[^;\s]*auth[-_]?request[^;\s]*\s*;`)
)

// ForwardAuth says whether the whole site asks an external service (Authelia,
// Authentik…) to authenticate: an `auth_request`, or the inclusion of a snippet
// holding one, on the host or on its "/" location. A protected sub-path does not
// make the site protected.
func (p *ProxyHost) ForwardAuth() bool {
	configs := []string{p.AdvancedConfig}
	for _, l := range p.Locations {
		if strings.TrimSpace(l.Path) == "/" {
			configs = append(configs, l.AdvancedConfig)
		}
	}
	for _, config := range configs {
		config = nginxComment.ReplaceAllString(config, "")
		if authInclusion.MatchString(config) {
			return true
		}
		for _, m := range authRequest.FindAllStringSubmatch(config, -1) {
			if m[1] != "off" {
				return true
			}
		}
	}
	return false
}

type tokenResponse struct {
	Token   string `json:"token"`
	Expires string `json:"expires"`
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

// Authenticate obtains a Bearer token from NPM. The token is valid for 1 day
// by default and should be used immediately for the current sync cycle.
func Authenticate(ctx context.Context, apiURL, identity, secret string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"identity": identity,
		"secret":   secret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(apiURL, "/")+"/api/tokens", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("NPM auth failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var tr tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("NPM auth: decode response: %w", err)
	}
	if tr.Token == "" {
		return "", fmt.Errorf("NPM auth: empty token in response")
	}
	return tr.Token, nil
}

// GetProxyHosts lists all proxy hosts from the NPM instance identified by apiURL
// using the given Bearer token.
func GetProxyHosts(ctx context.Context, apiURL, token string) ([]ProxyHost, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiURL, "/")+"/api/nginx/proxy-hosts?expand=certificate", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("NPM proxy-hosts failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	// NPM returns a plain JSON array.
	var raw []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("NPM proxy-hosts: decode: %w", err)
	}

	hosts := make([]ProxyHost, 0, len(raw))
	for _, r := range raw {
		var h ProxyHost
		if err := json.Unmarshal(r, &h); err != nil {
			continue
		}
		// Derive SSLEnabled from certificate_id field which may be int 0 / positive int.
		h.SSLForced = h.SSLForced || hasCertificate(r)
		hosts = append(hosts, h)
	}
	return hosts, nil
}

// AccessList is what says who an NPM access list lets in.
type AccessList struct {
	ID int `json:"id"`
	// One of the two is enough: the address, or a password.
	SatisfyAny bool           `json:"satisfy_any"`
	Clients    []AccessClient `json:"clients"`
	// The password accounts, counted only: their names and passwords are never decoded.
	Items []struct{} `json:"items"`
}

// AccessClient is one address rule of an access list.
type AccessClient struct {
	Address   string `json:"address"` // an address, a CIDR range or "all"
	Directive string `json:"directive"`
}

// Addresses nobody reaches the proxy from through the Internet; 100.64/10 is the
// range Tailscale numbers its machines in.
var localRanges = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
}

// localAddress says whether an address, or the whole of a range, is local. What
// cannot be read is not.
func localAddress(address string) bool {
	prefix, err := netip.ParsePrefix(address)
	if err != nil {
		ip, err := netip.ParseAddr(address)
		if err != nil {
			return false
		}
		prefix = netip.PrefixFrom(ip, ip.BitLen())
	}
	return slices.ContainsFunc(localRanges, func(local netip.Prefix) bool {
		return local.Bits() <= prefix.Bits() && local.Contains(prefix.Addr())
	})
}

// LocalOnly says whether the list keeps out everybody who is not on a local
// network. NPM reads the address rules in order, the first that matches winning,
// and ends them with "deny all". With "satisfy any", a password or an external
// authentication (forwardAuth) lets one in from anywhere instead.
func (l AccessList) LocalOnly(forwardAuth bool) bool {
	if len(l.Clients) == 0 || (l.SatisfyAny && (len(l.Items) > 0 || forwardAuth)) {
		return false
	}
	for _, c := range l.Clients {
		if c.Directive == "deny" {
			if c.Address == "all" {
				break
			}
			continue
		}
		if !localAddress(c.Address) {
			return false
		}
	}
	return true
}

// GetAccessLists lists the access lists of the NPM instance, with their address
// rules. A list that cannot be read is left out.
func GetAccessLists(ctx context.Context, apiURL, token string) ([]AccessList, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiURL, "/")+"/api/nginx/access-lists?expand=items,clients", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("NPM access-lists failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var raw []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("NPM access-lists: decode: %w", err)
	}

	lists := make([]AccessList, 0, len(raw))
	for _, r := range raw {
		var l AccessList
		if err := json.Unmarshal(r, &l); err != nil {
			continue
		}
		lists = append(lists, l)
	}
	return lists, nil
}

// EnableProxyHost enables a proxy host in NPM.
func EnableProxyHost(ctx context.Context, apiURL, token string, id int) error {
	return npmToggle(ctx, apiURL, token, id, "enable")
}

// DisableProxyHost disables a proxy host in NPM.
func DisableProxyHost(ctx context.Context, apiURL, token string, id int) error {
	return npmToggle(ctx, apiURL, token, id, "disable")
}

func npmToggle(ctx context.Context, apiURL, token string, id int, action string) error {
	url := fmt.Sprintf("%s/api/nginx/proxy-hosts/%d/%s", strings.TrimRight(apiURL, "/"), id, action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("NPM %s proxy-host %d failed (%d): %s", action, id, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// hasCertificate returns true when the raw proxy-host JSON has a non-zero certificate_id.
func hasCertificate(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	v, ok := m["certificate_id"]
	if !ok {
		return false
	}
	var n float64
	if err := json.Unmarshal(v, &n); err != nil {
		return false
	}
	return n > 0
}
