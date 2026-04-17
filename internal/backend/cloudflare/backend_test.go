package cloudflare

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/broven/smtp2cf/internal/backend"
	"github.com/broven/smtp2cf/internal/parser"
)

func TestSendSuccess(t *testing.T) {
	var captured sendReq
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer TKN" {
			t.Errorf("auth header: %s", got)
		}
		if !strings.Contains(r.URL.Path, "/accounts/ACC/email/sending/send") {
			t.Errorf("path: %s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &captured)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":true,"errors":[],"result":{"delivered":["a@x.com"],"permanent_bounces":[],"queued":[]}}`))
	}))
	defer ts.Close()

	b, err := New(ts.URL, "ACC", "TKN", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	msg := &parser.Message{
		From: "from@x.com", To: []string{"a@x.com", "b@x.com"},
		Cc: []string{"c@x.com"}, Subject: "hi", Text: "body",
		Attachments: []parser.Attachment{{Filename: "f.txt", ContentType: "text/plain", Content: []byte("hello")}},
	}
	res, err := b.Send(context.Background(), msg, nil)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if len(res.Delivered) != 1 || res.Delivered[0] != "a@x.com" {
		t.Fatalf("delivered: %v", res.Delivered)
	}
	if captured.To != "a@x.com" {
		t.Fatalf("to: %s", captured.To)
	}
	// b@x.com goes to cc when multiple recipients, plus original c@x.com
	if len(captured.Cc) != 2 {
		t.Fatalf("cc: %v", captured.Cc)
	}
	if len(captured.Attachments) != 1 || captured.Attachments[0].Content == "" {
		t.Fatalf("attachments: %+v", captured.Attachments)
	}
}

func TestSendErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		cfCode     int
		wantSMTP   int
	}{
		{"rate_limit", 429, 10004, 451},
		{"server_err", 500, 10002, 451},
		{"too_large", 400, 10202, 552},
		{"bad_format", 400, 10001, 550},
		{"forbidden", 403, 10203, 550},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				w.Write([]byte(`{"success":false,"errors":[{"code":` + itoa(c.cfCode) + `,"message":"x"}]}`))
			}))
			defer ts.Close()
			b, _ := New(ts.URL, "ACC", "TKN", time.Second)
			_, err := b.Send(context.Background(), &parser.Message{
				From: "f@x.com", To: []string{"a@x.com"}, Subject: "s", Text: "t",
			}, nil)
			se, ok := err.(*backend.SendError)
			if !ok {
				t.Fatalf("expected SendError, got %T %v", err, err)
			}
			if se.SMTPCode != c.wantSMTP {
				t.Fatalf("smtp code: got %d want %d", se.SMTPCode, c.wantSMTP)
			}
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
