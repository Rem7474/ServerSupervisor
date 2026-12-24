package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	proxmoxsvc "github.com/serversupervisor/server/internal/services/proxmox"
)

// The writes below are admin only and audited; the affected scope is re-read
// from PVE afterwards. A DELETE carries its structured target in the body.

func bindFirewallBody(c *gin.Context, req any) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return false
	}
	return true
}

func respondWrite(c *gin.Context, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// UpdateFirewallOptions changes the options of a firewall scope.
func (h *ProxmoxHandler) UpdateFirewallOptions(c *gin.Context) {
	var req struct {
		proxmoxsvc.FirewallTarget
		proxmoxsvc.FirewallOptionsInput
	}
	if !bindFirewallBody(c, &req) {
		return
	}
	respondWrite(c, h.svc.FirewallSetOptions(c.Request.Context(), req.FirewallTarget, req.FirewallOptionsInput, proxmoxActor(c)))
}

type firewallObjectRequest struct {
	proxmoxsvc.FirewallTarget
	proxmoxsvc.FirewallObjectInput
}

// firewallOp maps the request method to the operation on an object.
func firewallOp(method string) string {
	switch method {
	case http.MethodPut:
		return proxmoxsvc.FirewallUpdate
	case http.MethodDelete:
		return proxmoxsvc.FirewallDelete
	}
	return proxmoxsvc.FirewallCreate
}

// FirewallAlias creates (POST), updates (PUT) or deletes (DELETE) an alias.
func (h *ProxmoxHandler) FirewallAlias(c *gin.Context) {
	var req firewallObjectRequest
	if !bindFirewallBody(c, &req) {
		return
	}
	respondWrite(c, h.svc.FirewallAlias(c.Request.Context(), req.FirewallTarget, firewallOp(c.Request.Method), req.FirewallObjectInput, proxmoxActor(c)))
}

// FirewallIPSet creates (POST) or deletes (DELETE) an IP set.
func (h *ProxmoxHandler) FirewallIPSet(c *gin.Context) {
	var req firewallObjectRequest
	if !bindFirewallBody(c, &req) {
		return
	}
	respondWrite(c, h.svc.FirewallIPSet(c.Request.Context(), req.FirewallTarget, firewallOp(c.Request.Method), req.FirewallObjectInput, proxmoxActor(c)))
}

// FirewallIPSetEntry adds (POST), updates (PUT) or removes (DELETE) a member of
// the IP set :set.
func (h *ProxmoxHandler) FirewallIPSetEntry(c *gin.Context) {
	var req firewallObjectRequest
	if !bindFirewallBody(c, &req) {
		return
	}
	respondWrite(c, h.svc.FirewallIPSetEntry(c.Request.Context(), req.FirewallTarget, c.Param("set"), firewallOp(c.Request.Method), req.FirewallObjectInput, proxmoxActor(c)))
}

// FirewallGroup creates (POST) or deletes (DELETE) a security group.
func (h *ProxmoxHandler) FirewallGroup(c *gin.Context) {
	var req firewallObjectRequest
	if !bindFirewallBody(c, &req) {
		return
	}
	respondWrite(c, h.svc.FirewallGroup(c.Request.Context(), req.FirewallTarget, firewallOp(c.Request.Method), req.FirewallObjectInput, proxmoxActor(c)))
}

// PreviewFirewallRule evaluates a connection before and after a rule change.
// Nothing is written.
func (h *ProxmoxHandler) PreviewFirewallRule(c *gin.Context) {
	var req struct {
		proxmoxsvc.FirewallTarget
		proxmoxsvc.FirewallPreviewInput
	}
	if !bindFirewallBody(c, &req) {
		return
	}
	out, err := h.svc.FirewallPreview(c.Request.Context(), req.FirewallTarget, req.FirewallPreviewInput)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// GetFirewallMacros lists the rule macros of ?connection_id.
func (h *ProxmoxHandler) GetFirewallMacros(c *gin.Context) {
	out, err := h.svc.FirewallMacros(c.Request.Context(), c.Query("connection_id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
