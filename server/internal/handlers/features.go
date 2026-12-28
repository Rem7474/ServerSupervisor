package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/features"
)

// FeaturesHandler tells the interface which of its sections are in use.
type FeaturesHandler struct{ svc *features.Service }

// NewFeaturesHandler builds the handler.
func NewFeaturesHandler(svc *features.Service) *FeaturesHandler {
	return &FeaturesHandler{svc: svc}
}

// Get answers for the hosts the caller sees.
func (h *FeaturesHandler) Get(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), scope, c.GetString("role") == models.RoleAdmin)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
