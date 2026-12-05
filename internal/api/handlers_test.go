package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"tinystat/internal/config"
	"tinystat/internal/database"
)

func setupTestServer(t *testing.T) (*Server, *database.Store) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "api_test.db")
	store, err := database.Open(&config.DatabaseConfig{
		Type: "sqlite",
		Name: dbPath,
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	hash, salt, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := store.CreateUser("admin", "admin@example.com", hash, salt); err != nil {
		t.Fatalf("create user: %v", err)
	}

	cfg := config.Default()
	return NewServer(cfg, store, nil), store
}

func TestRenderMarkdownSafeSanitizesXSS(t *testing.T) {
	dirty := `Hello <script>alert(1)</script><img src=x onerror=alert(2)> [click](javascript:alert(3))`
	clean := RenderMarkdownSafe(dirty)
	if strings.Contains(clean, "<script") || strings.Contains(clean, "onerror") || strings.Contains(clean, "javascript:") {
		t.Fatalf("XSS payload was not sanitized: %s", clean)
	}
	if !strings.Contains(clean, "Hello") {
		t.Fatalf("expected safe text preserved, got: %s", clean)
	}
}

func TestAuthCSRFAndConfigWhitelist(t *testing.T) {
	srv, _ := setupTestServer(t)
	handler := srv.Handler()

	// Unauthenticated createService must fail with 403
	req := httptest.NewRequest(http.MethodPost, "/api/service", strings.NewReader(`{"name":"test","type":"icmp","host":"127.0.0.1"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 unauthenticated, got %d", rec.Code)
	}

	// Login
	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"secret123"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginResp)
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 || loginResp.CSRFToken == "" {
		t.Fatalf("expected session cookie and csrf token")
	}

	// Missing CSRF header must be rejected
	noCsrfReq := httptest.NewRequest(http.MethodPost, "/api/service", strings.NewReader(`{"name":"test","type":"icmp","host":"127.0.0.1"}`))
	noCsrfReq.AddCookie(cookies[0])
	noCsrfRec := httptest.NewRecorder()
	handler.ServeHTTP(noCsrfRec, noCsrfReq)
	if noCsrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", noCsrfRec.Code)
	}

	// Valid CSRF + valid service succeeds
	svcReq := httptest.NewRequest(http.MethodPost, "/api/service", strings.NewReader(`{"name":"Local","type":"icmp","host":"127.0.0.1"}`))
	svcReq.AddCookie(cookies[0])
	svcReq.Header.Set("X-CSRF-Token", loginResp.CSRFToken)
	svcRec := httptest.NewRecorder()
	handler.ServeHTTP(svcRec, svcReq)
	if svcRec.Code != http.StatusOK {
		t.Fatalf("expected 200 create service, got %d: %s", svcRec.Code, svcRec.Body.String())
	}

	// Invalid config key must be rejected
	cfgReq := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(`{"name":"arbitrary_key","data":"bad"}`))
	cfgReq.AddCookie(cookies[0])
	cfgReq.Header.Set("X-CSRF-Token", loginResp.CSRFToken)
	cfgRec := httptest.NewRecorder()
	handler.ServeHTTP(cfgRec, cfgReq)
	if cfgRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-whitelisted config key, got %d", cfgRec.Code)
	}

	// CRLF header injection in HTTP service must be rejected
	crlfBody, _ := json.Marshal(map[string]any{
		"name":    "Web",
		"type":    "http",
		"host":    "https://example.com",
		"headers": "X-Test: val\rEvil: injected",
	})
	crlfReq := httptest.NewRequest(http.MethodPost, "/api/service", bytes.NewReader(crlfBody))
	crlfReq.AddCookie(cookies[0])
	crlfReq.Header.Set("X-CSRF-Token", loginResp.CSRFToken)
	crlfRec := httptest.NewRecorder()
	handler.ServeHTTP(crlfRec, crlfReq)
	if crlfRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for CRLF header, got %d", crlfRec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	srv, _ := setupTestServer(t)
	handler := srv.Handler()

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"wrong"}`))
		req.RemoteAddr = "203.0.113.5:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("attempt %d: expected 403, got %d", i+1, rec.Code)
		}
	}

	// 6th attempt from same IP must be rate-limited with Retry-After header
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"wrong"}`))
	req.RemoteAddr = "203.0.113.5:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after rate limit, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429 response")
	}

	// Different IP should still be allowed
	otherReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"secret123"}`))
	otherReq.RemoteAddr = "203.0.113.6:54321"
	otherRec := httptest.NewRecorder()
	handler.ServeHTTP(otherRec, otherReq)
	if otherRec.Code != http.StatusOK {
		t.Fatalf("expected different IP to succeed, got %d", otherRec.Code)
	}
}

func TestDynamicIndexHTMLSEO(t *testing.T) {
	srv, store := setupTestServer(t)
	srv.staticFS = fstest.MapFS{
		"index.html": {
			Data: []byte(`<!doctype html><html lang="zh"><head><title>TinyStat</title></head><body><div id="app"></div></body></html>`),
		},
	}

	if err := store.SetSiteConfig("site_title", `My <Status>`); err != nil {
		t.Fatalf("set site_title: %v", err)
	}
	if err := store.SetSiteConfig("site_description", `Live "Uptime" Monitor`); err != nil {
		t.Fatalf("set site_description: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<title>My &lt;Status&gt; - Live &#34;Uptime&#34; Monitor</title>`) {
		t.Fatalf("expected escaped dynamic title, got: %s", body)
	}
	if !strings.Contains(body, `<meta name="description" content="Live &#34;Uptime&#34; Monitor" />`) {
		t.Fatalf("expected escaped meta description, got: %s", body)
	}
}

func TestSubscribeUnsubscribeAndRSS(t *testing.T) {
	srv, store := setupTestServer(t)
	handler := srv.Handler()

	// Invalid email rejected
	badReq := httptest.NewRequest(http.MethodPost, "/api/subscribe", strings.NewReader(`{"email":"not-an-email"}`))
	badReq.RemoteAddr = "198.51.100.1:1111"
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid email, got %d", badRec.Code)
	}

	// Subscribe to service 1
	subReq := httptest.NewRequest(http.MethodPost, "/api/subscribe", strings.NewReader(`{"email":"user@example.com","services":[1]}`))
	subReq.RemoteAddr = "198.51.100.2:1111"
	subRec := httptest.NewRecorder()
	handler.ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusOK {
		t.Fatalf("expected 200 subscribe, got %d: %s", subRec.Code, subRec.Body.String())
	}

	subs1, err := store.GetSubscriptionsForService(1)
	if err != nil || len(subs1) != 1 || subs1[0].Email != "user@example.com" {
		t.Fatalf("expected subscriber for service 1, got %+v, err=%v", subs1, err)
	}
	subs2, err := store.GetSubscriptionsForService(2)
	if err != nil || len(subs2) != 0 {
		t.Fatalf("expected 0 subscribers for service 2, got %+v", subs2)
	}

	// Unsubscribe by token
	unsubReq := httptest.NewRequest(http.MethodGet, "/api/unsubscribe?token="+subs1[0].Token, nil)
	unsubRec := httptest.NewRecorder()
	handler.ServeHTTP(unsubRec, unsubReq)
	if unsubRec.Code != http.StatusOK {
		t.Fatalf("expected 200 unsubscribe, got %d", unsubRec.Code)
	}
	subsAfter, _ := store.GetSubscriptionsForService(1)
	if len(subsAfter) != 0 {
		t.Fatalf("expected 0 subscribers after unsubscribe, got %d", len(subsAfter))
	}

	// RSS feed returns valid XML
	_ = store.UpsertIncident("2026.12.04", "Database maintenance", "admin")
	rssReq := httptest.NewRequest(http.MethodGet, "/api/rss", nil)
	rssRec := httptest.NewRecorder()
	handler.ServeHTTP(rssRec, rssReq)
	if rssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 rss, got %d", rssRec.Code)
	}
	if !strings.Contains(rssRec.Header().Get("Content-Type"), "application/rss+xml") {
		t.Fatalf("expected rss+xml content type, got %s", rssRec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rssRec.Body.String(), "Database maintenance") {
		t.Fatalf("expected incident in RSS feed, got: %s", rssRec.Body.String())
	}
}

func TestMaskSensitiveReason(t *testing.T) {
	r1 := MaskSensitiveReason(`HTTP request error: Get "https://secret.internal.net:8443/health": dial tcp 10.0.0.7:8443: i/o timeout`, "https://secret.internal.net:8443/health")
	if strings.Contains(r1, "secret.internal.net") || strings.Contains(r1, "10.0.0.7") {
		t.Fatalf("expected sensitive URL/IP masked, got: %s", r1)
	}
	if !strings.Contains(r1, "[hidden-url]") || !strings.Contains(r1, "[hidden-ip]") {
		t.Fatalf("expected placeholders in masked output, got: %s", r1)
	}

	r2 := MaskSensitiveReason("dial tcp [2001:db8::1]:443: connection refused", "2001:db8::1")
	if strings.Contains(r2, "2001:db8::1") {
		t.Fatalf("expected IPv6 masked, got: %s", r2)
	}
}

func TestIncidentsCacheInvalidation(t *testing.T) {
	srv, _ := setupTestServer(t)
	handler := srv.Handler()

	// Login as admin
	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"secret123"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	var loginResp struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginResp)
	cookies := loginRec.Result().Cookies()

	// Populate calendar cache
	calReq1 := httptest.NewRequest(http.MethodGet, "/api/incidents/calendar?offset=0", nil)
	calRec1 := httptest.NewRecorder()
	handler.ServeHTTP(calRec1, calReq1)
	if calRec1.Code != http.StatusOK || strings.Contains(calRec1.Body.String(), "Cached Maintenance") {
		t.Fatalf("unexpected initial calendar response: %d %s", calRec1.Code, calRec1.Body.String())
	}

	// Edit incident -> should invalidate cache immediately
	editReq := httptest.NewRequest(http.MethodPost, "/api/incident", strings.NewReader(`{"date":"2026.12.05","incident":"Cached Maintenance"}`))
	editReq.AddCookie(cookies[0])
	editReq.Header.Set("X-CSRF-Token", loginResp.CSRFToken)
	editRec := httptest.NewRecorder()
	handler.ServeHTTP(editRec, editReq)
	if editRec.Code != http.StatusOK {
		t.Fatalf("expected 200 edit incident, got %d", editRec.Code)
	}

	calReq2 := httptest.NewRequest(http.MethodGet, "/api/incidents/calendar?offset=0", nil)
	calRec2 := httptest.NewRecorder()
	handler.ServeHTTP(calRec2, calReq2)
	if !strings.Contains(calRec2.Body.String(), "Cached Maintenance") {
		t.Fatalf("expected invalidated cache to return updated incident, got: %s", calRec2.Body.String())
	}
}
