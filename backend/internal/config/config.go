package config

import (
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"home/internal/docker"

	"github.com/joho/godotenv"
)

const (
	defaultShutdownTimeout   = 10 * time.Second
	defaultReadHeaderTimeout = 5 * time.Second
)

// Config contains runtime settings sourced from environment variables.
type Config struct {
	HostPort                     string
	ShutdownTimeout              time.Duration
	ReadHeaderTimeout            time.Duration
	EnableAccessLogs             bool
	LogLevel                     string
	SQLitePath                   string
	APIToken                     string
	TrustedProxies               []string
	StorageUploadDir             string
	StorageMaxUploadMB           int64
	StorageCleanupDays           int
	StorageDownloadHistoryLimit  int
	StorageDownloadExcludedCIDRs []net.IPNet
	ReadingListCleanupDays       int
	SMTPHost                     string
	SMTPPort                     int
	SMTPUsername                 string
	SMTPPassword                 string
	SMTPFrom                     string
	MailerEmailPrivate           string
	MailerEmailWork              string
	IncidentManagerICALURL       string
	IncidentManagerNotifyAt      string
	IncidentManagerEmails        []string
	DockerHost                   string
}

// Load reads runtime configuration from environment variables with defaults.
func Load() (Config, error) {

	// load env vars from .env file.
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("failed to load .env file: %w", err)
	}

	cfg := Config{
		// set defaults for timeouts and other settings
		ShutdownTimeout:   defaultShutdownTimeout,
		ReadHeaderTimeout: defaultReadHeaderTimeout,

		// server settings
		HostPort:         os.Getenv("HTTP_BIND_ADDR"),
		LogLevel:         os.Getenv("LOG_LEVEL"),
		SQLitePath:       os.Getenv("SQLITE_PATH"),
		APIToken:         strings.TrimSpace(os.Getenv("API_TOKEN")),
		EnableAccessLogs: false, // default to false, can be enabled with env var

		// storage settings
		StorageUploadDir:            os.Getenv("STORAGE_UPLOAD_DIR"),
		StorageMaxUploadMB:          100, // default max upload size of 100 MB
		StorageCleanupDays:          30,
		StorageDownloadHistoryLimit: 1000,
		ReadingListCleanupDays:      30,

		// mailer settings
		SMTPHost:           os.Getenv("MAILER_SMTP_HOST"),
		SMTPUsername:       os.Getenv("MAILER_SMTP_USERNAME"),
		SMTPPassword:       os.Getenv("MAILER_SMTP_PASSWORD"),
		SMTPFrom:           os.Getenv("MAILER_SMTP_FROM"),
		SMTPPort:           587,
		MailerEmailPrivate: os.Getenv("MAILER_EMAIL_PRIVATE"),
		MailerEmailWork:    os.Getenv("MAILER_EMAIL_WORK"),

		// incident-manager notification settings
		IncidentManagerICALURL:  strings.TrimSpace(os.Getenv("INCIDENT_MANAGER_ICAL_URL")),
		IncidentManagerNotifyAt: "17:00",

		// services (Docker) settings
		DockerHost: strings.TrimSpace(os.Getenv("DOCKER_HOST")),
	}
	if cfg.DockerHost == "" {
		cfg.DockerHost = docker.DefaultHost
	}
	if _, err := docker.New(cfg.DockerHost); err != nil {
		return Config{}, fmt.Errorf("invalid DOCKER_HOST: %w", err)
	}
	if cfg.HostPort == "" {
		cfg.HostPort = "0.0.0.0:3000"
	}
	if cfg.SQLitePath == "" {
		cfg.SQLitePath = "home.db"
	}
	if raw := strings.TrimSpace(os.Getenv("INCIDENT_MANAGER_NOTIFICATION_TIME")); raw != "" {
		cfg.IncidentManagerNotifyAt = raw
	}
	if cfg.IncidentManagerICALURL != "" {
		feedURL, err := url.Parse(cfg.IncidentManagerICALURL)
		if err != nil || (feedURL.Scheme != "http" && feedURL.Scheme != "https") || feedURL.Host == "" {
			return Config{}, fmt.Errorf("invalid INCIDENT_MANAGER_ICAL_URL: expected an absolute HTTP or HTTPS URL")
		}
		if _, err := time.Parse("15:04", cfg.IncidentManagerNotifyAt); err != nil {
			return Config{}, fmt.Errorf("invalid INCIDENT_MANAGER_NOTIFICATION_TIME value %q: expected HH:MM", cfg.IncidentManagerNotifyAt)
		}
		rawEmails := strings.TrimSpace(os.Getenv("INCIDENT_MANAGER_NOTIFICATION_EMAILS"))
		if rawEmails == "" {
			return Config{}, fmt.Errorf("INCIDENT_MANAGER_NOTIFICATION_EMAILS is required when INCIDENT_MANAGER_ICAL_URL is configured")
		}
		addresses, err := mail.ParseAddressList(rawEmails)
		if err != nil {
			return Config{}, fmt.Errorf("invalid INCIDENT_MANAGER_NOTIFICATION_EMAILS value: %w", err)
		}
		cfg.IncidentManagerEmails = make([]string, len(addresses))
		for i, address := range addresses {
			cfg.IncidentManagerEmails[i] = address.Address
		}
	}

	if raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); raw != "" {
		for _, value := range strings.Split(raw, ",") {
			proxy := strings.TrimSpace(value)
			if net.ParseIP(proxy) == nil {
				if _, _, err := net.ParseCIDR(proxy); err != nil {
					return Config{}, fmt.Errorf("invalid TRUSTED_PROXIES entry %q: expected IP or CIDR", proxy)
				}
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, proxy)
		}
	}

	if raw := os.Getenv("STORAGE_DOWNLOAD_HISTORY_LIMIT"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			return Config{}, fmt.Errorf("invalid STORAGE_DOWNLOAD_HISTORY_LIMIT value %q: expected a positive integer", raw)
		}
		cfg.StorageDownloadHistoryLimit = limit
	}
	if raw := strings.TrimSpace(os.Getenv("STORAGE_DOWNLOAD_EXCLUDED_CIDRS")); raw != "" {
		for _, value := range strings.Split(raw, ",") {
			cidr := strings.TrimSpace(value)
			_, network, err := net.ParseCIDR(cidr)
			if err != nil {
				return Config{}, fmt.Errorf("invalid STORAGE_DOWNLOAD_EXCLUDED_CIDRS entry %q: expected CIDR", cidr)
			}
			cfg.StorageDownloadExcludedCIDRs = append(cfg.StorageDownloadExcludedCIDRs, *network)
		}
	}

	if rawPort := os.Getenv("SMTP_PORT"); rawPort != "" {
		port, err := strconv.Atoi(rawPort)
		if err != nil || port <= 0 {
			return Config{}, fmt.Errorf("invalid SMTP_PORT value %q", rawPort)
		}
		cfg.SMTPPort = port
	}

	if rawUploadDir := os.Getenv("STORAGE_UPLOAD_DIR"); rawUploadDir != "" {
		cfg.StorageUploadDir = rawUploadDir
	}

	if rawSQLitePath := strings.TrimSpace(os.Getenv("SQLITE_PATH")); rawSQLitePath != "" {
		cfg.SQLitePath = rawSQLitePath
	}

	if rawUploadMB := os.Getenv("STORAGE_MAX_UPLOAD_MB"); rawUploadMB != "" {
		uploadMB, err := strconv.ParseInt(rawUploadMB, 10, 64)
		if err != nil || uploadMB <= 0 {
			return Config{}, fmt.Errorf("invalid STORAGE_MAX_UPLOAD_MB value %q", rawUploadMB)
		}
		cfg.StorageMaxUploadMB = uploadMB
	}

	if rawCleanupDays := os.Getenv("STORAGE_CLEANUP_DAYS"); rawCleanupDays != "" {
		cleanupDays, err := strconv.Atoi(rawCleanupDays)
		if err != nil || cleanupDays < 0 {
			return Config{}, fmt.Errorf("invalid STORAGE_CLEANUP_DAYS value %q", rawCleanupDays)
		}
		cfg.StorageCleanupDays = cleanupDays
	}

	if rawCleanupDays := os.Getenv("READING_LIST_CLEANUP_DAYS"); rawCleanupDays != "" {
		cleanupDays, err := strconv.Atoi(rawCleanupDays)
		if err != nil || cleanupDays < 0 {
			return Config{}, fmt.Errorf("invalid READING_LIST_CLEANUP_DAYS value %q", rawCleanupDays)
		}
		cfg.ReadingListCleanupDays = cleanupDays
	}

	if raw := os.Getenv("ENABLE_ACCESS_LOGS"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid ENABLE_ACCESS_LOGS value %q", raw)
		}
		cfg.EnableAccessLogs = v
	}
	return cfg, nil
}
