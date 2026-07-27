package store

import (
	"context"
	"database/sql"
	"time"
)

// Source is a configured judge endpoint that dump jobs can be run against.
type Source struct {
	ID              int64
	Type            string // "cms" | "domjudge"
	URL             string // CMS base URL
	DJAPIBase       string
	DJContestID     string
	DJAPIUser       string
	DJAPISecret     string // encrypted ciphertext
	DefaultTitle    string
	DefaultCategory string
	LastFetchedAt   time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	hasLastFetched  bool
}

// HasLastFetched reports whether LastFetchedAt was set.
func (s *Source) HasLastFetched() bool { return s.hasLastFetched }

// ListSources returns all configured sources.
func ListSources(ctx context.Context, db *sql.DB) ([]*Source, error) {
	rows, err := db.QueryContext(ctx, `
SELECT id, type, url, dj_api_base, dj_contest_id, dj_api_user, dj_api_secret,
       default_title, default_category, last_fetched_at, created_at, updated_at
FROM sources ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Source
	for rows.Next() {
		s, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSource loads a source by id.
func GetSource(ctx context.Context, db *sql.DB, id int64) (*Source, error) {
	row := db.QueryRowContext(ctx, `
SELECT id, type, url, dj_api_base, dj_contest_id, dj_api_user, dj_api_secret,
       default_title, default_category, last_fetched_at, created_at, updated_at
FROM sources WHERE id=$1`, id)
	return scanSource(row)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSource(sc scanner) (*Source, error) {
	s := &Source{}
	var url, djBase, djCID, djUser, djSecret, dTitle, dCat sql.NullString
	var last sql.NullTime
	if err := sc.Scan(&s.ID, &s.Type, &url, &djBase, &djCID, &djUser, &djSecret,
		&dTitle, &dCat, &last, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	s.URL = url.String
	s.DJAPIBase = djBase.String
	s.DJContestID = djCID.String
	s.DJAPIUser = djUser.String
	s.DJAPISecret = djSecret.String
	s.DefaultTitle = dTitle.String
	s.DefaultCategory = dCat.String
	if last.Valid {
		s.LastFetchedAt = last.Time
		s.hasLastFetched = true
	}
	return s, nil
}

// SourceInput is the settable payload for a source.
type SourceInput struct {
	Type            string
	URL             string
	DJAPIBase       string
	DJContestID     string
	DJAPIUser       string
	DJAPISecret     string // already-encrypted ciphertext
	DefaultTitle    string
	DefaultCategory string
}

// InsertSource creates a source and returns its id.
func InsertSource(ctx context.Context, db *sql.DB, in SourceInput) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `
INSERT INTO sources(type, url, dj_api_base, dj_contest_id, dj_api_user, dj_api_secret,
                    default_title, default_category)
VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		in.Type, nullable(in.URL), nullable(in.DJAPIBase), nullable(in.DJContestID),
		nullable(in.DJAPIUser), nullable(in.DJAPISecret),
		nullable(in.DefaultTitle), nullable(in.DefaultCategory),
	).Scan(&id)
	return id, err
}

// UpdateSource overwrites all settable fields of a source.
func UpdateSource(ctx context.Context, db *sql.DB, id int64, in SourceInput) error {
	_, err := db.ExecContext(ctx, `
UPDATE sources SET type=$1, url=$2, dj_api_base=$3, dj_contest_id=$4, dj_api_user=$5,
       dj_api_secret=$6, default_title=$7, default_category=$8, updated_at=now()
WHERE id=$9`,
		in.Type, nullable(in.URL), nullable(in.DJAPIBase), nullable(in.DJContestID),
		nullable(in.DJAPIUser), nullable(in.DJAPISecret),
		nullable(in.DefaultTitle), nullable(in.DefaultCategory), id)
	return err
}

// DeleteSource removes a source.
func DeleteSource(ctx context.Context, db *sql.DB, id int64) error {
	_, err := db.ExecContext(ctx, `DELETE FROM sources WHERE id=$1`, id)
	return err
}

// UpdateSourceSecret overwrites only the encrypted API secret (used for lazy
// key-rotation re-encryption without touching the other source fields).
func UpdateSourceSecret(ctx context.Context, db *sql.DB, id int64, secret string) error {
	_, err := db.ExecContext(ctx,
		`UPDATE sources SET dj_api_secret=$1, updated_at=now() WHERE id=$2`,
		nullable(secret), id)
	return err
}

// TouchSourceFetched records a successful fetch timestamp.
func TouchSourceFetched(ctx context.Context, db *sql.DB, id int64) error {
	_, err := db.ExecContext(ctx, `UPDATE sources SET last_fetched_at=now(), updated_at=now() WHERE id=$1`, id)
	return err
}
