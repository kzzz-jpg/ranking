package scoreboard

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

var serveAnyTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func TestService_DirAndSlugDir(t *testing.T) {
	s := New(nil, "/var/data")
	if got := s.Dir("scoreboards/x"); got != filepath.Join("/var/data", "scoreboards", "x") {
		t.Errorf("Dir = %q", got)
	}
	if got := s.SlugDir("x"); got != filepath.Join("/var/data", "scoreboards", "x") {
		t.Errorf("SlugDir = %q", got)
	}
}

func TestCleanupDir_Idempotent(t *testing.T) {
	s := New(nil, t.TempDir())
	// Missing dir is fine.
	if err := s.CleanupDir("scoreboards/none"); err != nil {
		t.Errorf("CleanupDir missing: %v", err)
	}
}

func TestCleanupDir_RemovesExisting(t *testing.T) {
	root := t.TempDir()
	s := New(nil, root)
	dir := filepath.Join(root, "scoreboards", "s")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644)
	if err := s.CleanupDir("scoreboards/s"); err != nil {
		t.Fatalf("CleanupDir: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("dir still exists after cleanup")
	}
}

// mountRaw builds a gin engine with the raw handler mounted at /raw and returns
// a sqlmock-backed service so serveRaw can resolve scoreboard metadata.
func mountRaw(t *testing.T, dataDir string) (*Service, *sql.DB, sqlmock.Sqlmock, *gin.Engine) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db, dataDir)
	r := gin.New()
	s.RegisterRaw(r.Group("/raw"))
	return s, db, mock, r
}

func expectCMSBoard(mock sqlmock.Sqlmock, slug, storagePath string) {
	mock.ExpectQuery("WHERE slug").WithArgs(slug).WillReturnRows(
		sqlmock.NewRows([]string{"id", "slug", "title", "category", "year", "type",
			"source_url", "storage_path", "external_url", "status", "created_at", "updated_at"}).
			AddRow(int64(1), slug, "T", nil, nil, "cms", nil, storagePath, nil, "published", serveAnyTime, serveAnyTime))
}

func TestServeRaw_UnknownSlugReturns404(t *testing.T) {
	_, _, mock, r := mountRaw(t, t.TempDir())
	mock.ExpectQuery("WHERE slug").WithArgs("nope").WillReturnError(sql.ErrNoRows)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/nope/", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestServeRaw_NonCMSTypeReturns404(t *testing.T) {
	_, db, mock, r := mountRaw(t, t.TempDir())
	mock.ExpectQuery("WHERE slug").WithArgs("d").WillReturnRows(
		sqlmock.NewRows([]string{"id", "slug", "title", "category", "year", "type",
			"source_url", "storage_path", "external_url", "status", "created_at", "updated_at"}).
			AddRow(int64(1), "d", "T", nil, nil, "domjudge", nil, "scoreboards/d", nil, "published", serveAnyTime, serveAnyTime))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/d/index.html", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for domjudge raw", w.Code)
	}
	db.Close()
}

func TestServeRaw_ServesFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scoreboards", "s")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "Ranking.css"), []byte("body{}"), 0o644)

	_, _, mock, r := mountRaw(t, root)
	expectCMSBoard(mock, "s", "scoreboards/s")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/s/Ranking.css", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "body{}") {
		t.Errorf("body mismatch: %q", w.Body.String())
	}
}

func TestServeRaw_DirectoryReturnsIndexJSON(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scoreboards", "s", "contests")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "index.json"), []byte(`{"c1":{}}`), 0o644)

	_, _, mock, r := mountRaw(t, root)
	expectCMSBoard(mock, "s", "scoreboards/s")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/s/contests/", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if !strings.Contains(w.Body.String(), "c1") {
		t.Errorf("body should be contests index.json: %q", w.Body.String())
	}
}

func TestServeRaw_DirectoryFallsBackToIndexHTML(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scoreboards", "s")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte(`<html></html>`), 0o644)

	_, _, mock, r := mountRaw(t, root)
	expectCMSBoard(mock, "s", "scoreboards/s")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/s/", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "<html>") {
		t.Errorf("body should be index.html: %q", w.Body.String())
	}
}

func TestServeRaw_EmptyDirectoryReturns404(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "scoreboards", "s", "empty"), 0o755)

	_, _, mock, r := mountRaw(t, root)
	expectCMSBoard(mock, "s", "scoreboards/s")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/s/empty/", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for empty dir", w.Code)
	}
}

func TestServeRaw_MissingFileReturns404(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "scoreboards", "s"), 0o755)

	_, _, mock, r := mountRaw(t, root)
	expectCMSBoard(mock, "s", "scoreboards/s")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/s/missing.js", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestServeRaw_TraversalStaysInsideRoot(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "scoreboards", "s"), 0o755)

	_, _, mock, r := mountRaw(t, root)
	expectCMSBoard(mock, "s", "scoreboards/s")
	// Encoded dot-segments reach the handler un-cleaned; the guard must keep
	// the read under the scoreboard root and return 404 rather than escaping.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/raw/s/%2e%2e/%2e%2e/etc/passwd", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (must not escape root)", w.Code)
	}
}
