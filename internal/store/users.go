package store

import (
	"context"
	"database/sql"
	"errors"
)

type User struct {
	ID          string
	Provider    string
	ProviderSub string
	Email       string
	Username    string
	DisplayName string
	Bio         string
	AvatarURL   string
	BannerURL   string
	Role        string
	CreatedAt   string
	UpdatedAt   string
}

const userColumns = `id, provider, provider_sub, email, username, display_name, bio, avatar_url, banner_url, role, created_at, updated_at`

func scanUser(row *sql.Row) (User, bool, error) {
	var user User
	err := row.Scan(
		&user.ID, &user.Provider, &user.ProviderSub, &user.Email, &user.Username,
		&user.DisplayName, &user.Bio, &user.AvatarURL, &user.BannerURL, &user.Role,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

func (s *Store) CreateUser(ctx context.Context, user User) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (`+userColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		user.ID, user.Provider, user.ProviderSub, user.Email, user.Username,
		user.DisplayName, user.Bio, user.AvatarURL, user.BannerURL, user.Role,
		user.CreatedAt, user.UpdatedAt,
	)
	return err
}

func (s *Store) UserByProviderSub(ctx context.Context, sub string) (User, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE provider_sub = ?`, sub)
	return scanUser(row)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (User, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username)
	return scanUser(row)
}

func (s *Store) UserByID(ctx context.Context, id string) (User, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	return scanUser(row)
}

func (s *Store) UpdateUser(ctx context.Context, user User) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE users SET username = ?, display_name = ?, bio = ?, avatar_url = ?, banner_url = ?, updated_at = ?
		WHERE id = ?`,
		user.Username, user.DisplayName, user.Bio, user.AvatarURL, user.BannerURL, user.UpdatedAt, user.ID,
	)
	return err
}
