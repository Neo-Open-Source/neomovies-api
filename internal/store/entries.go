package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type Entry struct {
	UserID          string
	Key             string
	Kind            string
	Status          string
	Score           *float64
	Progress        *float64
	Total           *float64
	StartDate       string
	FinishDate      string
	Rewatches       int
	Notes           string
	Private         bool
	Title           string
	Poster          string
	Genres          []string
	DurationMinutes *float64
	CreatedAt       string
	UpdatedAt       string
}

func (s *Store) UpsertEntry(ctx context.Context, entry Entry) error {
	genres, err := json.Marshal(entry.Genres)
	if err != nil {
		return err
	}
	private := 0
	if entry.Private {
		private = 1
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO entries (user_id, key, kind, status, score, progress, total, start_date, finish_date,
			rewatches, notes, private, title, poster, genres, duration_minutes, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id, key) DO UPDATE SET
			kind = excluded.kind,
			status = excluded.status,
			score = excluded.score,
			progress = excluded.progress,
			total = excluded.total,
			start_date = excluded.start_date,
			finish_date = excluded.finish_date,
			rewatches = excluded.rewatches,
			notes = excluded.notes,
			private = excluded.private,
			title = excluded.title,
			poster = excluded.poster,
			genres = excluded.genres,
			duration_minutes = excluded.duration_minutes,
			updated_at = excluded.updated_at`,
		entry.UserID, entry.Key, entry.Kind, entry.Status, entry.Score, entry.Progress, entry.Total,
		entry.StartDate, entry.FinishDate, entry.Rewatches, entry.Notes, private,
		entry.Title, entry.Poster, string(genres), entry.DurationMinutes, entry.CreatedAt, entry.UpdatedAt,
	)
	return err
}

func (s *Store) Entries(ctx context.Context, userID, status, kind string) ([]Entry, error) {
	query := `SELECT user_id, key, kind, status, score, progress, total, start_date, finish_date,
		rewatches, notes, private, title, poster, genres, duration_minutes, created_at, updated_at
		FROM entries WHERE user_id = ?`
	args := []any{userID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if kind != "" {
		query += ` AND kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY updated_at DESC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []Entry{}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) EntryByKey(ctx context.Context, userID, key string) (Entry, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT user_id, key, kind, status, score, progress, total, start_date,
		finish_date, rewatches, notes, private, title, poster, genres, duration_minutes, created_at, updated_at
		FROM entries WHERE user_id = ? AND key = ?`, userID, key)

	entry, err := scanEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, err
	}
	return entry, true, nil
}

func (s *Store) DeleteEntry(ctx context.Context, userID, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM entries WHERE user_id = ? AND key = ?`, userID, key)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEntry(row rowScanner) (Entry, error) {
	var entry Entry
	var private int
	var genres string
	err := row.Scan(
		&entry.UserID, &entry.Key, &entry.Kind, &entry.Status, &entry.Score, &entry.Progress, &entry.Total,
		&entry.StartDate, &entry.FinishDate, &entry.Rewatches, &entry.Notes, &private,
		&entry.Title, &entry.Poster, &genres, &entry.DurationMinutes, &entry.CreatedAt, &entry.UpdatedAt,
	)
	if err != nil {
		return Entry{}, err
	}
	entry.Private = private == 1
	entry.Genres = []string{}
	_ = json.Unmarshal([]byte(genres), &entry.Genres)
	return entry, nil
}
