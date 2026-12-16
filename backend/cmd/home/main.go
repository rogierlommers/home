// @title home API
// @version 0.1.0
// @description API documentation generated from handler annotations.
// @description Dashboard routes trust the upstream VoidAuth ingress; /api/external routes require API_TOKEN.
// @securityDefinitions.apikey ExternalBearerAuth
// @in header
// @name Authorization
// @description Send Bearer followed by the configured API_TOKEN.
// @securityDefinitions.apikey ExternalQueryToken
// @in query
// @name token
// @description API_TOKEN query alternative for the external RSS route only. Prefer the Bearer header.
// @BasePath /
package main

import (
	"context"
	"fmt"
	"home/internal/config"
	"home/internal/server"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

var appBuildTime = "<< replaced during build >>"

func main() {

	logLevel := new(slog.LevelVar)
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel})))

	cfg, err := config.Load()
	if err != nil {
		fatal("failed to load config", err)
	}
	if cfg.LogLevel != "" {
		level, err := parseLogLevel(cfg.LogLevel)
		if err != nil {
			fatal("invalid LOG_LEVEL", err)
		}
		logLevel.Set(level)
	}

	// get a configured HTTP server instance
	ctx, err := server.NewHTTPServer(cfg, appBuildTime)
	if err != nil {
		fatal("failed to initialize HTTP server", err)
	}
	defer ctx.Service.Close()

	// set up graceful shutdown on SIGINT/SIGTERM
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh

		slog.Info("received signal, shutting down", "signal", sig.String())

		c, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		// attempt graceful shutdown with timeout
		if err := ctx.Server.Shutdown(c); err != nil {
			slog.Warn("graceful shutdown failed", "error", err)
		}
	}()

	// run the server
	slog.Info("home listening", "url", "http://"+cfg.HostPort, "build", appBuildTime)
	if err := ctx.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fatal("server error", err)
	}

	// wait for shutdown to complete
	<-shutdownDone
	slog.Info("server stopped")
}

// fatal logs err at error level and exits the process.
func fatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}

// parseLogLevel accepts slog level names plus the logrus-only names
// (trace, warning, fatal, panic) so existing LOG_LEVEL values keep working.
func parseLogLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "trace":
		return slog.LevelDebug, nil
	case "warning":
		return slog.LevelWarn, nil
	case "fatal", "panic":
		return slog.LevelError, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(s)); err != nil {
		return 0, fmt.Errorf("unknown log level %q", s)
	}
	return level, nil
}
