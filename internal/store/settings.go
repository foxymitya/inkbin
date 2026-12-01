package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Well-known setting keys.
const (
	SettingSetupCompleted  = "setup_completed"
	SettingLocale          = "locale"
	SettingBlogTitle       = "blog_title"
	SettingBlogDescription = "blog_description"
	SettingBlogURL         = "blog_url"
	SettingTheme           = "theme"
)

// GetSetting returns a single setting value or "" if not found.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var val string
	err := s.readDB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get setting %q: %w", key, err)
	}
	return val, nil
}

// GetSettings returns all settings as a map.
func (s *Store) GetSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, fmt.Errorf("query settings: %w", err)
	}
	defer rows.Close()

	res := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scan setting: %w", err)
		}
		res[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate settings: %w", err)
	}
	return res, nil
}

// SetSetting upserts a single setting key.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	const q = `
INSERT INTO settings (key, value, updated_at)
VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP;`
	if _, err := s.writeDB.ExecContext(ctx, q, key, value); err != nil {
		return fmt.Errorf("set setting %q: %w", key, err)
	}
	return nil
}

// SetSettings upserts multiple settings atomically in a transaction.
func (s *Store) SetSettings(ctx context.Context, kv map[string]string) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin settings tx: %w", err)
	}
	const q = `
INSERT INTO settings (key, value, updated_at)
VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP;`
	for k, v := range kv {
		if _, err := tx.ExecContext(ctx, q, k, v); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set setting %q: %w", k, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit settings tx: %w", err)
	}
	return nil
}

// IsSetupCompleted reports whether initial setup has been completed.
func (s *Store) IsSetupCompleted(ctx context.Context) (bool, error) {
	v, err := s.GetSetting(ctx, SettingSetupCompleted)
	if err != nil {
		return false, err
	}
	return v == "1", nil
}
