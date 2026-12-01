package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// User represents an Inkbin administrator account.
type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	DisplayName  string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Session represents an authenticated admin session.
type Session struct {
	TokenHash string
	UserID    int64
	CSRFToken string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// CreateUser inserts a new user and returns its ID.
func (s *Store) CreateUser(ctx context.Context, u User) (int64, error) {
	const q = `
INSERT INTO users (username, email, password_hash, display_name)
VALUES (?, ?, ?, ?);`
	res, err := s.writeDB.ExecContext(ctx, q, u.Username, u.Email, u.PasswordHash, u.DisplayName)
	if err != nil {
		return 0, fmt.Errorf("insert user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id: %w", err)
	}
	return id, nil
}

// GetUserByLogin fetches a user by username or email.
func (s *Store) GetUserByLogin(ctx context.Context, login string) (User, error) {
	const q = `
SELECT id, username, email, password_hash, display_name, created_at, updated_at
FROM users
WHERE lower(username) = lower(?) OR lower(email) = lower(?)
LIMIT 1;`
	var u User
	err := s.readDB.QueryRowContext(ctx, q, login, login).Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user by login: %w", err)
	}
	return u, nil
}

// GetUserByID fetches a user by ID.
func (s *Store) GetUserByID(ctx context.Context, id int64) (User, error) {
	const q = `
SELECT id, username, email, password_hash, display_name, created_at, updated_at
FROM users
WHERE id = ?;`
	var u User
	err := s.readDB.QueryRowContext(ctx, q, id).Scan(
		&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

// CountUsers returns the total number of users.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	if err := s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}

// CreateSession stores a new session record.
func (s *Store) CreateSession(ctx context.Context, sess Session) error {
	const q = `
INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at)
VALUES (?, ?, ?, ?);`
	if _, err := s.writeDB.ExecContext(ctx, q, sess.TokenHash, sess.UserID, sess.CSRFToken, sess.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// GetSession fetches a non-expired session by token hash.
func (s *Store) GetSession(ctx context.Context, tokenHash string) (Session, error) {
	const q = `
SELECT token_hash, user_id, csrf_token, expires_at, created_at
FROM sessions
WHERE token_hash = ? AND expires_at > CURRENT_TIMESTAMP;`
	var sess Session
	err := s.readDB.QueryRowContext(ctx, q, tokenHash).Scan(
		&sess.TokenHash, &sess.UserID, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("get session: %w", err)
	}
	return sess, nil
}

// DeleteSession removes a session by token hash.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions purges expired sessions from the database.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= CURRENT_TIMESTAMP`); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
