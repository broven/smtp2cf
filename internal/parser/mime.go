package parser

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
)

// Message is the parsed representation of an incoming SMTP DATA payload.
type Message struct {
	From        string
	To          []string
	Cc          []string
	Bcc         []string
	ReplyTo     string
	Subject     string
	Text        string
	HTML        string
	Headers     map[string]string
	Attachments []Attachment
}

type Attachment struct {
	Filename    string
	ContentType string
	Content     []byte
}

// Parse reads a raw RFC5322 message and extracts fields useful for the
// Cloudflare Email Sending API. smtpFrom / smtpTo come from the envelope
// (MAIL FROM / RCPT TO) and are used as fallbacks.
func Parse(r io.Reader, smtpFrom string, smtpTo []string) (*Message, error) {
	mr, err := mail.CreateReader(r)
	if err != nil {
		return nil, fmt.Errorf("read message: %w", err)
	}
	defer mr.Close()

	msg := &Message{
		From:    smtpFrom,
		To:      append([]string(nil), smtpTo...),
		Headers: map[string]string{},
	}

	hdr := mr.Header
	if addrs, err := hdr.AddressList("From"); err == nil && len(addrs) > 0 {
		msg.From = addrs[0].Address
	}
	if addrs, err := hdr.AddressList("To"); err == nil && len(addrs) > 0 {
		msg.To = addrListToStrings(addrs)
	}
	if addrs, err := hdr.AddressList("Cc"); err == nil {
		msg.Cc = addrListToStrings(addrs)
	}
	if addrs, err := hdr.AddressList("Bcc"); err == nil {
		msg.Bcc = addrListToStrings(addrs)
	}
	if addrs, err := hdr.AddressList("Reply-To"); err == nil && len(addrs) > 0 {
		msg.ReplyTo = addrs[0].Address
	}
	if subj, err := hdr.Subject(); err == nil {
		msg.Subject = subj
	}
	collectHeaders(hdr.Header, msg.Headers)

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if message.IsUnknownCharset(err) {
				continue
			}
			return nil, fmt.Errorf("next part: %w", err)
		}
		switch h := part.Header.(type) {
		case *mail.InlineHeader:
			ct, _, _ := h.ContentType()
			body, _ := io.ReadAll(part.Body)
			switch strings.ToLower(ct) {
			case "text/html":
				msg.HTML = string(body)
			default:
				msg.Text = string(body)
			}
		case *mail.AttachmentHeader:
			ct, _, _ := h.ContentType()
			name, _ := h.Filename()
			body, _ := io.ReadAll(part.Body)
			msg.Attachments = append(msg.Attachments, Attachment{
				Filename:    name,
				ContentType: ct,
				Content:     body,
			})
		}
	}
	return msg, nil
}

func addrListToStrings(as []*mail.Address) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		out = append(out, a.Address)
	}
	return out
}

// collectHeaders copies interesting non-address headers for passthrough.
func collectHeaders(h message.Header, into map[string]string) {
	skip := map[string]bool{
		"From": true, "To": true, "Cc": true, "Bcc": true,
		"Subject": true, "Reply-To": true,
		"Content-Type": true, "Content-Transfer-Encoding": true,
		"Mime-Version": true, "MIME-Version": true,
	}
	fields := h.Fields()
	for fields.Next() {
		k := fields.Key()
		if skip[k] {
			continue
		}
		into[k] = fields.Value()
	}
}

// Raw returns the message bytes (useful for dev backend .eml dumps).
func ReadAll(r io.Reader) ([]byte, error) {
	var b bytes.Buffer
	_, err := io.Copy(&b, r)
	return b.Bytes(), err
}
