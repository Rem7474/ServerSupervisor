package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
)

func (h *ReleaseTrackerHandler) List(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	trackers, err := h.svc.List(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"trackers": hostscope.Filter(scope, trackers, func(t models.ReleaseTracker) bool { return scope.AllowsOptional(t.HostID) })})
}

func (h *ReleaseTrackerHandler) Create(c *gin.Context) {
	if c.GetString("role") != models.RoleAdmin {
		respondError(c, apperr.Forbidden("admin role required"))
		return
	}
	var req models.ReleaseTrackerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	created, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"tracker": created})
}

// ListTrackableContainers returns compose-managed containers without a tracker
// (bulk auto-update opt-in).
func (h *ReleaseTrackerHandler) ListTrackableContainers(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	containers, err := h.svc.TrackableContainers(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"containers": hostscope.Filter(scope, containers, func(x models.TrackableContainer) bool { return scope.Allows(x.HostID) })})
}

// ListPickableContainers returns every running container, for the single-tracker
// container picker that replaced the free-text image/tag inputs.
func (h *ReleaseTrackerHandler) ListPickableContainers(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	containers, err := h.svc.PickableContainers(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"containers": hostscope.Filter(scope, containers, func(x models.TrackableContainer) bool { return scope.Allows(x.HostID) })})
}

// CreateBulk creates multiple compose trackers in one call (auto-discovery).
func (h *ReleaseTrackerHandler) CreateBulk(c *gin.Context) {
	if c.GetString("role") != models.RoleAdmin {
		respondError(c, apperr.Forbidden("admin role required"))
		return
	}
	var req struct {
		Trackers []models.ReleaseTrackerRequest `json:"trackers"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	created, results, err := h.svc.CreateBulk(c.Request.Context(), req.Trackers)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"created": created, "results": results})
}

func (h *ReleaseTrackerHandler) Get(c *gin.Context) {
	t, execs, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	if !callerSees(c, t.HostID) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"tracker": t, "executions": execs})
}

func (h *ReleaseTrackerHandler) Update(c *gin.Context) {
	if c.GetString("role") != models.RoleAdmin {
		respondError(c, apperr.Forbidden("admin role required"))
		return
	}
	var req models.ReleaseTrackerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	if err := h.svc.Update(c.Request.Context(), c.Param("id"), req); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *ReleaseTrackerHandler) Delete(c *gin.Context) {
	if c.GetString("role") != models.RoleAdmin {
		respondError(c, apperr.Forbidden("admin role required"))
		return
	}
	if err := h.svc.Delete(c.Request.Context(), c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ReleaseTrackerHandler) TriggerCheck(c *gin.Context) {
	if c.GetString("role") != models.RoleAdmin {
		respondError(c, apperr.Forbidden("admin role required"))
		return
	}
	if err := h.svc.TriggerCheck(c.Request.Context(), h.pollerCtx, c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "check scheduled"})
}

// Run manually triggers the tracker's task with the last known release info.
func (h *ReleaseTrackerHandler) Run(c *gin.Context) {
	if role := c.GetString("role"); role != models.RoleAdmin && role != models.RoleOperator {
		respondError(c, apperr.Forbidden("admin or operator role required"))
		return
	}
	t, _, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	if t.HostID != "" && !requireHostAccess(c, h.access, t.HostID, "operator") {
		return
	}
	if err := h.svc.Run(c.Request.Context(), h.pollerCtx, c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "execution scheduled"})
}

func (h *ReleaseTrackerHandler) GetExecutions(c *gin.Context) {
	if !h.callerSeesTracker(c) {
		return
	}
	execs, err := h.svc.Executions(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"executions": execs})
}

func (h *ReleaseTrackerHandler) GetVersionHistory(c *gin.Context) {
	if !h.callerSeesTracker(c) {
		return
	}
	limit := 20
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			if n > 50 {
				n = 50
			}
			limit = n
		}
	}
	history, err := h.svc.VersionHistory(c.Request.Context(), c.Param("id"), limit)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"history": history})
}

// callerSeesTracker answers "not found" when the tracker of the request
// targets a host the caller may not see.
func (h *ReleaseTrackerHandler) callerSeesTracker(c *gin.Context) bool {
	t, _, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return false
	}
	return callerSees(c, t.HostID)
}
