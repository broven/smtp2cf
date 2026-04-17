package db

import (
	"database/sql"
	"errors"
	"fmt"

	_ "modernc.org/sqlite"
	"golang.org/x/crypto/bcrypt"
)

var ErrUserNotFound = errors.New("user not found")

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	d, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	d.SetMaxOpenConns(1)
	s := &Store{db: d}
	if err := s.migrate(); err != nil {
		d.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS users (
		username TEXT PRIMARY KEY,
		password_hash TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	return err
}

// Upsert inserts or updates the user's bcrypt hash.
func (s *Store) Upsert(username, bcryptHash string) error {
	_, err := s.db.Exec(`INSERT INTO users(username, password_hash) VALUES(?, ?)
		ON CONFLICT(username) DO UPDATE SET password_hash=excluded.password_hash`,
		username, bcryptHash)
	return err
}

func (s *Store) Get(username string) (string, error) {
	var hash string
	err := s.db.QueryRow(`SELECT password_hash FROM users WHERE username=?`, username).Scan(&hash)
	if err == sql.ErrNoRows {
		return "", ErrUserNotFound
	}
	return hash, err
}

// Verify checks a plaintext password against the stored bcrypt hash.
func (s *Store) Verify(username, password string) error {
	hash, err := s.Get(username)
	if err != nil {
		return err
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// SeedFromMap inserts/updates users from {username: bcryptHash}.
func (s *Store) SeedFromMap(users map[string]string) error {
	for u, h := range users {
		if err := s.Upsert(u, h); err != nil {
			return fmt.Errorf("seed user %s: %w", u, err)
		}
	}
	return nil
}

// HashPassword generates a bcrypt hash for a plaintext password.
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	return string(b), err
}
