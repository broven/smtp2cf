package db

import (
	"path/filepath"
	"testing"
)

func TestUserCRUDAndVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Upsert("alice", hash); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("alice", "secret123"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := s.Verify("alice", "wrong"); err == nil {
		t.Fatal("expected verify fail")
	}
	if err := s.Verify("nobody", "x"); err != ErrUserNotFound {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestSeedFromMap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, _ := Open(path)
	defer s.Close()
	h, _ := HashPassword("p")
	err := s.SeedFromMap(map[string]string{"u1": h, "u2": h})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Verify("u1", "p"); err != nil {
		t.Fatal(err)
	}
}
