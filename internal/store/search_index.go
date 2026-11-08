package store

import (
	"context"
	"database/sql"
	"strings"
	"unicode"

	"openruntimes/handler/internal/platform/translit"
)

type SearchDoc struct {
	Key         string
	TMDBID      *float64
	Kind        string
	Title       string
	Terms       []string
	Votes       float64
	Available   bool
	Payload     []byte
	UpdatedAt   string
	ReleaseDate *string
}

type SearchHit struct {
	Key       string
	Title     string
	Terms     string
	Payload   []byte
	Available bool
}

func (s *Store) SaveSearchDocs(ctx context.Context, docs []SearchDoc) error {
	if len(docs) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	keys := make([]any, 0, len(docs))
	terms := make(map[string]string, len(docs))
	docValues := make([]string, 0, len(docs))
	docArgs := make([]any, 0, len(docs)*9)

	for _, doc := range docs {
		keys = append(keys, doc.Key)

		value := strings.Join(doc.Terms, " ")
		if value == "" {
			value = doc.Title
		}
		terms[doc.Key] = value

		available := 0
		if doc.Available {
			available = 1
		}

		docValues = append(docValues, "(?,?,?,?,?,?,?,?,?,?)")
		docArgs = append(docArgs,
			doc.Key, doc.TMDBID, doc.Kind, doc.Title, doc.Votes, available,
			string(doc.Payload), value, doc.UpdatedAt, doc.ReleaseDate,
		)
	}

	upsert := `INSERT INTO search_docs (key, tmdb_id, kind, title, votes, available, payload, terms, updated_at, release_date)
		VALUES ` + strings.Join(docValues, ",") + `
		ON CONFLICT(key) DO UPDATE SET
			tmdb_id = excluded.tmdb_id,
			kind = excluded.kind,
			title = excluded.title,
			votes = excluded.votes,
			available = excluded.available,
			payload = excluded.payload,
			terms = excluded.terms,
			updated_at = excluded.updated_at,
			release_date = excluded.release_date`
	if _, err := tx.ExecContext(ctx, upsert, docArgs...); err != nil {
		return err
	}

	rowids, err := docRowIDs(ctx, tx, keys)
	if err != nil {
		return err
	}

	rowidArgs := make([]any, 0, len(rowids))
	for _, rowid := range rowids {
		rowidArgs = append(rowidArgs, rowid)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM search_fts WHERE rowid IN (`+placeholders(len(rowidArgs))+`)`, rowidArgs...); err != nil {
		return err
	}

	ftsValues := make([]string, 0, len(rowids))
	ftsArgs := make([]any, 0, len(rowids)*3)
	for _, doc := range docs {
		rowid, ok := rowids[doc.Key]
		if !ok {
			continue
		}
		ftsValues = append(ftsValues, "(?,?,?)")
		ftsArgs = append(ftsArgs, rowid, doc.Key, terms[doc.Key])
	}
	if len(ftsValues) > 0 {
		insertFTS := `INSERT INTO search_fts (rowid, key, terms) VALUES ` + strings.Join(ftsValues, ",")
		if _, err := tx.ExecContext(ctx, insertFTS, ftsArgs...); err != nil {
			return err
		}
	}

	return tx.Commit()
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func docRowIDs(ctx context.Context, db queryer, keys []any) (map[string]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT key, rowid FROM search_docs WHERE key IN (`+placeholders(len(keys))+`)`, keys...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rowids := make(map[string]int64, len(keys))
	for rows.Next() {
		var key string
		var rowid int64
		if err := rows.Scan(&key, &rowid); err != nil {
			return nil, err
		}
		rowids[key] = rowid
	}
	return rowids, rows.Err()
}

func (s *Store) SearchDocs(ctx context.Context, tokens []string, title, kind string, limit, offset int) ([]SearchHit, error) {
	if len(tokens) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}

	expression := ftsExpression(tokens)
	if expression == "" {
		return nil, nil
	}

	args := []any{expression}
	where := "search_fts MATCH ?"
	if kind != "" {
		where += " AND d.kind = ?"
		args = append(args, kind)
	}

	query := `SELECT d.key, d.title, d.terms, d.payload, d.available
		FROM search_fts JOIN search_docs d ON d.key = search_fts.key
		WHERE ` + where + `
		ORDER BY CASE
				WHEN d.title = ? THEN 0
				WHEN d.title LIKE ? THEN 1
				WHEN d.title LIKE ? THEN 2
				WHEN d.title LIKE ? THEN 3
				ELSE 4
			END,
			d.release_date IS NULL, d.release_date ASC, bm25(search_fts), d.votes DESC, d.available DESC
		LIMIT ? OFFSET ?`
	args = append(args, title, title+"%", "%"+title+"%", "%"+russianStem(title)+"%", limit*3, offset)

	hits, err := s.queryHits(ctx, query, args...)
	if err != nil || len(hits) == 0 {
		return hits, err
	}

	if len(tokens) >= 3 {
		phrase := strings.Join(tokens, " ")
		phrases := hits[:0]
		for _, hit := range hits {
			if strings.Contains(hit.Terms, phrase) || strings.Contains(hit.Title, phrase) {
				phrases = append(phrases, hit)
			}
		}
		if len(phrases) == 0 {
			return nil, nil
		}
		hits = phrases
	}

	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

func ftsExpression(tokens []string) string {
	parts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		cleaned := strings.Map(func(symbol rune) rune {
			if unicode.IsLetter(symbol) || unicode.IsDigit(symbol) || symbol == '_' {
				return symbol
			}
			return -1
		}, token)
		if cleaned == "" {
			continue
		}
		cleaned = russianStem(cleaned)
		variants := []string{cleaned}
		if translit.HasCyrillic(cleaned) {
			if latin := translit.Latin(cleaned); latin != cleaned && latin != "" {
				variants = append(variants, latin)
				if strings.Contains(latin, "k") {
					variants = append(variants, strings.ReplaceAll(latin, "k", "c"))
				}
			}
		} else if cyrillic := translit.Cyrillic(cleaned); cyrillic != cleaned && cyrillic != "" {
			variants = append(variants, cyrillic)
		}

		group := make([]string, 0, len(variants))
		for _, variant := range variants {
			group = append(group, `"`+variant+`"*`)
		}
		if len(group) == 1 {
			parts = append(parts, group[0])
			continue
		}
		parts = append(parts, "("+strings.Join(group, " OR ")+")")
	}
	return strings.Join(parts, " AND ")
}

func russianStem(value string) string {
	runes := []rune(value)
	if len(runes) < 5 {
		return value
	}
	for _, symbol := range runes {
		if symbol < 'а' || symbol > 'я' {
			return value
		}
	}

	endings := []string{
		"иями", "ями", "ами", "ов", "ев", "ий", "ый", "ая", "ое", "ие", "ые",
		"ой", "ей", "ам", "ям", "ах", "ях", "ом", "ем", "ую", "юю", "ия", "ья",
		"и", "ы", "а", "е", "у", "ю", "я", "ь",
	}
	for _, ending := range endings {
		if !strings.HasSuffix(value, ending) {
			continue
		}
		trimmed := runes[:len(runes)-len([]rune(ending))]
		if len(trimmed) >= 4 {
			return string(trimmed)
		}
	}
	return value
}

func (s *Store) queryHits(ctx context.Context, query string, args ...any) ([]SearchHit, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hits := []SearchHit{}
	for rows.Next() {
		var hit SearchHit
		var payload string
		var available int
		if err := rows.Scan(&hit.Key, &hit.Title, &hit.Terms, &payload, &available); err != nil {
			return nil, err
		}
		hit.Payload = []byte(payload)
		hit.Available = available == 1
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

func (s *Store) DocsByTMDB(ctx context.Context, ids []float64) (map[float64]SearchHit, error) {
	hits := map[float64]SearchHit{}
	if len(ids) == 0 {
		return hits, nil
	}

	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	query := `SELECT tmdb_id, key, title, payload, available FROM search_docs WHERE tmdb_id IN (` +
		placeholders(len(ids)) + `)`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var tmdbID float64
		var hit SearchHit
		var payload string
		var available int
		if err := rows.Scan(&tmdbID, &hit.Key, &hit.Title, &payload, &available); err != nil {
			return nil, err
		}
		hit.Payload = []byte(payload)
		hit.Available = available == 1
		hits[tmdbID] = hit
	}
	return hits, rows.Err()
}

func (s *Store) DocsByKeys(ctx context.Context, keys []string) (map[string]SearchHit, error) {
	hits := map[string]SearchHit{}
	if len(keys) == 0 {
		return hits, nil
	}

	args := make([]any, 0, len(keys))
	for _, key := range keys {
		args = append(args, key)
	}
	query := `SELECT key, title, terms, payload, available FROM search_docs WHERE key IN (` + placeholders(len(keys)) + `)`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var hit SearchHit
		var payload string
		var available int
		if err := rows.Scan(&hit.Key, &hit.Title, &hit.Terms, &payload, &available); err != nil {
			return nil, err
		}
		hit.Payload = []byte(payload)
		hit.Available = available == 1
		hits[hit.Key] = hit
	}
	return hits, rows.Err()
}

type DocSummary struct {
	Key     string
	Payload []byte
}

func (s *Store) AllSearchDocs(ctx context.Context) ([]DocSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, payload FROM search_docs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	docs := []DocSummary{}
	for rows.Next() {
		var doc DocSummary
		var payload string
		if err := rows.Scan(&doc.Key, &payload); err != nil {
			return nil, err
		}
		doc.Payload = []byte(payload)
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (s *Store) DeleteSearchDocs(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	const batch = 200
	for start := 0; start < len(keys); start += batch {
		end := min(start+batch, len(keys))
		args := make([]any, 0, end-start)
		for _, key := range keys[start:end] {
			args = append(args, key)
		}

		rowids, err := docRowIDs(ctx, tx, args)
		if err != nil {
			return err
		}
		if len(rowids) > 0 {
			rowidArgs := make([]any, 0, len(rowids))
			for _, rowid := range rowids {
				rowidArgs = append(rowidArgs, rowid)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM search_fts WHERE rowid IN (`+placeholders(len(rowidArgs))+`)`, rowidArgs...); err != nil {
				return err
			}
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM search_docs WHERE key IN (`+placeholders(end-start)+`)`, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
