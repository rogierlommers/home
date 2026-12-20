package service

import (
	"log/slog"
	"net/http"
	"time"

	"home/internal/config"
	"home/internal/docker"
	"home/internal/mailer"
	"home/internal/repository"
)

// Service contains application use-cases.
type Service struct {
	store       repository.Store
	mailer      mailer.Sender
	mailQueue   chan mailTask
	done        chan struct{}
	cfg         config.Config
	httpClient  *http.Client
	docker      *docker.Client
	rates       rateTracker
	dockerCache dockerCache
}

type mailTask struct {
	msg mailer.Message
}

func New(store repository.Store, sender mailer.Sender, cfg config.Config) *Service {
	if cfg.StorageDownloadHistoryLimit <= 0 {
		cfg.StorageDownloadHistoryLimit = 1000
	}
	if sender == nil {
		sender = mailer.DisabledSender{}
	}

	// config.Load validates DOCKER_HOST; this only guards hand-built configs.
	dockerClient, err := docker.New(cfg.DockerHost)
	if err != nil {
		slog.Warn("invalid docker host, using the default socket", "error", err)
		dockerClient, _ = docker.New(docker.DefaultHost)
	}

	return &Service{
		store:      store,
		mailer:     sender,
		mailQueue:  make(chan mailTask, 100), // buffered queue for up to 100 pending emails
		done:       make(chan struct{}),
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		docker:     dockerClient,
	}
}

// Close gracefully shuts down all sevices, including background workers and the data store.
func (s *Service) Close() {
	close(s.done)
	close(s.mailQueue)

	if closer, ok := s.store.(interface{ Close() error }); ok {
		if err := closer.Close(); err != nil {
			slog.Warn("failed to close store", "error", err)
		}
	}
}
