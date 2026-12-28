package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	vulnwatchsvc "github.com/serversupervisor/server/internal/services/vulnwatch"
)

// VulnWatchHandler translates HTTP to the security watch service. Its routes
// are for administrators.
type VulnWatchHandler struct{ svc *vulnwatchsvc.Service }

func NewVulnWatchHandler(svc *vulnwatchsvc.Service) *VulnWatchHandler {
	return &VulnWatchHandler{svc: svc}
}

func (h *VulnWatchHandler) Summary(c *gin.Context) {
	out, err := h.svc.Summary(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Runs lists the passes, newest first.
func (h *VulnWatchHandler) Runs(c *gin.Context) {
	out, err := h.svc.Runs(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Targets counts the active vulnerabilities of each machine that has some.
func (h *VulnWatchHandler) Targets(c *gin.Context) {
	out, err := h.svc.Targets(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// Items lists the active vulnerabilities, or all of them.
func (h *VulnWatchHandler) Items(c *gin.Context) {
	status := c.DefaultQuery("status", "active")
	if status != "active" && status != "all" {
		respondError(c, apperr.Validation("status must be active or all"))
		return
	}
	out, err := h.svc.ListWithPulls(c.Request.Context(), status == "active")
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *VulnWatchHandler) GetContext(c *gin.Context) {
	out, err := h.svc.Context(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *VulnWatchHandler) PutContext(c *gin.Context) {
	var req models.VulnContextUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	out, err := h.svc.SetContext(c.Request.Context(), webActor(c), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func webActor(c *gin.Context) vulnwatchsvc.Actor {
	return vulnwatchsvc.Actor{Username: c.GetString("username"), IP: c.ClientIP()}
}

// itemID is 0, which no line has, for what is not a number.
func itemID(c *gin.Context) int64 {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func (h *VulnWatchHandler) PutDecision(c *gin.Context) {
	var req models.VulnDecisionUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body").I18n(apperr.CodeVulnWatchDecisionInvalid, nil))
		return
	}
	out, err := h.svc.Accept(c.Request.Context(), webActor(c), itemID(c), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *VulnWatchHandler) DeleteDecision(c *gin.Context) {
	out, err := h.svc.Unaccept(c.Request.Context(), webActor(c), itemID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *VulnWatchHandler) PutComment(c *gin.Context) {
	var req models.VulnCommentUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body").I18n(apperr.CodeVulnWatchCommentInvalid, nil))
		return
	}
	out, err := h.svc.SetComment(c.Request.Context(), webActor(c), itemID(c), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *VulnWatchHandler) DeleteItem(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), webActor(c), itemID(c)); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
