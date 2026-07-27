package store

import (
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetAdminByUsername(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM admins WHERE username").WithArgs("admin").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "password_hash", "created_at"}).
			AddRow(int64(1), "admin", "$2a$hash", anyTime))
	a, err := GetAdminByUsername(t.Context(), db, "admin")
	if err != nil {
		t.Fatalf("GetAdminByUsername: %v", err)
	}
	if a.ID != 1 || a.Username != "admin" || a.PasswordHash != "$2a$hash" {
		t.Errorf("mapping wrong: %+v", a)
	}
}

func TestGetAdminByUsername_NotFound(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("FROM admins WHERE username").WillReturnError(sql.ErrNoRows)
	if _, err := GetAdminByUsername(t.Context(), db, "ghost"); err != sql.ErrNoRows {
		t.Errorf("err = %v, want sql.ErrNoRows", err)
	}
}

func TestCreateAdmin(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("INSERT INTO admins").
		WithArgs("root", "$2a$hash").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(2)))
	id, err := CreateAdmin(t.Context(), db, "root", "$2a$hash")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if id != 2 {
		t.Errorf("id = %d, want 2", id)
	}
}

func TestAdminExists(t *testing.T) {
	db, mock := newMock(t)
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	got, err := AdminExists(t.Context(), db)
	if err != nil {
		t.Fatalf("AdminExists: %v", err)
	}
	if got {
		t.Error("AdminExists = true, want false")
	}
}
