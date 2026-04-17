package parser

import (
	"strings"
	"testing"
)

const sampleSimple = `From: sender@example.com
To: recipient@example.com
Subject: Test subject
Content-Type: text/plain; charset=UTF-8

Hello world
`

const sampleMulti = `From: sender@example.com
To: recipient@example.com
Cc: cc@example.com
Subject: Multipart test
Mime-Version: 1.0
Content-Type: multipart/mixed; boundary=BOUND

--BOUND
Content-Type: multipart/alternative; boundary=ALT

--ALT
Content-Type: text/plain; charset=UTF-8

plain body
--ALT
Content-Type: text/html; charset=UTF-8

<p>html body</p>
--ALT--
--BOUND
Content-Type: text/plain; charset=UTF-8
Content-Disposition: attachment; filename="note.txt"

attached contents
--BOUND--
`

func TestParseSimple(t *testing.T) {
	m, err := Parse(strings.NewReader(sampleSimple), "envelope@from.com", []string{"envelope@to.com"})
	if err != nil {
		t.Fatal(err)
	}
	if m.From != "sender@example.com" {
		t.Fatalf("from: %s", m.From)
	}
	if len(m.To) != 1 || m.To[0] != "recipient@example.com" {
		t.Fatalf("to: %v", m.To)
	}
	if m.Subject != "Test subject" {
		t.Fatalf("subject: %s", m.Subject)
	}
	if strings.TrimSpace(m.Text) != "Hello world" {
		t.Fatalf("text: %q", m.Text)
	}
}

func TestParseMultipartWithAttachment(t *testing.T) {
	m, err := Parse(strings.NewReader(sampleMulti), "env@f.com", []string{"env@t.com"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Text, "plain body") {
		t.Fatalf("text: %q", m.Text)
	}
	if !strings.Contains(m.HTML, "html body") {
		t.Fatalf("html: %q", m.HTML)
	}
	if len(m.Cc) != 1 || m.Cc[0] != "cc@example.com" {
		t.Fatalf("cc: %v", m.Cc)
	}
	if len(m.Attachments) != 1 {
		t.Fatalf("attachments: %d", len(m.Attachments))
	}
	a := m.Attachments[0]
	if a.Filename != "note.txt" || !strings.Contains(string(a.Content), "attached contents") {
		t.Fatalf("attachment: %+v", a)
	}
}

// Falls back to envelope sender when From header missing.
func TestParseEnvelopeFallback(t *testing.T) {
	msg := "Subject: s\nContent-Type: text/plain\n\nbody\n"
	m, err := Parse(strings.NewReader(msg), "envelope@from.com", []string{"rcpt@to.com"})
	if err != nil {
		t.Fatal(err)
	}
	if m.From != "envelope@from.com" {
		t.Fatalf("expected envelope fallback, got %s", m.From)
	}
	if len(m.To) != 1 || m.To[0] != "rcpt@to.com" {
		t.Fatalf("to fallback: %v", m.To)
	}
}
