package database

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"tinystat/internal/config"
	"tinystat/internal/model"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

// Store wraps a SQL database connection and provides parameterized CRUD operations.
type Store struct {
	DB     *sql.DB
	DBType string
}

// Open connects to SQLite or MySQL based on configuration and ensures tables exist.
func Open(cfg *config.DatabaseConfig) (*Store, error) {
	var dsn string
	var driver string

	switch cfg.Type {
	case "mysql":
		driver = "mysql"
		port := cfg.Port
		if port <= 0 {
			port = 3306
		}
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=true&loc=Local",
			cfg.User, cfg.Pass, cfg.Host, port, cfg.Name)
	default:
		driver = "sqlite"
		dsn = cfg.Name
		if !strings.Contains(dsn, "?") {
			dsn += "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
		}
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	s := &Store{DB: db, DBType: cfg.Type}
	if err := s.EnsureSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.DB.Close()
}

// EnsureSchema creates missing tables without dropping existing data.
func (s *Store) EnsureSchema() error {
	var stmts []string
	if s.DBType == "mysql" {
		stmts = mysqlCreateIfNotExistsStmts()
	} else {
		stmts = sqliteCreateIfNotExistsStmts()
	}
	for _, stmt := range stmts {
		if _, err := s.DB.Exec(stmt); err != nil {
			return fmt.Errorf("ensure schema: %w", err)
		}
	}
	// Safely add description column if migrating from an older schema without it.
	if s.DBType == "mysql" {
		_, _ = s.DB.Exec("ALTER TABLE `services` ADD COLUMN `description` text NULL AFTER `name`")
		_, _ = s.DB.Exec("CREATE INDEX `idx_status_date` ON `status` (`date`)")
	} else {
		_, _ = s.DB.Exec("ALTER TABLE services ADD COLUMN description TEXT NULL")
		_, _ = s.DB.Exec("CREATE INDEX IF NOT EXISTS idx_status_date ON status(date)")
	}
	return nil
}

// ResetSchema drops all tables and recreates them cleanly.
func (s *Store) ResetSchema() error {
	drops := []string{
		"DROP TABLE IF EXISTS `config`",
		"DROP TABLE IF EXISTS `incidents`",
		"DROP TABLE IF EXISTS `services`",
		"DROP TABLE IF EXISTS `status`",
		"DROP TABLE IF EXISTS `subscriptions`",
		"DROP TABLE IF EXISTS `users`",
	}
	for _, stmt := range drops {
		if _, err := s.DB.Exec(stmt); err != nil {
			return fmt.Errorf("drop table: %w", err)
		}
	}
	return s.EnsureSchema()
}

func mysqlCreateIfNotExistsStmts() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + "`config`" + ` (
			` + "`key`" + ` varchar(255) NOT NULL,
			` + "`value`" + ` longtext NULL,
			PRIMARY KEY (` + "`key`" + `)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ` + "`incidents`" + ` (
			` + "`date`" + ` varchar(255) NOT NULL,
			` + "`incident`" + ` longtext NULL,
			` + "`user`" + ` varchar(255) NULL,
			PRIMARY KEY (` + "`date`" + `)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ` + "`services`" + ` (
			` + "`id`" + ` bigint NOT NULL AUTO_INCREMENT,
			` + "`name`" + ` varchar(255) NOT NULL,
			` + "`description`" + ` text NULL,
			` + "`type`" + ` varchar(10) NOT NULL,
			` + "`host`" + ` varchar(255) NOT NULL,
			` + "`port`" + ` int NULL DEFAULT 0,
			` + "`failure`" + ` int NULL DEFAULT 0,
			` + "`status`" + ` int NULL DEFAULT NULL,
			` + "`response`" + ` text NULL,
			` + "`extra`" + ` text NULL,
			` + "`sort`" + ` int NULL DEFAULT 0,
			PRIMARY KEY (` + "`id`" + `)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ` + "`status`" + ` (
			` + "`id`" + ` bigint NOT NULL AUTO_INCREMENT,
			` + "`service`" + ` bigint NOT NULL,
			` + "`date`" + ` varchar(32) NOT NULL,
			` + "`status`" + ` varchar(32) NOT NULL,
			` + "`incident`" + ` longtext NULL,
			PRIMARY KEY (` + "`id`" + `),
			INDEX ` + "`idx_status_service_date`" + ` (` + "`service`" + `, ` + "`date`" + `)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ` + "`users`" + ` (
			` + "`id`" + ` bigint NOT NULL AUTO_INCREMENT,
			` + "`username`" + ` varchar(255) NOT NULL,
			` + "`password`" + ` varchar(255) NOT NULL,
			` + "`email`" + ` varchar(255) NOT NULL,
			` + "`salt`" + ` varchar(255) NULL,
			PRIMARY KEY (` + "`id`" + `),
			UNIQUE KEY ` + "`uniq_username`" + ` (` + "`username`" + `),
			UNIQUE KEY ` + "`uniq_email`" + ` (` + "`email`" + `)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS ` + "`subscriptions`" + ` (
			` + "`id`" + ` bigint NOT NULL AUTO_INCREMENT,
			` + "`email`" + ` varchar(255) NOT NULL,
			` + "`services`" + ` text NULL,
			` + "`token`" + ` varchar(64) NOT NULL,
			` + "`created_at`" + ` bigint NOT NULL,
			PRIMARY KEY (` + "`id`" + `),
			UNIQUE KEY ` + "`uniq_sub_email`" + ` (` + "`email`" + `),
			UNIQUE KEY ` + "`uniq_sub_token`" + ` (` + "`token`" + `)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
}

func sqliteCreateIfNotExistsStmts() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS config (
			key TEXT PRIMARY KEY NOT NULL,
			value TEXT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS incidents (
			date TEXT PRIMARY KEY NOT NULL,
			incident TEXT NULL,
			user TEXT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS services (
			id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NULL,
			type TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NULL DEFAULT 0,
			failure INTEGER NULL DEFAULT 0,
			status INTEGER NULL DEFAULT NULL,
			response TEXT NULL,
			extra TEXT NULL,
			sort INTEGER NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS status (
			id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
			service INTEGER NOT NULL,
			date TEXT NOT NULL,
			status TEXT NOT NULL,
			incident TEXT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_status_service_date ON status(service, date)`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
			username TEXT NOT NULL UNIQUE,
			password TEXT NOT NULL,
			email TEXT NOT NULL UNIQUE,
			salt TEXT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS subscriptions (
			id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
			email TEXT NOT NULL UNIQUE,
			services TEXT NULL,
			token TEXT NOT NULL UNIQUE,
			created_at INTEGER NOT NULL
		)`,
	}
}

// GetSiteConfig returns all key/value pairs from the `config` table.
func (s *Store) GetSiteConfig() (map[string]string, error) {
	rows, err := s.DB.Query("SELECT `key`, `value` FROM `config`")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cfg := make(map[string]string)
	for rows.Next() {
		var k string
		var v sql.NullString
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		cfg[k] = v.String
	}
	return cfg, rows.Err()
}

// SetSiteConfig upserts a key/value pair in the `config` table.
func (s *Store) SetSiteConfig(key, value string) error {
	var existing string
	err := s.DB.QueryRow("SELECT `key` FROM `config` WHERE `key` = ?", key).Scan(&existing)
	if err == sql.ErrNoRows {
		_, err = s.DB.Exec("INSERT INTO `config` (`key`, `value`) VALUES (?, ?)", key, value)
		return err
	}
	if err != nil {
		return err
	}
	_, err = s.DB.Exec("UPDATE `config` SET `value` = ? WHERE `key` = ?", value, key)
	return err
}

// GetServices returns all services ordered by `sort ASC, id ASC`.
func (s *Store) GetServices() ([]model.Service, error) {
	rows, err := s.DB.Query("SELECT `id`, `name`, COALESCE(`description`, ''), `type`, `host`, COALESCE(`port`, 0), COALESCE(`failure`, 0), `status`, COALESCE(`response`, ''), COALESCE(`extra`, ''), COALESCE(`sort`, 0) FROM `services` ORDER BY COALESCE(`sort`, 0) ASC, `id` ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var services []model.Service
	for rows.Next() {
		svc, err := scanService(rows)
		if err != nil {
			return nil, err
		}
		services = append(services, svc)
	}
	return services, rows.Err()
}

// GetServiceByID returns a single service by ID.
func (s *Store) GetServiceByID(id int64) (*model.Service, error) {
	row := s.DB.QueryRow("SELECT `id`, `name`, COALESCE(`description`, ''), `type`, `host`, COALESCE(`port`, 0), COALESCE(`failure`, 0), `status`, COALESCE(`response`, ''), COALESCE(`extra`, ''), COALESCE(`sort`, 0) FROM `services` WHERE `id` = ?", id)
	svc, err := scanService(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &svc, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanService(r rowScanner) (model.Service, error) {
	var svc model.Service
	var status sql.NullInt64
	var extraRaw string
	if err := r.Scan(&svc.ID, &svc.Name, &svc.Description, &svc.Type, &svc.Host, &svc.Port, &svc.Failure, &status, &svc.Response, &extraRaw, &svc.Sort); err != nil {
		return svc, err
	}
	if status.Valid {
		v := int(status.Int64)
		svc.Status = &v
	}
	svc.Extra = parseExtra(extraRaw)
	return svc, nil
}

func parseExtra(raw string) model.ServiceExtra {
	extra := model.ServiceExtra{Method: "GET"}
	if strings.TrimSpace(raw) == "" {
		return extra
	}
	// Handle legacy PHP json where ssl_verify might be "1"/"0" or bool
	var rawMap map[string]any
	if err := json.Unmarshal([]byte(raw), &rawMap); err != nil {
		return extra
	}
	if v, ok := rawMap["ssl_verify"]; ok {
		switch tv := v.(type) {
		case bool:
			extra.SSLVerify = tv
		case string:
			extra.SSLVerify = tv == "1" || strings.EqualFold(tv, "true")
		case float64:
			extra.SSLVerify = tv != 0
		}
	}
	if v, ok := rawMap["method"].(string); ok && v != "" {
		extra.Method = strings.ToUpper(v)
	}
	if v, ok := rawMap["data"].(string); ok {
		extra.Data = v
	}
	if v, ok := rawMap["headers"].([]any); ok {
		for _, h := range v {
			if hs, ok := h.(string); ok && strings.TrimSpace(hs) != "" {
				extra.Headers = append(extra.Headers, strings.TrimSpace(hs))
			}
		}
	}
	if v, ok := rawMap["hide_sensitive"]; ok {
		switch tv := v.(type) {
		case bool:
			extra.HideSensitive = tv
		case string:
			extra.HideSensitive = tv == "1" || strings.EqualFold(tv, "true")
		case float64:
			extra.HideSensitive = tv != 0
		}
	}
	return extra
}

// CreateService inserts a new service into the database.
func (s *Store) CreateService(svc *model.Service) error {
	extraJSON, err := json.Marshal(svc.Extra)
	if err != nil {
		return err
	}
	var statusArg any
	if svc.Status != nil {
		statusArg = *svc.Status
	}
	res, err := s.DB.Exec(
		"INSERT INTO `services` (`name`, `description`, `type`, `host`, `port`, `failure`, `status`, `response`, `extra`, `sort`) VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?, ?)",
		svc.Name, svc.Description, svc.Type, svc.Host, svc.Port, statusArg, svc.Response, string(extraJSON), svc.Sort,
	)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		svc.ID = id
	}
	return nil
}

// UpdateService updates an existing service.
func (s *Store) UpdateService(svc *model.Service) error {
	extraJSON, err := json.Marshal(svc.Extra)
	if err != nil {
		return err
	}
	var statusArg any
	if svc.Status != nil {
		statusArg = *svc.Status
	}
	_, err = s.DB.Exec(
		"UPDATE `services` SET `name` = ?, `description` = ?, `type` = ?, `host` = ?, `port` = ?, `status` = ?, `response` = ?, `extra` = ? WHERE `id` = ?",
		svc.Name, svc.Description, svc.Type, svc.Host, svc.Port, statusArg, svc.Response, string(extraJSON), svc.ID,
	)
	return err
}

// DeleteService removes a service and its status history.
func (s *Store) DeleteService(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.Exec("DELETE FROM `services` WHERE `id` = ?", id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM `status` WHERE `service` = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateServiceSort updates the display order of services.
func (s *Store) UpdateServiceSort(ids []int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	stmt, err := tx.Prepare("UPDATE `services` SET `sort` = ? WHERE `id` = ?")
	if err != nil {
		return err
	}
	defer stmt.Close()

	for idx, id := range ids {
		if _, err = stmt.Exec(idx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// IncrementServiceFailure atomically increments failure count and returns the new value.
func (s *Store) IncrementServiceFailure(id int64) (int, error) {
	if _, err := s.DB.Exec("UPDATE `services` SET `failure` = COALESCE(`failure`, 0) + 1 WHERE `id` = ?", id); err != nil {
		return 0, err
	}
	var failure int
	err := s.DB.QueryRow("SELECT COALESCE(`failure`, 0) FROM `services` WHERE `id` = ?", id).Scan(&failure)
	return failure, err
}

// ResetServiceFailure resets failure count to 0.
func (s *Store) ResetServiceFailure(id int64) error {
	_, err := s.DB.Exec("UPDATE `services` SET `failure` = 0 WHERE `id` = ?", id)
	return err
}

// GetDayStatus returns the status row for a given service and date (YYYY.MM.DD).
func (s *Store) GetDayStatus(serviceID int64, date string) (*model.DayStatus, error) {
	var ds model.DayStatus
	var incidentRaw sql.NullString
	err := s.DB.QueryRow(
		"SELECT `id`, `service`, `date`, `status`, `incident` FROM `status` WHERE `service` = ? AND `date` = ?",
		serviceID, date,
	).Scan(&ds.ID, &ds.Service, &ds.Date, &ds.Status, &incidentRaw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ds.Incident = parseStatusIncidents(incidentRaw.String)
	return &ds, nil
}

// GetEarliestRecordDate returns the earliest YYYY.MM.DD date present in `status` or `incidents`.
func (s *Store) GetEarliestRecordDate() (string, error) {
	var earliest string
	var minStatus, minInc sql.NullString
	if err := s.DB.QueryRow("SELECT MIN(`date`) FROM `status`").Scan(&minStatus); err != nil {
		return "", err
	}
	if err := s.DB.QueryRow("SELECT MIN(`date`) FROM `incidents`").Scan(&minInc); err != nil {
		return "", err
	}
	if minStatus.Valid && minStatus.String != "" {
		earliest = minStatus.String
	}
	if minInc.Valid && minInc.String != "" {
		if earliest == "" || minInc.String < earliest {
			earliest = minInc.String
		}
	}
	return earliest, nil
}

// GetRecentStatusSince returns status rows for all services on or after startDate (YYYY.MM.DD).
func (s *Store) GetRecentStatusSince(startDate string) ([]model.DayStatus, error) {
	rows, err := s.DB.Query(
		"SELECT `id`, `service`, `date`, `status`, `incident` FROM `status` WHERE `date` >= ? ORDER BY `date` ASC, `id` ASC",
		startDate,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.DayStatus
	for rows.Next() {
		var ds model.DayStatus
		var incidentRaw sql.NullString
		if err := rows.Scan(&ds.ID, &ds.Service, &ds.Date, &ds.Status, &incidentRaw); err != nil {
			return nil, err
		}
		ds.Incident = parseStatusIncidents(incidentRaw.String)
		list = append(list, ds)
	}
	return list, rows.Err()
}

// GetStatusInDateRange returns status rows for all services within [startDate, endDate] inclusive.
func (s *Store) GetStatusInDateRange(startDate, endDate string) ([]model.DayStatus, error) {
	rows, err := s.DB.Query(
		"SELECT `id`, `service`, `date`, `status`, `incident` FROM `status` WHERE `date` >= ? AND `date` <= ? ORDER BY `date` ASC, `id` ASC",
		startDate, endDate,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.DayStatus
	for rows.Next() {
		var ds model.DayStatus
		var incidentRaw sql.NullString
		if err := rows.Scan(&ds.ID, &ds.Service, &ds.Date, &ds.Status, &incidentRaw); err != nil {
			return nil, err
		}
		ds.Incident = parseStatusIncidents(incidentRaw.String)
		list = append(list, ds)
	}
	return list, rows.Err()
}

// UpsertDayStatus inserts or updates a daily status record.
func (s *Store) UpsertDayStatus(serviceID int64, date, status string, incidents []model.StatusIncident) error {
	if incidents == nil {
		incidents = []model.StatusIncident{}
	}
	incJSON, err := json.Marshal(incidents)
	if err != nil {
		return err
	}

	existing, err := s.GetDayStatus(serviceID, date)
	if err != nil {
		return err
	}
	if existing == nil {
		_, err = s.DB.Exec(
			"INSERT INTO `status` (`service`, `date`, `status`, `incident`) VALUES (?, ?, ?, ?)",
			serviceID, date, status, string(incJSON),
		)
		return err
	}
	_, err = s.DB.Exec(
		"UPDATE `status` SET `status` = ?, `incident` = ? WHERE `id` = ?",
		status, string(incJSON), existing.ID,
	)
	return err
}

// ClosePreviousOpenIncidents closes any unclosed incident intervals on days strictly before `beforeDate`
// by setting their End timestamp to 23:59:59 of that respective day.
func (s *Store) ClosePreviousOpenIncidents(serviceID int64, beforeDate string) error {
	rows, err := s.DB.Query(
		"SELECT `id`, `date`, COALESCE(`incident`, '') FROM `status` WHERE `service` = ? AND `date` < ? ORDER BY `date` DESC LIMIT 14",
		serviceID, beforeDate,
	)
	if err != nil {
		return err
	}
	type pendingRow struct {
		id        int64
		date      string
		incidents []model.StatusIncident
	}
	var toUpdate []pendingRow
	for rows.Next() {
		var id int64
		var d, raw string
		if err := rows.Scan(&id, &d, &raw); err != nil {
			_ = rows.Close()
			return err
		}
		incidents := parseStatusIncidents(raw)
		changed := false
		parsedDay, parseErr := time.ParseInLocation("2006.01.02", d, time.Local)
		if parseErr != nil {
			continue
		}
		dayEnd := parsedDay.Add(24*time.Hour - time.Second).Unix()
		for i := range incidents {
			if incidents[i].End == nil {
				endTs := dayEnd
				if endTs < incidents[i].Start {
					endTs = incidents[i].Start
				}
				incidents[i].End = &endTs
				changed = true
			}
		}
		if changed {
			toUpdate = append(toUpdate, pendingRow{id: id, date: d, incidents: incidents})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	for _, item := range toUpdate {
		b, err := json.Marshal(item.incidents)
		if err != nil {
			continue
		}
		if _, err := s.DB.Exec("UPDATE `status` SET `incident` = ? WHERE `id` = ?", string(b), item.id); err != nil {
			return err
		}
	}
	return nil
}

func parseStatusIncidents(raw string) []model.StatusIncident {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []model.StatusIncident{}
	}
	var list []model.StatusIncident
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []model.StatusIncident{}
	}
	return list
}

// GetIncidentsPage returns paginated incident records ordered by date descending.
func (s *Store) GetIncidentsPage(page, pageSize int) ([]model.IncidentRecord, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	var total int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM `incidents`").Scan(&total); err != nil {
		return nil, 0, err
	}
	pages := (total + pageSize - 1) / pageSize
	offset := (page - 1) * pageSize

	rows, err := s.DB.Query("SELECT `date`, COALESCE(`incident`, ''), COALESCE(`user`, '') FROM `incidents` ORDER BY `date` DESC LIMIT ? OFFSET ?", pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []model.IncidentRecord
	for rows.Next() {
		var rec model.IncidentRecord
		if err := rows.Scan(&rec.Date, &rec.Incident, &rec.User); err != nil {
			return nil, 0, err
		}
		list = append(list, rec)
	}
	return list, pages, rows.Err()
}

// GetIncidentsByDates fetches incident records for a specific list of dates.
func (s *Store) GetIncidentsByDates(dates []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(dates) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(dates))
	args := make([]any, len(dates))
	for i, d := range dates {
		placeholders[i] = "?"
		args[i] = d
	}
	query := fmt.Sprintf("SELECT `date`, COALESCE(`incident`, '') FROM `incidents` WHERE `date` IN (%s)", strings.Join(placeholders, ","))
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d, inc string
		if err := rows.Scan(&d, &inc); err != nil {
			return nil, err
		}
		result[d] = inc
	}
	return result, rows.Err()
}

// ServiceAutoIncident represents an automated monitoring incident enriched with service name.
type ServiceAutoIncident struct {
	ServiceID     int64  `json:"service_id"`
	ServiceName   string `json:"service_name"`
	ServiceHost   string `json:"-"`
	HideSensitive bool   `json:"-"`
	Date          string `json:"date"`
	Start         int64  `json:"start"`
	End           *int64 `json:"end"`
	Status        string `json:"status"`
	Reason        string `json:"reason"`
}

// GetEventDates returns all unique dates (descending) that have either a non-empty manual incident
// or at least one automated monitoring incident.
func (s *Store) GetEventDates() ([]string, error) {
	dateSet := make(map[string]struct{})

	rows, err := s.DB.Query("SELECT `date`, COALESCE(`incident`, '') FROM `incidents`")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d, inc string
		if err := rows.Scan(&d, &inc); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if strings.TrimSpace(inc) != "" {
			dateSet[d] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	sRows, err := s.DB.Query("SELECT `date`, COALESCE(`incident`, '') FROM `status` WHERE `incident` IS NOT NULL AND `incident` != '' AND `incident` != '[]'")
	if err != nil {
		return nil, err
	}
	for sRows.Next() {
		var d, raw string
		if err := sRows.Scan(&d, &raw); err != nil {
			_ = sRows.Close()
			return nil, err
		}
		if d == "" {
			continue
		}
		if _, exists := dateSet[d]; exists {
			continue
		}
		for _, inc := range parseStatusIncidents(raw) {
			if inc.Status != "normal" {
				dateSet[d] = struct{}{}
				break
			}
		}
	}
	if err := sRows.Err(); err != nil {
		_ = sRows.Close()
		return nil, err
	}
	_ = sRows.Close()

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	// Sort descending (YYYY.MM.DD lexicographical order matches chronological order)
	for i := 0; i < len(dates); i++ {
		for j := i + 1; j < len(dates); j++ {
			if dates[j] > dates[i] {
				dates[i], dates[j] = dates[j], dates[i]
			}
		}
	}
	return dates, nil
}

// GetAutoIncidentsByDates fetches automated monitoring incidents for the given dates, joined with service names.
func (s *Store) GetAutoIncidentsByDates(dates []string) (map[string][]ServiceAutoIncident, error) {
	result := make(map[string][]ServiceAutoIncident)
	if len(dates) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(dates))
	args := make([]any, len(dates))
	for i, d := range dates {
		placeholders[i] = "?"
		args[i] = d
	}
	query := fmt.Sprintf(
		"SELECT st.`service`, COALESCE(sv.`name`, ''), COALESCE(sv.`host`, ''), COALESCE(sv.`extra`, ''), st.`date`, COALESCE(st.`incident`, '') FROM `status` st LEFT JOIN `services` sv ON st.`service` = sv.`id` WHERE st.`date` IN (%s) ORDER BY st.`id` ASC",
		strings.Join(placeholders, ","),
	)
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var svcID int64
		var svcName, svcHost, svcExtraRaw, d, raw string
		if err := rows.Scan(&svcID, &svcName, &svcHost, &svcExtraRaw, &d, &raw); err != nil {
			return nil, err
		}
		if svcName == "" {
			svcName = fmt.Sprintf("#%d", svcID)
		}
		extra := parseExtra(svcExtraRaw)
		for _, inc := range parseStatusIncidents(raw) {
			if inc.Status == "normal" {
				continue
			}
			result[d] = append(result[d], ServiceAutoIncident{
				ServiceID:     svcID,
				ServiceName:   svcName,
				ServiceHost:   svcHost,
				HideSensitive: extra.HideSensitive,
				Date:          d,
				Start:         inc.Start,
				End:           inc.End,
				Status:        inc.Status,
				Reason:        inc.Reason,
			})
		}
	}
	return result, rows.Err()
}

// GetIncidentByDate returns a single incident record by date.
func (s *Store) GetIncidentByDate(date string) (*model.IncidentRecord, error) {
	var rec model.IncidentRecord
	err := s.DB.QueryRow("SELECT `date`, COALESCE(`incident`, ''), COALESCE(`user`, '') FROM `incidents` WHERE `date` = ?", date).
		Scan(&rec.Date, &rec.Incident, &rec.User)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// UpsertIncident creates or updates an incident entry for the specified date.
func (s *Store) UpsertIncident(date, incident, username string) error {
	existing, err := s.GetIncidentByDate(date)
	if err != nil {
		return err
	}
	if existing == nil {
		_, err = s.DB.Exec("INSERT INTO `incidents` (`date`, `incident`, `user`) VALUES (?, ?, ?)", date, incident, username)
		return err
	}
	_, err = s.DB.Exec("UPDATE `incidents` SET `incident` = ?, `user` = ? WHERE `date` = ?", incident, username, date)
	return err
}

// GetUserByUsernameOrEmail finds a user by username or email.
func (s *Store) GetUserByUsernameOrEmail(identifier string) (*model.User, error) {
	var u model.User
	var salt sql.NullString
	err := s.DB.QueryRow(
		"SELECT `id`, `username`, `password`, `email`, `salt` FROM `users` WHERE `username` = ? OR `email` = ? LIMIT 1",
		identifier, identifier,
	).Scan(&u.ID, &u.Username, &u.Password, &u.Email, &salt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Salt = salt.String
	return &u, nil
}

// GetUserByUsername finds a user by exact username.
func (s *Store) GetUserByUsername(username string) (*model.User, error) {
	var u model.User
	var salt sql.NullString
	err := s.DB.QueryRow(
		"SELECT `id`, `username`, `password`, `email`, `salt` FROM `users` WHERE `username` = ?",
		username,
	).Scan(&u.ID, &u.Username, &u.Password, &u.Email, &salt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Salt = salt.String
	return &u, nil
}

// GetUserByEmail finds a user by exact email.
func (s *Store) GetUserByEmail(email string) (*model.User, error) {
	var u model.User
	var salt sql.NullString
	err := s.DB.QueryRow(
		"SELECT `id`, `username`, `password`, `email`, `salt` FROM `users` WHERE `email` = ?",
		email,
	).Scan(&u.ID, &u.Username, &u.Password, &u.Email, &salt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Salt = salt.String
	return &u, nil
}

// CreateUser inserts a new user.
func (s *Store) CreateUser(username, email, passwordHash, salt string) error {
	_, err := s.DB.Exec(
		"INSERT INTO `users` (`username`, `email`, `password`, `salt`) VALUES (?, ?, ?, ?)",
		username, email, passwordHash, salt,
	)
	return err
}

// UpdateUserPassword updates a user's password hash and salt.
func (s *Store) UpdateUserPassword(username, passwordHash, salt string) error {
	_, err := s.DB.Exec(
		"UPDATE `users` SET `password` = ?, `salt` = ? WHERE `username` = ?",
		passwordHash, salt, username,
	)
	return err
}

// GetAllUsers returns all users (for notification emails).
func (s *Store) GetAllUsers() ([]model.User, error) {
	rows, err := s.DB.Query("SELECT `id`, `username`, `email` FROM `users`")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Username, &u.Email); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// Subscription represents an email subscriber with optional service ID filtering.
type Subscription struct {
	ID        int64
	Email     string
	Services  []int64
	Token     string
	CreatedAt int64
}

// UpsertSubscription creates or updates an email subscription.
func (s *Store) UpsertSubscription(email string, serviceIDs []int64, token string) error {
	if serviceIDs == nil {
		serviceIDs = []int64{}
	}
	svcJSON, err := json.Marshal(serviceIDs)
	if err != nil {
		return err
	}
	var existingID int64
	err = s.DB.QueryRow("SELECT `id` FROM `subscriptions` WHERE `email` = ?", email).Scan(&existingID)
	if err == sql.ErrNoRows {
		_, err = s.DB.Exec(
			"INSERT INTO `subscriptions` (`email`, `services`, `token`, `created_at`) VALUES (?, ?, ?, ?)",
			email, string(svcJSON), token, time.Now().Unix(),
		)
		return err
	}
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(
		"UPDATE `subscriptions` SET `services` = ?, `token` = ? WHERE `id` = ?",
		string(svcJSON), token, existingID,
	)
	return err
}

// DeleteSubscriptionByToken removes a subscription by its unsubscribe token.
func (s *Store) DeleteSubscriptionByToken(token string) (bool, error) {
	res, err := s.DB.Exec("DELETE FROM `subscriptions` WHERE `token` = ?", token)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// GetSubscriptionsForService returns all subscribers subscribed to all services or the specific serviceID.
func (s *Store) GetSubscriptionsForService(serviceID int64) ([]Subscription, error) {
	rows, err := s.DB.Query("SELECT `id`, `email`, COALESCE(`services`, '[]'), `token`, `created_at` FROM `subscriptions`")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var matched []Subscription
	for rows.Next() {
		var sub Subscription
		var rawSvc string
		if err := rows.Scan(&sub.ID, &sub.Email, &rawSvc, &sub.Token, &sub.CreatedAt); err != nil {
			return nil, err
		}
		var ids []int64
		_ = json.Unmarshal([]byte(rawSvc), &ids)
		sub.Services = ids
		if len(ids) == 0 {
			matched = append(matched, sub)
			continue
		}
		for _, id := range ids {
			if id == serviceID {
				matched = append(matched, sub)
				break
			}
		}
	}
	return matched, rows.Err()
}
