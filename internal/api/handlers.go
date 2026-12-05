package api

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tinystat/internal/config"
	"tinystat/internal/database"
	"tinystat/internal/i18n"
	"tinystat/internal/model"
)

var (
	validMethods = map[string]bool{
		"GET": true, "POST": true, "PUT": true, "DELETE": true,
		"HEAD": true, "OPTIONS": true, "PATCH": true,
	}
	dateRegex = regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}$`)
)

// Server serves the TinyStat HTTP API and embedded frontend assets.
type Server struct {
	cfg          *config.Config
	store        *database.Store
	sessions     *SessionManager
	loginLimiter *RateLimiter
	subLimiter   *RateLimiter
	cache        *MemoryCache
	staticFS     fs.FS
}

// NewServer constructs a configured API server.
func NewServer(cfg *config.Config, store *database.Store, staticFS fs.FS) *Server {
	return &Server{
		cfg:          cfg,
		store:        store,
		sessions:     NewSessionManager(24*time.Hour, cfg.Server.CookieSecure, cfg.Server.TrustProxy),
		loginLimiter: NewRateLimiter(5, 5*time.Minute),
		subLimiter:   NewRateLimiter(10, 5*time.Minute),
		cache:        NewMemoryCache(),
		staticFS:     staticFS,
	}
}

// InvalidateCache clears all cached incident and calendar responses.
func (s *Server) InvalidateCache() {
	s.cache.Clear()
}

// Handler returns the root HTTP handler with security middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("GET /api/logs", s.handleGetLogs)
	mux.HandleFunc("GET /api/incidents", s.handleGetIncidents)
	mux.HandleFunc("GET /api/incidents/calendar", s.handleGetIncidentsCalendar)

	mux.HandleFunc("GET /api/incident", s.requireAuth(s.handleGetIncident))
	mux.HandleFunc("POST /api/incident", s.requireAuthCSRF(s.handleEditIncident))

	mux.HandleFunc("GET /api/broadcast", s.requireAuth(s.handleGetBroadcast))
	mux.HandleFunc("POST /api/broadcast", s.requireAuthCSRF(s.handleEditBroadcast))

	mux.HandleFunc("POST /api/config", s.requireAuthCSRF(s.handleEditConfig))

	mux.HandleFunc("GET /api/service", s.requireAuth(s.handleGetService))
	mux.HandleFunc("POST /api/service", s.requireAuthCSRF(s.handleCreateService))
	mux.HandleFunc("PUT /api/service", s.requireAuthCSRF(s.handleEditService))
	mux.HandleFunc("DELETE /api/service", s.requireAuthCSRF(s.handleDeleteService))
	mux.HandleFunc("POST /api/service/sort", s.requireAuthCSRF(s.handleSortService))

	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.requireAuthCSRF(s.handleLogout))
	mux.HandleFunc("POST /api/subscribe", s.handleSubscribe)
	mux.HandleFunc("GET /api/unsubscribe", s.handleUnsubscribe)
	mux.HandleFunc("GET /api/rss", s.handleRSS)

	mux.Handle("/", s.handleSPA())

	return SecurityHeadersMiddleware(mux)
}

func (s *Server) handleSPA() http.Handler {
	if s.staticFS == nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(s.staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "Not Found"})
			return
		}
		cleanPath := strings.TrimPrefix(r.URL.Path, "/")
		if cleanPath == "" || cleanPath == "index.html" {
			s.serveIndexHTML(w)
			return
		}
		if _, err := fs.Stat(s.staticFS, cleanPath); err != nil {
			s.serveIndexHTML(w)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func (s *Server) serveIndexHTML(w http.ResponseWriter) {
	raw, err := fs.ReadFile(s.staticFS, "index.html")
	if err != nil {
		http.NotFound(w, nil)
		return
	}

	loc := s.cfg.General.Locale
	title := i18n.T(loc, "default.title")
	desc := i18n.T(loc, "default.description")
	if siteCfg, err := s.store.GetSiteConfig(); err == nil {
		if t := strings.TrimSpace(siteCfg["site_title"]); t != "" {
			title = t
		}
		if d := strings.TrimSpace(siteCfg["site_description"]); d != "" {
			desc = d
		}
	}

	escapedTitle := html.EscapeString(title)
	escapedDesc := html.EscapeString(desc)
	escapedLoc := html.EscapeString(loc)

	page := string(raw)
	page = strings.Replace(page, `<html lang="zh">`, fmt.Sprintf(`<html lang="%s">`, escapedLoc), 1)
	page = strings.Replace(
		page,
		`<title>TinyStat</title>`,
		fmt.Sprintf("<title>%s - %s</title>\n    <meta name=\"description\" content=\"%s\" />", escapedTitle, escapedDesc, escapedDesc),
		1,
	)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(page))
}

func (s *Server) requireAuth(next func(http.ResponseWriter, *http.Request, SessionData)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _, ok := s.sessions.Get(r)
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]any{"code": 403, "message": "Forbidden"})
			return
		}
		next(w, r, sess)
	}
}

func (s *Server) requireAuthCSRF(next func(http.ResponseWriter, *http.Request, SessionData)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _, ok := s.sessions.Get(r)
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]any{"code": 403, "message": "Forbidden"})
			return
		}
		if !VerifyCSRF(sess, r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"code": 403, "message": "Invalid CSRF token"})
			return
		}
		next(w, r, sess)
	}
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	siteCfg, err := s.store.GetSiteConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	loc := s.cfg.General.Locale
	title := siteCfg["site_title"]
	if title == "" {
		title = i18n.T(loc, "default.title")
	}
	desc := siteCfg["site_description"]
	if desc == "" {
		desc = i18n.T(loc, "default.description")
	}
	broadcastHTML := RenderMarkdownSafe(siteCfg["status_description"])

	var userInfo any = nil
	csrfToken := ""
	if sess, _, ok := s.sessions.Get(r); ok {
		userInfo = map[string]any{
			"id":       sess.UserID,
			"username": sess.Username,
		}
		csrfToken = sess.CSRFToken
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"code":                    200,
		"site_title":              title,
		"site_description":        desc,
		"status_description_html": broadcastHTML,
		"theme":                   s.cfg.General.Theme,
		"locale":                  loc,
		"messages":                i18n.All(loc),
		"user":                    userInfo,
		"csrf_token":              csrfToken,
	})
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	services, err := s.store.GetServices()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}

	now := time.Now()
	today := now.Format("2006.01.02")
	since := now.AddDate(0, 0, -89).Format("2006.01.02")

	statuses, err := s.store.GetRecentStatusSince(since)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}

	svcByID := make(map[int64]model.Service, len(services))
	for _, svc := range services {
		svcByID[svc.ID] = svc
	}

	byService := make(map[int64][]model.DayStatus)
	for _, st := range statuses {
		svc := svcByID[st.Service]
		incidents := make([]model.StatusIncident, len(st.Incident))
		for i, inc := range st.Incident {
			if svc.Extra.HideSensitive && inc.Reason != "" {
				inc.Reason = MaskSensitiveReason(inc.Reason, svc.Host)
			}
			incidents[i] = inc
		}
		byService[st.Service] = append(byService[st.Service], model.DayStatus{
			Date:     st.Date,
			Status:   st.Status,
			Incident: incidents,
		})
	}

	logs := make([]model.ServiceLog, 0, len(services))
	for _, svc := range services {
		data := byService[svc.ID]
		if data == nil {
			data = []model.DayStatus{}
		}
		logs = append(logs, model.ServiceLog{
			ID:          svc.ID,
			Name:        svc.Name,
			Description: svc.Description,
			Sort:        svc.Sort,
			Data:        data,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"code":     200,
		"today":    today,
		"now_unix": now.Unix(),
		"services": logs,
	})
}

func (s *Server) handleGetIncidents(w http.ResponseWriter, r *http.Request) {
	page := 1
	if pStr := r.URL.Query().Get("page"); pStr != "" {
		if p, err := strconv.Atoi(pStr); err == nil && p >= 1 {
			page = p
		}
	}
	filter := r.URL.Query().Get("filter")
	if filter != "all" {
		filter = "events"
	}

	cacheKey := fmt.Sprintf("incidents:%s:%d", filter, page)
	if cached, ok := s.cache.Get(cacheKey); ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}

	const pageSize = 10
	today := time.Now()
	todayStr := today.Format("2006.01.02")

	var dates []string
	var pages int

	if filter == "events" {
		eventDates, err := s.store.GetEventDates()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
			return
		}
		pages = (len(eventDates) + pageSize - 1) / pageSize
		if pages < 1 {
			pages = 1
		}
		if page > pages {
			page = pages
		}
		start := (page - 1) * pageSize
		end := start + pageSize
		if end > len(eventDates) {
			end = len(eventDates)
		}
		if start < len(eventDates) {
			dates = eventDates[start:end]
		}
	} else {
		_, dbPages, err := s.store.GetIncidentsPage(1, pageSize)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
			return
		}
		pages = dbPages
		if pages < 1 {
			pages = 1
		}
		startOffset := (page - 1) * pageSize
		dates = make([]string, 0, pageSize)
		for i := 0; i < pageSize; i++ {
			dates = append(dates, today.AddDate(0, 0, -(startOffset+i)).Format("2006.01.02"))
		}
	}

	rawMap, err := s.store.GetIncidentsByDates(dates)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	autoMap, err := s.store.GetAutoIncidentsByDates(dates)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}

	type incidentDay struct {
		Date          string                         `json:"date"`
		HTML          string                         `json:"html"`
		AutoIncidents []database.ServiceAutoIncident `json:"auto_incidents"`
	}
	items := make([]incidentDay, 0, len(dates))
	for _, d := range dates {
		htmlStr := ""
		if raw, ok := rawMap[d]; ok && strings.TrimSpace(raw) != "" {
			htmlStr = RenderMarkdownSafe(raw)
		}
		autos := autoMap[d]
		if autos == nil {
			autos = []database.ServiceAutoIncident{}
		}
		for i := range autos {
			if autos[i].HideSensitive && autos[i].Reason != "" {
				autos[i].Reason = MaskSensitiveReason(autos[i].Reason, autos[i].ServiceHost)
			}
		}
		// Sort auto incidents by start time descending so newest is first.
		for i := 0; i < len(autos); i++ {
			for j := i + 1; j < len(autos); j++ {
				if autos[j].Start > autos[i].Start {
					autos[i], autos[j] = autos[j], autos[i]
				}
			}
		}
		items = append(items, incidentDay{
			Date:          d,
			HTML:          htmlStr,
			AutoIncidents: autos,
		})
	}

	payload := map[string]any{
		"code":   200,
		"page":   page,
		"pages":  pages,
		"filter": filter,
		"date":   todayStr,
		"items":  items,
	}
	if rawJSON, err := json.Marshal(payload); err == nil {
		s.cache.Set(cacheKey, rawJSON, 10*time.Minute)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(rawJSON)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleGetIncidentsCalendar(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	todayStr := now.Format("2006.01.02")

	firstOfCurrentMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	earliestMonthFirst := firstOfCurrentMonth.AddDate(0, -2, 0)
	if earliestStr, err := s.store.GetEarliestRecordDate(); err == nil && earliestStr != "" {
		if parsed, err := time.ParseInLocation("2006.01.02", earliestStr, now.Location()); err == nil {
			cand := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, now.Location())
			if cand.Before(earliestMonthFirst) {
				earliestMonthFirst = cand
			}
		}
	}

	minOffset := (earliestMonthFirst.Year()-firstOfCurrentMonth.Year())*12 + int(earliestMonthFirst.Month()-firstOfCurrentMonth.Month()) + 2
	if minOffset > 0 {
		minOffset = 0
	}
	// Align minOffset down to a multiple of 3 so the earliest month is always reachable.
	if rem := (-minOffset) % 3; rem != 0 {
		minOffset -= (3 - rem)
	}

	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v <= 0 {
			offset = v
		}
	}
	if offset < minOffset {
		offset = minOffset
	}

	cacheKey := fmt.Sprintf("calendar:%d", offset)
	if cached, ok := s.cache.Get(cacheKey); ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}

	endMonthFirst := firstOfCurrentMonth.AddDate(0, offset, 0)
	startMonth := endMonthFirst.AddDate(0, -2, 0)
	canPrev := startMonth.After(earliestMonthFirst)
	endDay := endMonthFirst.AddDate(0, 1, -1)
	if endDay.After(now) {
		endDay = now
	}

	var dates []string
	for d := startMonth; !d.After(endDay); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format("2006.01.02"))
	}

	rawMap, err := s.store.GetIncidentsByDates(dates)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	autoMap, err := s.store.GetAutoIncidentsByDates(dates)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}

	statuses, err := s.store.GetStatusInDateRange(startMonth.Format("2006.01.02"), endDay.Format("2006.01.02"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	hasDataDates := make(map[string]bool)
	for _, st := range statuses {
		hasDataDates[st.Date] = true
	}

	manualHTML := make(map[string]string)
	for d, md := range rawMap {
		if strings.TrimSpace(md) != "" {
			manualHTML[d] = RenderMarkdownSafe(md)
		}
	}

	autoIncidents := make(map[string][]database.ServiceAutoIncident)
	for d, list := range autoMap {
		if len(list) == 0 {
			continue
		}
		for i := range list {
			if list[i].HideSensitive && list[i].Reason != "" {
				list[i].Reason = MaskSensitiveReason(list[i].Reason, list[i].ServiceHost)
			}
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].Start > list[j].Start
		})
		autoIncidents[d] = list
	}

	payload := map[string]any{
		"code":           200,
		"today":          todayStr,
		"now_unix":       now.Unix(),
		"offset":         offset,
		"can_prev":       canPrev,
		"start_month":    startMonth.Format("2006.01"),
		"end_month":      endMonthFirst.Format("2006.01"),
		"has_data_dates": hasDataDates,
		"manual_html":    manualHTML,
		"auto_incidents": autoIncidents,
	}
	if rawJSON, err := json.Marshal(payload); err == nil {
		s.cache.Set(cacheKey, rawJSON, 10*time.Minute)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(rawJSON)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleGetIncident(w http.ResponseWriter, r *http.Request, _ SessionData) {
	date := r.URL.Query().Get("date")
	if !isValidDate(date) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Invalid date"})
		return
	}
	rec, err := s.store.GetIncidentByDate(date)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	content := ""
	if rec != nil {
		content = rec.Incident
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":     200,
		"message":  "OK",
		"incident": content,
	})
}

func (s *Server) handleEditIncident(w http.ResponseWriter, r *http.Request, sess SessionData) {
	var body struct {
		Date     string `json:"date"`
		Incident string `json:"incident"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}
	if !isValidDate(body.Date) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Invalid date"})
		return
	}
	if err := s.store.UpsertIncident(body.Date, body.Incident, sess.Username); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	s.cache.Clear()
	writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "OK"})
}

func (s *Server) handleGetBroadcast(w http.ResponseWriter, _ *http.Request, _ SessionData) {
	cfg, err := s.store.GetSiteConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":      200,
		"message":   "OK",
		"broadcast": cfg["status_description"],
	})
}

func (s *Server) handleEditBroadcast(w http.ResponseWriter, r *http.Request, _ SessionData) {
	var body struct {
		Broadcast string `json:"broadcast"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}
	if err := s.store.SetSiteConfig("status_description", body.Broadcast); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":                    200,
		"message":                 "OK",
		"status_description_html": RenderMarkdownSafe(body.Broadcast),
	})
}

func (s *Server) handleEditConfig(w http.ResponseWriter, r *http.Request, _ SessionData) {
	var body struct {
		Name string `json:"name"`
		Data string `json:"data"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}
	// Whitelist allowed editable site config keys.
	if body.Name != "site_title" && body.Name != "site_description" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Invalid config key"})
		return
	}
	val := strings.TrimSpace(body.Data)
	if utf8.RuneCountInString(val) > 255 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Value too long"})
		return
	}
	if err := s.store.SetSiteConfig(body.Name, val); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "OK"})
}

type serviceRequest struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Type          string `json:"type"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Status        *int   `json:"status"`
	Response      string `json:"response"`
	SSLVerify     bool   `json:"ssl_verify"`
	Method        string `json:"method"`
	Data          string `json:"data"`
	Headers       string `json:"headers"`
	HideSensitive bool   `json:"hide_sensitive"`
}

func (s *Server) handleGetService(w http.ResponseWriter, r *http.Request, _ SessionData) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": i18n.T(s.cfg.General.Locale, "error.id.number")})
		return
	}
	svc, err := s.store.GetServiceByID(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	if svc == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": i18n.T(s.cfg.General.Locale, "error.id.notexist")})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": "OK",
		"service": svc,
	})
}

func (s *Server) handleCreateService(w http.ResponseWriter, r *http.Request, _ SessionData) {
	var req serviceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}
	svc, errMsg := s.validateService(req)
	if errMsg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": errMsg})
		return
	}
	if err := s.store.CreateService(&svc); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	s.cache.Clear()
	writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": i18n.T(s.cfg.General.Locale, "success.service.created"),
	})
}

func (s *Server) handleEditService(w http.ResponseWriter, r *http.Request, _ SessionData) {
	var req serviceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}
	if req.ID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": i18n.T(s.cfg.General.Locale, "error.id.required")})
		return
	}
	existing, err := s.store.GetServiceByID(req.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	if existing == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": i18n.T(s.cfg.General.Locale, "error.id.notexist")})
		return
	}

	svc, errMsg := s.validateService(req)
	if errMsg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": errMsg})
		return
	}
	svc.ID = req.ID

	if err := s.store.UpdateService(&svc); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	s.cache.Clear()
	writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": i18n.T(s.cfg.General.Locale, "success.service.updated"),
	})
}

func (s *Server) handleDeleteService(w http.ResponseWriter, r *http.Request, _ SessionData) {
	var body struct {
		ID int64 `json:"id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": i18n.T(s.cfg.General.Locale, "error.id.required")})
		return
	}
	if err := s.store.DeleteService(body.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	s.cache.Clear()
	writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": i18n.T(s.cfg.General.Locale, "success.service.deleted"),
	})
}

func (s *Server) handleSortService(w http.ResponseWriter, r *http.Request, _ SessionData) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}
	if err := s.store.UpdateServiceSort(body.IDs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "OK"})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.cfg.Server.TrustProxy)
	if allowed, retryAfter := s.loginLimiter.Check(ip); !allowed {
		sec := int(retryAfter.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(sec))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"code":    429,
			"message": fmt.Sprintf("Too many failed login attempts, please try again in %ds", sec),
		})
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Username) == "" || body.Password == "" {
		s.loginLimiter.RecordFailure(ip)
		writeJSON(w, http.StatusForbidden, map[string]any{"code": 403, "message": "Invalid username or password"})
		return
	}

	user, err := s.store.GetUserByUsernameOrEmail(strings.TrimSpace(body.Username))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}
	if user == nil || !VerifyPassword(body.Password, user.Salt, user.Password) {
		s.loginLimiter.RecordFailure(ip)
		writeJSON(w, http.StatusForbidden, map[string]any{"code": 403, "message": "Invalid username or password"})
		return
	}

	s.loginLimiter.Reset(ip)
	sess, err := s.sessions.Create(w, r, user.ID, user.Username)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Session error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":       200,
		"message":    "OK",
		"csrf_token": sess.CSRFToken,
		"user": map[string]any{
			"id":       user.ID,
			"username": user.Username,
		},
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, _ SessionData) {
	s.sessions.Destroy(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "OK"})
}

func (s *Server) handleSubscribe(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, s.cfg.Server.TrustProxy)
	if allowed, retryAfter := s.subLimiter.Check(ip); !allowed {
		sec := int(retryAfter.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(sec))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"code":    429,
			"message": fmt.Sprintf("Too many requests, please try again in %ds", sec),
		})
		return
	}
	s.subLimiter.RecordFailure(ip)

	var body struct {
		Email    string  `json:"email"`
		Services []int64 `json:"services"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "Bad Request"})
		return
	}

	rawEmail := strings.TrimSpace(body.Email)
	if rawEmail == "" || len(rawEmail) > 255 || strings.ContainsAny(rawEmail, "\r\n") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": i18n.T(s.cfg.General.Locale, "sub.error.email")})
		return
	}
	addr, err := mail.ParseAddress(rawEmail)
	if err != nil || addr.Address == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": i18n.T(s.cfg.General.Locale, "sub.error.email")})
		return
	}

	cleanIDs := make([]int64, 0, len(body.Services))
	seen := make(map[int64]struct{})
	for _, id := range body.Services {
		if id > 0 {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				cleanIDs = append(cleanIDs, id)
			}
		}
	}

	token, err := randomHex(32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Internal error"})
		return
	}
	if err := s.store.UpsertSubscription(strings.ToLower(addr.Address), cleanIDs, token); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 500, "message": "Database error"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"code":    200,
		"message": i18n.T(s.cfg.General.Locale, "sub.success"),
	})
}

func (s *Server) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		http.Error(w, "Invalid token", http.StatusBadRequest)
		return
	}
	ok, err := s.store.DeleteSubscriptionByToken(token)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<!doctype html><html><body><h3>Subscription not found or already unsubscribed.</h3></body></html>"))
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("<!doctype html><html><body><h3>You have been unsubscribed successfully.</h3></body></html>"))
}

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	PubDate     string    `xml:"pubDate"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	GUID        string `xml:"guid"`
}

func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request) {
	filterSet := make(map[int64]bool)
	if rawSvc := strings.TrimSpace(r.URL.Query().Get("services")); rawSvc != "" {
		for _, part := range strings.Split(rawSvc, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id > 0 {
				filterSet[id] = true
			}
		}
	}

	loc := s.cfg.General.Locale
	title := i18n.T(loc, "default.title")
	desc := i18n.T(loc, "default.description")
	if siteCfg, err := s.store.GetSiteConfig(); err == nil {
		if t := strings.TrimSpace(siteCfg["site_title"]); t != "" {
			title = t
		}
		if d := strings.TrimSpace(siteCfg["site_description"]); d != "" {
			desc = d
		}
	}

	scheme := "http"
	if s.sessions.isSecure(r) {
		scheme = "https"
	}
	baseURL := fmt.Sprintf("%s://%s", scheme, r.Host)

	eventDates, err := s.store.GetEventDates()
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if len(eventDates) > 30 {
		eventDates = eventDates[:30]
	}

	rawInc, err := s.store.GetIncidentsByDates(eventDates)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	autoInc, err := s.store.GetAutoIncidentsByDates(eventDates)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	type sortableItem struct {
		ts   int64
		item rssItem
	}
	var collected []sortableItem

	for _, d := range eventDates {
		parsedDay, err := time.ParseInLocation("2006.01.02", d, time.Local)
		if err != nil {
			parsedDay = time.Now()
		}
		// Manual incident posts are included for all feeds unless user explicitly filtered to non-matching?
		// Include manual posts when no service filter is specified.
		if len(filterSet) == 0 {
			if md := strings.TrimSpace(rawInc[d]); md != "" {
				collected = append(collected, sortableItem{
					ts: parsedDay.Unix(),
					item: rssItem{
						Title:       fmt.Sprintf("[%s] %s", d, i18n.T(loc, "incidents.list")),
						Link:        baseURL + "/#" + d,
						Description: RenderMarkdownSafe(md),
						PubDate:     parsedDay.Format(time.RFC1123Z),
						GUID:        fmt.Sprintf("manual-%s", d),
					},
				})
			}
		}

		for _, inc := range autoInc[d] {
			if len(filterSet) > 0 && !filterSet[inc.ServiceID] {
				continue
			}
			statusLabel := i18n.T(loc, "status.label."+inc.Status)
			reason := inc.Reason
			if inc.HideSensitive && reason != "" {
				reason = MaskSensitiveReason(reason, inc.ServiceHost)
			}
			if reason == "" {
				reason = i18n.T(loc, "notify.reason.none")
			}
			t := time.Unix(inc.Start, 0)
			collected = append(collected, sortableItem{
				ts: inc.Start,
				item: rssItem{
					Title:       fmt.Sprintf("[%s] %s - %s", d, inc.ServiceName, statusLabel),
					Link:        baseURL + "/#" + d,
					Description: fmt.Sprintf("%s (%s): %s", inc.ServiceName, statusLabel, reason),
					PubDate:     t.Format(time.RFC1123Z),
					GUID:        fmt.Sprintf("auto-%d-%d-%s", inc.ServiceID, inc.Start, inc.Status),
				},
			})
		}
	}

	sort.Slice(collected, func(i, j int) bool {
		return collected[i].ts > collected[j].ts
	})

	items := make([]rssItem, 0, len(collected))
	for _, c := range collected {
		items = append(items, c.item)
	}

	feed := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title:       title,
			Link:        baseURL + "/",
			Description: desc,
			PubDate:     time.Now().Format(time.RFC1123Z),
			Items:       items,
		},
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(feed)
}

func (s *Server) validateService(req serviceRequest) (model.Service, string) {
	loc := s.cfg.General.Locale
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return model.Service{}, i18n.T(loc, "error.name.required")
	}
	if utf8.RuneCountInString(name) > 64 {
		return model.Service{}, i18n.T(loc, "error.name.length")
	}
	description := strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(description) > 512 {
		return model.Service{}, i18n.T(loc, "error.description.length")
	}

	svcType := strings.ToLower(strings.TrimSpace(req.Type))
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return model.Service{}, i18n.T(loc, "error.host.required")
	}

	var port int
	var statusPtr *int
	var response string
	extra := model.ServiceExtra{Method: "GET", HideSensitive: req.HideSensitive}

	switch svcType {
	case "tcp", "udp":
		if req.Port < 1 || req.Port > 65535 {
			return model.Service{}, i18n.T(loc, "error.port.range")
		}
		if strings.ContainsAny(host, " \t\r\n/") {
			return model.Service{}, i18n.T(loc, "error.host.invalid")
		}
		port = req.Port
	case "icmp":
		if strings.ContainsAny(host, " \t\r\n/") {
			return model.Service{}, i18n.T(loc, "error.host.invalid")
		}
	case "http":
		parsed, err := url.Parse(host)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return model.Service{}, i18n.T(loc, "error.host.invalid")
		}
		if req.Status != nil && *req.Status != 0 {
			if *req.Status < 100 || *req.Status > 599 {
				return model.Service{}, i18n.T(loc, "error.status.range")
			}
			v := *req.Status
			statusPtr = &v
		}
		if utf8.RuneCountInString(req.Response) > 1024 {
			return model.Service{}, i18n.T(loc, "error.response.length")
		}
		response = req.Response

		method := strings.ToUpper(strings.TrimSpace(req.Method))
		if method == "" {
			method = "GET"
		}
		if !validMethods[method] {
			return model.Service{}, i18n.T(loc, "error.method.invalid")
		}
		var headers []string
		for _, line := range strings.Split(req.Headers, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.ContainsAny(line, "\r\n") || !strings.Contains(line, ":") {
				return model.Service{}, i18n.T(loc, "error.headers.invalid")
			}
			headers = append(headers, line)
		}
		extra = model.ServiceExtra{
			SSLVerify:     req.SSLVerify,
			Method:        method,
			Data:          req.Data,
			Headers:       headers,
			HideSensitive: req.HideSensitive,
		}
	default:
		return model.Service{}, i18n.T(loc, "error.type.invalid")
	}

	return model.Service{
		Name:        name,
		Description: description,
		Type:        svcType,
		Host:     host,
		Port:     port,
		Status:   statusPtr,
		Response: response,
		Extra:    extra,
	}, ""
}

func isValidDate(date string) bool {
	if !dateRegex.MatchString(date) {
		return false
	}
	_, err := time.Parse("2006.01.02", date)
	return err == nil
}

func decodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
