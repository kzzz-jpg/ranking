package worker

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"cmsrank/internal/crypto"
	"cmsrank/internal/scoreboard"
)

var workerTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func newWorkerTest(t *testing.T) (*Worker, *sql.DB, sqlmock.Sqlmock, string, *crypto.Box) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	box, err := crypto.New("worker-secret-key")
	if err != nil {
		t.Fatalf("crypto: %v", err)
	}
	dataDir := t.TempDir()
	sbSvc := scoreboard.New(db, dataDir)
	w := New(db, box, sbSvc, dataDir, true, true)
	return w, db, mock, dataDir, box
}

func jobCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "source_id", "type", "source_url",
		"scoreboard_id", "status", "log", "created_at", "finished_at"})
}

func sbCols() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "slug", "title", "category", "year", "type",
		"source_url", "storage_path", "external_url", "status", "created_at", "updated_at"})
}

func TestDeriveYear_CMS(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "contests"), 0o755); err != nil {
		t.Fatal(err)
	}
	// begin = 2024-06-01T00:00:00Z -> 1717200000
	if err := os.WriteFile(filepath.Join(dir, "contests", "index.json"),
		[]byte(`{"icpc": {"begin": 1717200000}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	y, ok := deriveYear("cms", dir)
	if !ok || y != 2024 {
		t.Errorf("deriveYear(cms) = %d, %v; want 2024, true", y, ok)
	}
}

func TestDeriveYear_CMS_MissingFile(t *testing.T) {
	y, ok := deriveYear("cms", t.TempDir())
	if ok || y != 0 {
		t.Errorf("deriveYear(cms, no file) = %d, %v; want 0, false", y, ok)
	}
}

func TestDeriveYear_CMS_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "contests"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "contests", "index.json"), []byte("{not json"), 0o644)
	y, ok := deriveYear("cms", dir)
	if ok || y != 0 {
		t.Errorf("deriveYear(cms, bad json) = %d, %v; want 0, false", y, ok)
	}
}

func TestDeriveYear_CMS_ZeroBeginIgnored(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "contests"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "contests", "index.json"),
		[]byte(`{"a": {"begin": 0}, "b": {"begin": 1700000000}}`), 0o644)
	y, ok := deriveYear("cms", dir)
	if !ok || y == 0 {
		t.Errorf("deriveYear(cms) = %d, %v; want a nonzero year, true", y, ok)
	}
}

func TestDeriveYear_DOMjudge(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "contest.json"),
		[]byte(`{"start_time": "2023-11-12T08:00:00+00:00"}`), 0o644)
	y, ok := deriveYear("domjudge", dir)
	if !ok || y != 2023 {
		t.Errorf("deriveYear(domjudge) = %d, %v; want 2023, true", y, ok)
	}
}

func TestDeriveYear_DOMjudge_BadTime(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "contest.json"),
		[]byte(`{"start_time": "not-a-time"}`), 0o644)
	y, ok := deriveYear("domjudge", dir)
	if ok || y != 0 {
		t.Errorf("deriveYear(domjudge, bad time) = %d, %v; want 0, false", y, ok)
	}
}

func TestDeriveYear_UnknownType(t *testing.T) {
	y, ok := deriveYear("mqtt", t.TempDir())
	if ok || y != 0 {
		t.Errorf("deriveYear(unknown) = %d, %v; want 0, false", y, ok)
	}
}

// --- resolveDOMjudgeConfig: token decryption ---

func TestResolveDOMjudgeConfig_DecryptsStoredSecret(t *testing.T) {
	w, _, mock, _, box := newWorkerTest(t)
	cipher, err := box.Encrypt("plain-token")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("FROM sources WHERE id").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
			"dj_api_user", "dj_api_secret", "default_title", "default_category",
			"last_fetched_at", "created_at", "updated_at"}).
			AddRow(int64(7), "domjudge", nil, "https://dj", "c1", "u", cipher, nil, nil, nil, workerTime, workerTime))
	cfg, err := w.resolveDOMjudgeConfig(t.Context(), 7, "fallback")
	if err != nil {
		t.Fatalf("resolveDOMjudgeConfig: %v", err)
	}
	if cfg.APIBase != "https://dj" || cfg.ContestID != "c1" || cfg.APIUser != "u" || cfg.APISecret != "plain-token" {
		t.Errorf("decrypted config wrong: %+v", cfg)
	}
}

func TestResolveDOMjudgeConfig_EmptySecretSkipsDecrypt(t *testing.T) {
	w, _, mock, _, _ := newWorkerTest(t)
	mock.ExpectQuery("FROM sources WHERE id").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
			"dj_api_user", "dj_api_secret", "default_title", "default_category",
			"last_fetched_at", "created_at", "updated_at"}).
			AddRow(int64(7), "domjudge", nil, "https://dj", "c1", "u", "", nil, nil, nil, workerTime, workerTime))
	cfg, err := w.resolveDOMjudgeConfig(t.Context(), 7, "fallback")
	if err != nil {
		t.Fatalf("resolveDOMjudgeConfig: %v", err)
	}
	if cfg.APISecret != "" {
		t.Errorf("APISecret = %q, want empty", cfg.APISecret)
	}
}

func TestResolveDOMjudgeConfig_ZeroSourceIDUsesFallback(t *testing.T) {
	w, _, _, _, _ := newWorkerTest(t)
	cfg, err := w.resolveDOMjudgeConfig(t.Context(), 0, "https://fallback")
	if err != nil {
		t.Fatalf("resolveDOMjudgeConfig: %v", err)
	}
	if cfg.APIBase != "https://fallback" {
		t.Errorf("APIBase = %q, want fallback", cfg.APIBase)
	}
}

func TestResolveDOMjudgeConfig_DecryptFailurePropagates(t *testing.T) {
	w, _, mock, _, _ := newWorkerTest(t)
	mock.ExpectQuery("FROM sources WHERE id").WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
			"dj_api_user", "dj_api_secret", "default_title", "default_category",
			"last_fetched_at", "created_at", "updated_at"}).
			AddRow(int64(7), "domjudge", nil, "https://dj", "c1", "u", "not-valid-ciphertext", nil, nil, nil, workerTime, workerTime))
	if _, err := w.resolveDOMjudgeConfig(t.Context(), 7, ""); err == nil {
		t.Fatal("resolveDOMjudgeConfig with bad ciphertext should error")
	}
}

// --- Worker.Run failure paths (no log lines -> deterministic DB sequence) ---

func TestWorkerRun_UnknownJobTypeFails(t *testing.T) {
	w, _, mock, _, _ := newWorkerTest(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WithArgs(int64(1)).
		WillReturnRows(jobCols().AddRow(int64(1), int64(2), "mqtt", "https://x", int64(5), "running", nil, workerTime, nil))
	mock.ExpectExec("UPDATE fetch_jobs SET status='running'").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("WHERE id").WithArgs(int64(5)).
		WillReturnRows(sbCols().AddRow(int64(5), "s", "S", nil, 2024, "cms", nil, "scoreboards/s", nil, "published", workerTime, workerTime))
	mock.ExpectExec("UPDATE fetch_jobs SET status").
		WithArgs("failed", nil, sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))

	w.Run(1)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestWorkerRun_LoadScoreboardFails(t *testing.T) {
	w, _, mock, _, _ := newWorkerTest(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WithArgs(int64(1)).
		WillReturnRows(jobCols().AddRow(int64(1), int64(2), "cms", "https://x", int64(5), "running", nil, workerTime, nil))
	mock.ExpectExec("UPDATE fetch_jobs SET status='running'").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("WHERE id").WithArgs(int64(5)).WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("UPDATE fetch_jobs SET status").
		WithArgs("failed", nil, sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))

	w.Run(1)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestWorkerRun_CMSDumpErrorFails(t *testing.T) {
	// A CMS server that 404s the required contests/ list -> dumper aborts with
	// no log lines, so the DB sequence is deterministic.
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contests/" {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(rw, "{}")
	}))
	defer srv.Close()

	w, _, mock, _, _ := newWorkerTest(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WithArgs(int64(1)).
		WillReturnRows(jobCols().AddRow(int64(1), int64(2), "cms", srv.URL, int64(5), "running", nil, workerTime, nil))
	mock.ExpectExec("UPDATE fetch_jobs SET status='running'").WithArgs(int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("WHERE id").WithArgs(int64(5)).
		WillReturnRows(sbCols().AddRow(int64(5), "s", "S", nil, 2024, "cms", nil, "scoreboards/s", nil, "published", workerTime, workerTime))
	mock.ExpectExec("UPDATE fetch_jobs SET status").
		WithArgs("failed", nil, sqlmock.AnyArg(), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))

	w.Run(1)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
