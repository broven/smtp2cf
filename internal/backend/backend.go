package backend

import (
	"context"

	"github.com/broven/smtp2cf/internal/parser"
)

// SendResult captures a backend's delivery outcome. Errors returned by Send
// already encode SMTP-appropriate failure codes via SendError.
type SendResult struct {
	ID        string
	Delivered []string
	Queued    []string
	Bounced   []string
}

// SendError lets backends tell the SMTP layer which SMTP response to return.
// SMTPCode is usually 550 (permanent) or 451 (temporary).
type SendError struct {
	SMTPCode int
	Message  string
}

func (e *SendError) Error() string { return e.Message }

func Temp(msg string) *SendError { return &SendError{SMTPCode: 451, Message: msg} }
func Perm(msg string) *SendError { return &SendError{SMTPCode: 550, Message: msg} }

// Backend is the transport that delivers a parsed email.
type Backend interface {
	Send(ctx context.Context, msg *parser.Message, raw []byte) (*SendResult, error)
	Name() string
	Close() error
}

// WebhookEmitter is an optional interface for backends that want to emit
// async delivery status; not implemented in MVP.
type WebhookEmitter interface {
	OnDeliveryStatus(fn func(id string, status string, detail string))
}
