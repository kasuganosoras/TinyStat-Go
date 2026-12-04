package monitor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"tinystat/internal/config"
	"tinystat/internal/database"
	"tinystat/internal/model"
)

func openTestStore(t *testing.T) *database.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := database.Open(&config.DatabaseConfig{
		Type: "sqlite",
		Name: dbPath,
	})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestMonitorStateMachineAndThresholds(t *testing.T) {
	store := openTestStore(t)
	cfg := config.Default()
	cfg.General.WarnFailure = 2
	cfg.General.ErrFailure = 4

	svc := model.Service{
		Name:  "Test API",
		Type:  "http",
		Host:  "http://127.0.0.1:1",
		Extra: model.ServiceExtra{Method: "GET"},
	}
	if err := store.CreateService(&svc); err != nil {
		t.Fatalf("create service: %v", err)
	}

	engine := NewEngine(cfg, store)
	today := time.Now().Format("2006.01.02")

	// Failure 1 (< WarnFailure=2): should stay normal, no incident recorded
	engine.applyResult(svc, CheckResult{Success: false, Reason: "conn refused"})
	ds, err := store.GetDayStatus(svc.ID, today)
	if err != nil || ds == nil {
		t.Fatalf("expected day status row, err=%v", err)
	}
	if ds.Status != "normal" || len(ds.Incident) != 0 {
		t.Fatalf("expected normal with 0 incidents, got status=%s incidents=%d", ds.Status, len(ds.Incident))
	}

	// Failure 2 (== WarnFailure=2): transitions to warning with 1 open incident
	engine.applyResult(svc, CheckResult{Success: false, Reason: "conn refused"})
	ds, _ = store.GetDayStatus(svc.ID, today)
	if ds.Status != "warning" || len(ds.Incident) != 1 || ds.Incident[0].End != nil {
		t.Fatalf("expected warning with 1 open incident, got %+v", ds)
	}

	// Failure 3 (< ErrFailure=4): stays warning, still 1 incident
	engine.applyResult(svc, CheckResult{Success: false, Reason: "conn refused"})
	ds, _ = store.GetDayStatus(svc.ID, today)
	if ds.Status != "warning" || len(ds.Incident) != 1 {
		t.Fatalf("expected warning with 1 incident, got %+v", ds)
	}

	// Failure 4 (== ErrFailure=4): closes warning incident, opens error incident
	engine.applyResult(svc, CheckResult{Success: false, Reason: "conn refused"})
	ds, _ = store.GetDayStatus(svc.ID, today)
	if ds.Status != "error" || len(ds.Incident) != 2 {
		t.Fatalf("expected error with 2 incidents, got %+v", ds)
	}
	if ds.Incident[0].End == nil || ds.Incident[1].End != nil {
		t.Fatalf("expected first incident closed and second open, got %+v", ds.Incident)
	}

	// Recovery: closes error incident, does NOT append a bogus normal incident
	engine.applyResult(svc, CheckResult{Success: true})
	ds, _ = store.GetDayStatus(svc.ID, today)
	if ds.Status != "normal" || len(ds.Incident) != 2 {
		t.Fatalf("expected normal with 2 closed incidents, got %+v", ds)
	}
	if ds.Incident[1].End == nil {
		t.Fatalf("expected second incident closed on recovery")
	}
}

func TestFirstCheckOfDayFailure(t *testing.T) {
	store := openTestStore(t)
	cfg := config.Default()
	cfg.General.WarnFailure = 1
	cfg.General.ErrFailure = 2

	svc := model.Service{Name: "S1", Type: "tcp", Host: "127.0.0.1", Port: 1}
	if err := store.CreateService(&svc); err != nil {
		t.Fatalf("create service: %v", err)
	}

	engine := NewEngine(cfg, store)
	today := time.Now().Format("2006.01.02")

	engine.applyResult(svc, CheckResult{Success: false, Reason: "dial timeout"})
	ds, err := store.GetDayStatus(svc.ID, today)
	if err != nil || ds == nil {
		t.Fatalf("expected day status row, err=%v", err)
	}
	if ds.Status != "warning" || len(ds.Incident) != 1 || ds.Incident[0].Reason != "dial timeout" {
		t.Fatalf("unexpected first-check failure status: %+v", ds)
	}
}

func TestCheckHTTP(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Probe") != "tinystat" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello tinystat-ok"))
	}))
	defer ts.Close()

	expected := 200
	svc := model.Service{
		Name:     "HTTP Test",
		Type:     "http",
		Host:     ts.URL,
		Status:   &expected,
		Response: "tinystat-ok",
		Extra: model.ServiceExtra{
			Method:  "GET",
			Headers: []string{"X-Probe: tinystat"},
		},
	}

	res := CheckHTTP(context.Background(), svc, 3*time.Second)
	if !res.Success {
		t.Fatalf("expected HTTP check to succeed, got reason: %s", res.Reason)
	}

	svc.Response = "missing-string"
	res = CheckHTTP(context.Background(), svc, 3*time.Second)
	if res.Success {
		t.Fatalf("expected HTTP check to fail on missing response body")
	}
}

func TestClosePreviousOpenIncidents(t *testing.T) {
	store := openTestStore(t)
	svc := model.Service{Name: "CrossDay", Type: "tcp", Host: "127.0.0.1", Port: 80}
	if err := store.CreateService(&svc); err != nil {
		t.Fatalf("create service: %v", err)
	}

	yesterday := time.Now().AddDate(0, 0, -1).Format("2006.01.02")
	today := time.Now().Format("2006.01.02")
	startTs := time.Now().Add(-25 * time.Hour).Unix()

	if err := store.UpsertDayStatus(svc.ID, yesterday, "error", []model.StatusIncident{
		{Start: startTs, End: nil, Status: "error", Reason: "502 Bad Gateway"},
	}); err != nil {
		t.Fatalf("insert yesterday: %v", err)
	}

	if err := store.ClosePreviousOpenIncidents(svc.ID, today); err != nil {
		t.Fatalf("close previous open incidents: %v", err)
	}

	ds, err := store.GetDayStatus(svc.ID, yesterday)
	if err != nil || ds == nil || len(ds.Incident) != 1 {
		t.Fatalf("expected yesterday record, got %+v, err=%v", ds, err)
	}
	if ds.Incident[0].End == nil {
		t.Fatalf("expected yesterday incident End to be closed")
	}
}
