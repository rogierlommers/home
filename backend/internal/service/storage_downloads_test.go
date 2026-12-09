package service

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"home/internal/config"
	"home/internal/repository"
)

func downloadTestService(t *testing.T, limit int) *Service {
	t.Helper()
	store, err := repository.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	svc := New(store, nil, config.Config{StorageDownloadHistoryLimit: limit})
	t.Cleanup(svc.Close)
	return svc
}

func downloadSnapshot(t *testing.T, svc *Service) ([]StorageDownload, int) {
	t.Helper()
	entries, limit, err := svc.StorageDownloads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return entries, limit
}

func TestStorageDownloadsRetentionAndSnapshot(t *testing.T) {
	svc := downloadTestService(t, 3)
	if entries, limit := downloadSnapshot(t, svc); len(entries) != 0 || entries == nil || limit != 3 {
		t.Fatalf("empty history = (%v, %d)", entries, limit)
	}
	timestamp := time.Date(2026, 12, 7, 10, 0, 0, 0, time.FixedZone("test", 3600))
	for i := 0; i < 8; i++ {
		if err := svc.RecordStorageDownload(context.Background(), StorageDownload{Filename: fmt.Sprint(i), Timestamp: timestamp, UserAgent: "Browser/1.0", ClientIP: "203.0.113.1"}); err != nil {
			t.Fatal(err)
		}
		entries, _ := downloadSnapshot(t, svc)
		if entries[0].Filename != fmt.Sprint(i) {
			t.Fatalf("newest after insert %d = %v", i, entries)
		}
	}
	entries, limit := downloadSnapshot(t, svc)
	if limit != 3 || len(entries) != 3 || entries[0].Filename != "7" || entries[1].Filename != "6" || entries[2].Filename != "5" {
		t.Fatalf("retained history = (%v, %d)", entries, limit)
	}
	if entries[0].Timestamp.Location() != time.UTC || !entries[0].Timestamp.Equal(timestamp) {
		t.Fatalf("timestamp not preserved as UTC: %v", entries[0].Timestamp)
	}
	entries[0].Filename = "mutated"
	again, _ := downloadSnapshot(t, svc)
	if again[0].Filename != "7" {
		t.Fatal("snapshot mutation changed history")
	}
	if other, _ := downloadSnapshot(t, downloadTestService(t, 0)); len(other) != 0 {
		t.Fatal("history leaked between databases")
	}
}

func TestStorageDownloadExcludedCIDRs(t *testing.T) {
	var networks []net.IPNet
	for _, cidr := range []string{"192.168.1.0/24", "fd00::/8"} {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		networks = append(networks, *network)
	}
	for _, test := range []struct {
		ip       string
		excluded bool
	}{
		{"192.168.1.1", true},
		{"192.168.1.42", true},
		{"192.168.1.0", true},
		{"192.168.1.255", true},
		{"::ffff:192.168.1.42", true},
		{"fd12::42", true},
		{"192.168.0.255", false},
		{"192.168.2.0", false},
		{"203.0.113.9", false},
		{"2001:db8::42", false},
		{"", false},
		{"invalid", false},
	} {
		t.Run(test.ip, func(t *testing.T) {
			svc := downloadTestService(t, 1)
			// An existing entry in an excluded subnet must remain, without pruning.
			if err := svc.RecordStorageDownload(context.Background(), StorageDownload{Filename: "existing.txt", ClientIP: "192.168.1.1"}); err != nil {
				t.Fatal(err)
			}
			svc.cfg.StorageDownloadExcludedCIDRs = networks
			if err := svc.RecordStorageDownload(context.Background(), StorageDownload{Filename: "new.txt", ClientIP: test.ip}); err != nil {
				t.Fatal(err)
			}
			wantFilename := "new.txt"
			if test.excluded {
				wantFilename = "existing.txt"
			}
			entries, _ := downloadSnapshot(t, svc)
			if len(entries) != 1 || entries[0].Filename != wantFilename {
				t.Fatalf("history = %v, want only %s", entries, wantFilename)
			}
		})
	}
}

func TestStorageDownloadsSingleEntryAndUserAgentBound(t *testing.T) {
	svc := downloadTestService(t, 1)
	for i := 0; i < 2; i++ {
		if err := svc.RecordStorageDownload(context.Background(), StorageDownload{Filename: fmt.Sprint(i), UserAgent: strings.Repeat("界", 1000)}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := downloadSnapshot(t, svc)
	if len(entries) != 1 || entries[0].Filename != "1" || len(entries[0].UserAgent) > 1024 || !utf8.ValidString(entries[0].UserAgent) {
		t.Fatalf("bounded history = %v", entries)
	}
	_, limit := downloadSnapshot(t, downloadTestService(t, 0))
	if limit != 1000 {
		t.Fatalf("zero-config limit = %d", limit)
	}
}

func TestStorageDownloadsConcurrentReadersAndWriters(t *testing.T) {
	svc := downloadTestService(t, 25)
	var wg sync.WaitGroup
	for worker := 0; worker < 10; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if err := svc.RecordStorageDownload(context.Background(), StorageDownload{Filename: "file.txt", Timestamp: time.Now()}); err != nil {
					t.Error(err)
					return
				}
				entries, _, err := svc.StorageDownloads(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				if len(entries) > 25 {
					t.Errorf("history exceeds limit: %d", len(entries))
				}
			}
		}()
	}
	wg.Wait()
	entries, _ := downloadSnapshot(t, svc)
	if len(entries) != 25 {
		t.Fatalf("history length = %d", len(entries))
	}
}
