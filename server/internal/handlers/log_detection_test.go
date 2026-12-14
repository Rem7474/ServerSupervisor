package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/logdetect"
)

type detectionRepo struct {
	rules   map[string]models.LogDetectionRule
	created bool
}

func (r *detectionRepo) ListLogDetectionRules(context.Context) ([]models.LogDetectionRule, error) {
	out := []models.LogDetectionRule{}
	for _, v := range r.rules {
		out = append(out, v)
	}
	return out, nil
}
func (r *detectionRepo) GetLogDetectionRule(_ context.Context, k string) (*models.LogDetectionRule, error) {
	if v, ok := r.rules[k]; ok {
		return &v, nil
	}
	return nil, nil
}
func (r *detectionRepo) CreateLogDetectionRule(_ context.Context, v models.LogDetectionRule) (bool, error) {
	if _, taken := r.rules[v.Key]; taken {
		return false, nil
	}
	r.rules[v.Key] = v
	return true, nil
}
func (r *detectionRepo) UpdateLogDetectionRule(_ context.Context, v models.LogDetectionRule) (bool, error) {
	if _, ok := r.rules[v.Key]; !ok {
		return false, nil
	}
	r.rules[v.Key] = v
	return true, nil
}
func (r *detectionRepo) DeleteLogDetectionRule(_ context.Context, k string) (bool, error) {
	delete(r.rules, k)
	return true, nil
}
func (r *detectionRepo) ReplaceLogDetectionCounts(context.Context, string, map[string]int64) error {
	return nil
}

func detectionRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	repo := &detectionRepo{rules: map[string]models.LogDetectionRule{"builtin": {Key: "builtin", Name: "B", Query: "q", WindowSeconds: 60, Builtin: true}}}
	h := NewLogDetectionHandler(logdetect.NewService(repo, nil))
	r := gin.New()
	r.GET("/rules", h.List)
	r.POST("/rules", h.Create)
	r.PUT("/rules/:key", h.Update)
	r.DELETE("/rules/:key", h.Delete)
	return r
}

func callDetection(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestLogDetectionHandlerLifecycle(t *testing.T) {
	r := detectionRouter()
	const body = `{"key":"oom","name":"OOM","query":"\"Out of memory\"","window_seconds":600,"enabled":true}`

	if w := callDetection(r, http.MethodPost, "/rules", body); w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	if w := callDetection(r, http.MethodPost, "/rules", body); w.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d, want 409", w.Code)
	}
	if w := callDetection(r, http.MethodPut, "/rules/oom", strings.Replace(body, "OOM", "OOM killer", 1)); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "OOM killer") {
		t.Fatalf("update = %d %s", w.Code, w.Body)
	}
	if w := callDetection(r, http.MethodPut, "/rules/missing", body); w.Code != http.StatusNotFound {
		t.Fatalf("update missing = %d, want 404", w.Code)
	}
	if w := callDetection(r, http.MethodGet, "/rules", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"oom"`) {
		t.Fatalf("list = %d %s", w.Code, w.Body)
	}
	if w := callDetection(r, http.MethodDelete, "/rules/builtin", ""); w.Code != http.StatusConflict {
		t.Fatalf("delete builtin = %d, want 409", w.Code)
	}
	if w := callDetection(r, http.MethodDelete, "/rules/oom", ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", w.Code)
	}
}

func TestLogDetectionHandlerRejectsInvalidInput(t *testing.T) {
	r := detectionRouter()
	for name, body := range map[string]string{
		"not json":     `{`,
		"bad key":      `{"key":"Bad Key","name":"x","query":"q","window_seconds":300}`,
		"short window": `{"key":"ok","name":"x","query":"q","window_seconds":10}`,
		"no query":     `{"key":"ok","name":"x","query":" ","window_seconds":300}`,
	} {
		if w := callDetection(r, http.MethodPost, "/rules", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s -> %d, want 400", name, w.Code)
		}
	}
	if w := callDetection(r, http.MethodPut, "/rules/x", `{`); w.Code != http.StatusBadRequest {
		t.Errorf("update with a bad body -> %d, want 400", w.Code)
	}
}

func (r *detectionRepo) TouchHostLogActivity(context.Context, []string) error { return nil }
