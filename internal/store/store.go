package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tursodatabase/libsql-client-go/libsql"
)

const schema = `
CREATE TABLE IF NOT EXISTS pages (
	id TEXT PRIMARY KEY,
	payload TEXT NOT NULL,
	generated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS search_docs (
	key TEXT PRIMARY KEY,
	tmdb_id REAL,
	kind TEXT NOT NULL,
	title TEXT NOT NULL,
	votes REAL NOT NULL DEFAULT 0,
	available INTEGER NOT NULL DEFAULT 0,
	payload TEXT NOT NULL,
	terms TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	release_date TEXT
);
CREATE INDEX IF NOT EXISTS search_docs_kind ON search_docs(kind);
CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(
	key UNINDEXED,
	terms,
	tokenize = 'unicode61 remove_diacritics 2'
);
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	provider TEXT NOT NULL,
	provider_sub TEXT NOT NULL UNIQUE,
	email TEXT NOT NULL DEFAULT '',
	username TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL DEFAULT '',
	bio TEXT NOT NULL DEFAULT '',
	avatar_url TEXT NOT NULL DEFAULT '',
	banner_url TEXT NOT NULL DEFAULT '',
	role TEXT NOT NULL DEFAULT 'user',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS refresh_tokens (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	user_agent TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	last_used_at TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL,
	revoked_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS entries (
	user_id TEXT NOT NULL,
	key TEXT NOT NULL,
	kind TEXT NOT NULL,
	status TEXT NOT NULL,
	score REAL,
	progress REAL,
	total REAL,
	start_date TEXT NOT NULL DEFAULT '',
	finish_date TEXT NOT NULL DEFAULT '',
	rewatches INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	private INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL,
	poster TEXT NOT NULL DEFAULT '',
	genres TEXT NOT NULL DEFAULT '[]',
	duration_minutes REAL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (user_id, key)
);
CREATE INDEX IF NOT EXISTS entries_user ON entries(user_id, updated_at);
CREATE TABLE IF NOT EXISTS favorites (
	user_id TEXT NOT NULL,
	type TEXT NOT NULL,
	id TEXT NOT NULL,
	title TEXT NOT NULL,
	image TEXT NOT NULL DEFAULT '',
	subtitle TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	PRIMARY KEY (user_id, type, id)
);
CREATE INDEX IF NOT EXISTS favorites_user ON favorites(user_id, type, created_at);
CREATE TABLE IF NOT EXISTS posts (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	body TEXT NOT NULL DEFAULT '',
	image_url TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS posts_user ON posts(user_id, created_at);
CREATE TABLE IF NOT EXISTS availability (
	key TEXT PRIMARY KEY,
	status TEXT NOT NULL,
	payload TEXT NOT NULL,
	checked_at TEXT NOT NULL
);
`

type Store struct {
	db *sql.DB
}

type Page struct {
	ID          string
	Payload     []byte
	GeneratedAt string
}

type Repository interface {
	Verdict(ctx context.Context, key string) (Verdict, bool, error)
	SaveVerdicts(ctx context.Context, verdicts []Verdict) error
	SearchDocs(ctx context.Context, tokens []string, title, kind string, limit, offset int) ([]SearchHit, error)
	SaveSearchDocs(ctx context.Context, docs []SearchDoc) error
	DocsByTMDB(ctx context.Context, ids []float64) (map[float64]SearchHit, error)
	DocsByKeys(ctx context.Context, keys []string) (map[string]SearchHit, error)
}

func Open(ctx context.Context, url, token string) (*Store, error) {
	if url == "" {
		return nil, errors.New("TURSO_DATABASE_URL is not configured")
	}

	options := []libsql.Option{}
	if token != "" {
		options = append(options, libsql.WithAuthToken(token))
	}

	connector, err := libsql.NewConnector(url, options...)
	if err != nil {
		return nil, err
	}

	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)

	store := &Store{db: db}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate pages: %w", err)
	}

	// Existing databases predate tmdb_id; SQLite has no ADD COLUMN IF NOT EXISTS.
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE search_docs ADD COLUMN tmdb_id REAL`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return fmt.Errorf("migrate tmdb_id: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS search_docs_tmdb ON search_docs(tmdb_id)`); err != nil {
		return fmt.Errorf("index tmdb_id: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE search_docs ADD COLUMN terms TEXT NOT NULL DEFAULT ''`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return fmt.Errorf("migrate terms: %w", err)
	}
	// Verdict payloads written before `playable` existed must be re-resolved.
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE availability ADD COLUMN version INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return fmt.Errorf("migrate availability version: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE search_docs ADD COLUMN release_date TEXT`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column") {
		return fmt.Errorf("migrate release_date: %w", err)
	}
	if err := s.alignFTSRowIDs(ctx); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DROP TABLE IF EXISTS search_terms`); err != nil {
		return fmt.Errorf("drop search_terms: %w", err)
	}
	if err := s.backfillFTS(ctx); err != nil {
		return err
	}
	return nil
}

func (s *Store) backfillFTS(ctx context.Context) error {
	var indexed int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM search_fts LIMIT 1`).Scan(&indexed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return s.rebuildFTS(ctx)
		}
		return fmt.Errorf("probe fts: %w", err)
	}
	return nil
}

// FTS deletes are by rowid: a key-based DELETE scans the whole FTS table and
// costs one Turso row read per indexed doc on every batch.
func (s *Store) alignFTSRowIDs(ctx context.Context) error {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = 'fts_rowids'`).Scan(&value)
	if err == nil && value == "1" {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read fts marker: %w", err)
	}

	if err := s.rebuildFTS(ctx); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO meta (key, value) VALUES ('fts_rowids', '1')`); err != nil {
		return fmt.Errorf("write fts marker: %w", err)
	}
	return nil
}

func (s *Store) rebuildFTS(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM search_fts`); err != nil {
		return fmt.Errorf("clear fts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO search_fts (rowid, key, terms)
		SELECT rowid, key, CASE WHEN terms = '' THEN title ELSE terms END FROM search_docs`); err != nil {
		return fmt.Errorf("rebuild fts: %w", err)
	}
	return tx.Commit()
}

func (s *Store) Page(ctx context.Context, id string) (Page, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, payload, generated_at FROM pages WHERE id = ?`, id)

	var page Page
	if err := row.Scan(&page.ID, &page.Payload, &page.GeneratedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Page{}, false, nil
		}
		return Page{}, false, err
	}
	return page, true, nil
}

func (s *Store) SavePages(ctx context.Context, pages []Page) error {
	if len(pages) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	statement, err := tx.PrepareContext(ctx, `
		INSERT INTO pages (id, payload, generated_at) VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET payload = excluded.payload, generated_at = excluded.generated_at
	`)
	if err != nil {
		return err
	}
	defer statement.Close()

	for _, page := range pages {
		if _, err := statement.ExecContext(ctx, page.ID, string(page.Payload), page.GeneratedAt); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) DeletePages(ctx context.Context, prefix string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pages WHERE id LIKE ?`, prefix+"%")
	return err
}

func (s *Store) AllPages(ctx context.Context) ([]Page, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, payload, generated_at FROM pages ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	pages := []Page{}
	for rows.Next() {
		var page Page
		var payload string
		if err := rows.Scan(&page.ID, &payload, &page.GeneratedAt); err != nil {
			return nil, err
		}
		page.Payload = []byte(payload)
		pages = append(pages, page)
	}
	return pages, rows.Err()
}

func placeholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}
