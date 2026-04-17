package cloudflare

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/broven/smtp2cf/internal/backend"
	"github.com/broven/smtp2cf/internal/parser"
)

type Backend struct {
	endpoint  string
	accountID string
	token     string
	http      *http.Client
}

func New(endpoint, accountID, token string, timeout time.Duration) (*Backend, error) {
	if endpoint == "" {
		endpoint = "https://api.cloudflare.com/client/v4"
	}
	if accountID == "" {
		return nil, fmt.Errorf("cloudflare: account_id required")
	}
	if token == "" {
		return nil, fmt.Errorf("cloudflare: api_token required")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Backend{
		endpoint:  endpoint,
		accountID: accountID,
		token:     token,
		http:      &http.Client{Timeout: timeout},
	}, nil
}

func (b *Backend) Name() string { return "cloudflare" }
func (b *Backend) Close() error { return nil }

type sendReq struct {
	To          string            `json:"to"`
	From        string            `json:"from"`
	Subject     string            `json:"subject"`
	Text        string            `json:"text,omitempty"`
	HTML        string            `json:"html,omitempty"`
	Cc          []string          `json:"cc,omitempty"`
	Bcc         []string          `json:"bcc,omitempty"`
	ReplyTo     string            `json:"reply_to,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Attachments []cfAttachment    `json:"attachments,omitempty"`
}

type cfAttachment struct {
	Content  string `json:"content"`
	Filename string `json:"filename"`
	Type     string `json:"type"`
}

type cfResp struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result struct {
		Delivered        []string `json:"delivered"`
		PermanentBounces []string `json:"permanent_bounces"`
		Queued           []string `json:"queued"`
	} `json:"result"`
}

func (b *Backend) Send(ctx context.Context, msg *parser.Message, _ []byte) (*backend.SendResult, error) {
	if len(msg.To) == 0 {
		return nil, backend.Perm("no recipient")
	}
	payload := b.buildPayload(msg)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, backend.Perm(fmt.Sprintf("marshal: %v", err))
	}
	url := fmt.Sprintf("%s/accounts/%s/email/sending/send", b.endpoint, b.accountID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, backend.Temp(err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+b.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		return nil, backend.Temp(fmt.Sprintf("http: %v", err))
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	return handleResponse(resp.StatusCode, respBody)
}

func (b *Backend) buildPayload(msg *parser.Message) sendReq {
	p := sendReq{
		To:      msg.To[0],
		From:    msg.From,
		Subject: msg.Subject,
		Text:    msg.Text,
		HTML:    msg.HTML,
		Cc:      append(msg.To[1:], msg.Cc...),
		Bcc:     msg.Bcc,
		ReplyTo: msg.ReplyTo,
	}
	if len(msg.Headers) > 0 {
		p.Headers = msg.Headers
	}
	for _, a := range msg.Attachments {
		p.Attachments = append(p.Attachments, cfAttachment{
			Content:  base64.StdEncoding.EncodeToString(a.Content),
			Filename: a.Filename,
			Type:     a.ContentType,
		})
	}
	return p
}

func handleResponse(status int, body []byte) (*backend.SendResult, error) {
	var cr cfResp
	if len(body) > 0 {
		_ = json.Unmarshal(body, &cr)
	}
	if status >= 200 && status < 300 && cr.Success {
		return &backend.SendResult{
			Delivered: cr.Result.Delivered,
			Queued:    cr.Result.Queued,
			Bounced:   cr.Result.PermanentBounces,
		}, nil
	}
	code := 0
	msg := http.StatusText(status)
	if len(cr.Errors) > 0 {
		code = cr.Errors[0].Code
		msg = cr.Errors[0].Message
	}
	return nil, mapError(status, code, msg)
}

// mapError maps Cloudflare HTTP+code pairs to SMTP responses per README spec.
func mapError(httpStatus, cfCode int, message string) *backend.SendError {
	smtpCode := 550
	switch {
	case httpStatus == 429 || cfCode == 10004:
		smtpCode = 451
	case httpStatus >= 500:
		smtpCode = 451
	case cfCode == 10202:
		smtpCode = 552
	case cfCode == 10002:
		smtpCode = 451
	}
	return &backend.SendError{
		SMTPCode: smtpCode,
		Message:  fmt.Sprintf("cloudflare http=%d code=%d: %s", httpStatus, cfCode, message),
	}
}
