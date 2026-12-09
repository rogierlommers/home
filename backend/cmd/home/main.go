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
	"home/internal/config"
	"home/internal/server"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"
)

var appBuildTime = "<< replaced during build >>"

func main() {

	cfg, err := config.Load()
	if err != nil {
		logrus.Fatalf("failed to load config: %v", err)
	}
	if cfg.LogLevel != "" {
		level, err := logrus.ParseLevel(cfg.LogLevel)
		if err != nil {
			logrus.Fatalf("invalid LOG_LEVEL: %v", err)
		}
		logrus.SetLevel(level)
	}

	// get a configured HTTP server instance
	ctx, err := server.NewHTTPServer(cfg, appBuildTime)
	if err != nil {
		logrus.Fatalf("failed to initialize HTTP server: %v", err)
	}
	defer ctx.Service.Close()

	// set up graceful shutdown on SIGINT/SIGTERM
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh

		logrus.Infof("received signal %s, shutting down", sig)

		c, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		// attempt graceful shutdown with timeout
		if err := ctx.Server.Shutdown(c); err != nil {
			logrus.Infof("graceful shutdown failed: %v", err)
		}
	}()

	// run the server
	logrus.Infof("home listening on http://%s (build %s)", cfg.HostPort, appBuildTime)
	if err := ctx.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logrus.Fatalf("server error: %v", err)
	}

	// wait for shutdown to complete
	<-shutdownDone
	logrus.Infof("server stopped")
}
