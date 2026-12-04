package api

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	"golang.org/x/crypto/bcrypt"
)

const sessionCookieName = "tinystat_session"

// SessionData represents an authenticated admin session.
type SessionData struct {
	UserID    int64
	Username  string
	CSRFToken string
	ExpiresAt time.Time
}

// SessionManager manages in-memory authenticated sessions.
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]SessionData
	ttl      time.Duration
	secure   bool
	trustPx  bool
}

// NewSessionManager creates a SessionManager and starts background cleanup.
func NewSessionManager(ttl time.Duration, secure, trustProxy bool) *SessionManager {
	sm := &SessionManager{
		sessions: make(map[string]SessionData),
		ttl:      ttl,
		secure:   secure,
		trustPx:  trustProxy,
	}
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			sm.cleanup()
		}
	}()
	return sm
}

func (sm *SessionManager) cleanup() {
	now := time.Now()
	sm.mu.Lock()
	for k, v := range sm.sessions {
		if now.After(v.ExpiresAt) {
			delete(sm.sessions, k)
		}
	}
	sm.mu.Unlock()
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Create creates a new session and sets the session cookie on w.
func (sm *SessionManager) Create(w http.ResponseWriter, r *http.Request, userID int64, username string) (SessionData, error) {
	sid, err := randomHex(32)
	if err != nil {
		return SessionData{}, err
	}
	csrf, err := randomHex(32)
	if err != nil {
		return SessionData{}, err
	}
	data := SessionData{
		UserID:    userID,
		Username:  username,
		CSRFToken: csrf,
		ExpiresAt: time.Now().Add(sm.ttl),
	}

	sm.mu.Lock()
	sm.sessions[sid] = data
	sm.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sm.isSecure(r),
		MaxAge:   int(sm.ttl.Seconds()),
	})
	return data, nil
}

// Get retrieves the active session for r, if any.
func (sm *SessionManager) Get(r *http.Request) (SessionData, string, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return SessionData{}, "", false
	}
	sm.mu.RLock()
	data, ok := sm.sessions[cookie.Value]
	sm.mu.RUnlock()
	if !ok || time.Now().After(data.ExpiresAt) {
		if ok {
			sm.mu.Lock()
			delete(sm.sessions, cookie.Value)
			sm.mu.Unlock()
		}
		return SessionData{}, "", false
	}
	return data, cookie.Value, true
}

// Destroy invalidates the current session and clears the cookie.
func (sm *SessionManager) Destroy(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		sm.mu.Lock()
		delete(sm.sessions, cookie.Value)
		sm.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sm.isSecure(r),
		MaxAge:   -1,
	})
}

func (sm *SessionManager) isSecure(r *http.Request) bool {
	if sm.secure || r.TLS != nil {
		return true
	}
	if sm.trustPx && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return false
}

// VerifyCSRF checks that the X-CSRF-Token header matches the session token.
func VerifyCSRF(sess SessionData, r *http.Request) bool {
	token := r.Header.Get("X-CSRF-Token")
	if token == "" || sess.CSRFToken == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(sess.CSRFToken)) == 1
}

// RateLimiter implements a per-IP fixed-window failure rate limiter.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rateEntry
	limit   int
	window  time.Duration
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

// NewRateLimiter creates a RateLimiter allowing `limit` failed attempts per `window`.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		entries: make(map[string]*rateEntry),
		limit:   limit,
		window:  window,
	}
	go func() {
		ticker := time.NewTicker(window)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			rl.mu.Lock()
			for k, v := range rl.entries {
				if now.After(v.resetAt) {
					delete(rl.entries, k)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

// Check returns whether the key is allowed and, if blocked, the remaining wait duration.
func (rl *RateLimiter) Check(key string) (allowed bool, retryAfter time.Duration) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	entry, ok := rl.entries[key]
	if !ok || now.After(entry.resetAt) {
		return true, 0
	}
	if entry.count >= rl.limit {
		return false, time.Until(entry.resetAt)
	}
	return true, 0
}

// RecordFailure increments the failed attempt counter for the given key.
func (rl *RateLimiter) RecordFailure(key string) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	entry, ok := rl.entries[key]
	if !ok || now.After(entry.resetAt) {
		rl.entries[key] = &rateEntry{count: 1, resetAt: now.Add(rl.window)}
		return
	}
	entry.count++
}

// Reset clears the failure counter for the given key (e.g. after successful login).
func (rl *RateLimiter) Reset(key string) {
	rl.mu.Lock()
	delete(rl.entries, key)
	rl.mu.Unlock()
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[0]); ip != "" {
				return ip
			}
		}
		if xrip := strings.TrimSpace(r.Header.Get("X-Real-IP")); xrip != "" {
			return xrip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// HashPassword hashes password+salt with bcrypt.
func HashPassword(password string) (hash string, salt string, err error) {
	salt, err = randomHex(16)
	if err != nil {
		return "", "", err
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password+salt), bcrypt.DefaultCost)
	if err != nil {
		return "", "", err
	}
	return string(hashed), salt, nil
}

// VerifyPassword checks password+salt against a stored bcrypt hash.
func VerifyPassword(password, salt, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password+salt)) == nil
}

var (
	mdParser = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(html.WithHardWraps()),
	)
	htmlSanitizer = bluemonday.UGCPolicy()
)

// RenderMarkdownSafe converts Markdown to sanitized HTML safe against XSS.
func RenderMarkdownSafe(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := mdParser.Convert([]byte(src), &buf); err != nil {
		return ""
	}
	return htmlSanitizer.Sanitize(buf.String())
}

// SecurityHeadersMiddleware attaches standard HTTP security headers.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

var (
	urlMaskRegex  = regexp.MustCompile(`https?://[^\s"'<>]+`)
	ipv4MaskRegex = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b`)
	ipv6MaskRegex = regexp.MustCompile(`\[[0-9a-fA-F:]+\](?::\d{1,5})?`)
)

// MaskSensitiveReason redacts URLs, IP addresses, and the service's host from public error strings.
func MaskSensitiveReason(reason, serviceHost string) string {
	if strings.TrimSpace(reason) == "" {
		return reason
	}
	masked := urlMaskRegex.ReplaceAllString(reason, "[hidden-url]")
	masked = ipv6MaskRegex.ReplaceAllString(masked, "[hidden-ip]")
	masked = ipv4MaskRegex.ReplaceAllString(masked, "[hidden-ip]")

	if host := strings.TrimSpace(serviceHost); host != "" {
		candidates := []string{host}
		if u, err := url.Parse(host); err == nil && u.Host != "" {
			candidates = append(candidates, u.Host)
			if hn := u.Hostname(); hn != "" && hn != u.Host {
				candidates = append(candidates, hn)
			}
		}
		for _, c := range candidates {
			if len(c) > 2 {
				masked = strings.ReplaceAll(masked, c, "[hidden-host]")
			}
		}
	}
	return masked
}
