package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/handlers"
	"github.com/serversupervisor/server/internal/mcpserver"
	authnsvc "github.com/serversupervisor/server/internal/services/authn"
	oauthsvc "github.com/serversupervisor/server/internal/services/oauth"
)

// isMachinePath reports whether an unknown path belongs to a protocol rather
// than to the web interface.
func isMachinePath(path string) bool {
	return strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/.well-known/") ||
		path == oauthsvc.ResourcePath || strings.HasPrefix(path, oauthsvc.ResourcePath+"/") ||
		path == oauthsvc.AuthorizePath || path == oauthsvc.TokenPath || path == oauthsvc.RegistrationPath
}

// registerOAuthRoutes exposes the authorization server when the MCP server is
// enabled. The list of accesses answers either way, to say it is off.
func registerOAuthRoutes(r *gin.Engine, g *gin.RouterGroup, cfg *config.Config, svc *oauthsvc.Service, authn *authnsvc.Service, rl, registerRL *IPRateLimiter) {
	h := handlers.NewOAuthHandler(svc, authn, cfg.MCPEnabled)
	g.GET("/oauth/grants", h.Access)
	if !cfg.MCPEnabled {
		return
	}
	g.DELETE("/oauth/grants/:id", h.Revoke)
	g.PUT("/oauth/grants/:id/scopes", h.SetRights)
	g.POST("/oauth/grants/:id/webauthn", h.BeginWebAuthn)
	g.GET("/oauth/requests/:id", h.Request)
	g.POST("/oauth/requests/:id/webauthn", h.BeginWebAuthn)
	g.POST("/oauth/requests/:id/approve", h.Approve)
	g.POST("/oauth/requests/:id/deny", h.Deny)

	protocol := svc.Handler()
	limited := r.Group("", RateLimiterMiddleware(rl))
	limited.Any(oauthsvc.AuthorizePath, h.Protocol(protocol))
	limited.Any(oauthsvc.TokenPath, h.Protocol(protocol))

	// With a list of accepted clients, there is nothing to register.
	if len(cfg.MCPClientIDs) == 0 {
		r.Any(oauthsvc.RegistrationPath, RateLimiterMiddleware(registerRL), h.Protocol(svc.RegistrationHandler()))
	}

	resource := func(c *gin.Context) { c.JSON(http.StatusOK, svc.ResourceMetadata()) }
	r.GET("/.well-known/oauth-protected-resource", resource)
	r.GET("/.well-known/oauth-protected-resource"+oauthsvc.ResourcePath, resource)
	r.GET("/.well-known/oauth-authorization-server", func(c *gin.Context) { c.JSON(http.StatusOK, svc.Metadata()) })
}

// registerMCPRoute exposes the MCP server. The endpoint has its own
// authentication: sessions, API keys and agent tokens open nothing here.
func registerMCPRoute(r *gin.Engine, cfg *config.Config, src mcpserver.Sources, svc *oauthsvc.Service, rl *IPRateLimiter) {
	if !cfg.MCPEnabled {
		return
	}
	type ipKey struct{}
	h := mcpserver.NewHandler(src, svc, func(r *http.Request) string {
		ip, _ := r.Context().Value(ipKey{}).(string)
		return ip
	})
	r.Any(oauthsvc.ResourcePath, RateLimiterMiddleware(rl), func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request.WithContext(context.WithValue(c.Request.Context(), ipKey{}, c.ClientIP())))
	})
}
