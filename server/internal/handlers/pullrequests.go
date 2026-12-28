package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	pullsvc "github.com/serversupervisor/server/internal/services/pullrequests"
)

// PullRequestsHandler translates HTTP to the pull request service. Its routes
// are for administrators.
type PullRequestsHandler struct{ svc *pullsvc.Service }

func NewPullRequestsHandler(svc *pullsvc.Service) *PullRequestsHandler {
	return &PullRequestsHandler{svc: svc}
}

func pullActor(c *gin.Context) pullsvc.Actor {
	return pullsvc.Actor{Username: c.GetString("username"), ClientIP: c.ClientIP()}
}

// bind reads a request body, or answers that it is invalid.
func bind[T any](c *gin.Context) (T, bool) {
	var req T
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return req, false
	}
	return req, true
}

func done(c *gin.Context, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Poll reads every repository; main schedules it.
func (h *PullRequestsHandler) Poll(ctx context.Context) { h.svc.Poll(ctx) }

func (h *PullRequestsHandler) Overview(c *gin.Context) {
	out, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) List(c *gin.Context) {
	out, err := h.svc.List(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) Get(c *gin.Context) {
	// 0, which no pull request has, for what is not a number.
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		id = 0
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) Refresh(c *gin.Context) {
	done(c, h.svc.Refresh(c.Request.Context(), pullActor(c)))
}

func (h *PullRequestsHandler) StartConnection(c *gin.Context) {
	out, err := h.svc.StartConnection(c.Request.Context(), pullActor(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) CompleteConnection(c *gin.Context) {
	req, ok := bind[models.GitConversionRequest](c)
	if !ok {
		return
	}
	out, err := h.svc.CompleteConnection(c.Request.Context(), pullActor(c), req)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) CompleteInstallation(c *gin.Context) {
	req, ok := bind[models.GitInstallationRequest](c)
	if !ok {
		return
	}
	out, err := h.svc.CompleteInstallation(c.Request.Context(), pullActor(c), req.InstallationID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) AccountRepositories(c *gin.Context) {
	out, err := h.svc.Repositories(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PullRequestsHandler) SelectRepositories(c *gin.Context) {
	req, ok := bind[models.GitRepositorySelection](c)
	if !ok {
		return
	}
	done(c, h.svc.Select(c.Request.Context(), pullActor(c), c.Param("id"), req))
}

func (h *PullRequestsHandler) SetToken(c *gin.Context) {
	req, ok := bind[models.GitTokenUpdate](c)
	if !ok {
		return
	}
	done(c, h.svc.SetToken(c.Request.Context(), pullActor(c), c.Param("id"), req.Token))
}

func (h *PullRequestsHandler) DeleteAccount(c *gin.Context) {
	done(c, h.svc.DeleteAccount(c.Request.Context(), pullActor(c), c.Param("id")))
}

func (h *PullRequestsHandler) AddRepository(c *gin.Context) {
	req, ok := bind[models.GitRepositoryAdd](c)
	if !ok {
		return
	}
	done(c, h.svc.AddRepository(c.Request.Context(), pullActor(c), req))
}

func (h *PullRequestsHandler) UpdateRepository(c *gin.Context) {
	req, ok := bind[models.GitRepositoryUpdate](c)
	if !ok {
		return
	}
	done(c, h.svc.SetVisibility(c.Request.Context(), pullActor(c), c.Param("id"), req.ClaudeVisible))
}

func (h *PullRequestsHandler) RemoveRepository(c *gin.Context) {
	done(c, h.svc.Remove(c.Request.Context(), pullActor(c), c.Param("id")))
}
