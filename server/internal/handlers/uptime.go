package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	uptimesvc "github.com/serversupervisor/server/internal/services/uptime"
)

// UptimeHandler translates HTTP to the uptime service; all probe logic lives in
// the service layer (internal/services/uptime) and error semantics are carried by
// typed apperr values rendered uniformly via respondError.
type UptimeHandler struct {
	svc *uptimesvc.Service
}

func NewUptimeHandler(svc *uptimesvc.Service) *UptimeHandler {
	return &UptimeHandler{svc: svc}
}

// List returns all uptime probes.
func (h *UptimeHandler) List(c *gin.Context) {
	probes, err := h.svc.ListProbes(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"probes": probes})
}

func (h *UptimeHandler) Get(c *gin.Context) {
	p, err := h.svc.GetProbe(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *UptimeHandler) Create(c *gin.Context) {
	var req models.UptimeProbeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	out, err := h.svc.CreateProbe(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (h *UptimeHandler) Update(c *gin.Context) {
	var req models.UptimeProbeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	out, err := h.svc.UpdateProbe(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *UptimeHandler) Delete(c *gin.Context) {
	if err := h.svc.DeleteProbe(c.Request.Context(), c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// History returns recent result samples for a probe.
func (h *UptimeHandler) History(c *gin.Context) {
	limit := 200
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	results, err := h.svc.History(c.Request.Context(), c.Param("id"), limit)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": results})
}

// Stats returns aggregated uptime % and latency over a time window.
func (h *UptimeHandler) Stats(c *gin.Context) {
	hours := 24
	if v := c.Query("hours"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			hours = n
		}
	}
	stats, err := h.svc.Stats(c.Request.Context(), c.Param("id"), hours)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}

// HistoryBuckets returns the availability/latency chart data, time-bucketed over
// the requested window (see uptime.Service.HistoryBuckets).
func (h *UptimeHandler) HistoryBuckets(c *gin.Context) {
	hours := 24
	if v := c.Query("hours"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			hours = n
		}
	}
	buckets, err := h.svc.HistoryBuckets(c.Request.Context(), c.Param("id"), hours)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"buckets": buckets})
}

// CheckNow runs a probe immediately and records the result.
func (h *UptimeHandler) CheckNow(c *gin.Context) {
	result, err := h.svc.CheckNow(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// SLA returns every probe's availability over 7/30/90-day windows against its
// objective, with the remaining error budget.
func (h *UptimeHandler) SLA(c *gin.Context) {
	report, err := h.svc.SLA(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

// Board returns every probe with its recent availability and the recent
// outages, in one answer.
func (h *UptimeHandler) Board(c *gin.Context) {
	board, err := h.svc.Board(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, board)
}
