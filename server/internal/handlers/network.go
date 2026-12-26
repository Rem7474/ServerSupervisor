package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	networksvc "github.com/serversupervisor/server/internal/services/network"
)

// NetworkHandler translates HTTP to the network service.
type NetworkHandler struct {
	svc *networksvc.Service
}

func NewNetworkHandler(svc *networksvc.Service) *NetworkHandler {
	return &NetworkHandler{svc: svc}
}

func (h *NetworkHandler) GetNetworkSnapshot(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	snapshot, err := h.svc.Snapshot(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, scope.Network(snapshot))
}

// GetTopologyConfig returns persisted network configuration.
func (h *NetworkHandler) GetTopologyConfig(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	cfg, err := h.svc.TopologyConfig(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, scope.TopologyConfig(cfg))
}

// SaveTopologyConfig persists network configuration. Operator+ only: the
// route sits in the shared authenticated group (viewers read the same
// config), so the role is enforced here.
func (h *NetworkHandler) SaveTopologyConfig(c *gin.Context) {
	if role := c.GetString("role"); role != models.RoleAdmin && role != models.RoleOperator {
		respondError(c, apperr.Forbidden("operator role required"))
		return
	}
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	if scope.Limited() {
		// The map is saved whole and describes every host.
		respondError(c, apperr.Forbidden("the network map covers every host"))
		return
	}
	var cfg models.NetworkTopologyConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		respondError(c, apperr.Validation(err.Error()))
		return
	}
	if err := h.svc.SaveTopologyConfig(c.Request.Context(), &cfg, c.GetString("username"), c.ClientIP()); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "updated_at": cfg.UpdatedAt})
}

// GetTopologySnapshot returns topology with config.
func (h *NetworkHandler) GetTopologySnapshot(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	snapshot, err := h.svc.TopologySnapshot(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	visible := scope.Network(&models.NetworkSnapshot{Hosts: snapshot.Hosts, Containers: snapshot.Containers})
	snapshot.Hosts, snapshot.Containers = visible.Hosts, visible.Containers
	snapshot.Config = scope.TopologyConfig(snapshot.Config)
	c.JSON(http.StatusOK, snapshot)
}

// GetIPInventory returns the live, non-persisted Proxmox guest IPs + NPM
// domain mappings shown on the Network page's cards view.
func (h *NetworkHandler) GetIPInventory(c *gin.Context) {
	scope, ok := callerScope(c)
	if !ok {
		return
	}
	inventory, err := h.svc.IPInventory(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, scope.IPInventory(inventory))
}
