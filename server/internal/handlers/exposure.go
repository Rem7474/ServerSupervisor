package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	exposuresvc "github.com/serversupervisor/server/internal/services/exposure"
)

// ExposureHandler translates HTTP to the exposure service. The db reference is
// only for host authorization (requireHostAccess / resolveAlertHostScope).
type ExposureHandler struct {
	svc *exposuresvc.Service
	db  *database.DB
}

func NewExposureHandler(svc *exposuresvc.Service, db *database.DB) *ExposureHandler {
	return &ExposureHandler{svc: svc, db: db}
}

// Service exposes the service so the agent report path can be wired to Ingest.
func (h *ExposureHandler) Service() *exposuresvc.Service { return h.svc }

// GetHostSurface returns a host's listeners and docker/sshd posture (viewer level,
// enforced by HostPermissionMiddleware on the route group).
func (h *ExposureHandler) GetHostSurface(c *gin.Context) {
	surface, err := h.svc.Surface(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, surface)
}

// GetHostFindings lists one host's findings (viewer level).
func (h *ExposureHandler) GetHostFindings(c *gin.Context) {
	findings, err := h.svc.ListFindings(c.Request.Context(), models.ExposureFindingFilter{
		HostID: c.Param("id"), Severity: c.Query("severity"), Status: c.Query("status"),
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, findings)
}

// scopedHostIDs returns the host ids the caller may see, or nil for "all hosts".
func (h *ExposureHandler) scopedHostIDs(c *gin.Context) ([]string, error) {
	scope, err := resolveAlertHostScope(c, h.db)
	if err != nil {
		return nil, err
	}
	if scope.unrestricted {
		return nil, nil
	}
	ids := make([]string, 0, len(scope.hosts))
	for id := range scope.hosts {
		ids = append(ids, id)
	}
	return ids, nil
}

// ListFindings lists findings across the hosts the caller may see.
func (h *ExposureHandler) ListFindings(c *gin.Context) {
	ids, err := h.scopedHostIDs(c)
	if err != nil {
		respondError(c, apperr.Failed("failed to resolve host permissions"))
		return
	}
	findings, err := h.svc.ListFindings(c.Request.Context(), models.ExposureFindingFilter{
		HostIDs: ids, HostID: c.Query("host_id"), Severity: c.Query("severity"), Status: c.Query("status"),
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, findings)
}

// GetSummary counts open unacknowledged findings per severity (dashboard card).
func (h *ExposureHandler) GetSummary(c *gin.Context) {
	ids, err := h.scopedHostIDs(c)
	if err != nil {
		respondError(c, apperr.Failed("failed to resolve host permissions"))
		return
	}
	sum, err := h.svc.Summary(c.Request.Context(), ids)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, sum)
}

// authorizeFinding resolves :id and requires Operator+ on the finding's host.
func (h *ExposureHandler) authorizeFinding(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		respondError(c, apperr.Validation("invalid finding id"))
		return 0, false
	}
	f, err := h.svc.GetFinding(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return 0, false
	}
	if !requireHostAccess(c, h.db, f.HostID, "operator") {
		return 0, false
	}
	return id, true
}

// Acknowledge records a decision (mandatory reason) on an open finding.
func (h *ExposureHandler) Acknowledge(c *gin.Context) {
	id, ok := h.authorizeFinding(c)
	if !ok {
		return
	}
	var req models.ExposureAckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	if err := h.svc.Acknowledge(c.Request.Context(), id, c.GetString("username"), c.ClientIP(), req.Reason); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "acknowledged"})
}

// Unacknowledge re-arms alerting for a finding.
func (h *ExposureHandler) Unacknowledge(c *gin.Context) {
	id, ok := h.authorizeFinding(c)
	if !ok {
		return
	}
	if err := h.svc.Unacknowledge(c.Request.Context(), id, c.GetString("username"), c.ClientIP()); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "unacknowledged"})
}
