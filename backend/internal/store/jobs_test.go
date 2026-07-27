package store

import (
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func jobColumns() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "source_id", "type", "source_url",
		"scoreboard_id", "status", "log", "created_at", "finished_at"})
}

func TestCreateJob(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("INSERT INTO fetch_jobs").
		WithArgs(int64(1), "cms", "https://cms").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	id, err := CreateJob(t.Context(), db, 1, "cms", "https://cms")
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if id != 7 {
		t.Errorf("id = %d, want 7", id)
	}
}

func TestCreateJob_ZeroSourceID(t *testing.T) {
	db, mock := newMock(t)
	// sourceID 0 must be stored as NULL (nullableInt64).
	mock.ExpectQuery("INSERT INTO fetch_jobs").
		WithArgs(nil, "domjudge", "https://dj").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(8)))
	id, err := CreateJob(t.Context(), db, 0, "domjudge", "https://dj")
	if err != nil || id != 8 {
		t.Fatalf("CreateJob zero source: id=%d err=%v", id, err)
	}
}

func TestSetJobRunning(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE fetch_jobs SET status='running'").WithArgs(int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := SetJobRunning(t.Context(), db, 1); err != nil {
		t.Fatalf("SetJobRunning: %v", err)
	}
}

func TestFinishJob(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE fetch_jobs SET status").
		WithArgs("succeeded", int64(3), "log-line", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := FinishJob(t.Context(), db, 1, "succeeded", 3, "log-line"); err != nil {
		t.Fatalf("FinishJob: %v", err)
	}
}

func TestFinishJob_ZeroScoreboardID(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE fetch_jobs SET status").
		WithArgs("failed", nil, "err", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := FinishJob(t.Context(), db, 1, "failed", 0, "err"); err != nil {
		t.Fatalf("FinishJob: %v", err)
	}
}

func TestAppendJobLog(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE fetch_jobs SET log=COALESCE").WithArgs("line\n", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := AppendJobLog(t.Context(), db, 1, "line"); err != nil {
		t.Fatalf("AppendJobLog: %v", err)
	}
}

func TestGetJob(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WithArgs(int64(1)).
		WillReturnRows(jobColumns().
			AddRow(int64(1), int64(2), "cms", "https://x", int64(5), "succeeded", "done", anyTime, anyTime))
	j, err := GetJob(t.Context(), db, 1)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if j.ID != 1 || j.SourceID != 2 || j.ScoreboardID != 5 || j.Status != "succeeded" || j.Log != "done" {
		t.Errorf("mapping wrong: %+v", j)
	}
	if !j.FinishedAt.Equal(anyTime) {
		t.Errorf("FinishedAt = %v, want %v", j.FinishedAt, anyTime)
	}
}

func TestGetJob_NullOptionals(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WithArgs(int64(1)).
		WillReturnRows(jobColumns().
			AddRow(int64(1), nil, "cms", "https://x", nil, "pending", nil, anyTime, nil))
	j, err := GetJob(t.Context(), db, 1)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if j.SourceID != 0 || j.ScoreboardID != 0 || j.Log != "" {
		t.Errorf("null optionals not zeroed: %+v", j)
	}
	if !j.FinishedAt.IsZero() {
		t.Errorf("FinishedAt should be zero for NULL")
	}
}

func TestGetJob_NotFound(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WillReturnError(sql.ErrNoRows)
	if _, err := GetJob(t.Context(), db, 99); err != sql.ErrNoRows {
		t.Errorf("err = %v, want sql.ErrNoRows", err)
	}
}

func TestListRecentJobs_LimitClamping(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 50}, {-1, 50}, {10, 10}, {200, 200}, {201, 50}, {999, 50},
	}
	for _, c := range cases {
		db, mock := newMock(t)
		mock.ExpectQuery("FROM fetch_jobs ORDER BY id DESC").
			WithArgs(c.want).
			WillReturnRows(jobColumns())
		if _, err := ListRecentJobs(t.Context(), db, c.in); err != nil {
			t.Errorf("ListRecentJobs(%d): %v", c.in, err)
		}
	}
}
func TestListRecentJobs_ScanMapping(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM fetch_jobs ORDER BY id DESC").WithArgs(50).
		WillReturnRows(jobColumns().
			AddRow(int64(3), int64(9), "domjudge", "https://dj", int64(7), "running", "partial", anyTime, nil).
			AddRow(int64(2), nil, "cms", "https://cms", nil, "succeeded", nil, anyTime, anyTime))
	out, err := ListRecentJobs(t.Context(), db, 50)
	if err != nil {
		t.Fatalf("ListRecentJobs: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("got %d, want 2", len(out))
	}
	if out[0].ID != 3 || out[0].SourceID != 9 || out[0].ScoreboardID != 7 ||
		out[0].Status != "running" || out[0].Log != "partial" || !out[0].FinishedAt.IsZero() {
		t.Errorf("row0 mapping wrong: %+v", out[0])
	}
	if out[1].SourceID != 0 || out[1].ScoreboardID != 0 || out[1].Log != "" {
		t.Errorf("row1 null optionals not zeroed: %+v", out[1])
	}
}
