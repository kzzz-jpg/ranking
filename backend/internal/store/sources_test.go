package store

import (
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func sourceColumns() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
		"dj_api_user", "dj_api_secret", "default_title", "default_category",
		"last_fetched_at", "created_at", "updated_at"})
}

func TestListSources(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM sources").WillReturnRows(
		sourceColumns().
			AddRow(int64(1), "cms", "https://cms", nil, nil, nil, nil, "Title", "Cat", nil, anyTime, anyTime).
			AddRow(int64(2), "domjudge", nil, "https://dj", "c1", "u", "enc", nil, nil, anyTime, anyTime, anyTime),
	)
	out, err := ListSources(t.Context(), db)
	if err != nil {
		t.Fatalf("ListSources: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("got %d, want 2", len(out))
	}
	if out[0].Type != "cms" || out[0].URL != "https://cms" || out[0].DefaultTitle != "Title" {
		t.Errorf("row0 wrong: %+v", out[0])
	}
	if out[0].HasLastFetched() {
		t.Error("row0 should not have last_fetched_at")
	}
	if !out[1].HasLastFetched() {
		t.Error("row1 should have last_fetched_at")
	}
	if out[1].DJContestID != "c1" || out[1].DJAPISecret != "enc" {
		t.Errorf("row1 wrong: %+v", out[1])
	}
}

func TestGetSource(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM sources WHERE id").WithArgs(int64(3)).
		WillReturnRows(sourceColumns().
			AddRow(int64(3), "domjudge", nil, "https://dj", "c1", "u", "enc", "T", "C", anyTime, anyTime, anyTime))
	s, err := GetSource(t.Context(), db, 3)
	if err != nil {
		t.Fatalf("GetSource: %v", err)
	}
	if s.ID != 3 || s.DJAPIBase != "https://dj" || !s.HasLastFetched() {
		t.Errorf("mapping wrong: %+v", s)
	}
}

func TestGetSource_NotFound(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM sources WHERE id").WillReturnError(sql.ErrNoRows)
	if _, err := GetSource(t.Context(), db, 99); err != sql.ErrNoRows {
		t.Errorf("err = %v, want sql.ErrNoRows", err)
	}
}

func TestInsertSource(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("INSERT INTO sources").
		WithArgs("cms", "https://cms", nil, nil, nil, nil, "T", "C").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
	id, err := InsertSource(t.Context(), db, SourceInput{
		Type: "cms", URL: "https://cms", DefaultTitle: "T", DefaultCategory: "C",
	})
	if err != nil {
		t.Fatalf("InsertSource: %v", err)
	}
	if id != 1 {
		t.Errorf("id = %d, want 1", id)
	}
}

func TestUpdateSource(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE sources SET").
		WithArgs("domjudge", nil, "https://dj", "c1", "u", "enc", nil, nil, int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := UpdateSource(t.Context(), db, 2, SourceInput{
		Type: "domjudge", DJAPIBase: "https://dj", DJContestID: "c1",
		DJAPIUser: "u", DJAPISecret: "enc",
	}); err != nil {
		t.Fatalf("UpdateSource: %v", err)
	}
}

func TestDeleteSource(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("DELETE FROM sources").WithArgs(int64(4)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := DeleteSource(t.Context(), db, 4); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
}

func TestTouchSourceFetched(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE sources SET last_fetched_at").WithArgs(int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := TouchSourceFetched(t.Context(), db, 1); err != nil {
		t.Fatalf("TouchSourceFetched: %v", err)
	}
}
