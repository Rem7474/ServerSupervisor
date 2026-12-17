package logdetect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/logstore"
	"github.com/serversupervisor/server/internal/models"
)

type fakeRepo struct {
	rules    []models.LogDetectionRule
	stored   map[string]map[string]int64
	storeErr error
	touched  []string
}

func (f *fakeRepo) ListLogDetectionRules(context.Context) ([]models.LogDetectionRule, error) {
	return f.rules, nil
}
func (f *fakeRepo) GetLogDetectionRule(_ context.Context, key string) (*models.LogDetectionRule, error) {
	for i := range f.rules {
		if f.rules[i].Key == key {
			return &f.rules[i], nil
		}
	}
	return nil, nil
}
func (f *fakeRepo) CreateLogDetectionRule(context.Context, models.LogDetectionRule) (bool, error) {
	return true, nil
}
func (f *fakeRepo) UpdateLogDetectionRule(context.Context, models.LogDetectionRule) (bool, error) {
	return true, nil
}
func (f *fakeRepo) DeleteLogDetectionRule(context.Context, string) (bool, error) { return true, nil }
func (f *fakeRepo) TouchHostLogActivity(_ context.Context, ids []string) error {
	f.touched = ids
	return nil
}
func (f *fakeRepo) ReplaceLogDetectionCounts(_ context.Context, key string, c map[string]int64) error {
	if f.storeErr != nil {
		return f.storeErr
	}
	if f.stored == nil {
		f.stored = map[string]map[string]int64{}
	}
	f.stored[key] = c
	return nil
}

type fakeStore struct {
	logstore.Store
	failFor string
	asked   []string
	window  time.Duration
}

func (s *fakeStore) CountBy(_ context.Context, query, field string, w time.Duration) (map[string]int64, error) {
	s.asked = append(s.asked, query)
	s.window = w
	if query == s.failFor {
		return nil, logstore.ErrUnavailable
	}
	if query == "*" {
		return map[string]int64{"h1": 4, "h2": 1}, nil
	}
	if field != "host_id" {
		return nil, errors.New("rules must be counted per host")
	}
	return map[string]int64{"h1": 2}, nil
}

func TestEvaluateAllSkipsDisabledAndSurvivesAFailingRule(t *testing.T) {
	repo := &fakeRepo{rules: []models.LogDetectionRule{
		{Key: "off", Query: "q-off", WindowSeconds: 60, Enabled: false},
		{Key: "bad", Query: "q-bad", WindowSeconds: 60, Enabled: true},
		{Key: "ok", Query: "q-ok", WindowSeconds: 300, Enabled: true},
	}}
	store := &fakeStore{failFor: "q-bad"}
	NewService(repo, store).EvaluateAll(context.Background())

	if len(repo.touched) != 2 {
		t.Errorf("hosts with recent lines = %v, want both stamped as active", repo.touched)
	}
	store.asked = store.asked[1:] // the first query is the activity scan
	if len(store.asked) != 2 {
		t.Fatalf("asked %v: the disabled rule must not be queried", store.asked)
	}
	if _, stored := repo.stored["bad"]; stored {
		t.Error("a failed query must keep the previous counts")
	}
	if repo.stored["ok"]["h1"] != 2 || store.window != 300*time.Second {
		t.Errorf("ok rule stored %v over %v", repo.stored["ok"], store.window)
	}
}

func TestEvaluateAllKeepsGoingWhenStoringFails(t *testing.T) {
	repo := &fakeRepo{
		rules:    []models.LogDetectionRule{{Key: "a", Query: "qa", WindowSeconds: 60, Enabled: true}, {Key: "b", Query: "qb", WindowSeconds: 60, Enabled: true}},
		storeErr: errors.New("db down"),
	}
	store := &fakeStore{}
	NewService(repo, store).EvaluateAll(context.Background())
	if len(store.asked) != 3 { // activity scan + two rules
		t.Fatalf("asked %v, want both rules evaluated despite the storage error", store.asked)
	}
}
