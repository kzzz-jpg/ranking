package store

import (
	"context"
	"database/sql"
	"time"
)

// Admin is a backend user able to manage scoreboards.
type Admin struct {
	ID           int64
	Username     string
	PasswordHash string
	CreatedAt    time.Time
}

// GetAdminByUsername loads an admin by username. Returns sql.ErrNoRows if missing.
func GetAdminByUsername(ctx context.Context, db *sql.DB, username string) (*Admin, error) {
	a := &Admin{}
	err := db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at FROM admins WHERE username=$1`, username,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// CreateAdmin inserts a new admin with the given bcrypt hash.
func CreateAdmin(ctx context.Context, db *sql.DB, username, passwordHash string) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx,
		`INSERT INTO admins(username, password_hash) VALUES($1,$2) RETURNING id`,
		username, passwordHash,
	).Scan(&id)
	return id, err
}

// AdminExists reports whether any admin row exists.
func AdminExists(ctx context.Context, db *sql.DB) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM admins)`).Scan(&exists)
	return exists, err
}