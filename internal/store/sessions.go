package store

import (
	"context"
	"database/sql"
	"errors"
)

type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	UserAgent  string
	CreatedAt  string
	LastUsedAt string
	ExpiresAt  string
	RevokedAt  string
}

func (s *Store) CreateSession(ctx context.Context, session Session) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, user_agent, created_at, last_used_at, expires_at, revoked_at)
		VALUES (?,?,?,?,?,?,?,?)`,
		session.ID, session.UserID, session.TokenHash, session.UserAgent,
		session.CreatedAt, session.LastUsedAt, session.ExpiresAt, session.RevokedAt,
	)
	return err
}

func (s *Store) SessionByHash(ctx context.Context, hash string) (Session, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, user_agent, created_at, last_used_at, expires_at, revoked_at
		FROM refresh_tokens WHERE token_hash = ?`, hash)

	var session Session
	err := row.Scan(
		&session.ID, &session.UserID, &session.TokenHash, &session.UserAgent,
		&session.CreatedAt, &session.LastUsedAt, &session.ExpiresAt, &session.RevokedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	return session, true, nil
}

func (s *Store) ConsumeSession(ctx context.Context, id, now string) (bool, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ?, last_used_at = ? WHERE id = ? AND revoked_at = ''`,
		now, now, id,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (s *Store) RevokeUserSessions(ctx context.Context, userID, now string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at = ''`, now, userID)
	return err
}

func (s *Store) RevokeSession(ctx context.Context, id, now string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ? WHERE id = ? AND revoked_at = ''`, now, id)
	return err
}
