package model

// ServiceExtra stores probe options serialized as JSON in `services.extra`.
type ServiceExtra struct {
	SSLVerify     bool     `json:"ssl_verify"`
	Method        string   `json:"method"`
	Data          string   `json:"data"`
	Headers       []string `json:"headers"`
	HideSensitive bool     `json:"hide_sensitive"`
}

// Service represents a monitored service in the `services` table.
type Service struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Type        string       `json:"type"`
	Host        string       `json:"host"`
	Port        int          `json:"port"`
	Failure     int          `json:"failure"`
	Status      *int         `json:"status"`
	Response    string       `json:"response"`
	Extra       ServiceExtra `json:"extra"`
	Sort        int          `json:"sort"`
}

// StatusIncident represents a single downtime/degradation interval within a day.
type StatusIncident struct {
	Start  int64  `json:"start"`
	End    *int64 `json:"end"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// DayStatus represents one day of status history for a service.
type DayStatus struct {
	ID       int64            `json:"id,omitempty"`
	Service  int64            `json:"service,omitempty"`
	Date     string           `json:"date"`
	Status   string           `json:"status"`
	Incident []StatusIncident `json:"incident"`
}

// ServiceLog is the public API shape for GET /api/logs.
type ServiceLog struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Sort        int         `json:"sort"`
	Data        []DayStatus `json:"data"`
}

// IncidentRecord represents a manual announcement/incident entry for a date.
type IncidentRecord struct {
	Date     string `json:"date"`
	Incident string `json:"incident"`
	User     string `json:"user,omitempty"`
}

// User represents an administrator account.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Password string `json:"-"`
	Email    string `json:"email"`
	Salt     string `json:"-"`
}
