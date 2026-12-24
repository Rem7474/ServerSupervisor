package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	inventorysvc "github.com/serversupervisor/server/internal/services/inventory"
)

// InventoryTargetKey is the gin context key the token middleware sets: the only
// target the request may write.
const InventoryTargetKey = "inventory_target_id"

// InventoryHandler translates HTTP to the inventory service. The db reference
// is only for host authorization (resolveAlertHostScope).
type InventoryHandler struct {
	svc *inventorysvc.Service
	db  *database.DB
}

func NewInventoryHandler(svc *inventorysvc.Service, db *database.DB) *InventoryHandler {
	return &InventoryHandler{svc: svc, db: db}
}

// Service exposes the service to the Proxmox poller and the MCP server.
func (h *InventoryHandler) Service() *inventorysvc.Service { return h.svc }

// --- Agent side -----------------------------------------------------------

// Receive stores a report under the target of the token that sent it. The
// answer never carries anything for the agent to do.
func (h *InventoryHandler) Receive(c *gin.Context) {
	var report models.InventoryReport
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(&report)
	if err == nil {
		if _, tail := dec.Token(); tail != io.EOF {
			err = errors.New("trailing data")
			if tail != nil {
				err = tail
			}
		}
	}
	if err != nil {
		if tooBig := new(http.MaxBytesError); errors.As(err, &tooBig) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		respondError(c, apperr.Validation("invalid inventory: malformed JSON"))
		return
	}
	if err := h.svc.Ingest(c.Request.Context(), c.GetString(InventoryTargetKey), &report); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Enroll exchanges the agent key of a supervised host for its inventory token.
func (h *InventoryHandler) Enroll(c *gin.Context) {
	created, err := h.svc.Enroll(c.Request.Context(), c.GetString("host_id"), c.ClientIP())
	respondToken(c, created, err)
}

func respondToken(c *gin.Context, created *models.InventoryTokenCreated, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, created)
}

// --- Administration -------------------------------------------------------

func inventoryActor(c *gin.Context) inventorysvc.Actor {
	return inventorysvc.Actor{Username: c.GetString("username"), IP: c.ClientIP()}
}

func (h *InventoryHandler) ListAgents(c *gin.Context) {
	agents, err := h.svc.Agents(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, agents)
}

// CreateAgent registers a machine that only sends its inventory.
func (h *InventoryHandler) CreateAgent(c *gin.Context) {
	var req models.InventoryAgentCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid name").I18n(apperr.CodeInventoryNameInvalid, nil))
		return
	}
	created, err := h.svc.CreateStandalone(c.Request.Context(), req.Name, inventoryActor(c))
	respondToken(c, created, err)
}

func (h *InventoryHandler) RenewToken(c *gin.Context) {
	created, err := h.svc.RenewToken(c.Request.Context(), c.Param("id"), inventoryActor(c))
	respondToken(c, created, err)
}

func (h *InventoryHandler) RevokeToken(c *gin.Context) {
	if err := h.svc.RevokeToken(c.Request.Context(), c.Param("id"), inventoryActor(c)); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteAgent removes a standalone machine and everything it sent.
func (h *InventoryHandler) DeleteAgent(c *gin.Context) {
	if err := h.svc.DeleteStandalone(c.Request.Context(), c.Param("id"), inventoryActor(c)); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Reads ----------------------------------------------------------------

// viewer resolves what the caller may see; it has answered when ok is false.
func (h *InventoryHandler) viewer(c *gin.Context) (v inventorysvc.Viewer, ok bool) {
	scope, err := resolveAlertHostScope(c, h.db)
	if err != nil {
		respondError(c, apperr.Failed("failed to resolve host permissions"))
		return v, false
	}
	if scope.unrestricted {
		return inventorysvc.Viewer{All: true}, true
	}
	for id := range scope.hosts {
		v.HostIDs = append(v.HostIDs, id)
	}
	return v, true
}

func respondRead[T any](c *gin.Context, v T, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func (h *InventoryHandler) ListTargets(c *gin.Context) {
	if v, ok := h.viewer(c); ok {
		targets, err := h.svc.Targets(c.Request.Context(), v)
		respondRead(c, targets, err)
	}
}

func (h *InventoryHandler) GetTarget(c *gin.Context) {
	if v, ok := h.viewer(c); ok {
		target, err := h.svc.Target(c.Request.Context(), v, c.Param("id"))
		respondRead(c, target, err)
	}
}

func queryLimit(c *gin.Context) int {
	n, _ := strconv.Atoi(c.Query("limit"))
	return n
}

func (h *InventoryHandler) ListComponents(c *gin.Context) {
	v, ok := h.viewer(c)
	if !ok {
		return
	}
	// The target is resolved first, so a hidden one is a 404, not an empty page.
	if _, err := h.svc.Target(c.Request.Context(), v, c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	page, err := h.svc.Components(c.Request.Context(), v, inventorysvc.ComponentQuery{
		TargetID: c.Param("id"), Kind: c.Query("kind"), Name: c.Query("name"), Match: c.Query("match"),
		Cursor: c.Query("cursor"), Limit: queryLimit(c),
	})
	respondRead(c, page, err)
}

func (h *InventoryHandler) Search(c *gin.Context) {
	if v, ok := h.viewer(c); ok {
		res, err := h.svc.Search(c.Request.Context(), v, inventorysvc.ComponentQuery{
			Kind: c.Query("kind"), Name: c.Query("name"), Match: c.Query("match"), Cursor: c.Query("cursor"), Limit: queryLimit(c),
		})
		respondRead(c, res, err)
	}
}

func (h *InventoryHandler) ListChanges(c *gin.Context) {
	v, ok := h.viewer(c)
	if !ok {
		return
	}
	var since time.Time
	if raw := c.Query("since"); raw != "" {
		var err error
		if since, err = time.Parse(time.RFC3339, raw); err != nil {
			respondError(c, apperr.Validation("since must be an RFC 3339 date").I18n(apperr.CodeInventorySinceInvalid, nil))
			return
		}
	}
	page, err := h.svc.Changes(c.Request.Context(), v, inventorysvc.ChangeQuery{
		TargetID: c.Query("target_id"), Kind: c.Query("kind"), Since: since, Cursor: c.Query("cursor"), Limit: queryLimit(c),
	})
	respondRead(c, page, err)
}
