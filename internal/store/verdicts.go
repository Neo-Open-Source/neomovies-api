package store

import (
	"context"
	"database/sql"
	"errors"
)

type Verdict struct {
	Key       string
	Status    string
	Payload   []byte
	CheckedAt string
	Version   int
}

func (s *Store) Verdict(ctx context.Context, key string) (Verdict, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT key, status, payload, checked_at, version FROM availability WHERE key = ?`, key)

	var verdict Verdict
	if err := row.Scan(&verdict.Key, &verdict.Status, &verdict.Payload, &verdict.CheckedAt, &verdict.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Verdict{}, false, nil
		}
		return Verdict{}, false, err
	}
	return verdict, true, nil
}

func (s *Store) SaveVerdicts(ctx context.Context, verdicts []Verdict) error {
	if len(verdicts) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	statement, err := tx.PrepareContext(ctx, `
		INSERT INTO availability (key, status, payload, checked_at, version) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			status = excluded.status,
			payload = excluded.payload,
			checked_at = excluded.checked_at,
			version = excluded.version
	`)
	if err != nil {
		return err
	}
	defer statement.Close()

	for _, verdict := range verdicts {
		if _, err := statement.ExecContext(ctx, verdict.Key, verdict.Status, string(verdict.Payload), verdict.CheckedAt, verdict.Version); err != nil {
			return err
		}
	}

	return tx.Commit()
}
