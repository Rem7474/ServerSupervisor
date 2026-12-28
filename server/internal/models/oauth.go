package models

import "time"

// ========== MCP access (OAuth) ==========

// OAuthConsentRequest is what the consent page shows before an account lets a
// client read it.
type OAuthConsentRequest struct {
	ID           string `json:"id"`
	ClientName   string `json:"client_name"`
	ClientID     string `json:"client_id"`
	// ClientHost is the site that publishes the client's description; empty when
	// the client registered itself, in which case nothing backs its name.
	ClientHost   string `json:"client_host"`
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
	// Choices are the rights the signed-in account may leave on this access:
	// every right its role allows on its own, only the ones held on another's.
	Choices []string `json:"choices"`
	// HolderRole bounds the rights of the access.
	HolderRole string `json:"-"`
}

// OAuthAccess lists the authorizations and says how to add one.
type OAuthAccess struct {
	Enabled      bool         `json:"enabled"`
	ConnectorURL string       `json:"connector_url"`
	CanAuthorize bool         `json:"can_authorize"`
	HasMFA       bool         `json:"has_mfa"`
	Grants       []OAuthGrant `json:"grants"`
	// MFA says which second factors the signed-in account can give.
	MFA MFARequirement `json:"mfa"`
}
