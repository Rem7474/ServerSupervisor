package main

import (
	"context"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

const demoNPMConnName = "Demo - Nginx Proxy Manager"

// seedTopology gives the network map something to draw: domains that lead to a
// host, one that leads nowhere known, and a saved map whose entry point is
// web-01. The NPM poller never runs in demo mode (cmd/server/main.go).
func seedTopology(ctx context.Context, db *database.DB) error {
	conns, err := db.ListNPMConnections(ctx)
	if err != nil {
		return err
	}
	for _, c := range conns {
		if c.Name == demoNPMConnName {
			if err := db.DeleteNPMConnection(ctx, c.ID); err != nil {
				return err
			}
		}
	}
	conn, err := db.CreateNPMConnection(ctx, models.NPMConnectionRequest{
		Name: demoNPMConnName, APIURL: "https://npm-demo.example.com", Identity: "demo@example.com", Secret: "demo",
	})
	if err != nil {
		return err
	}
	for i, h := range []models.NPMProxyHost{
		{DomainNames: []string{"www.example.com", "example.com"}, ForwardHost: "10.0.10.11", ForwardPort: 3000, SSLEnabled: true, NPMEnabled: true},
		{DomainNames: []string{"api.example.com"}, ForwardHost: "10.0.10.21", ForwardPort: 8000, SSLEnabled: true, NPMEnabled: true},
		{DomainNames: []string{"legacy.example.com"}, ForwardHost: "10.0.10.99", ForwardPort: 8080, NPMEnabled: true},
	} {
		h.ConnectionID, h.NPMID = conn.ID, i+1
		if _, err := db.UpsertNPMProxyHost(ctx, h); err != nil {
			return err
		}
	}

	return db.SaveNetworkTopologyConfig(ctx, &models.NetworkTopologyConfig{
		RootLabel: "Nginx Proxy Manager", RootHostID: "demo-web-01", ServiceMap: "{}", NodePositions: "{}",
		ExcludedPorts: []int{}, AutheliaLabel: "Authelia", InternetLabel: "Internet", ProxyPublic: true,
		HostOverrides: `[{"hostId":"demo-web-01","ports":{"3000":{"name":"Site","domain":"www.example.com","path":"/","enabled":true,` +
			`"linkToProxy":true,"linkToAuthelia":false,"exposedToInternet":true,"externalPort":443}}}]`,
		ManualServices: `[{"id":"demo-batch","name":"Console batch","domain":"batch.example.com","path":"/","internalPort":9000,` +
			`"externalPort":null,"hostId":"demo-worker-01","tags":"","linkToProxy":true,"linkToAuthelia":true,"exposedToInternet":false}]`,
	})
}
