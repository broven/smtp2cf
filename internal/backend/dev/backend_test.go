package dev

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/broven/smtp2cf/internal/parser"
)

func TestDevWritesEml(t *testing.T) {
	dir := t.TempDir()
	b, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("From: a\nTo: b\nSubject: s\n\nbody\n")
	res, err := b.Send(context.Background(), &parser.Message{To: []string{"r@x.com"}}, raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.ID == "" {
		t.Fatal("no id")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("files: %d", len(entries))
	}
	if !strings.HasSuffix(entries[0].Name(), ".eml") {
		t.Fatalf("name: %s", entries[0].Name())
	}
	content, _ := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if !strings.Contains(string(content), "Subject: s") {
		t.Fatalf("content: %s", content)
	}
}
