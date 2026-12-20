package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var configEnvKeys = []string{
	"HTTP_BIND_ADDR",
	"LOG_LEVEL",
	"SQLITE_PATH",
	"API_TOKEN",
	"TRUSTED_PROXIES",
	"STORAGE_DOWNLOAD_HISTORY_LIMIT",
	"STORAGE_DOWNLOAD_EXCLUDED_CIDRS",
	"STORAGE_UPLOAD_DIR",
	"STORAGE_MAX_UPLOAD_MB",
	"STORAGE_CLEANUP_DAYS",
	"READING_LIST_CLEANUP_DAYS",
	"MAILER_SMTP_HOST",
	"MAILER_SMTP_USERNAME",
	"MAILER_SMTP_PASSWORD",
	"MAILER_SMTP_FROM",
	"MAILER_EMAIL_PRIVATE",
	"MAILER_EMAIL_WORK",
	"INCIDENT_MANAGER_ICAL_URL",
	"INCIDENT_MANAGER_NOTIFICATION_TIME",
	"INCIDENT_MANAGER_NOTIFICATION_EMAILS",
	"SMTP_PORT",
	"ENABLE_ACCESS_LOGS",
	"DOCKER_HOST",
}

func TestLoadDefaults(t *testing.T) {
	withConfigTestEnv(t, map[string]string{}, true, func() {
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}

		if cfg.ShutdownTimeout != 10*time.Second {
			t.Fatalf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, 10*time.Second)
		}
		if cfg.ReadHeaderTimeout != 5*time.Second {
			t.Fatalf("ReadHeaderTimeout = %v, want %v", cfg.ReadHeaderTimeout, 5*time.Second)
		}
		if cfg.StorageMaxUploadMB != 100 {
			t.Fatalf("StorageMaxUploadMB = %d, want %d", cfg.StorageMaxUploadMB, 100)
		}
		if cfg.StorageCleanupDays != 30 {
			t.Fatalf("StorageCleanupDays = %d, want %d", cfg.StorageCleanupDays, 30)
		}
		if cfg.StorageDownloadHistoryLimit != 1000 || len(cfg.TrustedProxies) != 0 {
			t.Fatalf("download/proxy defaults = (%d, %v)", cfg.StorageDownloadHistoryLimit, cfg.TrustedProxies)
		}
		if len(cfg.StorageDownloadExcludedCIDRs) != 0 {
			t.Fatalf("default excluded CIDRs = %v, want none", cfg.StorageDownloadExcludedCIDRs)
		}
		if cfg.ReadingListCleanupDays != 30 {
			t.Fatalf("ReadingListCleanupDays = %d, want %d", cfg.ReadingListCleanupDays, 30)
		}
		if cfg.SMTPPort != 587 {
			t.Fatalf("SMTPPort = %d, want %d", cfg.SMTPPort, 587)
		}
		if cfg.IncidentManagerNotifyAt != "17:00" {
			t.Fatalf("IncidentManagerNotifyAt = %q, want %q", cfg.IncidentManagerNotifyAt, "17:00")
		}
		if cfg.EnableAccessLogs {
			t.Fatal("EnableAccessLogs = true, want false")
		}
		if cfg.APIToken != "" {
			t.Fatal("APIToken should be empty by default")
		}
	})
}

func TestLoadParsesOverrides(t *testing.T) {
	withConfigTestEnv(t, map[string]string{
		"HTTP_BIND_ADDR":                       "127.0.0.1:3000",
		"LOG_LEVEL":                            "debug",
		"SQLITE_PATH":                          "  /tmp/home.db  ",
		"API_TOKEN":                            "  test-external-token  ",
		"TRUSTED_PROXIES":                      " 192.0.2.10, 2001:db8::/64 ",
		"STORAGE_DOWNLOAD_HISTORY_LIMIT":       "25",
		"STORAGE_DOWNLOAD_EXCLUDED_CIDRS":      " 192.168.1.42/24, fd00::/8 ",
		"STORAGE_UPLOAD_DIR":                   "/tmp/uploads",
		"STORAGE_MAX_UPLOAD_MB":                "256",
		"STORAGE_CLEANUP_DAYS":                 "14",
		"READING_LIST_CLEANUP_DAYS":            "7",
		"MAILER_SMTP_HOST":                     "smtp.example.com",
		"MAILER_SMTP_USERNAME":                 "mailer-user",
		"MAILER_SMTP_PASSWORD":                 "mailer-pass",
		"MAILER_SMTP_FROM":                     "home@example.com",
		"MAILER_EMAIL_PRIVATE":                 "private@example.com",
		"MAILER_EMAIL_WORK":                    "work@example.com",
		"INCIDENT_MANAGER_ICAL_URL":            "https://calendar.example.com/duty.ics",
		"INCIDENT_MANAGER_NOTIFICATION_TIME":   "16:30",
		"INCIDENT_MANAGER_NOTIFICATION_EMAILS": "primary@example.com, secondary@example.com",
		"SMTP_PORT":                            "2525",
		"ENABLE_ACCESS_LOGS":                   "true",
	}, true, func() {
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}

		if cfg.HostPort != "127.0.0.1:3000" {
			t.Fatalf("HostPort = %q, want %q", cfg.HostPort, "127.0.0.1:3000")
		}
		if cfg.LogLevel != "debug" {
			t.Fatalf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
		}
		if cfg.SQLitePath != "/tmp/home.db" {
			t.Fatalf("SQLitePath = %q, want %q", cfg.SQLitePath, "/tmp/home.db")
		}
		if cfg.APIToken != "test-external-token" {
			t.Fatal("APIToken override was not loaded and trimmed")
		}
		if cfg.StorageDownloadHistoryLimit != 25 || len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[0] != "192.0.2.10" || cfg.TrustedProxies[1] != "2001:db8::/64" {
			t.Fatalf("download/proxy settings = (%d, %v)", cfg.StorageDownloadHistoryLimit, cfg.TrustedProxies)
		}
		if cfg.StorageUploadDir != "/tmp/uploads" {
			t.Fatalf("StorageUploadDir = %q, want %q", cfg.StorageUploadDir, "/tmp/uploads")
		}
		if len(cfg.StorageDownloadExcludedCIDRs) != 2 || cfg.StorageDownloadExcludedCIDRs[0].String() != "192.168.1.0/24" || cfg.StorageDownloadExcludedCIDRs[1].String() != "fd00::/8" {
			t.Fatalf("excluded CIDRs = %v", cfg.StorageDownloadExcludedCIDRs)
		}
		if cfg.StorageMaxUploadMB != 256 {
			t.Fatalf("StorageMaxUploadMB = %d, want %d", cfg.StorageMaxUploadMB, 256)
		}
		if cfg.StorageCleanupDays != 14 {
			t.Fatalf("StorageCleanupDays = %d, want %d", cfg.StorageCleanupDays, 14)
		}
		if cfg.ReadingListCleanupDays != 7 {
			t.Fatalf("ReadingListCleanupDays = %d, want %d", cfg.ReadingListCleanupDays, 7)
		}
		if cfg.SMTPHost != "smtp.example.com" || cfg.SMTPFrom != "home@example.com" {
			t.Fatalf("SMTP settings = (%q, %q), want (%q, %q)", cfg.SMTPHost, cfg.SMTPFrom, "smtp.example.com", "home@example.com")
		}
		if cfg.SMTPPort != 2525 {
			t.Fatalf("SMTPPort = %d, want %d", cfg.SMTPPort, 2525)
		}
		if cfg.IncidentManagerICALURL != "https://calendar.example.com/duty.ics" || cfg.IncidentManagerNotifyAt != "16:30" {
			t.Fatalf("incident manager settings = (%q, %q)", cfg.IncidentManagerICALURL, cfg.IncidentManagerNotifyAt)
		}
		if len(cfg.IncidentManagerEmails) != 2 || cfg.IncidentManagerEmails[0] != "primary@example.com" || cfg.IncidentManagerEmails[1] != "secondary@example.com" {
			t.Fatalf("IncidentManagerEmails = %v", cfg.IncidentManagerEmails)
		}
		if !cfg.EnableAccessLogs {
			t.Fatal("EnableAccessLogs = false, want true")
		}
	})
}

func TestLoadWorksWhenDotEnvMissing(t *testing.T) {
	withConfigTestEnv(t, map[string]string{}, false, func() {
		if _, err := Load(); err != nil {
			t.Fatalf("environment-only configuration must work: %v", err)
		}
	})
}

func TestLoadIgnoresRemovedBankingSettings(t *testing.T) {
	withConfigTestEnv(t, map[string]string{
		"ENABLE_BANKING_APPLICATION_ID":   "obsolete-app",
		"ENABLE_BANKING_PRIVATE_KEY_PATH": "/nonexistent/key.pem",
		"ENABLE_BANKING_CALLBACK_URL":     "not-a-url",
		"ENABLE_BANKING_CACHE_MINUTES":    "not-a-duration",
		"DATA_PROTECTION_EMAIL":           "not-an-email",
	}, true, func() {
		if _, err := Load(); err != nil {
			t.Fatalf("obsolete banking configuration should be ignored: %v", err)
		}
	})
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "invalid smtp port", env: map[string]string{"SMTP_PORT": "abc"}},
		{name: "non-positive smtp port", env: map[string]string{"SMTP_PORT": "0"}},
		{name: "invalid upload size", env: map[string]string{"STORAGE_MAX_UPLOAD_MB": "abc"}},
		{name: "non-positive upload size", env: map[string]string{"STORAGE_MAX_UPLOAD_MB": "0"}},
		{name: "invalid storage cleanup", env: map[string]string{"STORAGE_CLEANUP_DAYS": "-1"}},
		{name: "invalid reading list cleanup", env: map[string]string{"READING_LIST_CLEANUP_DAYS": "-1"}},
		{name: "invalid access logs", env: map[string]string{"ENABLE_ACCESS_LOGS": "maybe"}},
		{name: "invalid history limit", env: map[string]string{"STORAGE_DOWNLOAD_HISTORY_LIMIT": "abc"}},
		{name: "zero history limit", env: map[string]string{"STORAGE_DOWNLOAD_HISTORY_LIMIT": "0"}},
		{name: "negative history limit", env: map[string]string{"STORAGE_DOWNLOAD_HISTORY_LIMIT": "-1"}},
		{name: "invalid trusted proxy", env: map[string]string{"TRUSTED_PROXIES": "caddy.example.com"}},
		{name: "invalid trusted CIDR", env: map[string]string{"TRUSTED_PROXIES": "192.0.2.0/99"}},
		{name: "empty trusted proxy entry", env: map[string]string{"TRUSTED_PROXIES": "192.0.2.10,"}},
		{name: "invalid excluded CIDR", env: map[string]string{"STORAGE_DOWNLOAD_EXCLUDED_CIDRS": "192.168.1.0/33"}},
		{name: "bare excluded IP", env: map[string]string{"STORAGE_DOWNLOAD_EXCLUDED_CIDRS": "192.168.1.1"}},
		{name: "invalid excluded IPv6 CIDR", env: map[string]string{"STORAGE_DOWNLOAD_EXCLUDED_CIDRS": "fd00::/129"}},
		{name: "empty excluded CIDR entry", env: map[string]string{"STORAGE_DOWNLOAD_EXCLUDED_CIDRS": "192.168.1.0/24,"}},
		{name: "invalid incident notification time", env: map[string]string{"INCIDENT_MANAGER_ICAL_URL": "https://example.com/duty.ics", "INCIDENT_MANAGER_NOTIFICATION_EMAILS": "work@example.com", "INCIDENT_MANAGER_NOTIFICATION_TIME": "25:00"}},
		{name: "missing incident recipient", env: map[string]string{"INCIDENT_MANAGER_ICAL_URL": "https://example.com/duty.ics"}},
		{name: "invalid incident feed URL", env: map[string]string{"INCIDENT_MANAGER_ICAL_URL": "file:///tmp/duty.ics", "INCIDENT_MANAGER_NOTIFICATION_EMAILS": "work@example.com"}},
		{name: "invalid incident recipient", env: map[string]string{"INCIDENT_MANAGER_ICAL_URL": "https://example.com/duty.ics", "INCIDENT_MANAGER_NOTIFICATION_EMAILS": "valid@example.com, not-an-email"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withConfigTestEnv(t, tt.env, true, func() {
				if _, err := Load(); err == nil {
					t.Fatal("Load() error = nil, want error")
				}
			})
		})
	}
}

func withConfigTestEnv(t *testing.T, env map[string]string, createDotEnv bool, fn func()) {
	t.Helper()

	for _, key := range configEnvKeys {
		t.Setenv(key, "")
	}
	for key, value := range env {
		t.Setenv(key, value)
	}

	dir := t.TempDir()
	if createDotEnv {
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("\n"), 0o644); err != nil {
			t.Fatalf("WriteFile(.env) error = %v", err)
		}
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir(%q) error = %v", dir, err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatalf("restore working directory: %v", err)
		}
	})

	fn()
}

func TestLoadDockerHost(t *testing.T) {
	withConfigTestEnv(t, map[string]string{}, true, func() {
		cfg, err := Load()
		if err != nil || cfg.DockerHost != "unix:///var/run/docker.sock" {
			t.Fatalf("default DockerHost = %q, err = %v", cfg.DockerHost, err)
		}
	})
	withConfigTestEnv(t, map[string]string{"DOCKER_HOST": " tcp://socket-proxy:2375 "}, true, func() {
		cfg, err := Load()
		if err != nil || cfg.DockerHost != "tcp://socket-proxy:2375" {
			t.Fatalf("DockerHost = %q, err = %v", cfg.DockerHost, err)
		}
	})
	withConfigTestEnv(t, map[string]string{"DOCKER_HOST": "ssh://host"}, true, func() {
		if _, err := Load(); err == nil {
			t.Fatal("Load() with an unsupported DOCKER_HOST scheme succeeded")
		}
	})
}
