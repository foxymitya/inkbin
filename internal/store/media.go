package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Media represents an uploaded and WebP-encoded image asset.
type Media struct {
	ID          int64
	Filename    string
	StoragePath string
	MimeType    string
	SizeBytes   int64
	Width       int
	Height      int
	CreatedAt   time.Time
}

// CreateMedia inserts a media record (or returns existing ID if storage_path already exists).
func (s *Store) CreateMedia(ctx context.Context, m Media) (int64, error) {
	if m.MimeType == "" {
		m.MimeType = "image/webp"
	}
	const q = `
INSERT INTO media (filename, storage_path, mime_type, size_bytes, width, height)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(storage_path) DO UPDATE SET filename = excluded.filename;`
	res, err := s.writeDB.ExecContext(ctx, q, m.Filename, m.StoragePath, m.MimeType, m.SizeBytes, m.Width, m.Height)
	if err != nil {
		return 0, fmt.Errorf("insert media: %w", err)
	}
	var id int64
	if err := s.readDB.QueryRowContext(ctx, `SELECT id FROM media WHERE storage_path = ?`, m.StoragePath).Scan(&id); err == nil {
		return id, nil
	}
	id, err = res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("media last insert id: %w", err)
	}
	return id, nil
}

// GetMediaByID fetches a media record by ID.
func (s *Store) GetMediaByID(ctx context.Context, id int64) (Media, error) {
	const q = `
SELECT id, filename, storage_path, mime_type, size_bytes, width, height, created_at
FROM media WHERE id = ?;`
	var m Media
	err := s.readDB.QueryRowContext(ctx, q, id).Scan(
		&m.ID, &m.Filename, &m.StoragePath, &m.MimeType, &m.SizeBytes, &m.Width, &m.Height, &m.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, ErrNotFound
	}
	if err != nil {
		return Media{}, fmt.Errorf("get media %d: %w", id, err)
	}
	return m, nil
}

// ListMedia returns uploaded media ordered newest-first.
func (s *Store) ListMedia(ctx context.Context, limit, offset int) ([]Media, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
SELECT id, filename, storage_path, mime_type, size_bytes, width, height, created_at
FROM media
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?;`
	rows, err := s.readDB.QueryContext(ctx, q, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list media: %w", err)
	}
	defer rows.Close()

	var out []Media
	for rows.Next() {
		var m Media
		if err := rows.Scan(&m.ID, &m.Filename, &m.StoragePath, &m.MimeType, &m.SizeBytes, &m.Width, &m.Height, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan media: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteMedia removes a media record by ID and returns its storage_path.
func (s *Store) DeleteMedia(ctx context.Context, id int64) (string, error) {
	m, err := s.GetMediaByID(ctx, id)
	if err != nil {
		return "", err
	}
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, id); err != nil {
		return "", fmt.Errorf("delete media %d: %w", id, err)
	}
	return m.StoragePath, nil
}
