package store

import "context"

type Favorite struct {
	UserID    string
	Type      string
	ID        string
	Title     string
	Image     string
	Subtitle  string
	CreatedAt string
}

func (s *Store) AddFavorite(ctx context.Context, favorite Favorite) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO favorites (user_id, type, id, title, image, subtitle, created_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(user_id, type, id) DO UPDATE SET
			title = excluded.title,
			image = excluded.image,
			subtitle = excluded.subtitle`,
		favorite.UserID, favorite.Type, favorite.ID, favorite.Title,
		favorite.Image, favorite.Subtitle, favorite.CreatedAt,
	)
	return err
}

func (s *Store) RemoveFavorite(ctx context.Context, userID, favoriteType, id string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM favorites WHERE user_id = ? AND type = ? AND id = ?`, userID, favoriteType, id)
	return err
}

func (s *Store) Favorites(ctx context.Context, userID, favoriteType string) ([]Favorite, error) {
	query := `SELECT user_id, type, id, title, image, subtitle, created_at
		FROM favorites WHERE user_id = ?`
	args := []any{userID}
	if favoriteType != "" {
		query += ` AND type = ?`
		args = append(args, favoriteType)
	}
	query += ` ORDER BY created_at DESC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	favorites := []Favorite{}
	for rows.Next() {
		var favorite Favorite
		if err := rows.Scan(&favorite.UserID, &favorite.Type, &favorite.ID, &favorite.Title,
			&favorite.Image, &favorite.Subtitle, &favorite.CreatedAt); err != nil {
			return nil, err
		}
		favorites = append(favorites, favorite)
	}
	return favorites, rows.Err()
}

func (s *Store) FavoriteIDs(ctx context.Context, userID, favoriteType string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM favorites WHERE user_id = ? AND type = ?`, userID, favoriteType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}
