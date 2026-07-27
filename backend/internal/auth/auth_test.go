package auth

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func init() { gin.SetMode(gin.TestMode) }

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("s3cret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "s3cret" {
		t.Fatal("hash equals plaintext")
	}
	if !VerifyPassword(hash, "s3cret") {
		t.Error("VerifyPassword rejected correct password")
	}
	if VerifyPassword(hash, "wrong") {
		t.Error("VerifyPassword accepted wrong password")
	}
	// Different hashes for same password (bcrypt salt).
	h2, _ := HashPassword("s3cret")
	if hash == h2 {
		t.Error("two hashes of same password are identical; salt missing")
	}
}

func TestVerifyPassword_MalformedHashReturnsFalse(t *testing.T) {
	if VerifyPassword("not-a-bcrypt-hash", "x") {
		t.Error("VerifyPassword accepted malformed hash")
	}
}

func newAuth(secret string) *Service { return New(nil, secret) }

func makeToken(t *testing.T, secret []byte, claims jwt.MapClaims) string {
	t.Helper()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	if _, ok := claims["iat"]; !ok {
		claims["iat"] = time.Now().Unix()
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, err := tok.SignedString(secret)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func requireReq(t *testing.T, secret string, req *http.Request) (*httptest.ResponseRecorder, int64) {
	t.Helper()
	s := newAuth(secret)
	r := gin.New()
	var capturedID int64
	r.Use(s.Require())
	r.GET("/x", func(c *gin.Context) {
		capturedID = AdminID(c)
		c.Status(http.StatusOK)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w, capturedID
}

func TestRequire_CookieTokenSetsAdminID(t *testing.T) {
	secret := []byte("jwt-secret")
	tok := makeToken(t, secret, jwt.MapClaims{"sub": float64(42), "username": "admin"})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.AddCookie(&http.Cookie{Name: "cmsrank_token", Value: tok})
	w, id := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if id != 42 {
		t.Errorf("admin_id = %d, want 42", id)
	}
}

func TestRequire_BearerHeader(t *testing.T) {
	secret := []byte("jwt-secret")
	tok := makeToken(t, secret, jwt.MapClaims{"sub": float64(7)})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w, _ := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestRequire_MissingToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	w, _ := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestRequire_InvalidToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.AddCookie(&http.Cookie{Name: "cmsrank_token", Value: "garbage"})
	w, _ := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestRequire_WrongSecret(t *testing.T) {
	tok := makeToken(t, []byte("other-secret"), jwt.MapClaims{"sub": float64(1)})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.AddCookie(&http.Cookie{Name: "cmsrank_token", Value: tok})
	w, _ := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestRequire_ExpiredToken(t *testing.T) {
	secret := []byte("jwt-secret")
	tok := makeToken(t, secret, jwt.MapClaims{
		"sub": float64(1),
		"exp": time.Now().Add(-time.Hour).Unix(),
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.AddCookie(&http.Cookie{Name: "cmsrank_token", Value: tok})
	w, _ := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (expired)", w.Code)
	}
}

func TestRequire_RejectsNonHMACAlgorithm(t *testing.T) {
	// A token using alg=none must be rejected; the keyfunc only accepts HMAC.
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{"sub": float64(1)})
	signing, err := tok.SigningString()
	if err != nil {
		t.Fatal(err)
	}
	noneToken := signing + "."
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+noneToken)
	w, _ := requireReq(t, "jwt-secret", req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (alg=none)", w.Code)
	}
}

func TestAdminID_DefaultsToZero(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if got := AdminID(c); got != 0 {
		t.Errorf("AdminID on empty context = %d, want 0", got)
	}
}

// --- Login / bootstrap (DB-backed, via sqlmock) ---

func TestLogin_ValidCredentials(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	hash, _ := HashPassword("pw")
	mock.ExpectQuery("FROM admins WHERE username").
		WithArgs("admin").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "password_hash", "created_at"}).
			AddRow(int64(1), "admin", hash, time.Now()))

	s := New(db, "jwt-secret")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	if err := s.Login(c, "admin", "pw"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	// http-only cookie set.
	found := false
	for _, ck := range w.Result().Cookies() {
		if ck.Name == "cmsrank_token" && ck.HttpOnly {
			found = true
		}
	}
	if !found {
		t.Error("http-only cmsrank_token cookie not set on login")
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	db, mock, _ := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	defer db.Close()
	hash, _ := HashPassword("correct")
	mock.ExpectQuery("FROM admins WHERE username").
		WithArgs("admin").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "password_hash", "created_at"}).
			AddRow(int64(1), "admin", hash, time.Now()))

	s := New(db, "jwt-secret")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	err := s.Login(c, "admin", "wrong")
	if err == nil || err.Error() != "invalid credentials" {
		t.Errorf("Login wrong password err = %v, want 'invalid credentials'", err)
	}
}

func TestLogin_UnknownUser(t *testing.T) {
	db, mock, _ := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	defer db.Close()
	mock.ExpectQuery("FROM admins WHERE username").
		WithArgs("ghost").
		WillReturnError(sql.ErrNoRows)

	s := New(db, "jwt-secret")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	err := s.Login(c, "ghost", "pw")
	if err == nil || err.Error() != "invalid credentials" {
		t.Errorf("Login unknown user err = %v, want 'invalid credentials'", err)
	}
}

func TestEnsureBootstrapAdmin_SkipsWhenAdminExists(t *testing.T) {
	db, mock, _ := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	// No insert expected.
	if err := EnsureBootstrapAdmin(t.Context(), db, "admin", "pw"); err != nil {
		t.Fatalf("EnsureBootstrapAdmin: %v", err)
	}
}

func TestEnsureBootstrapAdmin_SkipsWhenCredsEmpty(t *testing.T) {
	db, mock, _ := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	if err := EnsureBootstrapAdmin(t.Context(), db, "", ""); err != nil {
		t.Fatalf("EnsureBootstrapAdmin: %v", err)
	}
}

func TestEnsureBootstrapAdmin_CreatesWhenEmpty(t *testing.T) {
	db, mock, _ := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	defer db.Close()
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("INSERT INTO admins").
		WithArgs("admin", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
	if err := EnsureBootstrapAdmin(t.Context(), db, "admin", "pw"); err != nil {
		t.Fatalf("EnsureBootstrapAdmin: %v", err)
	}
}
func TestLogout_ClearsCookie(t *testing.T) {
	s := newAuth("jwt-secret")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	s.Logout(c)
	found := false
	for _, ck := range w.Result().Cookies() {
		if ck.Name == "cmsrank_token" && ck.MaxAge < 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("Logout did not set an expired cmsrank_token cookie")
	}
}
