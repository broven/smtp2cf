package test

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/broven/smtp2cf/internal/auth"
	"github.com/broven/smtp2cf/internal/backend"
	devbackend "github.com/broven/smtp2cf/internal/backend/dev"
	"github.com/broven/smtp2cf/internal/db"
	"github.com/broven/smtp2cf/internal/server"
)

func startServer(t *testing.T, allowedDomains []string) (string, string, backend.Backend, *db.Store, func()) {
	t.Helper()
	tmp := t.TempDir()
	maildrop := filepath.Join(tmp, "maildrop")
	store, err := db.Open(filepath.Join(tmp, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := db.HashPassword("pw")
	store.Upsert("alice", hash)
	be, err := devbackend.New(maildrop)
	if err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	srv := server.New(server.Options{
		Addr:              addr,
		Domain:            "localhost",
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		MaxMessageBytes:   5 * 1024 * 1024,
		MaxRecipients:     10,
		AllowInsecureAuth: true,
		Auth:              auth.New(store, allowedDomains),
		Backend:           be,
		Logger:            slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	})
	go func() { _ = srv.ListenAndServe() }()

	if err := waitListen(addr, 2*time.Second); err != nil {
		t.Fatalf("server not ready: %v", err)
	}
	cleanup := func() {
		srv.Shutdown(context.Background())
		store.Close()
	}
	return addr, maildrop, be, store, cleanup
}

func waitListen(addr string, d time.Duration) error {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			c.Close()
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for %s", addr)
}

type smtpConn struct {
	c net.Conn
	r *bufio.Reader
}

func dial(t *testing.T, addr string) *smtpConn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	s := &smtpConn{c: c, r: bufio.NewReader(c)}
	s.read(t, "220")
	return s
}

func (s *smtpConn) cmd(t *testing.T, format string, args ...any) string {
	t.Helper()
	line := fmt.Sprintf(format, args...)
	if _, err := s.c.Write([]byte(line + "\r\n")); err != nil {
		t.Fatalf("write %q: %v", line, err)
	}
	// Read all multi-line response lines.
	var full strings.Builder
	for {
		l, err := s.r.ReadString('\n')
		if err != nil {
			t.Fatalf("read after %q: %v", line, err)
		}
		full.WriteString(l)
		if len(l) >= 4 && l[3] == ' ' {
			break
		}
	}
	return full.String()
}

func (s *smtpConn) read(t *testing.T, want string) string {
	t.Helper()
	var full strings.Builder
	for {
		l, err := s.r.ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		full.WriteString(l)
		if len(l) >= 4 && l[3] == ' ' {
			break
		}
	}
	if !strings.HasPrefix(full.String(), want) {
		t.Fatalf("expected %s, got: %s", want, full.String())
	}
	return full.String()
}

func (s *smtpConn) close() { s.c.Close() }

func authPlain(user, pass string) string {
	raw := "\x00" + user + "\x00" + pass
	return base64.StdEncoding.EncodeToString([]byte(raw))
}

func TestE2E_SendToDevBackend(t *testing.T) {
	addr, maildrop, _, _, cleanup := startServer(t, []string{"mail.example.com"})
	defer cleanup()

	s := dial(t, addr)
	defer s.close()
	s.cmd(t, "EHLO client.test")
	if r := s.cmd(t, "AUTH PLAIN %s", authPlain("alice", "pw")); !strings.HasPrefix(r, "235") {
		t.Fatalf("auth: %s", r)
	}
	if r := s.cmd(t, "MAIL FROM:<alice@mail.example.com>"); !strings.HasPrefix(r, "250") {
		t.Fatalf("mail: %s", r)
	}
	if r := s.cmd(t, "RCPT TO:<recipient@external.com>"); !strings.HasPrefix(r, "250") {
		t.Fatalf("rcpt: %s", r)
	}
	if r := s.cmd(t, "DATA"); !strings.HasPrefix(r, "354") {
		t.Fatalf("data: %s", r)
	}
	body := "From: alice@mail.example.com\r\nTo: recipient@external.com\r\nSubject: E2E\r\nContent-Type: text/plain\r\n\r\nhello e2e\r\n.\r\n"
	if _, err := s.c.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	s.read(t, "250")
	s.cmd(t, "QUIT")

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		entries, _ := os.ReadDir(maildrop)
		if len(entries) == 1 {
			content, _ := os.ReadFile(filepath.Join(maildrop, entries[0].Name()))
			if !strings.Contains(string(content), "E2E") {
				t.Fatalf("eml content: %s", content)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no eml file produced")
}

func TestE2E_AuthFailure(t *testing.T) {
	addr, _, _, _, cleanup := startServer(t, nil)
	defer cleanup()
	s := dial(t, addr)
	defer s.close()
	s.cmd(t, "EHLO client.test")
	r := s.cmd(t, "AUTH PLAIN %s", authPlain("alice", "wrong"))
	if strings.HasPrefix(r, "235") {
		t.Fatalf("expected auth failure, got: %s", r)
	}
}

func TestE2E_DomainWhitelist(t *testing.T) {
	addr, _, _, _, cleanup := startServer(t, []string{"mail.example.com"})
	defer cleanup()
	s := dial(t, addr)
	defer s.close()
	s.cmd(t, "EHLO client.test")
	if r := s.cmd(t, "AUTH PLAIN %s", authPlain("alice", "pw")); !strings.HasPrefix(r, "235") {
		t.Fatalf("auth: %s", r)
	}
	r := s.cmd(t, "MAIL FROM:<alice@wrong.com>")
	if !strings.HasPrefix(r, "550") {
		t.Fatalf("expected 550, got: %s", r)
	}
}
