package models

// Features tells which sections of the interface have something to show: a
// connection is configured, or a visible host has reported data.
type Features struct {
	Proxmox  bool `json:"proxmox"`
	NPM      bool `json:"npm"`
	UPS      bool `json:"ups"`
	Logs     bool `json:"logs"`
	Docker   bool `json:"docker"`
	APT      bool `json:"apt"`
	WebLogs  bool `json:"web_logs"`
	Exposure bool `json:"exposure"`
	// VulnWatch: a client may use the security watch, or it holds data.
	VulnWatch bool `json:"vulnwatch"`
	// PullRequests: GitHub is connected, or a repository is tracked.
	PullRequests bool `json:"pullrequests"`
}
