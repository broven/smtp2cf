package auth

import (
	"path/filepath"
	"testing"

	"github.com/broven/smtp2cf/internal/db"
)

func TestVerify(t *testing.T) {
	s, _ := db.Open(filepath.Join(t.TempDir(), "t.db"))
	defer s.Close()
	h, _ := db.HashPassword("pw")
	s.Upsert("alice", h)
	a := New(s, nil)
	if err := a.Verify("alice", "pw"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := a.Verify("alice", "bad"); err == nil {
		t.Fatal("expected fail")
	}
	if err := a.Verify("nobody", "pw"); err == nil {
		t.Fatal("expected fail")
	}
}

func TestCheckFromDomain(t *testing.T) {
	a := New(nil, []string{"allowed.com", "Other.Com"})
	if err := a.CheckFromDomain("x@allowed.com"); err != nil {
		t.Fatal(err)
	}
	if err := a.CheckFromDomain("x@other.com"); err != nil {
		t.Fatal(err)
	}
	if err := a.CheckFromDomain("x@nope.com"); err == nil {
		t.Fatal("expected deny")
	}
	if err := a.CheckFromDomain("bogus"); err == nil {
		t.Fatal("expected deny")
	}
}

func TestCheckFromDomain_AllowAll(t *testing.T) {
	a := New(nil, nil)
	if err := a.CheckFromDomain("x@anything.com"); err != nil {
		t.Fatal(err)
	}
}
