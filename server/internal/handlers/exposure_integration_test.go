package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/handlers"
	"github.com/serversupervisor/server/internal/models"
	exposuresvc "github.com/serversupervisor/server/internal/services/exposure"
	"github.com/serversupervisor/server/internal/testutil"

	"github.com/gin-gonic/gin"
)

func newExposureRouter(t *testing.T, role string) (*gin.Engine, *database.DB) {
	t.Helper()
	db, _ := testutil.NewPostgresDBWithConfig(t)
	h := handlers.NewExposureHandler(exposuresvc.NewService(db, events.NewBus()), db)
	r := gin.New()
	r.Use(withRole(role))
	r.GET("/hosts/:id/exposure/surface", h.GetHostSurface)
	r.GET("/hosts/:id/exposure/findings", h.GetHostFindings)
	r.GET("/exposure/findings", h.ListFindings)
	r.GET("/exposure/summary", h.GetSummary)
	r.POST("/exposure/findings/:id/ack", h.Acknowledge)
	r.DELETE("/exposure/findings/:id/ack", h.Unacknowledge)
	return r, db
}

func seedExposureFindings(t *testing.T, db *database.DB, hostID string) []models.ExposureFinding {
	t.Helper()
	ctx := context.Background()
	if _, err := db.SyncExposureFindings(ctx, hostID, []database.ExposureFindingInput{
		{RuleKey: "docker_api_plain_tcp", Subject: "docker-api", Severity: models.ExposureSeverityCritical, Evidence: map[string]any{"a": 1}},
		{RuleKey: "ssh_password_auth", Subject: "sshd", Severity: models.ExposureSeverityMedium, Evidence: map[string]any{}},
	}); err != nil {
		t.Fatalf("seed findings: %v", err)
	}
	list, err := db.ListExposureFindings(ctx, models.ExposureFindingFilter{HostID: hostID})
	if err != nil || len(list) != 2 {
		t.Fatalf("list seeded = %d, %v", len(list), err)
	}
	return list
}

func decodeFindings(t *testing.T, body []byte) []models.ExposureFinding {
	t.Helper()
	var out []models.ExposureFinding
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode findings: %v (%s)", err, body)
	}
	return out
}

func TestExposureHandlerReads(t *testing.T) {
	r, db := newExposureRouter(t, "admin")
	seedHost(t, db, "exp-h1")
	seedHost(t, db, "exp-h2")
	seedExposureFindings(t, db, "exp-h1")

	w := doJSON(t, r, http.MethodGet, "/hosts/exp-h1/exposure/findings", nil)
	if w.Code != http.StatusOK || len(decodeFindings(t, w.Body.Bytes())) != 2 {
		t.Fatalf("host findings: %d %s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodGet, "/hosts/exp-h1/exposure/findings?severity=critical", nil)
	if got := decodeFindings(t, w.Body.Bytes()); len(got) != 1 || got[0].RuleKey != "docker_api_plain_tcp" {
		t.Fatalf("severity filter: %s", w.Body.String())
	}
	if w = doJSON(t, r, http.MethodGet, "/hosts/exp-h1/exposure/findings?status=bogus", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, want 400", w.Code)
	}
	if w = doJSON(t, r, http.MethodGet, "/exposure/findings?host_id=exp-h2", nil); w.Code != http.StatusOK || len(decodeFindings(t, w.Body.Bytes())) != 0 {
		t.Fatalf("other host must be empty: %d %s", w.Code, w.Body.String())
	}
	if w = doJSON(t, r, http.MethodGet, "/exposure/findings", nil); len(decodeFindings(t, w.Body.Bytes())) != 2 {
		t.Fatalf("global list: %s", w.Body.String())
	}
	if w = doJSON(t, r, http.MethodGet, "/exposure/findings?status=bogus", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("global invalid status = %d", w.Code)
	}

	w = doJSON(t, r, http.MethodGet, "/exposure/summary", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("summary: %d %s", w.Code, w.Body.String())
	}
	var sum models.ExposureSummary
	if err := json.Unmarshal(w.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if sum.Critical != 1 || sum.Medium != 1 {
		t.Fatalf("summary = %+v", sum)
	}

	if w = doJSON(t, r, http.MethodGet, "/hosts/exp-h1/exposure/surface", nil); w.Code != http.StatusOK {
		t.Fatalf("surface: %d %s", w.Code, w.Body.String())
	}
}

func TestExposureHandlerAcknowledge(t *testing.T) {
	r, db := newExposureRouter(t, "admin")
	seedHost(t, db, "exp-ack")
	f := seedExposureFindings(t, db, "exp-ack")[0]
	path := "/exposure/findings/" + strconv.FormatInt(f.ID, 10) + "/ack"

	if w := doJSON(t, r, http.MethodPost, path, map[string]any{"reason": "  "}); w.Code != http.StatusBadRequest {
		t.Fatalf("blank reason = %d, want 400 (%s)", w.Code, w.Body.String())
	}
	if w := doJSON(t, r, http.MethodPost, "/exposure/findings/abc/ack", map[string]any{"reason": "x"}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d, want 400", w.Code)
	}
	if w := doJSON(t, r, http.MethodPost, "/exposure/findings/999999/ack", map[string]any{"reason": "x"}); w.Code != http.StatusNotFound {
		t.Fatalf("unknown id = %d, want 404", w.Code)
	}
	if w := doJSON(t, r, http.MethodPost, path, map[string]any{"reason": "bastion interne"}); w.Code != http.StatusOK {
		t.Fatalf("ack = %d %s", w.Code, w.Body.String())
	}
	got, err := db.GetExposureFinding(context.Background(), f.ID)
	if err != nil || got.AcknowledgedBy != "tester" || got.AckReason != "bastion interne" {
		t.Fatalf("after ack: %+v, %v", got, err)
	}
	// An acknowledged finding no longer counts in the summary.
	var sum models.ExposureSummary
	w := doJSON(t, r, http.MethodGet, "/exposure/summary", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &sum)
	if sum.Critical != 0 {
		t.Fatalf("acked critical still counted: %+v", sum)
	}
	if w := doJSON(t, r, http.MethodDelete, path, nil); w.Code != http.StatusOK {
		t.Fatalf("unack = %d %s", w.Code, w.Body.String())
	}
	if got, _ = db.GetExposureFinding(context.Background(), f.ID); got.AcknowledgedBy != "" {
		t.Fatalf("ack not cleared: %+v", got)
	}
}

func TestExposureHandlerAckRequiresOperator(t *testing.T) {
	r, db := newExposureRouter(t, "viewer")
	seedHost(t, db, "exp-rbac")
	f := seedExposureFindings(t, db, "exp-rbac")[0]
	w := doJSON(t, r, http.MethodPost, "/exposure/findings/"+strconv.FormatInt(f.ID, 10)+"/ack", map[string]any{"reason": "x"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("viewer ack = %d, want 403 (%s)", w.Code, w.Body.String())
	}
}
