package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	c := Default()
	if c.SMTP.Addr != ":2525" {
		t.Fatalf("addr: %s", c.SMTP.Addr)
	}
	if c.Backend.Type != "dev" {
		t.Fatalf("backend: %s", c.Backend.Type)
	}
}

func TestLoadYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.yaml")
	os.WriteFile(path, []byte("smtp:\n  addr: :1025\nbackend:\n  type: cloudflare\n"), 0o600)
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.SMTP.Addr != ":1025" {
		t.Fatalf("addr: %s", c.SMTP.Addr)
	}
	if c.Backend.Type != "cloudflare" {
		t.Fatalf("backend: %s", c.Backend.Type)
	}
}

func TestEnvOverride(t *testing.T) {
	t.Setenv("SMTP_ADDR", ":9999")
	t.Setenv("BACKEND", "cloudflare")
	t.Setenv("ALLOWED_FROM_DOMAINS", "a.com, b.com")
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.SMTP.Addr != ":9999" {
		t.Fatal("env not applied")
	}
	if c.Backend.Type != "cloudflare" {
		t.Fatal("backend env not applied")
	}
	if len(c.Security.AllowedFromDomains) != 2 || c.Security.AllowedFromDomains[1] != "b.com" {
		t.Fatalf("domains: %v", c.Security.AllowedFromDomains)
	}
}

func TestParseSMTPUsers(t *testing.T) {
	u, err := ParseSMTPUsers("alice:$2a$10$abc,bob:$2a$10$xyz")
	if err != nil {
		t.Fatal(err)
	}
	if u["alice"] != "$2a$10$abc" || u["bob"] != "$2a$10$xyz" {
		t.Fatalf("users: %v", u)
	}
	if _, err := ParseSMTPUsers("bad"); err == nil {
		t.Fatal("expected err")
	}
	m, _ := ParseSMTPUsers("")
	if len(m) != 0 {
		t.Fatal("expected empty")
	}
}
