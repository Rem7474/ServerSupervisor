package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	upssvc "github.com/serversupervisor/server/internal/services/ups"
)

// UPSHandler translates HTTP to the ups service.
type UPSHandler struct {
	svc *upssvc.Service
}

func NewUPSHandler(svc *upssvc.Service) *UPSHandler { return &UPSHandler{svc: svc} }

// PollDue reads the upsd servers whose interval has elapsed (scheduling owned
// by poller.Every, at upssvc.PollTick).
func (h *UPSHandler) PollDue(ctx context.Context) { h.svc.PollDue(ctx) }

func upsActor(c *gin.Context) upssvc.Actor {
	return upssvc.Actor{Username: c.GetString("username"), ClientIP: c.ClientIP()}
}

// respond renders a service result.
func respond[T any](c *gin.Context, status int, v T, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(status, v)
}

func bindBody[T any](c *gin.Context) (body T, ok bool) {
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return body, false
	}
	return body, true
}

// ── Reads ────────────────────────────────────────────────────────────────────

func (h *UPSHandler) List(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	list, err := h.svc.List(c.Request.Context(), scope)
	respond(c, http.StatusOK, list, err)
}

func (h *UPSHandler) ListByHost(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	list, err := h.svc.ListByHost(c.Request.Context(), c.Param("id"), scope)
	respond(c, http.StatusOK, list, err)
}

func (h *UPSHandler) Get(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	u, err := h.svc.Get(c.Request.Context(), c.Param("id"), scope)
	respond(c, http.StatusOK, u, err)
}

func (h *UPSHandler) Events(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	list, err := h.svc.Events(c.Request.Context(), c.Param("id"), before, limit)
	respond(c, http.StatusOK, list, err)
}

func (h *UPSHandler) History(c *gin.Context) {
	hours, _ := strconv.Atoi(c.Query("hours"))
	history, err := h.svc.History(c.Request.Context(), c.Param("id"), hours)
	respond(c, http.StatusOK, history, err)
}

// ── Administration ───────────────────────────────────────────────────────────

func (h *UPSHandler) SetHosts(c *gin.Context) {
	req, ok := bindBody[models.UPSHostsRequest](c)
	if !ok {
		return
	}
	err := h.svc.SetHosts(c.Request.Context(), upsActor(c), c.Param("id"), req.HostIDs)
	respond(c, http.StatusOK, gin.H{"message": "hosts updated"}, err)
}

func (h *UPSHandler) Delete(c *gin.Context) {
	err := h.svc.Delete(c.Request.Context(), upsActor(c), c.Param("id"))
	respond(c, http.StatusOK, gin.H{"message": "UPS deleted"}, err)
}

func (h *UPSHandler) Controls(c *gin.Context) {
	controls, err := h.svc.Controls(c.Request.Context(), c.Param("id"))
	respond(c, http.StatusOK, controls, err)
}

func (h *UPSHandler) RunCommand(c *gin.Context) {
	req, ok := bindBody[models.UPSCommandRequest](c)
	if !ok {
		return
	}
	err := h.svc.RunCommand(c.Request.Context(), upsActor(c), c.Param("id"), req)
	respond(c, http.StatusAccepted, gin.H{"message": "command passed on to the UPS"}, err)
}

func (h *UPSHandler) SetVariable(c *gin.Context) {
	req, ok := bindBody[models.UPSVariableRequest](c)
	if !ok {
		return
	}
	err := h.svc.SetVariable(c.Request.Context(), upsActor(c), c.Param("id"), req)
	respond(c, http.StatusAccepted, gin.H{"message": "change passed on to the UPS"}, err)
}

func (h *UPSHandler) ListConnections(c *gin.Context) {
	list, err := h.svc.ListConnections(c.Request.Context())
	respond(c, http.StatusOK, list, err)
}

func (h *UPSHandler) CreateConnection(c *gin.Context) {
	req, ok := bindBody[models.UPSConnectionRequest](c)
	if !ok {
		return
	}
	conn, err := h.svc.CreateConnection(c.Request.Context(), upsActor(c), req)
	respond(c, http.StatusCreated, conn, err)
}

func (h *UPSHandler) UpdateConnection(c *gin.Context) {
	req, ok := bindBody[models.UPSConnectionRequest](c)
	if !ok {
		return
	}
	conn, err := h.svc.UpdateConnection(c.Request.Context(), upsActor(c), c.Param("id"), req)
	respond(c, http.StatusOK, conn, err)
}

func (h *UPSHandler) DeleteConnection(c *gin.Context) {
	err := h.svc.DeleteConnection(c.Request.Context(), upsActor(c), c.Param("id"))
	respond(c, http.StatusOK, gin.H{"message": "connection deleted"}, err)
}

func (h *UPSHandler) TestConnection(c *gin.Context) {
	req, ok := bindBody[models.UPSConnectionRequest](c)
	if !ok {
		return
	}
	res, err := h.svc.TestConnection(c.Request.Context(), req)
	respond(c, http.StatusOK, res, err)
}

func (h *UPSHandler) TestConnectionByID(c *gin.Context) {
	res, err := h.svc.TestConnectionByID(c.Request.Context(), c.Param("id"))
	respond(c, http.StatusOK, res, err)
}

// PollNow reads one server and answers once it is done.
func (h *UPSHandler) PollNow(c *gin.Context) {
	conn, err := h.svc.PollNow(c.Request.Context(), c.Param("id"))
	respond(c, http.StatusOK, conn, err)
}
