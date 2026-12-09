package repository

import (
	"context"
	"fmt"
	"time"
)

func (s *SQLiteStore) RecordStorageDownload(ctx context.Context, download StorageDownload, limit int) error {
	if limit <= 0 {
		return fmt.Errorf("storage download history limit must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin storage download transaction: %w", err)
	}
	defer rollbackTx(tx)

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO storage_downloads(filename, client_ip, timestamp, user_agent) VALUES(?, ?, ?, ?)`,
		download.Filename, download.ClientIP, download.Timestamp.UTC().Format(time.RFC3339Nano), download.UserAgent,
	); err != nil {
		return fmt.Errorf("record storage download: %w", err)
	}
	// Prune in the same transaction so failed writes cannot discard existing history.
	if _, err := tx.ExecContext(ctx, `DELETE FROM storage_downloads WHERE id <= (
		SELECT id FROM storage_downloads ORDER BY id DESC LIMIT 1 OFFSET ?
	)`, limit); err != nil {
		return fmt.Errorf("prune storage downloads: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit storage download transaction: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListStorageDownloads(ctx context.Context, limit int) ([]StorageDownload, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("storage download history limit must be positive")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT filename, client_ip, timestamp, user_agent
		FROM storage_downloads ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list storage downloads: %w", err)
	}
	defer rows.Close()

	downloads := make([]StorageDownload, 0)
	for rows.Next() {
		var download StorageDownload
		var timestamp string
		if err := rows.Scan(&download.Filename, &download.ClientIP, &timestamp, &download.UserAgent); err != nil {
			return nil, fmt.Errorf("scan storage download: %w", err)
		}
		download.Timestamp, err = parseSQLiteTime(timestamp)
		if err != nil {
			return nil, err
		}
		download.Timestamp = download.Timestamp.UTC()
		downloads = append(downloads, download)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate storage downloads: %w", err)
	}
	return downloads, nil
}
