package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
	authnsvc "github.com/serversupervisor/server/internal/services/authn"
	oauthsvc "github.com/serversupervisor/server/internal/services/oauth"
)

// OAuthHandler translates HTTP to the authorization service.
type OAuthHandler struct {
	svc     *oauthsvc.Service
	authn   *authnsvc.Service
	enabled bool
}

func NewOAuthHandler(svc *oauthsvc.Service, authn *authnsvc.Service, enabled bool) *OAuthHandler {
	return &OAuthHandler{svc: svc, authn: authn, enabled: enabled}
}

// Protocol passes a request to the OAuth library, with the caller's address for
// the audit log.
func (h *OAuthHandler) Protocol(next http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		next.ServeHTTP(c.Writer, c.Request.WithContext(oauthsvc.WithIP(c.Request.Context(), c.ClientIP())))
	}
}

func oauthActor(c *gin.Context) oauthsvc.Actor {
	return oauthsvc.Actor{Username: c.GetString("username"), IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}

// Access lists the authorizations given to MCP clients: the caller's own, or every
// account's for an admin.
func (h *OAuthHandler) Access(c *gin.Context) {
	if !h.enabled {
		c.JSON(http.StatusOK, models.OAuthAccess{Grants: []models.OAuthGrant{}})
		return
	}
	out, err := h.svc.Access(c.Request.Context(), c.GetString("username"), c.GetString("role") == models.RoleAdmin)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *OAuthHandler) Revoke(c *gin.Context) {
	if err := h.svc.Revoke(c.Request.Context(), oauthActor(c), c.GetString("role") == models.RoleAdmin, c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// SetRights changes the rights of an authorization. A second factor comes with
// the change when it adds one.
func (h *OAuthHandler) SetRights(c *gin.Context) {
	var req struct {
		Scopes       []string        `json:"scopes"`
		SeenScope    string          `json:"seen_scope"`
		Code         string          `json:"code"`
		SessionToken string          `json:"session_token"`
		Credential   json.RawMessage `json:"credential"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request"))
		return
	}
	err := h.svc.SetRights(c.Request.Context(), oauthActor(c), c.GetString("role") == models.RoleAdmin, c.Param("id"), oauthsvc.RightsChange{
		Scopes: req.Scopes, SeenScope: req.SeenScope,
		Proof: oauthsvc.Proof{Code: req.Code, WebAuthnSession: req.SessionToken, WebAuthnAnswer: req.Credential},
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Request describes the pending request shown on the consent page.
func (h *OAuthHandler) Request(c *gin.Context) {
	out, err := h.svc.Request(c.Request.Context(), c.GetString("username"), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// BeginWebAuthn starts a security-key check for an approval or an added right.
func (h *OAuthHandler) BeginWebAuthn(c *gin.Context) {
	assertion, token, err := h.authn.BeginSecondFactorWebAuthn(c.Request.Context(), c.GetString("username"), c.ClientIP())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"options": assertion, "session_token": token})
}

func (h *OAuthHandler) Approve(c *gin.Context) {
	var req struct {
		Scopes       []string        `json:"scopes"`
		Code         string          `json:"code"`
		SessionToken string          `json:"session_token"`
		Credential   json.RawMessage `json:"credential"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request"))
		return
	}
	to, err := h.svc.Approve(c.Request.Context(), oauthActor(c), c.Param("id"), req.Scopes,
		oauthsvc.Proof{Code: req.Code, WebAuthnSession: req.SessionToken, WebAuthnAnswer: req.Credential})
	h.redirect(c, to, err)
}

func (h *OAuthHandler) Deny(c *gin.Context) {
	to, err := h.svc.Deny(c.Request.Context(), oauthActor(c), c.Param("id"))
	h.redirect(c, to, err)
}

// redirect hands the page the address to open: a fetch cannot follow a redirect
// to another site.
func (h *OAuthHandler) redirect(c *gin.Context, to string, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"redirect_to": to})
}
