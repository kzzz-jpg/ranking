package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Scoreboard is the metadata record for one archived scoreboard.
type Scoreboard struct {
	ID          int64
	Slug        string
	Title       string
	Category    string
	Year        int
	Type        string // "cms" | "domjudge"
	SourceURL   string
	StoragePath string
	ExternalURL string
	Status      string // "draft" | "published"
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ScoreboardFilter controls listing.
type ScoreboardFilter struct {
	Category string
	Year     int
	Type     string
	Status   string // defaults to "published" for public listing; empty = all
}

// ListScoreboards returns scoreboards matching the filter, newest year first.
func ListScoreboards(ctx context.Context, db *sql.DB, f ScoreboardFilter) ([]*Scoreboard, error) {
	q := `SELECT id, slug, title, category, year, type, source_url, storage_path,
	             external_url, status, created_at, updated_at
	      FROM scoreboards WHERE 1=1`
	var args []any
	i := 1
	if f.Category != "" {
		q += fmt.Sprintf(" AND category=$%d", i)
		args = append(args, f.Category)
		i++
	}
	if f.Year != 0 {
		q += fmt.Sprintf(" AND year=$%d", i)
		args = append(args, f.Year)
		i++
	}
	if f.Type != "" {
		q += fmt.Sprintf(" AND type=$%d", i)
		args = append(args, f.Type)
		i++
	}
	if f.Status != "" {
		q += fmt.Sprintf(" AND status=$%d", i)
		args = append(args, f.Status)
		i++
	}
	q += " ORDER BY year DESC NULLS LAST, title ASC"

	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Scoreboard
	for rows.Next() {
		s := &Scoreboard{}
		var cat, src, ext sql.NullString
		var yr sql.NullInt64
		if err := rows.Scan(&s.ID, &s.Slug, &s.Title, &cat, &yr, &s.Type, &src, &s.StoragePath,
			&ext, &s.Status, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.Category = cat.String
		s.Year = int(yr.Int64)
		s.SourceURL = src.String
		s.ExternalURL = ext.String
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetScoreboardBySlug loads a scoreboard by slug.
func GetScoreboardBySlug(ctx context.Context, db *sql.DB, slug string) (*Scoreboard, error) {
	return getScoreboard(ctx, db, `SELECT id, slug, title, category, year, type, source_url, storage_path,
	             external_url, status, created_at, updated_at
	      FROM scoreboards WHERE slug=$1`, slug)
}

// GetScoreboard loads a scoreboard by id.
func GetScoreboard(ctx context.Context, db *sql.DB, id int64) (*Scoreboard, error) {
	return getScoreboard(ctx, db, `SELECT id, slug, title, category, year, type, source_url, storage_path,
	             external_url, status, created_at, updated_at
	      FROM scoreboards WHERE id=$1`, id)
}

func getScoreboard(ctx context.Context, db *sql.DB, q string, arg any) (*Scoreboard, error) {
	s := &Scoreboard{}
	var cat, src, ext sql.NullString
	var yr sql.NullInt64
	err := db.QueryRowContext(ctx, q, arg).Scan(
		&s.ID, &s.Slug, &s.Title, &cat, &yr, &s.Type, &src, &s.StoragePath,
		&ext, &s.Status, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.Category = cat.String
	s.Year = int(yr.Int64)
	s.SourceURL = src.String
	s.ExternalURL = ext.String
	return s, nil
}

// ScoreboardInput is the settable payload for insert/update.
type ScoreboardInput struct {
	Slug        string
	Title       string
	Category    string
	Year        int
	Type        string
	SourceURL   string
	StoragePath string
	ExternalURL string
	Status      string
}

// InsertScoreboard creates a scoreboard and returns the new id.
func InsertScoreboard(ctx context.Context, db *sql.DB, in ScoreboardInput) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `
INSERT INTO scoreboards(slug, title, category, year, type, source_url, storage_path, external_url, status)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		in.Slug, in.Title, nullable(in.Category), nullableInt(in.Year), in.Type,
		nullable(in.SourceURL), in.StoragePath, nullable(in.ExternalURL), in.Status,
	).Scan(&id)
	return id, err
}

// UpdateScoreboardMeta updates the admin-editable metadata fields.
func UpdateScoreboardMeta(ctx context.Context, db *sql.DB, id int64, title, category string, year int, status, externalURL string) error {
	_, err := db.ExecContext(ctx, `
UPDATE scoreboards SET title=$1, category=$2, year=$3, status=$4, external_url=$5, updated_at=now()
WHERE id=$6`,
		title, nullable(category), nullableInt(year), status, nullable(externalURL), id)
	return err
}

// SetScoreboardStoragePath sets the storage path after a dump is moved into place.
func SetScoreboardStoragePath(ctx context.Context, db *sql.DB, id int64, storagePath string) error {
	_, err := db.ExecContext(ctx, `UPDATE scoreboards SET storage_path=$1, updated_at=now() WHERE id=$2`,
		storagePath, id)
	return err
}

// SetScoreboardStatus sets the status (e.g. draft -> published after a dump).
func SetScoreboardStatus(ctx context.Context, db *sql.DB, id int64, status string) error {
	_, err := db.ExecContext(ctx, `UPDATE scoreboards SET status=$1, updated_at=now() WHERE id=$2`,
		status, id)
	return err
}

// SlugExists reports whether a slug is already taken (by a different id).
func SlugExists(ctx context.Context, db *sql.DB, slug string, ignoreID int64) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM scoreboards WHERE slug=$1 AND ($2=0 OR id<>$2))`,
		slug, ignoreID).Scan(&exists)
	return exists, err
}

// DeleteScoreboard removes a scoreboard record.
func DeleteScoreboard(ctx context.Context, db *sql.DB, id int64) error {
	_, err := db.ExecContext(ctx, `DELETE FROM scoreboards WHERE id=$1`, id)
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}