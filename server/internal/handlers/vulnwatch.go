package handlers

import (
	"net/http"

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

// Items lists the open and to be checked vulnerabilities, or all of them.
func (h *VulnWatchHandler) Items(c *gin.Context) {
	status := c.DefaultQuery("status", "active")
	if status != "active" && status != "all" {
		respondError(c, apperr.Validation("status must be active or all"))
		return
	}
	out, err := h.svc.List(c.Request.Context(), status == "active")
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
	out, err := h.svc.SetContext(c.Request.Context(), vulnwatchsvc.Actor{Username: c.GetString("username"), IP: c.ClientIP()}, req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
