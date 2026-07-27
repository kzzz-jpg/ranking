package store

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db, mock
}

var anyTime = time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)

func scoreboardColumns() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "slug", "title", "category", "year", "type",
		"source_url", "storage_path", "external_url", "status", "created_at", "updated_at"})
}

func TestListScoreboards_NoFilter(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM scoreboards WHERE 1=1").WillReturnRows(
		scoreboardColumns().
			AddRow(int64(1), "a", "A", "Reg", 2024, "cms", "src", "scoreboards/a", "ext", "published", anyTime, anyTime).
			AddRow(int64(2), "b", "B", nil, nil, "domjudge", nil, "scoreboards/b", nil, "draft", anyTime, anyTime))
	out, err := ListScoreboards(t.Context(), db, ScoreboardFilter{})
	if err != nil {
		t.Fatalf("ListScoreboards: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("got %d rows, want 2", len(out))
	}
	if out[0].Slug != "a" || out[0].Category != "Reg" || out[0].Year != 2024 {
		t.Errorf("row0 mapping wrong: %+v", out[0])
	}
	// NULL columns map to zero values.
	if out[1].Category != "" || out[1].Year != 0 || out[1].SourceURL != "" || out[1].ExternalURL != "" {
		t.Errorf("NULL columns not zeroed: %+v", out[1])
	}
	if out[1].Type != "domjudge" || out[1].Status != "draft" {
		t.Errorf("non-null columns wrong: %+v", out[1])
	}
}

func TestListScoreboards_WithFilters(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM scoreboards WHERE 1=1").
		WithArgs("Reg", 2024, "cms", "published").
		WillReturnRows(scoreboardColumns())
	out, err := ListScoreboards(t.Context(), db, ScoreboardFilter{
		Category: "Reg", Year: 2024, Type: "cms", Status: "published",
	})
	if err != nil {
		t.Fatalf("ListScoreboards: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("expected empty result, got %d", len(out))
	}
}

func TestListScoreboards_QueryError(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM scoreboards").WillReturnError(sql.ErrConnDone)
	if _, err := ListScoreboards(t.Context(), db, ScoreboardFilter{}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetScoreboardBySlug_Found(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("WHERE slug").WithArgs("a").
		WillReturnRows(scoreboardColumns().
			AddRow(int64(1), "a", "A", "Reg", 2024, "cms", "src", "scoreboards/a", "ext", "published", anyTime, anyTime))
	sb, err := GetScoreboardBySlug(t.Context(), db, "a")
	if err != nil {
		t.Fatalf("GetScoreboardBySlug: %v", err)
	}
	if sb.ID != 1 || sb.Slug != "a" || sb.StoragePath != "scoreboards/a" {
		t.Errorf("mapping wrong: %+v", sb)
	}
}

func TestGetScoreboardBySlug_NotFound(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("WHERE slug").WithArgs("missing").WillReturnError(sql.ErrNoRows)
	if _, err := GetScoreboardBySlug(t.Context(), db, "missing"); err != sql.ErrNoRows {
		t.Errorf("err = %v, want sql.ErrNoRows", err)
	}
}

func TestGetScoreboardByID(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("WHERE id").WithArgs(int64(9)).
		WillReturnRows(scoreboardColumns().
			AddRow(int64(9), "x", "X", nil, nil, "cms", nil, "scoreboards/x", nil, "published", anyTime, anyTime))
	sb, err := GetScoreboard(t.Context(), db, 9)
	if err != nil {
		t.Fatalf("GetScoreboard: %v", err)
	}
	if sb.ID != 9 || sb.Slug != "x" {
		t.Errorf("mapping wrong: %+v", sb)
	}
}

func TestInsertScoreboard(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("INSERT INTO scoreboards").
		WithArgs("slug", "Title", "Reg", 2024, "cms", "src", "scoreboards/slug", "ext", "published").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(42)))
	id, err := InsertScoreboard(t.Context(), db, ScoreboardInput{
		Slug: "slug", Title: "Title", Category: "Reg", Year: 2024, Type: "cms",
		SourceURL: "src", StoragePath: "scoreboards/slug", ExternalURL: "ext", Status: "published",
	})
	if err != nil {
		t.Fatalf("InsertScoreboard: %v", err)
	}
	if id != 42 {
		t.Errorf("id = %d, want 42", id)
	}
}

func TestUpdateScoreboardMeta(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE scoreboards SET title").
		WithArgs("T", "Cat", 2024, "published", "ext", int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := UpdateScoreboardMeta(t.Context(), db, 7, "T", "Cat", 2024, "published", "ext"); err != nil {
		t.Fatalf("UpdateScoreboardMeta: %v", err)
	}
}

func TestSetScoreboardStoragePath(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE scoreboards SET storage_path").
		WithArgs("scoreboards/x", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := SetScoreboardStoragePath(t.Context(), db, 1, "scoreboards/x"); err != nil {
		t.Fatalf("SetScoreboardStoragePath: %v", err)
	}
}

func TestSetScoreboardStatus(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("UPDATE scoreboards SET status").
		WithArgs("published", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := SetScoreboardStatus(t.Context(), db, 1, "published"); err != nil {
		t.Fatalf("SetScoreboardStatus: %v", err)
	}
}

func TestSlugExists(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("slug", int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	taken, err := SlugExists(t.Context(), db, "slug", 0)
	if err != nil {
		t.Fatalf("SlugExists: %v", err)
	}
	if !taken {
		t.Error("SlugExists = false, want true")
	}
}

func TestDeleteScoreboard(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectExec("DELETE FROM scoreboards").WithArgs(int64(5)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := DeleteScoreboard(t.Context(), db, 5); err != nil {
		t.Fatalf("DeleteScoreboard: %v", err)
	}
}

func TestNullable_And_NullableInt(t *testing.T) {
	if nullable("") != nil {
		t.Error("nullable('') should be nil")
	}
	if nullable("x") != "x" {
		t.Error("nullable('x') should be 'x'")
	}
	if nullableInt(0) != nil {
		t.Error("nullableInt(0) should be nil")
	}
	if nullableInt(7) != 7 {
		t.Error("nullableInt(7) should be 7")
	}
	// Guard against accidental change of return types.
	if reflect.TypeOf(nullable("x")).Kind() != reflect.String {
		t.Error("nullable non-empty should return a string")
	}
}
