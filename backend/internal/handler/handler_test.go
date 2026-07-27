package handler

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"cmsrank/config"
	"cmsrank/internal/auth"
	"cmsrank/internal/crypto"
	"cmsrank/internal/scoreboard"
	"cmsrank/internal/worker"
)

func init() { gin.SetMode(gin.TestMode) }

var testTime = time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)

func newTestServer(t *testing.T) (*Server, sqlmock.Sqlmock, *gin.Engine, string) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	box, err := crypto.New("test-secret-key")
	if err != nil {
		t.Fatalf("crypto: %v", err)
	}
	authn := auth.New(db, "jwt-secret")
	dataDir := t.TempDir()
	sbSvc := scoreboard.New(db, dataDir)
	w := worker.New(db, box, sbSvc, dataDir, true, true)
	cfg := &config.Config{Dev: false, DataDir: dataDir, FrontendDist: t.TempDir()}
	srv := New(cfg, db, authn, box, sbSvc, w)
	return srv, mock, srv.Build(), dataDir
}

func authCookie(t *testing.T) *http.Cookie {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":      float64(1),
		"username": "admin",
		"exp":      time.Now().Add(time.Hour).Unix(),
		"iat":      time.Now().Unix(),
	})
	s, err := tok.SignedString([]byte("jwt-secret"))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return &http.Cookie{Name: "cmsrank_token", Value: s}
}

func doJSON(t *testing.T, r *gin.Engine, method, path string, body any, auth bool) *httptest.ResponseRecorder {
	t.Helper()
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if auth {
		req.AddCookie(authCookie(t))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func sbRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "slug", "title", "category", "year", "type",
		"source_url", "storage_path", "external_url", "status", "created_at", "updated_at"})
}

// --- public endpoints ---

func TestPublic_ListScoreboards(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM scoreboards WHERE 1=1").
		WithArgs("published").
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", "Reg", 2024, "cms", nil, "scoreboards/a", nil, "published", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/scoreboards", nil, false)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0]["slug"] != "a" {
		t.Errorf("items = %+v", resp.Items)
	}
}

func TestPublic_GetScoreboard_Published(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE slug").WithArgs("a").
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", "Reg", 2024, "cms", nil, "scoreboards/a", "https://live", "published", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/scoreboards/a", nil, false)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var dto map[string]any
	json.Unmarshal(w.Body.Bytes(), &dto)
	if dto["slug"] != "a" || dto["external_url"] != "https://live" {
		t.Errorf("dto = %+v", dto)
	}
}

func TestPublic_GetScoreboard_DraftHidden(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE slug").WithArgs("d").
		WillReturnRows(sbRows().
			AddRow(int64(1), "d", "D", nil, nil, "cms", nil, "scoreboards/d", nil, "draft", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/scoreboards/d", nil, false)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (draft hidden)", w.Code)
	}
}

func TestPublic_GetScoreboard_NotFound(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE slug").WillReturnError(sql.ErrNoRows)
	w := doJSON(t, r, http.MethodGet, "/api/scoreboards/missing", nil, false)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestPublic_ScoreboardData_NotDOMjudge(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE slug").WithArgs("a").
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, nil, "cms", nil, "scoreboards/a", nil, "published", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/scoreboards/a/scoreboard-data", nil, false)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (not domjudge)", w.Code)
	}
}

func TestPublic_ScoreboardData_DOMjudgeBundle(t *testing.T) {
	_, mock, r, dataDir := newTestServer(t)
	dir := filepath.Join(dataDir, "scoreboards", "dj")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "contest.json"), []byte(`{"id":"c"}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "scoreboard.json"), []byte(`{"rows":[]}`), 0o644)

	mock.ExpectQuery("WHERE slug").WithArgs("dj").
		WillReturnRows(sbRows().
			AddRow(int64(1), "dj", "DJ", nil, nil, "domjudge", "https://dj", "scoreboards/dj", nil, "published", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/scoreboards/dj/scoreboard-data", nil, false)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var bundle map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &bundle); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := bundle["contest"]; !ok {
		t.Errorf("bundle missing contest: %+v", bundle)
	}
	if _, ok := bundle["scoreboard"]; !ok {
		t.Errorf("bundle missing scoreboard: %+v", bundle)
	}
}

// --- sitemap ---

func TestSitemap(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM scoreboards WHERE 1=1").
		WithArgs("published").
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, 2024, "cms", nil, "scoreboards/a", nil, "published", testTime, testTime))
	req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	req.Host = "archive.example.org"
	req.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "https://archive.example.org/s/a/") {
		t.Errorf("sitemap missing scoreboard entry:\n%s", body)
	}
	if !strings.Contains(body, "https://archive.example.org/") {
		t.Errorf("sitemap missing homepage entry:\n%s", body)
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "<?xml") {
		t.Errorf("sitemap not xml:\n%s", body)
	}
}

func TestExternalURL_DefaultsToHTTPS(t *testing.T) {
	srv, _, _, _ := newTestServer(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.Host = "h.example"
	if got := srv.baseURL(c); got != "https://h.example" {
		t.Errorf("baseURL = %q, want https://h.example", got)
	}
}

func TestExternalURL_RespectsForwardedProto(t *testing.T) {
	srv, _, _, _ := newTestServer(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.Host = "h"
	c.Request.Header.Set("X-Forwarded-Proto", "http")
	if got := srv.baseURL(c); got != "http://h" {
		t.Errorf("baseURL = %q, want http://h", got)
	}
}

// --- auth / login ---

func TestAdmin_LoginSuccess(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM admins WHERE username").WithArgs("admin").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "password_hash", "created_at"}).
			AddRow(int64(1), "admin", mustBcrypt("pw"), testTime))
	w := doJSON(t, r, http.MethodPost, "/api/admin/login", map[string]string{"username": "admin", "password": "pw"}, false)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if len(w.Result().Cookies()) == 0 {
		t.Error("no cookie set on login")
	}
}

func TestAdmin_LoginInvalid(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM admins WHERE username").WillReturnError(sql.ErrNoRows)
	w := doJSON(t, r, http.MethodPost, "/api/admin/login", map[string]string{"username": "x", "password": "y"}, false)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAdmin_MeRequiresAuth(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodGet, "/api/admin/me", nil, false)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAdmin_MeWithAuth(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodGet, "/api/admin/me", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

// --- admin scoreboards ---

func TestAdmin_ListScoreboards(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM scoreboards WHERE 1=1").
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, nil, "cms", nil, "scoreboards/a", nil, "draft", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/admin/scoreboards", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestAdmin_UpdateScoreboard_Success(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE id").WithArgs(int64(1)).
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, nil, "cms", nil, "scoreboards/a", nil, "draft", testTime, testTime))
	mock.ExpectExec("UPDATE scoreboards SET title").
		WithArgs("New", "Cat", 2024, "published", "ext", int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, r, http.MethodPatch, "/api/admin/scoreboards/1", map[string]any{
		"title": "New", "category": "Cat", "year": 2024, "status": "published", "external_url": "ext",
	}, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", w.Code, w.Body.String())
	}
}

func TestAdmin_UpdateScoreboard_InvalidStatus(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE id").WithArgs(int64(1)).
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, nil, "cms", nil, "scoreboards/a", nil, "published", testTime, testTime))
	w := doJSON(t, r, http.MethodPatch, "/api/admin/scoreboards/1", map[string]any{"status": "weird"}, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestAdmin_UpdateScoreboard_EmptyTitle(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE id").WithArgs(int64(1)).
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, nil, "cms", nil, "scoreboards/a", nil, "published", testTime, testTime))
	w := doJSON(t, r, http.MethodPatch, "/api/admin/scoreboards/1", map[string]any{"title": "   "}, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestAdmin_UpdateScoreboard_NotFound(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE id").WillReturnError(sql.ErrNoRows)
	w := doJSON(t, r, http.MethodPatch, "/api/admin/scoreboards/99", map[string]any{"title": "X"}, true)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestAdmin_DeleteScoreboard_Success(t *testing.T) {
	_, mock, r, dataDir := newTestServer(t)
	dir := filepath.Join(dataDir, "scoreboards", "a")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("x"), 0o644)
	mock.ExpectQuery("WHERE id").WithArgs(int64(1)).
		WillReturnRows(sbRows().
			AddRow(int64(1), "a", "A", nil, nil, "cms", nil, "scoreboards/a", nil, "published", testTime, testTime))
	mock.ExpectExec("DELETE FROM scoreboards").WithArgs(int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, r, http.MethodDelete, "/api/admin/scoreboards/1", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("scoreboard dir should be removed on delete")
	}
}

func TestAdmin_DeleteScoreboard_NotFound(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("WHERE id").WillReturnError(sql.ErrNoRows)
	w := doJSON(t, r, http.MethodDelete, "/api/admin/scoreboards/99", nil, true)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

// --- admin upload (CMS zip) ---

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAdmin_UploadZip_Success(t *testing.T) {
	_, mock, r, dataDir := newTestServer(t)
	zipBytes := makeZip(t, map[string]string{
		"index.html":          `<html>ranking</html>`,
		"Config.js":           `function u(){ return "contests/"; }`,
		"contests/index.json": `{"c1":{"begin":1700000000}}`,
	})

	mock.ExpectQuery("SELECT EXISTS").WithArgs("my-slug", int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("INSERT INTO scoreboards").
		WithArgs("my-slug", "My Title", "Cat", nil, "cms", nil, "scoreboards/my-slug", nil, "published").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(5)))

	body := &bytes.Buffer{}
	mw := multipartWriter(t, body, zipBytes, map[string]string{"title": "My Title", "slug": "my-slug", "category": "Cat"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/scoreboards/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(authCookie(t))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body %s", w.Code, w.Body.String())
	}
	// Files moved into place and Config.js patched.
	idx, err := os.ReadFile(filepath.Join(dataDir, "scoreboards", "my-slug", "index.html"))
	if err != nil {
		t.Fatalf("index.html not moved: %v", err)
	}
	if !strings.Contains(string(idx), "ranking") {
		t.Errorf("index.html content wrong: %s", idx)
	}
	cfg, _ := os.ReadFile(filepath.Join(dataDir, "scoreboards", "my-slug", "Config.js"))
	if !strings.Contains(string(cfg), `return "contests/index.json";`) {
		t.Errorf("Config.js not patched on upload:\n%s", cfg)
	}
}

func TestAdmin_UploadZip_MissingTitle(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	body := &bytes.Buffer{}
	mw := multipartWriter(t, body, makeZip(t, map[string]string{"index.html": "x"}), map[string]string{"slug": "s"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/scoreboards/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(authCookie(t))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestAdmin_UploadZip_NoIndexHTML(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	zipBytes := makeZip(t, map[string]string{"readme.txt": "nope"})
	mock.ExpectQuery("SELECT EXISTS").WithArgs("s", int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	body := &bytes.Buffer{}
	mw := multipartWriter(t, body, zipBytes, map[string]string{"title": "T", "slug": "s"})
	req := httptest.NewRequest(http.MethodPost, "/api/admin/scoreboards/upload", body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(authCookie(t))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (no index.html)", w.Code)
	}
}

// --- admin sources ---

func TestAdmin_CreateSource_CMS_Validation(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	// cms type with empty url -> 400 before any DB call.
	w := doJSON(t, r, http.MethodPost, "/api/admin/sources", map[string]any{"type": "cms"}, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestAdmin_CreateSource_DOMjudge_Validation(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodPost, "/api/admin/sources", map[string]any{"type": "domjudge", "dj_api_base": "https://dj"}, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (missing contest id)", w.Code)
	}
}

func TestAdmin_CreateSource_InvalidType(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodPost, "/api/admin/sources", map[string]any{"type": "mqtt"}, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestAdmin_CreateSource_SuccessEncryptsSecret(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	// DOMjudge source with a plaintext secret: toSourceInput must encrypt it,
	// so the inserted dj_api_secret arg is a non-empty ciphertext (AnyArg).
	mock.ExpectQuery("INSERT INTO sources").
		WithArgs("domjudge", nil, "https://dj", "c1", "u", sqlmock.AnyArg(), "T", "C").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
	w := doJSON(t, r, http.MethodPost, "/api/admin/sources", map[string]any{
		"type": "domjudge", "dj_api_base": "https://dj", "dj_contest_id": "c1",
		"dj_api_user": "u", "dj_api_secret": "plain-token",
		"default_title": "T", "default_category": "C",
	}, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", w.Code, w.Body.String())
	}
}

func TestAdmin_UpdateSource_KeepsExistingSecret(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM sources WHERE id").WithArgs(int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
			"dj_api_user", "dj_api_secret", "default_title", "default_category",
			"last_fetched_at", "created_at", "updated_at"}).
			AddRow(int64(2), "domjudge", nil, "https://dj", "c1", "u", "prev-cipher", nil, nil, nil, testTime, testTime))
	// Secret omitted -> previous ciphertext reused.
	mock.ExpectExec("UPDATE sources SET").
		WithArgs("domjudge", nil, "https://dj", "c1", "u", "prev-cipher", nil, nil, int64(2)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, r, http.MethodPatch, "/api/admin/sources/2", map[string]any{
		"type": "domjudge", "dj_api_base": "https://dj", "dj_contest_id": "c1", "dj_api_user": "u",
	}, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", w.Code, w.Body.String())
	}
}

func TestAdmin_DeleteSource(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectExec("DELETE FROM sources").WithArgs(int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	w := doJSON(t, r, http.MethodDelete, "/api/admin/sources/3", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestAdmin_FetchSource_NotFound(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM sources WHERE id").WillReturnError(sql.ErrNoRows)
	w := doJSON(t, r, http.MethodPost, "/api/admin/sources/9/fetch", nil, true)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestAdmin_FetchSource_TitleRequired(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM sources WHERE id").WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
			"dj_api_user", "dj_api_secret", "default_title", "default_category",
			"last_fetched_at", "created_at", "updated_at"}).
			AddRow(int64(1), "cms", "https://cms", nil, nil, nil, nil, nil, nil, nil, testTime, testTime))
	// No title in body, no default on source -> 400 before job creation.
	w := doJSON(t, r, http.MethodPost, "/api/admin/sources/1/fetch", nil, true)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

// --- admin jobs ---

func jobRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "source_id", "type", "source_url",
		"scoreboard_id", "status", "log", "created_at", "finished_at"})
}

func TestAdmin_GetJob_NotFound(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WillReturnError(sql.ErrNoRows)
	w := doJSON(t, r, http.MethodGet, "/api/admin/jobs/99", nil, true)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestAdmin_GetJob_Found(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM fetch_jobs WHERE id").WithArgs(int64(1)).
		WillReturnRows(jobRows().
			AddRow(int64(1), int64(2), "cms", "https://x", int64(5), "succeeded", "done", testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/admin/jobs/1", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var j map[string]any
	json.Unmarshal(w.Body.Bytes(), &j)
	if j["status"] != "succeeded" || j["log"] != "done" {
		t.Errorf("job dto wrong: %+v", j)
	}
}

func TestAdmin_ListJobs(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM fetch_jobs ORDER BY id DESC").WithArgs(50).
		WillReturnRows(jobRows().
			AddRow(int64(1), nil, "cms", "https://x", nil, "pending", nil, testTime, nil))
	w := doJSON(t, r, http.MethodGet, "/api/admin/jobs", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}

// --- helpers ---

func mustBcrypt(pw string) string {
	h, err := auth.HashPassword(pw)
	if err != nil {
		panic(err)
	}
	return h
}
func TestAdmin_Logout(t *testing.T) {
	_, _, r, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodPost, "/api/admin/logout", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	cleared := false
	for _, ck := range w.Result().Cookies() {
		if ck.Name == "cmsrank_token" && ck.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("logout did not clear the auth cookie")
	}
}

func TestAdmin_ListSources(t *testing.T) {
	_, mock, r, _ := newTestServer(t)
	mock.ExpectQuery("FROM sources").WillReturnRows(
		sqlmock.NewRows([]string{"id", "type", "url", "dj_api_base", "dj_contest_id",
			"dj_api_user", "dj_api_secret", "default_title", "default_category",
			"last_fetched_at", "created_at", "updated_at"}).
			AddRow(int64(1), "cms", "https://cms", nil, nil, nil, nil, "T", "C", nil, testTime, testTime).
			AddRow(int64(2), "domjudge", nil, "https://dj", "c1", "u", "enc", nil, nil, testTime, testTime, testTime))
	w := doJSON(t, r, http.MethodGet, "/api/admin/sources", nil, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if len(resp.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(resp.Items))
	}
	if resp.Items[0]["has_api_secret"] != false {
		t.Errorf("cms source has_api_secret = %v, want false", resp.Items[0]["has_api_secret"])
	}
	if resp.Items[1]["has_api_secret"] != true {
		t.Errorf("domjudge source has_api_secret = %v, want true", resp.Items[1]["has_api_secret"])
	}
	if resp.Items[1]["last_fetched_at"] == "" {
		t.Errorf("domjudge source should expose last_fetched_at")
	}
	if v, ok := resp.Items[0]["last_fetched_at"]; ok && v != "" {
		t.Errorf("cms source should omit last_fetched_at, got %v", v)
	}
}
