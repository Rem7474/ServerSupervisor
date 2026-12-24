package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	proxmoxsvc "github.com/serversupervisor/server/internal/services/proxmox"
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

// firewallRuleRequest is the body of a rule write: the scope plus the rule.
type firewallRuleRequest struct {
	proxmoxsvc.FirewallTarget
	proxmoxsvc.FirewallRuleInput
}

func bindFirewallRule(c *gin.Context) (firewallRuleRequest, bool) {
	var req firewallRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return req, false
	}
	return req, true
}

// CreateFirewallRule adds a rule to a firewall scope. Admin only; the write is
// audited and the scope is re-read from PVE afterwards.
func (h *ProxmoxHandler) CreateFirewallRule(c *gin.Context) {
	req, ok := bindFirewallRule(c)
	if !ok {
		return
	}
	if err := h.svc.FirewallRuleCreate(c.Request.Context(), req.FirewallTarget, req.FirewallRuleInput, proxmoxActor(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// UpdateFirewallRule rewrites the rule at :pos, optionally moving it.
func (h *ProxmoxHandler) UpdateFirewallRule(c *gin.Context) {
	pos, perr := strconv.Atoi(c.Param("pos"))
	if perr != nil {
		respondError(c, apperr.Validation("invalid rule position"))
		return
	}
	req, ok := bindFirewallRule(c)
	if !ok {
		return
	}
	if err := h.svc.FirewallRuleUpdate(c.Request.Context(), req.FirewallTarget, pos, req.FirewallRuleInput, proxmoxActor(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// DeleteFirewallRule removes the rule at :pos. The scope and revision come in the
// body (with the revision) since a DELETE has no other place for a structured target.
func (h *ProxmoxHandler) DeleteFirewallRule(c *gin.Context) {
	pos, perr := strconv.Atoi(c.Param("pos"))
	if perr != nil {
		respondError(c, apperr.Validation("invalid rule position"))
		return
	}
	req, ok := bindFirewallRule(c)
	if !ok {
		return
	}
	if err := h.svc.FirewallRuleDelete(c.Request.Context(), req.FirewallTarget, pos, req.Revision, proxmoxActor(c)); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
