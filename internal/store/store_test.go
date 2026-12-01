package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenWALAndMigrations(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "inkbin.db")

	st, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	var mode string
	if err := st.readDB.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&mode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", mode)
	}

	// Re-open to verify migrations are idempotent.
	if err := st.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	st2, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("second Open failed: %v", err)
	}
	defer st2.Close()

	// Verify settings CRUD.
	if err := st2.SetSettings(ctx, map[string]string{
		SettingBlogTitle:      "Inkbin Test",
		SettingLocale:         "ru",
		SettingSetupCompleted: "1",
	}); err != nil {
		t.Fatalf("SetSettings failed: %v", err)
	}
	done, err := st2.IsSetupCompleted(ctx)
	if err != nil || !done {
		t.Fatalf("expected setup completed=true, got %v, err=%v", done, err)
	}
	title, err := st2.GetSetting(ctx, SettingBlogTitle)
	if err != nil || title != "Inkbin Test" {
		t.Fatalf("unexpected blog_title=%q err=%v", title, err)
	}
}

func TestUsersAndSessions(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "inkbin.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer st.Close()

	uid, err := st.CreateUser(ctx, User{
		Username:     "admin",
		Email:        "admin@example.com",
		PasswordHash: "hash123",
		DisplayName:  "Admin User",
	})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	got, err := st.GetUserByLogin(ctx, "ADMIN@EXAMPLE.COM")
	if err != nil || got.ID != uid {
		t.Fatalf("GetUserByLogin failed: got=%+v err=%v", got, err)
	}

	// Active session
	err = st.CreateSession(ctx, Session{
		TokenHash: "tok_active",
		UserID:    uid,
		CSRFToken: "csrf_1",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	sess, err := st.GetSession(ctx, "tok_active")
	if err != nil || sess.CSRFToken != "csrf_1" {
		t.Fatalf("GetSession failed: sess=%+v err=%v", sess, err)
	}

	// Expired session should not be returned
	err = st.CreateSession(ctx, Session{
		TokenHash: "tok_expired",
		UserID:    uid,
		CSRFToken: "csrf_2",
		ExpiresAt: time.Now().UTC().Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateSession expired failed: %v", err)
	}
	if _, err := st.GetSession(ctx, "tok_expired"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for expired session, got %v", err)
	}

	if err := st.DeleteSession(ctx, "tok_active"); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	if _, err := st.GetSession(ctx, "tok_active"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
