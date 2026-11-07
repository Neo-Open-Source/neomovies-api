package store

import "context"

type Post struct {
	ID        string
	UserID    string
	Body      string
	ImageURL  string
	CreatedAt string
}

func (s *Store) CreatePost(ctx context.Context, post Post) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO posts (id, user_id, body, image_url, created_at) VALUES (?,?,?,?,?)`,
		post.ID, post.UserID, post.Body, post.ImageURL, post.CreatedAt,
	)
	return err
}

func (s *Store) PostsByUser(ctx context.Context, userID string, limit, offset int) ([]Post, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, body, image_url, created_at FROM posts
		WHERE user_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := []Post{}
	for rows.Next() {
		var post Post
		if err := rows.Scan(&post.ID, &post.UserID, &post.Body, &post.ImageURL, &post.CreatedAt); err != nil {
			return nil, err
		}
		posts = append(posts, post)
	}
	return posts, rows.Err()
}

func (s *Store) DeletePost(ctx context.Context, userID, id string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM posts WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}
