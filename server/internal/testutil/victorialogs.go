package testutil

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// VictoriaLogsImage is the pinned image used by tests and kept in sync with
// the compose files.
const VictoriaLogsImage = "victoriametrics/victoria-logs:v1.40.0"

// NewVictoriaLogs starts a throwaway VictoriaLogs and returns its base URL.
// It skips when Docker is unavailable, like NewPostgresDB.
func NewVictoriaLogs(t *testing.T) string {
	t.Helper()
	if os.Getenv("SS_SKIP_INTEGRATION") != "" {
		t.Skip("SS_SKIP_INTEGRATION is set — skipping integration test")
	}
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        VictoriaLogsImage,
			ExposedPorts: []string{"9428/tcp"},
			Cmd:          []string{"-storageDataPath=/vlogs"},
			WaitingFor:   wait.ForHTTP("/health").WithPort("9428/tcp").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		if isDockerUnavailable(err) {
			t.Skipf("Docker not available — skipping integration test: %v", err)
		}
		t.Fatalf("start victorialogs: %v", err)
	}
	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	host, err := c.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := c.MappedPort(ctx, "9428/tcp")
	if err != nil {
		t.Fatal(err)
	}
	return "http://" + host + ":" + port.Port() // NOSONAR: loopback test container, no TLS
}
