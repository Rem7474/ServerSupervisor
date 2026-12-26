// Package proxmoxclient provides a minimal HTTP client for the Proxmox VE REST API.
// Authentication is done via API token (PVEAPIToken header).
// All responses are unwrapped from the {"data": ...} envelope.
package proxmoxclient

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// FlexInt unmarshals a JSON value that Proxmox sometimes returns as a quoted
// string ("100") and sometimes as a plain number (100). Absent values unmarshal
// to 0.
type FlexInt int

func (f *FlexInt) UnmarshalJSON(b []byte) error {
	// Unquote if it's a JSON string.
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		// Non-numeric string (e.g. "N/A") — treat as 0.
		*f = 0
		return nil
	}
	*f = FlexInt(v)
	return nil
}

// Client talks to one Proxmox VE instance.
type Client struct {
	baseURL     string
	tokenID     string
	tokenSecret string
	httpClient  *http.Client
}

// New creates a Client.
// insecureSkipVerify should only be true for self-signed certificates in dev/lab environments.
func New(baseURL, tokenID, tokenSecret string, insecureSkipVerify bool) *Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecureSkipVerify}, //nolint:gosec
	}
	return &Client{
		baseURL:     strings.TrimRight(baseURL, "/"),
		tokenID:     tokenID,
		tokenSecret: tokenSecret,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   20 * time.Second,
		},
	}
}

// get performs a GET request and unmarshals the Proxmox {"data": ...} envelope into result.
func (c *Client) get(path string, result interface{}) error {
	_, err := c.getWithTotal(path, result)
	return err
}

// getWithTotal is get plus the envelope's `total`, which PVE sets on paginated
// endpoints to the number of records available beyond the returned page. The
// task log needs it: without it a caller cannot tell a 50-line log from the
// first 50 lines of a 5 000-line one. Endpoints that don't paginate simply
// report 0, which every caller but the log reader ignores.
func (c *Client) getWithTotal(path string, result interface{}) (int, error) {
	// path is always an absolute reference (leading "/", e.g. "/nodes"), and
	// c.baseURL already carries the API prefix (e.g. ".../api2/json") with no
	// trailing slash — resolving path via baseURL.ResolveReference(relURL)
	// discards that whole prefix per RFC 3986 (an absolute-path reference
	// replaces the base's entire path), silently turning every request into
	// one PVE's web server can't route (e.g. "/nodes" instead of
	// "/api2/json/nodes", which pveproxy reports as a static-file 404/500
	// rather than a real API error). Plain concatenation is what every other
	// method in this file already does successfully; the URL is still parsed
	// and its host/scheme re-verified against baseURL afterward so a
	// caller-supplied path segment can never redirect the request elsewhere.
	targetURL, err := url.Parse(c.baseURL + path)
	if err != nil {
		return 0, fmt.Errorf("parse request URL: %w", err)
	}
	baseURL, err := url.Parse(c.baseURL)
	if err != nil {
		return 0, fmt.Errorf("parse base URL: %w", err)
	}
	if targetURL.Host != baseURL.Host || targetURL.Scheme != baseURL.Scheme {
		return 0, fmt.Errorf("request host or scheme does not match base URL: %s", targetURL.String())
	}

	req, err := http.NewRequest(http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("request to %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read response from %s: %w", path, err)
	}

	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return 0, &APIError{Path: path, Status: resp.StatusCode, Body: snippet}
	}

	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Total int             `json:"total"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return 0, fmt.Errorf("parse envelope from %s: %w", path, err)
	}
	if err := json.Unmarshal(envelope.Data, result); err != nil {
		return 0, fmt.Errorf("parse data from %s: %w", path, err)
	}
	return envelope.Total, nil
}

// APIError is a non-200 answer from the PVE API. Its message is the same
// "API <path> returned HTTP <status>: <body>" text callers have always seen;
// the type exists so a caller can tell a missing privilege (403) from a real
// failure without parsing that text.
type APIError struct {
	Path   string
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API %s returned HTTP %d: %s", e.Path, e.Status, e.Body)
}

// IsPermissionDenied reports whether err is a PVE 401/403 — the token lacks a
// privilege on the requested path. Callers use it to surface "insufficient
// rights" instead of reporting an empty or disabled result.
func IsPermissionDenied(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.Status == http.StatusForbidden || apiErr.Status == http.StatusUnauthorized)
}

// ─── Proxmox API response structs ────────────────────────────────────────────

// PVENode is the element returned by GET /nodes.
type PVENode struct {
	Node       string  `json:"node"`
	Status     string  `json:"status"` // online | offline
	CPU        float64 `json:"cpu"`    // 0–1 fraction
	MaxCPU     int     `json:"maxcpu"`
	Mem        int64   `json:"mem"`
	MaxMem     int64   `json:"maxmem"`
	Uptime     int64   `json:"uptime"`
	IP         string  `json:"ip,omitempty"`
	PVEVersion string  `json:"pveversion,omitempty"`
}

// PVEGuest is used both for QEMU VMs and LXC containers.
type PVEGuest struct {
	VMID    int     `json:"vmid"`
	Name    string  `json:"name"`
	Status  string  `json:"status"` // running | stopped | paused
	CPU     float64 `json:"cpu"`    // current usage fraction
	CPUs    float64 `json:"cpus"`   // allocated vCPUs (float for LXC fractions)
	Mem     int64   `json:"mem"`    // current used bytes
	MaxMem  int64   `json:"maxmem"` // allocated bytes
	MaxDisk int64   `json:"maxdisk,omitempty"`
	Disk    int64   `json:"disk,omitempty"` // actual used bytes — reliable for LXC, usually 0 for a QEMU VM without guest agent
	Tags    string  `json:"tags,omitempty"`
	Uptime  int64   `json:"uptime,omitempty"`
	// Present only when fetched via /cluster/resources
	Node string `json:"node,omitempty"`
	Type string `json:"type,omitempty"` // qemu | lxc
}

// PVEStorage is an element from GET /nodes/{node}/storage.
type PVEStorage struct {
	Storage string `json:"storage"`
	Type    string `json:"type"`
	Total   int64  `json:"total"`
	Used    int64  `json:"used"`
	Avail   int64  `json:"avail"`
	Enabled int    `json:"enabled"` // 0 or 1
	Active  int    `json:"active"`  // 0 or 1
	Shared  int    `json:"shared"`  // 0 or 1
	// Content is PVE's comma-separated list of what the storage may hold
	// ("images,rootdir,backup,iso,..."). Only backup-capable storages are worth
	// listing content for.
	Content string `json:"content,omitempty"`
}

// SupportsBackup reports whether this storage is declared to hold backups.
func (s PVEStorage) SupportsBackup() bool {
	for _, part := range strings.Split(s.Content, ",") {
		if strings.TrimSpace(part) == "backup" {
			return true
		}
	}
	return false
}

// PVEClusterStatus is an element from GET /cluster/status.
type PVEClusterStatus struct {
	Name string `json:"name"`
	Type string `json:"type"` // cluster | node
	ID   string `json:"id"`
}

// PVEVersion is from GET /nodes/{node}/version.
type PVEVersion struct {
	Version string `json:"version"`
	Release string `json:"release"`
}

// ─── API methods ─────────────────────────────────────────────────────────────

// TestConnection verifies that the API is reachable and the token is valid.
func (c *Client) TestConnection() error {
	var nodes []PVENode
	return c.get("/nodes", &nodes)
}

// GetNodes returns all nodes visible to this connection.
func (c *Client) GetNodes() ([]PVENode, error) {
	var nodes []PVENode
	if err := c.get("/nodes", &nodes); err != nil {
		return nil, err
	}
	return nodes, nil
}

// GetClusterStatus returns the cluster status (name, members).
// Returns an empty slice without error if the Proxmox instance is not clustered.
func (c *Client) GetClusterStatus() ([]PVEClusterStatus, error) {
	var statuses []PVEClusterStatus
	if err := c.get("/cluster/status", &statuses); err != nil {
		// Non-clustered nodes may return 500 on this endpoint; treat as empty.
		return []PVEClusterStatus{}, nil
	}
	return statuses, nil
}

// GetNodeQemu returns all QEMU VMs on the given node.
func (c *Client) GetNodeQemu(node string) ([]PVEGuest, error) {
	var guests []PVEGuest
	if err := c.get(fmt.Sprintf("/nodes/%s/qemu", node), &guests); err != nil {
		return nil, err
	}
	return guests, nil
}

// GetNodeLXC returns all LXC containers on the given node.
func (c *Client) GetNodeLXC(node string) ([]PVEGuest, error) {
	var guests []PVEGuest
	if err := c.get(fmt.Sprintf("/nodes/%s/lxc", node), &guests); err != nil {
		return nil, err
	}
	return guests, nil
}

// GetNodeStorage returns storage pools visible on the given node.
func (c *Client) GetNodeStorage(node string) ([]PVEStorage, error) {
	var storages []PVEStorage
	if err := c.get(fmt.Sprintf("/nodes/%s/storage", node), &storages); err != nil {
		return nil, err
	}
	return storages, nil
}

// PVEStorageContent is an entry from
// GET /nodes/{node}/storage/{storage}/content.
type PVEStorageContent struct {
	VolID  string `json:"volid"`
	Format string `json:"format,omitempty"`
	Size   int64  `json:"size,omitempty"`
	// CTime is the creation time in Unix seconds.
	CTime int64 `json:"ctime,omitempty"`
	// VMID is the guest the volume belongs to.
	VMID lenientVMID `json:"vmid,omitempty"`
}

// lenientVMID decodes PVE's vmid whether it arrives as a JSON number or as a
// string — both have been seen across versions — and yields 0 for anything
// else instead of failing. One odd entry must not sink the whole listing:
// these volumes are the only backup evidence for guests a multi-VM job
// swallowed, so losing the batch would empty the tab again.
type lenientVMID int

func (v *lenientVMID) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(string(b), `"`))
	if err != nil {
		*v = 0
		return nil
	}
	*v = lenientVMID(n)
	return nil
}

// GuestID returns the volume's guest id, or 0 when absent or unusable.
func (e PVEStorageContent) GuestID() int {
	if e.VMID <= 0 {
		return 0
	}
	return int(e.VMID)
}

// GetStorageBackups lists the backup volumes held by one storage on a node.
func (c *Client) GetStorageBackups(node, storage string) ([]PVEStorageContent, error) {
	var entries []PVEStorageContent
	path := fmt.Sprintf("/nodes/%s/storage/%s/content?content=backup",
		url.PathEscape(node), url.PathEscape(storage))
	if err := c.get(path, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// GetNodeVersion returns the PVE version string for the given node.
func (c *Client) GetNodeVersion(node string) (string, error) {
	var v PVEVersion
	if err := c.get(fmt.Sprintf("/nodes/%s/version", node), &v); err != nil {
		return "", err
	}
	if v.Release != "" {
		return v.Version + "-" + v.Release, nil
	}
	return v.Version, nil
}

// ClusterName extracts the cluster name from a /cluster/status response.
// Returns an empty string if the instance is standalone (not clustered).
func ClusterName(statuses []PVEClusterStatus) string {
	for _, s := range statuses {
		if s.Type == "cluster" {
			return s.Name
		}
	}
	return ""
}

// ─── Extended API types ───────────────────────────────────────────────────────

// PVETask is an element returned by GET /nodes/{node}/tasks.
// starttime/endtime are Unix epoch seconds.
type PVETask struct {
	UPID       string `json:"upid"`
	Type       string `json:"type"`
	Status     string `json:"status"` // running | stopped
	User       string `json:"user"`
	StartTime  int64  `json:"starttime"`
	EndTime    int64  `json:"endtime,omitempty"`
	ID         string `json:"id,omitempty"` // vmid or other Proxmox object
	Node       string `json:"node,omitempty"`
	ExitStatus string `json:"exitstatus,omitempty"` // OK | error msg (only when stopped)
}

// PVEAptPackage is an element returned by GET /nodes/{node}/apt/update.
type PVEAptPackage struct {
	Package     string `json:"package"`
	Title       string `json:"title"`
	Version     string `json:"version"`
	OldVersion  string `json:"old-version"`
	Priority    string `json:"priority"`
	Section     string `json:"section"`
	Origin      string `json:"origin"`
	Description string `json:"description"`
}

// UnmarshalJSON accepts both legacy/capitalized field names (Origin, Section, ...)
// and lowercase/hyphenated variants (origin, section, old-version, ...).
func (p *PVEAptPackage) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	pick := func(keys ...string) string {
		for _, key := range keys {
			if v, ok := raw[key]; ok {
				var s string
				if err := json.Unmarshal(v, &s); err == nil {
					return s
				}
			}
		}
		return ""
	}

	p.Package = pick("package", "Package")
	p.Title = pick("title", "Title")
	p.Version = pick("version", "Version")
	p.OldVersion = pick("old-version", "old_version", "OldVersion")
	p.Priority = pick("priority", "Priority")
	p.Section = pick("section", "Section")
	p.Origin = pick("origin", "Origin")
	p.Description = pick("description", "Description")

	return nil
}

// PVEInstalledPackage is an element of GET /nodes/{node}/apt/versions. PVE names
// the installed version OldVersion and leaves it out for a package that is not
// installed; its Version is the one an upgrade would bring.
type PVEInstalledPackage struct {
	Package          string `json:"Package"`
	InstalledVersion string `json:"OldVersion"`
	Arch             string `json:"Arch"`
	RunningKernel    string `json:"RunningKernel"` // on "proxmox-ve" only
}

// GetNodePackageVersions lists the packages PVE considers important on a node.
// Requires Sys.Audit on the node.
func (c *Client) GetNodePackageVersions(node string) ([]PVEInstalledPackage, error) {
	var pkgs []PVEInstalledPackage
	err := c.get(fmt.Sprintf("/nodes/%s/apt/versions", node), &pkgs)
	return pkgs, err
}

// PVEDisk is an element returned by GET /nodes/{node}/disks/list.
type PVEDisk struct {
	DevPath string  `json:"devpath"`
	Model   string  `json:"model"`
	Serial  string  `json:"serial"`
	Size    int64   `json:"size"`
	Type    string  `json:"type"`    // ssd | hdd | nvme | unknown
	Health  string  `json:"health"`  // PASSED | FAILED | UNKNOWN
	Wearout FlexInt `json:"wearout"` // SSD wear % (100=new, absent for HDD) — may be quoted string in PVE API
}

// PVEBackupJob is an element returned by GET /cluster/backup.
type PVEBackupJob struct {
	ID       string `json:"id"`
	Enabled  int    `json:"enabled"` // 0 or 1
	Schedule string `json:"schedule,omitempty"`
	Storage  string `json:"storage,omitempty"`
	Mode     string `json:"mode,omitempty"` // snapshot | suspend | stop
	Compress string `json:"compress,omitempty"`
	VMIDs    string `json:"vmid,omitempty"` // comma-separated or "all"
	MailTo   string `json:"mailto,omitempty"`
}

// ─── Extended API methods ─────────────────────────────────────────────────────

// GetNodeTasks returns up to limit recent tasks for the given node.
// limit ≤ 0 defaults to 50. typeFilter, when non-empty, restricts the result
// server-side to PVE tasks of that exact type (PVE's own `typefilter` query
// param, e.g. "vzdump") — applied before the limit, so that type is never
// silently pushed out of a plain top-N window by unrelated task volume (a
// node busy with e.g. replication tasks).
func (c *Client) GetNodeTasks(node string, limit int, typeFilter string) ([]PVETask, error) {
	if limit <= 0 {
		limit = 50
	}
	path := fmt.Sprintf("/nodes/%s/tasks?limit=%d", node, limit)
	if typeFilter != "" {
		path += "&typefilter=" + url.QueryEscape(typeFilter)
	}
	var tasks []PVETask
	if err := c.get(path, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// GetNodeAptUpdate returns the list of pending apt packages on the given node.
// This endpoint reads the cached package list; it never triggers an update.
// Returns the actual error so callers can log it; use graceful handling at call site.
func (c *Client) GetNodeAptUpdate(node string) ([]PVEAptPackage, error) {
	var pkgs []PVEAptPackage
	if err := c.get(fmt.Sprintf("/nodes/%s/apt/update", node), &pkgs); err != nil {
		return []PVEAptPackage{}, err
	}
	return pkgs, nil
}

// GetNodeDisksList returns physical disks on the given node.
// Returns the actual error so callers can log it; use graceful handling at call site.
func (c *Client) GetNodeDisksList(node string) ([]PVEDisk, error) {
	var disks []PVEDisk
	if err := c.get(fmt.Sprintf("/nodes/%s/disks/list", node), &disks); err != nil {
		return []PVEDisk{}, err
	}
	return disks, nil
}

// PVENodeStatus is the response from GET /nodes/{node}/status.
type PVENodeStatus struct {
	CPU    float64 `json:"cpu"`
	Wait   float64 `json:"wait"` // IO wait fraction (0–1)
	Memory struct {
		Free  int64 `json:"free"`
		Total int64 `json:"total"`
		Used  int64 `json:"used"`
	} `json:"memory"`
	Swap struct {
		Free  int64 `json:"free"`
		Total int64 `json:"total"`
		Used  int64 `json:"used"`
	} `json:"swap"`
	RootFS struct {
		Avail int64 `json:"avail"`
		Free  int64 `json:"free"`
		Total int64 `json:"total"`
		Used  int64 `json:"used"`
	} `json:"rootfs"`
	Uptime int64           `json:"uptime"`
	KSM    json.RawMessage `json:"ksm,omitempty"` // PVE returns an object {shared:int64}, not a scalar
}

// GetNodeStatus returns detailed real-time status for a node.
func (c *Client) GetNodeStatus(node string) (*PVENodeStatus, error) {
	var status PVENodeStatus
	if err := c.get(fmt.Sprintf("/nodes/%s/status", node), &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// PVETaskLogLine is one line from GET /nodes/{node}/tasks/{upid}/log.
type PVETaskLogLine struct {
	N int    `json:"n"` // line number (1-based)
	T string `json:"t"` // text
}

// PVESyslogLine is one line from GET /nodes/{node}/syslog.
// Proxmox payload shape can vary between versions, so fields are optional.
type PVESyslogLine struct {
	N     int    `json:"n"`
	T     string `json:"t,omitempty"`
	Time  int64  `json:"time,omitempty"`
	Node  string `json:"node,omitempty"`
	Tag   string `json:"tag,omitempty"`
	PID   string `json:"pid,omitempty"`
	Level string `json:"level,omitempty"`
	Msg   string `json:"msg,omitempty"`
}

// PVETaskStatus is GET /nodes/{node}/tasks/{upid}/status. Unlike the task
// *list*, this endpoint reports the lifecycle in `status` ("running" |
// "stopped") and the outcome separately in `exitstatus`.
type PVETaskStatus struct {
	UPID       string `json:"upid"`
	Node       string `json:"node,omitempty"`
	Type       string `json:"type,omitempty"`
	ID         string `json:"id,omitempty"`
	User       string `json:"user,omitempty"`
	Status     string `json:"status"`               // running | stopped
	ExitStatus string `json:"exitstatus,omitempty"` // only once stopped
	StartTime  int64  `json:"starttime,omitempty"`
}

// Finished reports whether PVE considers the task done.
func (s PVETaskStatus) Finished() bool { return s.Status != "" && s.Status != "running" }

// GetNodeTaskStatus returns one task's lifecycle state. Callers use this to
// decide whether a task is still running instead of sniffing the tail of its
// log for a "TASK OK"/"TASK ERROR" marker, which is only correct when the
// whole log happens to have been fetched.
func (c *Client) GetNodeTaskStatus(node, upid string) (PVETaskStatus, error) {
	var st PVETaskStatus
	err := c.get(fmt.Sprintf("/nodes/%s/tasks/%s/status", node, url.PathEscape(upid)), &st)
	return st, err
}

// taskLogPageSize is how many log lines are fetched per request. PVE's own
// default is 50, which silently truncates any real backup or migration log.
const taskLogPageSize = 500

// GetNodeTaskLog returns the *last* taskLogPageSize lines of a task's log,
// plus the total number of lines available.
//
// PVE paginates this endpoint and defaults to the first 50 lines. For a long
// task that hides exactly the part that matters — the errors and the closing
// "TASK OK"/"TASK ERROR" marker are at the end, not the start — so this reads
// `total` from a probe request and then fetches the trailing window.
func (c *Client) GetNodeTaskLog(node, upid string) ([]PVETaskLogLine, int, error) {
	escapedNode := url.PathEscape(node)
	escapedUPID := url.PathEscape(upid)
	base := fmt.Sprintf("/nodes/%s/tasks/%s/log", escapedNode, escapedUPID)

	// limit=1 is the cheapest way to learn `total`; PVE reports the full line
	// count regardless of how small the requested page is.
	var probe []PVETaskLogLine
	total, err := c.getWithTotal(base+"?start=0&limit=1", &probe)
	if err != nil {
		return nil, 0, err
	}

	start := total - taskLogPageSize
	if start < 0 {
		start = 0
	}
	var lines []PVETaskLogLine
	if _, err := c.getWithTotal(fmt.Sprintf("%s?start=%d&limit=%d", base, start, taskLogPageSize), &lines); err != nil {
		return nil, 0, err
	}
	return lines, total, nil
}

// GetNodeSyslog returns recent syslog lines for a node.
// limit <= 0 defaults to 200.
// service narrows logs to a service unit (e.g. pveproxy, sshd) when provided.
func (c *Client) GetNodeSyslog(node string, limit int, service string) ([]PVESyslogLine, error) {
	if limit <= 0 {
		limit = 200
	}

	// Proxmox syslog can be ordered oldest->newest; limit alone may return old lines.
	// Read total first, then request the tail window via start=total-limit.
	_, total, err := c.getNodeSyslogWindow(node, 1, 0, service)
	if err != nil {
		return nil, err
	}

	start := 0
	if total > limit {
		start = total - limit
	}

	lines, _, err := c.getNodeSyslogWindow(node, limit, start, service)
	if err != nil {
		return nil, err
	}
	return lines, nil
}

func (c *Client) getNodeSyslogWindow(node string, limit int, start int, service string) ([]PVESyslogLine, int, error) {
	path := fmt.Sprintf("/nodes/%s/syslog?limit=%d&start=%d", node, limit, start)
	if strings.TrimSpace(service) != "" {
		path += "&service=" + url.QueryEscape(strings.TrimSpace(service))
	}

	url := c.baseURL + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request to %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("read response from %s: %w", path, err)
	}

	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return nil, 0, fmt.Errorf("API %s returned HTTP %d: %s", path, resp.StatusCode, snippet)
	}

	var envelope struct {
		Data  []PVESyslogLine `json:"data"`
		Total int             `json:"total"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, 0, fmt.Errorf("parse envelope from %s: %w", path, err)
	}

	if envelope.Total < len(envelope.Data) {
		envelope.Total = len(envelope.Data)
	}

	return envelope.Data, envelope.Total, nil
}

// TriggerNodeAptUpdate triggers an `apt-get update` on the given node via
// POST /nodes/{node}/apt/update. Requires Sys.Modify privilege.
// Returns the task UPID on success.
func (c *Client) TriggerNodeAptUpdate(node string) (string, error) {
	url := c.baseURL + fmt.Sprintf("/nodes/%s/apt/update", node)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
	}

	var envelope struct {
		Data string `json:"data"` // UPID of the created task
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}
	return envelope.Data, nil
}

// GetClusterBackup returns backup job configurations from /cluster/backup.
// Returns an empty slice (no error) if the cluster backup endpoint is unavailable.
func (c *Client) GetClusterBackup() ([]PVEBackupJob, error) {
	var jobs []PVEBackupJob
	if err := c.get("/cluster/backup", &jobs); err != nil {
		return []PVEBackupJob{}, nil
	}
	return jobs, nil
}

// ─── RRD metrics ──────────────────────────────────────────────────────────────

// PVERRDPoint is one data point from GET /nodes/{node}/rrddata.
// Numeric fields use *float64 to handle JSON null (absent data in PVE round-robin DB).
type PVERRDPoint struct {
	Time      int64    `json:"time"`
	CPU       *float64 `json:"cpu"`
	MemUsed   *float64 `json:"memused"`
	MemTotal  *float64 `json:"memtotal"`
	SwapUsed  *float64 `json:"swapused"`
	SwapTotal *float64 `json:"swaptotal"`
	NetIn     *float64 `json:"netin"`
	NetOut    *float64 `json:"netout"`
	IOWait    *float64 `json:"iowait"`
}

// GetNodeRRDData returns time-series metrics for a node.
// timeframe must be one of: hour | day | week | month | year.
func (c *Client) GetNodeRRDData(node, timeframe string) ([]PVERRDPoint, error) {
	var points []PVERRDPoint
	if err := c.get(fmt.Sprintf("/nodes/%s/rrddata?timeframe=%s&cf=AVERAGE", node, timeframe), &points); err != nil {
		return nil, err
	}
	return points, nil
}

// ─── Services ─────────────────────────────────────────────────────────────────

// PVEService is an element returned by GET /nodes/{node}/services.
type PVEService struct {
	Name        string `json:"name"`
	State       string `json:"state"`        // running | stopped
	ActiveState string `json:"active-state"` // active | inactive | failed
	SubState    string `json:"sub-state"`
	Description string `json:"desc"`
	UnitState   string `json:"unit-state,omitempty"` // enabled | disabled | static
}

// GetNodeServices returns all services on the given node. Requires Sys.Audit.
func (c *Client) GetNodeServices(node string) ([]PVEService, error) {
	var services []PVEService
	if err := c.get(fmt.Sprintf("/nodes/%s/services", node), &services); err != nil {
		return nil, err
	}
	return services, nil
}

// ─── Guest network interfaces ─────────────────────────────────────────────────

// GuestNetworkIface is a normalized network interface for a guest (VM or LXC).
type GuestNetworkIface struct {
	Name string   `json:"name"` // e.g. eth0, ens18
	MAC  string   `json:"mac"`
	IPs  []string `json:"ips"` // CIDR notation, e.g. ["192.168.1.10/24"]
}

// GetVMNetworkInterfaces fetches guest network interfaces via the QEMU guest agent.
// Returns an error if the agent is not running; callers should handle this gracefully.
func (c *Client) GetVMNetworkInterfaces(node string, vmid int) ([]GuestNetworkIface, error) {
	type pveIPAddr struct {
		Type    string `json:"ip-address-type"` // ipv4 | ipv6
		Address string `json:"ip-address"`
		Prefix  int    `json:"prefix"`
	}
	type pveIface struct {
		Name    string      `json:"name"`
		MAC     string      `json:"hardware-address"`
		IPAddrs []pveIPAddr `json:"ip-addresses"`
	}
	var raw []pveIface
	if err := c.get(fmt.Sprintf("/nodes/%s/qemu/%d/agent/network-get-interfaces", node, vmid), &raw); err != nil {
		return nil, err
	}
	var result []GuestNetworkIface
	for _, iface := range raw {
		if iface.Name == "lo" {
			continue
		}
		g := GuestNetworkIface{Name: iface.Name, MAC: iface.MAC}
		for _, ip := range iface.IPAddrs {
			if ip.Address == "" {
				continue
			}
			g.IPs = append(g.IPs, fmt.Sprintf("%s/%d", ip.Address, ip.Prefix))
		}
		result = append(result, g)
	}
	return result, nil
}

// GetLXCInterfaces fetches the network interfaces of an LXC container.
func (c *Client) GetLXCInterfaces(node string, vmid int) ([]GuestNetworkIface, error) {
	type pveIface struct {
		Name  string `json:"name"`
		MAC   string `json:"hwaddr"`
		Inet  string `json:"inet,omitempty"`  // IPv4 CIDR
		Inet6 string `json:"inet6,omitempty"` // IPv6 CIDR
	}
	var raw []pveIface
	if err := c.get(fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", node, vmid), &raw); err != nil {
		return nil, err
	}
	var result []GuestNetworkIface
	for _, iface := range raw {
		if iface.Name == "lo" {
			continue
		}
		g := GuestNetworkIface{Name: iface.Name, MAC: iface.MAC}
		if iface.Inet != "" {
			g.IPs = append(g.IPs, iface.Inet)
		}
		if iface.Inet6 != "" {
			g.IPs = append(g.IPs, iface.Inet6)
		}
		result = append(result, g)
	}
	return result, nil
}

// GetLXCConfig returns the raw persisted config of an LXC container (its
// pct config, e.g. "net0", "cores", "memory", ...). Unlike GetLXCInterfaces,
// this works even when the container is stopped — it only reflects what's
// written to the config file, not the live network stack.
func (c *Client) GetLXCConfig(node string, vmid int) (map[string]any, error) {
	var raw map[string]any
	if err := c.get(fmt.Sprintf("/nodes/%s/lxc/%d/config", node, vmid), &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// GetVMConfig returns the raw persisted config of a QEMU VM. Same
// stopped-guest advantage as GetLXCConfig, but with a real limitation: a
// plain "netN" line never carries an IP (that lives inside the guest OS,
// invisible to Proxmox without qemu-guest-agent) — only cloud-init's
// "ipconfigN" keys do, and only when cloud-init is actually in use.
func (c *Client) GetVMConfig(node string, vmid int) (map[string]any, error) {
	var raw map[string]any
	if err := c.get(fmt.Sprintf("/nodes/%s/qemu/%d/config", node, vmid), &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

var (
	configNetKeyRe       = regexp.MustCompile(`^net\d+$`)
	configIPConfigKeyRe  = regexp.MustCompile(`^ipconfig(\d+)$`)
	staticIPPlaceholders = map[string]bool{"": true, "dhcp": true, "manual": true, "auto": true}
)

// parseConfigLine splits a PVE config value line ("name=eth0,bridge=vmbr0,
// ip=192.168.1.10/24,...") into its comma-separated key=value pairs.
func parseConfigLine(line string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(line, ",") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		out[kv[0]] = kv[1]
	}
	return out
}

// ParseStaticConfigIPs extracts statically-configured IPs from a guest's raw
// PVE config: LXC "netN" lines (ip=.../ip6=...) and VM cloud-init
// "ipconfigN" lines. A DHCP/manual/auto-assigned address ("ip=dhcp" etc.) is
// never visible here — Proxmox only persists what's actually written to the
// config file, so this is strictly a fallback for guests (or fields) a live
// agent/interfaces query can't reach, not a full replacement for it.
func ParseStaticConfigIPs(cfg map[string]any) []GuestNetworkIface {
	var result []GuestNetworkIface
	for key, val := range cfg {
		line, ok := val.(string)
		if !ok {
			continue
		}
		switch {
		case configNetKeyRe.MatchString(key):
			kv := parseConfigLine(line)
			name := kv["name"]
			if name == "" {
				name = key
			}
			ips := staticIPsFromKV(kv)
			if len(ips) == 0 {
				continue
			}
			result = append(result, GuestNetworkIface{Name: name, MAC: kv["hwaddr"], IPs: ips})
		case configIPConfigKeyRe.MatchString(key):
			idx := configIPConfigKeyRe.FindStringSubmatch(key)[1]
			kv := parseConfigLine(line)
			ips := staticIPsFromKV(kv)
			if len(ips) == 0 {
				continue
			}
			// cloud-init's ipconfigN doesn't name its interface; netN/eth
			// numbering conventionally lines up with the same index N.
			result = append(result, GuestNetworkIface{Name: "eth" + idx, IPs: ips})
		}
	}
	return result
}

func staticIPsFromKV(kv map[string]string) []string {
	var ips []string
	if ip := kv["ip"]; !staticIPPlaceholders[ip] {
		ips = append(ips, ip)
	}
	if ip6 := kv["ip6"]; !staticIPPlaceholders[ip6] {
		ips = append(ips, ip6)
	}
	return ips
}

// NodeServiceAction performs an action on a service. Requires Sys.Modify.
// action must be one of: start | stop | restart | reload.
// MigrateGuest migrates a VM or LXC container to another node.
// guestType must be "vm" or "lxc". online=true requests live migration.
// Returns the UPID of the migration task.
func (c *Client) MigrateGuest(node string, vmid int, guestType, target string, online bool) (string, error) {
	var apiPath string
	if guestType == "lxc" {
		apiPath = fmt.Sprintf("/nodes/%s/lxc/%d/migrate", node, vmid)
	} else {
		apiPath = fmt.Sprintf("/nodes/%s/qemu/%d/migrate", node, vmid)
	}
	onlineVal := "0"
	if online {
		onlineVal = "1"
	}
	form := url.Values{"target": {target}, "online": {onlineVal}}
	reqURL := c.baseURL + apiPath
	req, err := http.NewRequest(http.MethodPost, reqURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
	}

	var envelope struct {
		Data string `json:"data"` // UPID of the migration task
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}
	return envelope.Data, nil
}

// GuestAction issues a power action (start/shutdown/reboot) on a VM or LXC
// container. guestType must be "vm" or "lxc". Returns the UPID of the
// resulting PVE task — the action itself is async on the PVE side.
func (c *Client) GuestAction(node string, vmid int, guestType, action string) (string, error) {
	var apiPath string
	if guestType == "lxc" {
		apiPath = fmt.Sprintf("/nodes/%s/lxc/%d/status/%s", node, vmid, action)
	} else {
		apiPath = fmt.Sprintf("/nodes/%s/qemu/%d/status/%s", node, vmid, action)
	}
	reqURL := c.baseURL + apiPath
	req, err := http.NewRequest(http.MethodPost, reqURL, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
	}

	var envelope struct {
		Data string `json:"data"` // UPID of the task
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}
	return envelope.Data, nil
}

func (c *Client) NodeServiceAction(node, service, action string) (string, error) {
	url := c.baseURL + fmt.Sprintf("/nodes/%s/services/%s/%s", node, service, action)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", c.tokenID, c.tokenSecret))
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
	}

	var envelope struct {
		Data string `json:"data"` // UPID of the created task
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}
	return envelope.Data, nil
}
