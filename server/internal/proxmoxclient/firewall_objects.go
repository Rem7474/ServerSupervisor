package proxmoxclient

import (
	"fmt"
	"net/http"
	"net/url"
)

// Write access to the objects rules refer to (options, aliases, IP sets,
// security groups), and the list of rule macros PVE knows.

// PVEFirewallMacro is one predefined service a rule can name.
type PVEFirewallMacro struct {
	Macro string `json:"macro"`
	Descr string `json:"descr"`
}

// GetFirewallMacros returns the macros of the cluster's PVE version.
func (c *Client) GetFirewallMacros() ([]PVEFirewallMacro, error) {
	var out []PVEFirewallMacro
	if err := c.get("/cluster/firewall/macros", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SetFirewallOptions changes the given options of a scope and leaves the others
// untouched.
func (c *Client) SetFirewallOptions(scope FirewallScope, opts url.Values) error {
	prefix, err := scope.prefix()
	if err != nil {
		return err
	}
	if len(opts) == 0 {
		return fmt.Errorf("no firewall option to change")
	}
	return c.sendForm(http.MethodPut, prefix+"/options", opts)
}

// objectPath returns the API path of an alias or IP set collection of a scope,
// or of one named object in it.
func (s FirewallScope) objectPath(collection, name string) (string, error) {
	prefix, err := s.prefix()
	if err != nil {
		return "", err
	}
	if !s.supportsObjects() {
		return "", fmt.Errorf("firewall scope %q has no %s", s.Kind, collection)
	}
	if name == "" {
		return prefix + "/" + collection, nil
	}
	if !firewallNameRe.MatchString(name) {
		return "", fmt.Errorf("invalid name %q", name)
	}
	return prefix + "/" + collection + "/" + name, nil
}

func (c *Client) writeObject(method string, scope FirewallScope, collection, name string, v url.Values) error {
	path, err := scope.objectPath(collection, name)
	if err != nil {
		return err
	}
	return c.sendForm(method, path, v)
}

// CreateFirewallAlias names an address or network.
func (c *Client) CreateFirewallAlias(scope FirewallScope, name, cidr, comment string) error {
	if !firewallNameRe.MatchString(name) {
		return fmt.Errorf("invalid name %q", name)
	}
	v := url.Values{"name": {name}, "cidr": {cidr}}
	if comment != "" {
		v.Set("comment", comment)
	}
	return c.writeObject(http.MethodPost, scope, "aliases", "", v)
}

// UpdateFirewallAlias changes an alias' address and comment.
func (c *Client) UpdateFirewallAlias(scope FirewallScope, name, cidr, comment string) error {
	if name == "" {
		return fmt.Errorf("invalid name %q", name)
	}
	return c.writeObject(http.MethodPut, scope, "aliases", name, url.Values{"cidr": {cidr}, "comment": {comment}})
}

// DeleteFirewallAlias removes an alias.
func (c *Client) DeleteFirewallAlias(scope FirewallScope, name string) error {
	if name == "" {
		return fmt.Errorf("invalid name %q", name)
	}
	return c.writeObject(http.MethodDelete, scope, "aliases", name, url.Values{})
}

// CreateFirewallIPSet adds an empty IP set.
func (c *Client) CreateFirewallIPSet(scope FirewallScope, name, comment string) error {
	if !firewallNameRe.MatchString(name) {
		return fmt.Errorf("invalid name %q", name)
	}
	v := url.Values{"name": {name}}
	if comment != "" {
		v.Set("comment", comment)
	}
	return c.writeObject(http.MethodPost, scope, "ipset", "", v)
}

// DeleteFirewallIPSet removes an IP set; PVE refuses while it has entries.
func (c *Client) DeleteFirewallIPSet(scope FirewallScope, name string) error {
	if name == "" {
		return fmt.Errorf("invalid name %q", name)
	}
	return c.writeObject(http.MethodDelete, scope, "ipset", name, url.Values{})
}

func ipsetEntryValues(comment string, noMatch bool) url.Values {
	v := url.Values{"comment": {comment}}
	if noMatch {
		v.Set("nomatch", "1")
	} else {
		v.Set("nomatch", "0")
	}
	return v
}

// AddFirewallIPSetEntry adds an address, network or alias to a set.
func (c *Client) AddFirewallIPSetEntry(scope FirewallScope, set, cidr, comment string, noMatch bool) error {
	if set == "" {
		return fmt.Errorf("invalid name %q", set)
	}
	v := ipsetEntryValues(comment, noMatch)
	v.Set("cidr", cidr)
	return c.writeObject(http.MethodPost, scope, "ipset", set, v)
}

func (c *Client) writeIPSetEntry(method string, scope FirewallScope, set, cidr string, v url.Values) error {
	if set == "" || cidr == "" {
		return fmt.Errorf("invalid IP set entry %q %q", set, cidr)
	}
	path, err := scope.objectPath("ipset", set)
	if err != nil {
		return err
	}
	// The CIDR is one path segment: its slash must stay escaped.
	return c.sendForm(method, path+"/"+url.PathEscape(cidr), v)
}

// UpdateFirewallIPSetEntry changes the comment and negation of a set member.
func (c *Client) UpdateFirewallIPSetEntry(scope FirewallScope, set, cidr, comment string, noMatch bool) error {
	return c.writeIPSetEntry(http.MethodPut, scope, set, cidr, ipsetEntryValues(comment, noMatch))
}

// DeleteFirewallIPSetEntry removes a member from a set.
func (c *Client) DeleteFirewallIPSetEntry(scope FirewallScope, set, cidr string) error {
	return c.writeIPSetEntry(http.MethodDelete, scope, set, cidr, url.Values{})
}

// CreateFirewallGroup adds an empty datacenter security group.
func (c *Client) CreateFirewallGroup(name, comment string) error {
	if !firewallNameRe.MatchString(name) {
		return fmt.Errorf("invalid name %q", name)
	}
	v := url.Values{"group": {name}}
	if comment != "" {
		v.Set("comment", comment)
	}
	return c.sendForm(http.MethodPost, "/cluster/firewall/groups", v)
}

// DeleteFirewallGroup removes a security group; PVE refuses while it has rules.
func (c *Client) DeleteFirewallGroup(name string) error {
	if !firewallNameRe.MatchString(name) {
		return fmt.Errorf("invalid name %q", name)
	}
	return c.sendForm(http.MethodDelete, "/cluster/firewall/groups/"+name, url.Values{})
}
