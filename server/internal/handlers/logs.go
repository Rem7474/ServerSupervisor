package handlers

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/models"
	logssvc "github.com/serversupervisor/server/internal/services/logs"
)

// LogsHandler translates HTTP to the logs service: agent upload, per-host and
// cross-host reads. db is only for host authorization.
type LogsHandler struct {
	svc *logssvc.Service
	db  *database.DB
}

func NewLogsHandler(svc *logssvc.Service, db *database.DB) *LogsHandler {
	return &LogsHandler{svc: svc, db: db}
}

// Service exposes the service for background consumers (detection, silence rule).
func (h *LogsHandler) Service() *logssvc.Service { return h.svc }

// LogsDisabledHeader marks a 404 that means "centralized logs are turned off
// on this server" (LOGS_ENABLED=false), as opposed to a 404 from a proxy or a
// server version without the route. Only this signal lets an agent discard its
// spool; a bare 404 keeps the buffered lines.
const LogsDisabledHeader = "X-Logs-Disabled"

// LogsDisabled answers agent log uploads while LOGS_ENABLED is false.
func LogsDisabled(c *gin.Context) {
	c.Header(LogsDisabledHeader, "1")
	c.Status(http.StatusNotFound)
}

// ReceiveLogs accepts a (optionally gzip) NDJSON batch from an agent.
// 204 = stored, 400 = nothing valid, 413 = too large, 429 = host over its
// rate (Retry-After), 503 = store down. The agent advances its cursor on 204 only.
func (h *LogsHandler) ReceiveLogs(c *gin.Context) {
	hostID := c.GetString("host_id")
	host, _ := c.Get("host")
	hm, ok := host.(*models.Host)
	if hostID == "" || !ok {
		respondError(c, apperr.Unauthorized("host not identified"))
		return
	}
	limit := int64(h.svc.MaxBatchBytes())
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit+1)
	var r io.Reader = c.Request.Body
	if c.GetHeader("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(r)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		defer zr.Close()
		r = zr
	}
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusBadRequest)
		return
	}
	name := hm.Hostname
	if name == "" {
		name = hm.Name
	}
	switch err := h.svc.Ingest(c.Request.Context(), hostID, name, body, time.Now()); {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, logssvc.ErrTooLarge):
		c.Status(http.StatusRequestEntityTooLarge)
	case errors.Is(err, logssvc.ErrRateLimited):
		c.Header("Retry-After", "10")
		c.Status(http.StatusTooManyRequests)
	case errors.Is(err, logssvc.ErrBadBatch):
		c.Status(http.StatusBadRequest)
	default:
		c.Header("Retry-After", "30")
		c.Status(http.StatusServiceUnavailable)
	}
}

func (h *LogsHandler) params(c *gin.Context, hostIDs []string) (logssvc.SearchParams, error) {
	p := logssvc.SearchParams{HostIDs: hostIDs, Text: c.Query("q"), Unit: c.Query("unit"), Raw: c.Query("raw")}
	if p.Raw != "" && c.GetString("role") != models.RoleAdmin {
		return p, apperr.Forbidden("raw LogsQL is admin-only")
	}
	if v := c.Query("priority"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return p, apperr.Validation("invalid priority")
		}
		p.MaxPriority = &n
	}
	var err error
	if p.Start, err = parseTime(c.Query("start")); err != nil {
		return p, err
	}
	if p.End, err = parseTime(c.Query("end")); err != nil {
		return p, err
	}
	if v := c.Query("limit"); v != "" {
		if p.Limit, err = strconv.Atoi(v); err != nil {
			return p, apperr.Validation("invalid limit")
		}
	}
	return p, nil
}

func parseTime(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return t, apperr.Validation("times must be RFC 3339")
	}
	return t, nil
}

// scope resolves the host ids a cross-host read may touch. nil = every host.
func (h *LogsHandler) scope(c *gin.Context) ([]string, error) {
	if id := c.Query("host_id"); id != "" {
		if !requireHostAccess(c, h.db, id, "viewer") {
			return nil, errAlreadyResponded
		}
		return []string{id}, nil
	}
	s, err := resolveAlertHostScope(c, h.db)
	if err != nil {
		return nil, apperr.Failed("failed to resolve host permissions")
	}
	if s.unrestricted {
		return nil, nil
	}
	ids := make([]string, 0, len(s.hosts))
	for id := range s.hosts {
		ids = append(ids, id)
	}
	return ids, nil
}

var errAlreadyResponded = errors.New("response already written")

func (h *LogsHandler) fail(c *gin.Context, err error) {
	if !errors.Is(err, errAlreadyResponded) {
		respondError(c, err)
	}
}

// HostLogs reads one host's logs (viewer level, enforced by the route group).
func (h *LogsHandler) HostLogs(c *gin.Context) {
	p, err := h.params(c, []string{c.Param("id")})
	if err != nil {
		respondError(c, err)
		return
	}
	h.respondSearch(c, p)
}

// SearchLogs reads logs across the hosts the caller may see.
func (h *LogsHandler) SearchLogs(c *gin.Context) {
	ids, err := h.scope(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	p, err := h.params(c, ids)
	if err != nil {
		respondError(c, err)
		return
	}
	h.respondSearch(c, p)
}

func (h *LogsHandler) respondSearch(c *gin.Context, p logssvc.SearchParams) {
	entries, err := h.svc.Search(c.Request.Context(), p)
	if err != nil {
		respondError(c, err)
		return
	}
	if entries == nil {
		entries = []logstore.Entry{}
	}
	c.JSON(http.StatusOK, entries)
}

// LogHits returns a histogram of matching lines across the caller's hosts.
func (h *LogsHandler) LogHits(c *gin.Context) {
	ids, err := h.scope(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	p, err := h.params(c, ids)
	if err != nil {
		respondError(c, err)
		return
	}
	step := time.Duration(0)
	if v := c.Query("step"); v != "" {
		secs, err := strconv.Atoi(v)
		if err != nil || secs <= 0 {
			respondError(c, apperr.Validation("invalid step"))
			return
		}
		step = time.Duration(secs) * time.Second
	}
	b, err := h.svc.Hits(c.Request.Context(), p, step)
	if err != nil {
		respondError(c, err)
		return
	}
	if b == nil {
		b = []logstore.Bucket{}
	}
	c.JSON(http.StatusOK, b)
}

// Status is the admin panel payload (Settings → Logs).
func (h *LogsHandler) Status(c *gin.Context) {
	c.JSON(http.StatusOK, h.svc.Status(c.Request.Context()))
}
