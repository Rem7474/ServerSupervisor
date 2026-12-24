package models

import "time"

// ========== Claude access (OAuth) ==========

// OAuthConsentRequest is what the consent page shows before an account lets a
// client read the inventory.
type OAuthConsentRequest struct {
	ID           string `json:"id"`
	ClientName   string `json:"client_name"`
	ClientID     string `json:"client_id"`
	RedirectHost string `json:"redirect_host"`
	// Loopback is true when the answer goes to a program on the user's own
	// computer rather than to a website.
	Loopback  bool      `json:"loopback"`
	Scope     string    `json:"scope"`
	ExpiresAt time.Time `json:"expires_at"`
	// Allowed is the account's right to authorize a client.
	Allowed bool           `json:"allowed"`
	MFA     MFARequirement `json:"mfa"`
	// AllHosts is true when the account sees every host; otherwise HostNames
	// lists the ones it sees.
	AllHosts  bool     `json:"all_hosts"`
	HostNames []string `json:"host_names"`
}

// OAuthGrant is one authorization given to a client.
type OAuthGrant struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	ClientName   string     `json:"client_name"`
	ClientID     string     `json:"client_id"`
	RedirectHost string     `json:"redirect_host"`
	Scope        string     `json:"scope"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	LastUsedIP   string     `json:"last_used_ip"`
	// IdleExpiresAt is when the access ends if the client does not use it.
	IdleExpiresAt time.Time `json:"idle_expires_at"`
}

// OAuthAccess is the state of the "Claude access" page.
type OAuthAccess struct {
	Enabled      bool         `json:"enabled"`
	ConnectorURL string       `json:"connector_url"`
	CanAuthorize bool         `json:"can_authorize"`
	HasMFA       bool         `json:"has_mfa"`
	Grants       []OAuthGrant `json:"grants"`
}
