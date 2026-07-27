package store

import (
	"context"
	"database/sql"
	"time"
)

// FetchJob tracks one asynchronous dump run.
type FetchJob struct {
	ID          int64
	SourceID    int64
	Type        string
	SourceURL   string
	ScoreboardID int64
	Status      string // pending | running | succeeded | failed
	Log         string
	CreatedAt   time.Time
	FinishedAt  time.Time
}

// CreateJob inserts a pending job and returns its id.
func CreateJob(ctx context.Context, db *sql.DB, sourceID int64, typ, sourceURL string) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, `
INSERT INTO fetch_jobs(source_id, type, source_url, status) VALUES($1,$2,$3,'pending') RETURNING id`,
		nullableInt64(sourceID), typ, sourceURL).Scan(&id)
	return id, err
}

// SetJobRunning marks a job as running.
func SetJobRunning(ctx context.Context, db *sql.DB, id int64) error {
	_, err := db.ExecContext(ctx, `UPDATE fetch_jobs SET status='running' WHERE id=$1`, id)
	return err
}

// FinishJob sets terminal status, log, and the produced scoreboard id.
func FinishJob(ctx context.Context, db *sql.DB, id int64, status string, scoreboardID int64, log string) error {
	_, err := db.ExecContext(ctx, `
UPDATE fetch_jobs SET status=$1, scoreboard_id=$2, log=$3, finished_at=now() WHERE id=$4`,
		status, nullableInt64(scoreboardID), log, id)
	return err
}

// AppendJobLog appends a line to the job log.
func AppendJobLog(ctx context.Context, db *sql.DB, id int64, line string) error {
	_, err := db.ExecContext(ctx, `UPDATE fetch_jobs SET log=COALESCE(log,'') || $1 WHERE id=$2`, line+"\n", id)
	return err
}

// GetJob loads a job by id.
func GetJob(ctx context.Context, db *sql.DB, id int64) (*FetchJob, error) {
	j := &FetchJob{}
	var srcID, sbID sql.NullInt64
	var log sql.NullString
	var fin sql.NullTime
	err := db.QueryRowContext(ctx, `
SELECT id, source_id, type, source_url, scoreboard_id, status, log, created_at, finished_at
FROM fetch_jobs WHERE id=$1`, id).Scan(
		&j.ID, &srcID, &j.Type, &j.SourceURL, &sbID, &j.Status, &log, &j.CreatedAt, &fin)
	if err != nil {
		return nil, err
	}
	j.SourceID = srcID.Int64
	j.ScoreboardID = sbID.Int64
	j.Log = log.String
	if fin.Valid {
		j.FinishedAt = fin.Time
	}
	return j, nil
}

// ListRecentJobs returns the most recent jobs.
func ListRecentJobs(ctx context.Context, db *sql.DB, limit int) ([]*FetchJob, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := db.QueryContext(ctx, `
SELECT id, source_id, type, source_url, scoreboard_id, status, log, created_at, finished_at
FROM fetch_jobs ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FetchJob
	for rows.Next() {
		j := &FetchJob{}
		var srcID, sbID sql.NullInt64
		var log sql.NullString
		var fin sql.NullTime
		if err := rows.Scan(&j.ID, &srcID, &j.Type, &j.SourceURL, &sbID, &j.Status, &log, &j.CreatedAt, &fin); err != nil {
			return nil, err
		}
		j.SourceID = srcID.Int64
		j.ScoreboardID = sbID.Int64
		j.Log = log.String
		if fin.Valid {
			j.FinishedAt = fin.Time
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func nullableInt64(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}