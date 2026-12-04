package config

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds all application configuration loaded from YAML and environment variables.
type Config struct {
	Server     ServerConfig     `yaml:"server"`
	Database   DatabaseConfig   `yaml:"database"`
	General    GeneralConfig    `yaml:"general"`
	SMTP       SMTPConfig       `yaml:"smtp"`
	Notify     NotifyConfig     `yaml:"notify"`
	Discord    DiscordConfig    `yaml:"discord"`
	Kook       KookConfig       `yaml:"kook"`
	DingTalk   DingTalkConfig   `yaml:"dingtalk"`
	WeCom      WeComConfig      `yaml:"wecom"`
	FreeMobile FreeMobileConfig `yaml:"freemobile"`
}

type ServerConfig struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	CookieSecure bool   `yaml:"cookie_secure"`
	TrustProxy   bool   `yaml:"trust_proxy"`
}

type DatabaseConfig struct {
	Type string `yaml:"type"`
	Name string `yaml:"name"`
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	User string `yaml:"user"`
	Pass string `yaml:"pass"`
}

type GeneralConfig struct {
	Locale        string `yaml:"locale"`
	Theme         string `yaml:"theme"`
	WarnFailure   int    `yaml:"warn_failure"`
	ErrFailure    int    `yaml:"err_failure"`
	TimeoutSec    int    `yaml:"timeout_sec"`
	CheckInterval int    `yaml:"check_interval"`
}

type SMTPConfig struct {
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	Mode       string `yaml:"mode"`
	VerifyCert bool   `yaml:"verify_cert"`
	User       string `yaml:"user"`
	Pass       string `yaml:"pass"`
	From       string `yaml:"from"`
}

type NotifyConfig struct {
	Email      bool `yaml:"email"`
	Kook       bool `yaml:"kook"`
	Discord    bool `yaml:"discord"`
	DingTalk   bool `yaml:"dingtalk"`
	WeCom      bool `yaml:"wecom"`
	FreeMobile bool `yaml:"freemobile"`
}

type DiscordConfig struct {
	Channel  string `yaml:"channel"`
	Token    string `yaml:"token"`
	Username string `yaml:"username"`
}

type KookConfig struct {
	Channel string `yaml:"channel"`
	Token   string `yaml:"token"`
}

type DingTalkConfig struct {
	Token  string `yaml:"token"`
	Secret string `yaml:"secret"`
}

type WeComConfig struct {
	Key string `yaml:"key"`
}

type FreeMobileConfig struct {
	User string `yaml:"user"`
	Pass string `yaml:"pass"`
}

// Default returns a Config populated with safe defaults.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Host: "0.0.0.0",
			Port: 8080,
		},
		Database: DatabaseConfig{
			Type: "sqlite",
			Name: "tinystat.db",
			Host: "127.0.0.1",
			Port: 3306,
			User: "root",
		},
		General: GeneralConfig{
			Locale:        "zh",
			Theme:         "light",
			WarnFailure:   3,
			ErrFailure:    10,
			TimeoutSec:    5,
			CheckInterval: 10,
		},
		SMTP: SMTPConfig{
			Port: 25,
		},
		Discord: DiscordConfig{
			Username: "TinyStat",
		},
	}
}

// Load reads configuration from the given YAML file (if it exists) and applies
// environment variable overrides.
func Load(path string) (*Config, error) {
	cfg := Default()

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		} else if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	}

	applyEnv(cfg)
	normalize(cfg)
	return cfg, nil
}

func applyEnv(cfg *Config) {
	overrideStr(&cfg.Server.Host, "TINYSTAT_HOST")
	overrideInt(&cfg.Server.Port, "TINYSTAT_PORT")
	overrideBool(&cfg.Server.CookieSecure, "TINYSTAT_COOKIE_SECURE")
	overrideBool(&cfg.Server.TrustProxy, "TINYSTAT_TRUST_PROXY")

	overrideStr(&cfg.Database.Type, "DB_TYPE")
	overrideStr(&cfg.Database.Host, "DB_HOST")
	overrideInt(&cfg.Database.Port, "DB_PORT")
	overrideStr(&cfg.Database.User, "DB_USER")
	overrideStr(&cfg.Database.Pass, "DB_PASS")
	overrideStr(&cfg.Database.Name, "DB_NAME")

	overrideStr(&cfg.General.Locale, "LOCALE")
	overrideStr(&cfg.General.Theme, "THEME")
	overrideInt(&cfg.General.WarnFailure, "WARN_FAILURE")
	overrideInt(&cfg.General.ErrFailure, "ERR_FAILURE")
	overrideInt(&cfg.General.TimeoutSec, "TIMEOUT_SEC")
	overrideInt(&cfg.General.CheckInterval, "CHECK_INTERVAL")

	overrideStr(&cfg.SMTP.Host, "SMTP_HOST")
	overrideInt(&cfg.SMTP.Port, "SMTP_PORT")
	overrideStr(&cfg.SMTP.Mode, "SMTP_MODE")
	overrideBool(&cfg.SMTP.VerifyCert, "SMTP_VERI")
	overrideStr(&cfg.SMTP.User, "SMTP_USER")
	overrideStr(&cfg.SMTP.Pass, "SMTP_PASS")
	overrideStr(&cfg.SMTP.From, "SMTP_FROM")

	overrideBool(&cfg.Notify.Email, "NOTIFY_EMAIL")
	overrideBool(&cfg.Notify.Kook, "NOTIFY_KOOK")
	overrideBool(&cfg.Notify.Discord, "NOTIFY_DISCORD")
	overrideBool(&cfg.Notify.DingTalk, "NOTIFY_DINGTALK")
	overrideBool(&cfg.Notify.WeCom, "NOTIFY_WECOM")
	overrideBool(&cfg.Notify.FreeMobile, "NOTIFY_FREEMOBILE")

	overrideStr(&cfg.Discord.Channel, "DISCORD_CHANNEL")
	overrideStr(&cfg.Discord.Token, "DISCORD_TOKEN")
	overrideStr(&cfg.Discord.Username, "DISCORD_USERNAME")

	overrideStr(&cfg.Kook.Channel, "KOOK_CHANNEL")
	overrideStr(&cfg.Kook.Token, "KOOK_TOKEN")

	overrideStr(&cfg.DingTalk.Token, "DINGTALK_TOKEN")
	overrideStr(&cfg.DingTalk.Secret, "DINGTALK_SECRET")

	overrideStr(&cfg.WeCom.Key, "WECOM_KEY")

	overrideStr(&cfg.FreeMobile.User, "FREEMOBILE_USER")
	overrideStr(&cfg.FreeMobile.Pass, "FREEMOBILE_PASS")
}

func normalize(cfg *Config) {
	cfg.Database.Type = strings.ToLower(strings.TrimSpace(cfg.Database.Type))
	if cfg.Database.Type != "mysql" && cfg.Database.Type != "sqlite" {
		cfg.Database.Type = "sqlite"
	}
	cfg.General.Locale = strings.ToLower(strings.TrimSpace(cfg.General.Locale))
	if cfg.General.Locale == "" {
		cfg.General.Locale = "zh"
	}
	cfg.General.Theme = strings.ToLower(strings.TrimSpace(cfg.General.Theme))
	if cfg.General.Theme != "dark" {
		cfg.General.Theme = "light"
	}
	if cfg.General.WarnFailure < 1 {
		cfg.General.WarnFailure = 1
	}
	if cfg.General.ErrFailure < cfg.General.WarnFailure {
		cfg.General.ErrFailure = cfg.General.WarnFailure
	}
	if cfg.General.TimeoutSec < 1 {
		cfg.General.TimeoutSec = 5
	}
	if cfg.General.CheckInterval < 1 {
		cfg.General.CheckInterval = 10
	}
	if cfg.Server.Port <= 0 || cfg.Server.Port > 65535 {
		cfg.Server.Port = 8080
	}
}

func overrideStr(target *string, key string) {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		*target = v
	}
}

func overrideInt(target *int, key string) {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			*target = n
		}
	}
}

func overrideBool(target *bool, key string) {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			*target = b
		}
	}
}
