package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/logdetect"
)

// LogDetectionHandler serves the admin CRUD of log detection rules.
type LogDetectionHandler struct {
	svc *logdetect.Service
}

func NewLogDetectionHandler(svc *logdetect.Service) *LogDetectionHandler {
	return &LogDetectionHandler{svc: svc}
}

type logDetectionRequest struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Query         string `json:"query"`
	WindowSeconds int    `json:"window_seconds"`
	Enabled       bool   `json:"enabled"`
}

func (r logDetectionRequest) rule() models.LogDetectionRule {
	return models.LogDetectionRule{Key: r.Key, Name: r.Name, Description: r.Description, Query: r.Query, WindowSeconds: r.WindowSeconds, Enabled: r.Enabled}
}

func (h *LogDetectionHandler) List(c *gin.Context) {
	rules, err := h.svc.List(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, rules)
}

func (h *LogDetectionHandler) Create(c *gin.Context) {
	var req logDetectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body").I18n(apperr.CodeLogDetectionInvalid, nil))
		return
	}
	r, err := h.svc.Create(c.Request.Context(), req.rule())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, r)
}

func (h *LogDetectionHandler) Update(c *gin.Context) {
	var req logDetectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body").I18n(apperr.CodeLogDetectionInvalid, nil))
		return
	}
	req.Key = c.Param("key")
	r, err := h.svc.Update(c.Request.Context(), req.rule())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

func (h *LogDetectionHandler) Delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.Param("key")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
