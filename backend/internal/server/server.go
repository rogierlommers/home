package server

import (
	"home/internal/config"
	"home/internal/httpapi"
	"home/internal/httpmiddleware"
	"home/internal/mailer"
	"home/internal/repository"
	"home/internal/service"
	"home/web"
	"log/slog"
	"net/http"

	openapiui "github.com/PeterTakahashi/gin-openapi/openapiui"
	"github.com/gin-gonic/gin"
)

// ServerContext holds the HTTP server and service components.
type ServerContext struct {
	Server  *http.Server
	Service *service.Service
}

// NewHTTPServer builds an HTTP server configured with the project's Gin router.
func NewHTTPServer(cfg config.Config, appBuildTime string) (*ServerContext, error) {

	// set Gin to release mode for production use
	gin.SetMode(gin.ReleaseMode)

	// create a new router with logging and recovery middleware.
	router := gin.New()
	// Only configured ingress peers may supply a forwarded client IP.
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, err
	}
	router.RemoteIPHeaders = []string{"X-Forwarded-For"}

	// Access logging wraps recovery so requests that panic are logged as 500s.
	if cfg.EnableAccessLogs {
		slog.Info("access logs are enabled")
		router.Use(httpmiddleware.AccessLog(slog.Default()))
	} else {
		slog.Info("access logs are disabled")
	}
	router.Use(httpmiddleware.Recovery(slog.Default()))

	httpmiddleware.RegisterGlobal(router)

	// persistency layer
	store, err := repository.NewSQLiteStore(cfg.SQLitePath)
	if err != nil {
		return nil, err
	}

	// mailer setup, using SMTP if configured, otherwise a disabled sender
	var sender mailer.Sender = mailer.DisabledSender{}
	if cfg.SMTPHost != "" && cfg.SMTPFrom != "" {
		slog.Info("configured SMTP mailer", "host", cfg.SMTPHost, "from", cfg.SMTPFrom)
		sender = mailer.NewSMTPSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom)
	}

	// service layer
	svc := service.New(store, sender, cfg)

	// start background workers
	svc.StartMailWorker()
	svc.StartStorageCleanupWorker()
	svc.StartReadingListCleanupWorker()
	svc.StartIncidentManagerWorker()
	httpapi.RegisterPublic(router, svc, cfg)

	// API documentation endpoint
	router.GET("/docs/*any", openapiui.WrapHandler(openapiui.Config{
		SpecURL:      "/openapi.yaml",
		SpecFilePath: "./swagger-docs/swagger.yaml",
		Title:        "home API",
		Theme:        "light",
	}))

	// register API and web handlers
	httpapi.Register(router, svc, cfg)
	httpapi.RegisterExternal(router, svc, cfg)
	web.Register(router)

	return &ServerContext{
		Server: &http.Server{
			Addr:              cfg.HostPort,
			Handler:           router,
			ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		},
		Service: svc,
	}, nil
}
