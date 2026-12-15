package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetFirewallOverview returns the stored firewall scopes and the findings
// derived from them, optionally restricted to ?connection_id.
func (h *ProxmoxHandler) GetFirewallOverview(c *gin.Context) {
	out, err := h.svc.FirewallOverview(c.Request.Context(), c.Query("connection_id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// ListFirewallChanges returns the recent firewall change history of
// ?connection_id (required), at most ?limit entries.
func (h *ProxmoxHandler) ListFirewallChanges(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	out, err := h.svc.FirewallChanges(c.Request.Context(), c.Query("connection_id"), limit)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// EvaluateFirewall answers whether ?src reaches ?guest (node/vmid) on
// ?proto/?dport according to the stored rules. Read-only: it never touches
// Proxmox.
func (h *ProxmoxHandler) EvaluateFirewall(c *gin.Context) {
	port, _ := strconv.Atoi(c.Query("dport"))
	out, err := h.svc.FirewallEvaluate(c.Request.Context(),
		c.Query("connection_id"), c.Query("guest"), c.Query("src"), c.Query("proto"), port)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// GetFirewallScope returns the stored configuration of one scope: ?connection_id,
// ?kind (cluster, node, lxc, qemu) and ?ref ("node" or "node/vmid"; empty for the cluster).
func (h *ProxmoxHandler) GetFirewallScope(c *gin.Context) {
	out, err := h.svc.FirewallScope(c.Request.Context(), c.Query("connection_id"), c.Query("kind"), c.Query("ref"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
