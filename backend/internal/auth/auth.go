package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"cmsrank/internal/store"
)

const (
	cookieName  = "cmsrank_token"
	tokenMaxAge = 24 * time.Hour
	contextKey  = "admin_id"
)

// Service handles authentication: password hashing, JWT issuing, and request
// guarding.
type Service struct {
	db     *sql.DB
	secret []byte
}

// New creates an auth Service signing tokens with the given HS256 secret.
func New(db *sql.DB, secret string) *Service {
	return &Service{db: db, secret: []byte(secret)}
}

// HashPassword returns a bcrypt hash.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// VerifyPassword checks a plaintext password against a bcrypt hash.
func VerifyPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Login validates credentials and sets a JWT cookie on success.
func (s *Service) Login(c *gin.Context, username, password string) error {
	a, err := store.GetAdminByUsername(c.Request.Context(), s.db, username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("invalid credentials")
		}
		return err
	}
	if !VerifyPassword(a.PasswordHash, password) {
		return errors.New("invalid credentials")
	}
	tok, err := s.issue(a.ID, a.Username)
	if err != nil {
		return err
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(cookieName, tok, int(tokenMaxAge.Seconds()), "/", "", isSecureRequest(c), true)
	return nil
}

// Logout clears the auth cookie.
func (s *Service) Logout(c *gin.Context) {
	c.SetCookie(cookieName, "", -1, "/", "", isSecureRequest(c), true)
}

// isSecureRequest reports whether the request reached the server over TLS,
// either directly or via a reverse proxy advertising X-Forwarded-Proto.
func isSecureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
}

func (s *Service) issue(adminID int64, username string) (string, error) {
	claims := jwt.MapClaims{
		"sub":      adminID,
		"username": username,
		"exp":      time.Now().Add(tokenMaxAge).Unix(),
		"iat":      time.Now().Unix(),
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(s.secret)
}

// Require is Gin middleware protecting admin routes. It validates the JWT from
// the cookie (or Authorization: Bearer) and stores the admin id in context.
func (s *Service) Require() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok := c.GetString(contextKey)
		if tok == "" {
			if v, err := c.Cookie(cookieName); err == nil {
				tok = v
			} else if h := c.GetHeader("Authorization"); strings.HasPrefix(h, "Bearer ") {
				tok = strings.TrimPrefix(h, "Bearer ")
			}
		}
		if tok == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		claims := jwt.MapClaims{}
		parsed, err := jwt.ParseWithClaims(tok, claims, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected signing method")
			}
			return s.secret, nil
		})
		if err != nil || !parsed.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		if v, ok := claims["sub"].(float64); ok {
			c.Set("admin_id", int64(v))
		}
		c.Next()
	}
}

// AdminID returns the authenticated admin id from context, or 0.
func AdminID(c *gin.Context) int64 {
	if v, ok := c.Get("admin_id"); ok {
		if id, ok := v.(int64); ok {
			return id
		}
	}
	return 0
}

// EnsureBootstrapAdmin creates the bootstrap admin from env credentials when no
// admin exists yet.
func EnsureBootstrapAdmin(ctx context.Context, db *sql.DB, username, password string) error {
	exists, err := store.AdminExists(ctx, db)
	if err != nil {
		return err
	}
	if exists || username == "" || password == "" {
		return nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = store.CreateAdmin(ctx, db, username, hash)
	return err
}
