package proxmoxclient

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Write access to firewall rules. Everything else in firewall.go stays
// read-only. The token needs Sys.Modify (cluster and node scopes) or
// VM.Config.Network (guest scope).

// FirewallRuleSpec is the writable part of a rule. Optional fields left empty
// are omitted on create and removed on update (PVE's `delete` parameter), so
// an update always leaves the rule exactly as described.
type FirewallRuleSpec struct {
	Type     string
	Action   string
	Enable   bool
	Source   string
	Dest     string
	Proto    string
	Sport    string
	Dport    string
	Macro    string
	Iface    string
	Log      string
	Comment  string
	ICMPType string
}

func (r FirewallRuleSpec) optional() [][2]string {
	return [][2]string{
		{"source", r.Source}, {"dest", r.Dest}, {"proto", r.Proto}, {"sport", r.Sport},
		{"dport", r.Dport}, {"macro", r.Macro}, {"iface", r.Iface}, {"log", r.Log},
		{"comment", r.Comment}, {"icmp-type", r.ICMPType},
	}
}

func (r FirewallRuleSpec) values() url.Values {
	v := url.Values{}
	v.Set("type", r.Type)
	v.Set("action", r.Action)
	if r.Enable {
		v.Set("enable", "1")
	} else {
		v.Set("enable", "0")
	}
	return v
}

// CreateFirewallRule adds a rule. PVE always inserts it at position 0, the
// highest priority, whatever `pos` says: use MoveFirewallRule to place it.
func (c *Client) CreateFirewallRule(scope FirewallScope, rule FirewallRuleSpec) error {
	prefix, err := scope.prefix()
	if err != nil {
		return err
	}
	v := rule.values()
	for _, o := range rule.optional() {
		if o[1] != "" {
			v.Set(o[0], o[1])
		}
	}
	return c.sendForm(http.MethodPost, prefix+"/rules", v)
}

// UpdateFirewallRule rewrites the rule at pos. A non-empty digest makes PVE
// refuse the change when the rule set was modified since it was read.
func (c *Client) UpdateFirewallRule(scope FirewallScope, pos int, rule FirewallRuleSpec, digest string) error {
	prefix, err := scope.prefix()
	if err != nil {
		return err
	}
	if pos < 0 {
		return fmt.Errorf("invalid rule position %d", pos)
	}
	v := rule.values()
	var clear []string
	for _, o := range rule.optional() {
		if o[1] != "" {
			v.Set(o[0], o[1])
		} else {
			clear = append(clear, o[0])
		}
	}
	if len(clear) > 0 {
		v.Set("delete", strings.Join(clear, ","))
	}
	if digest != "" {
		v.Set("digest", digest)
	}
	return c.sendForm(http.MethodPut, fmt.Sprintf("%s/rules/%d", prefix, pos), v)
}

// MoveFirewallRule moves the rule at from so that it ends up at position to.
// PVE's `moveto` means "insert before this index of the current list", so a
// move towards the end has to aim one past the target. PVE ignores every other
// field of the request when it moves a rule.
func (c *Client) MoveFirewallRule(scope FirewallScope, from, to int, digest string) error {
	prefix, err := scope.prefix()
	if err != nil {
		return err
	}
	if from < 0 || to < 0 {
		return fmt.Errorf("invalid rule position %d -> %d", from, to)
	}
	if to == from {
		return nil
	}
	moveTo := to
	if to > from {
		moveTo++
	}
	v := url.Values{}
	v.Set("moveto", strconv.Itoa(moveTo))
	if digest != "" {
		v.Set("digest", digest)
	}
	return c.sendForm(http.MethodPut, fmt.Sprintf("%s/rules/%d", prefix, from), v)
}

// DeleteFirewallRule removes the rule at pos.
func (c *Client) DeleteFirewallRule(scope FirewallScope, pos int, digest string) error {
	prefix, err := scope.prefix()
	if err != nil {
		return err
	}
	if pos < 0 {
		return fmt.Errorf("invalid rule position %d", pos)
	}
	v := url.Values{}
	if digest != "" {
		v.Set("digest", digest)
	}
	return c.sendForm(http.MethodDelete, fmt.Sprintf("%s/rules/%d", prefix, pos), v)
}

// sendForm performs a write request: the parameters go in the query string for
// DELETE and in a form body otherwise. Any non-200 answer is an *APIError.
func (c *Client) sendForm(method, path string, v url.Values) error {
	target, err := url.Parse(c.baseURL + path)
	if err != nil {
		return fmt.Errorf("parse request URL: %w", err)
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return fmt.Errorf("parse base URL: %w", err)
	}
	if target.Host != base.Host || target.Scheme != base.Scheme {
		return fmt.Errorf("request host or scheme does not match base URL: %s", target.String())
	}
	var body io.Reader
	if method == http.MethodDelete {
		target.RawQuery = v.Encode()
	} else {
		body = strings.NewReader(v.Encode())
	}
	req, err := http.NewRequest(method, target.String(), body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request to %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		snippet := string(data)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return &APIError{Path: path, Status: resp.StatusCode, Body: snippet}
	}
	return nil
}
