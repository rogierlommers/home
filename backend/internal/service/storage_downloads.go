package service

import (
	"context"
	"fmt"
	"net"
	"time"
	"unicode/utf8"

	"home/internal/repository"
)

// StorageDownload describes a successful file response, not proof of receipt by a client.
type StorageDownload struct {
	Filename  string
	ClientIP  string
	Timestamp time.Time
	UserAgent string
}

func (s *Service) RecordStorageDownload(ctx context.Context, download StorageDownload) error {
	// Match the resolved client IP, never an unvalidated forwarding header.
	if ip := net.ParseIP(download.ClientIP); ip != nil {
		for _, network := range s.cfg.StorageDownloadExcludedCIDRs {
			if network.Contains(ip) {
				return nil
			}
		}
	}
	// Request headers are untrusted; bound retained user-agent data per entry.
	const maxUserAgentBytes = 1024
	if len(download.UserAgent) > maxUserAgentBytes {
		download.UserAgent = download.UserAgent[:maxUserAgentBytes]
		for !utf8.ValidString(download.UserAgent) && len(download.UserAgent) > 0 {
			download.UserAgent = download.UserAgent[:len(download.UserAgent)-1]
		}
	}
	if err := s.store.RecordStorageDownload(ctx, repository.StorageDownload{
		Filename: download.Filename, ClientIP: download.ClientIP,
		Timestamp: download.Timestamp.UTC(), UserAgent: download.UserAgent,
	}, s.cfg.StorageDownloadHistoryLimit); err != nil {
		return fmt.Errorf("record storage download: %w", err)
	}
	return nil
}

// StorageDownloads returns an independent snapshot, newest recorded response first.
func (s *Service) StorageDownloads(ctx context.Context) ([]StorageDownload, int, error) {
	rows, err := s.store.ListStorageDownloads(ctx, s.cfg.StorageDownloadHistoryLimit)
	if err != nil {
		return nil, s.cfg.StorageDownloadHistoryLimit, fmt.Errorf("list storage downloads: %w", err)
	}
	entries := make([]StorageDownload, len(rows))
	for i, row := range rows {
		entries[i] = StorageDownload{
			Filename: row.Filename, ClientIP: row.ClientIP,
			Timestamp: row.Timestamp, UserAgent: row.UserAgent,
		}
	}
	return entries, s.cfg.StorageDownloadHistoryLimit, nil
}
