package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/broven/smtp2cf/internal/auth"
	"github.com/broven/smtp2cf/internal/backend"
	"github.com/broven/smtp2cf/internal/parser"
)

type Options struct {
	Addr              string
	Domain            string
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	MaxMessageBytes   int64
	MaxRecipients     int
	TLSConfig         *tls.Config
	AllowInsecureAuth bool
	Auth              *auth.Authenticator
	Backend           backend.Backend
	Limiter           *RateLimiter
	Logger            *slog.Logger
}

// New builds a ready-to-serve *smtp.Server.
func New(opts Options) *smtp.Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	be := &sessionBackend{opts: opts}
	s := smtp.NewServer(be)
	s.Addr = opts.Addr
	s.Domain = opts.Domain
	s.ReadTimeout = opts.ReadTimeout
	s.WriteTimeout = opts.WriteTimeout
	s.MaxMessageBytes = opts.MaxMessageBytes
	s.MaxRecipients = opts.MaxRecipients
	s.TLSConfig = opts.TLSConfig
	s.AllowInsecureAuth = opts.AllowInsecureAuth
	return s
}

type sessionBackend struct {
	opts Options
}

func (b *sessionBackend) NewSession(c *smtp.Conn) (smtp.Session, error) {
	return &session{
		opts:   b.opts,
		logger: b.opts.Logger.With("remote", c.Conn().RemoteAddr().String()),
	}, nil
}

type session struct {
	opts   Options
	logger *slog.Logger

	authed bool
	user   string
	from   string
	to     []string
}

func (s *session) AuthMechanisms() []string {
	if s.opts.Auth == nil {
		return nil
	}
	return []string{sasl.Plain, sasl.Login}
}

func (s *session) Auth(mech string) (sasl.Server, error) {
	if s.opts.Auth == nil {
		return nil, errors.New("auth not available")
	}
	verify := func(user, pass string) error {
		if err := s.opts.Auth.Verify(user, pass); err != nil {
			s.logger.Warn("auth failed", "user", user)
			return err
		}
		s.authed = true
		s.user = user
		s.logger.Info("auth ok", "user", user)
		return nil
	}
	switch mech {
	case sasl.Plain:
		return sasl.NewPlainServer(func(identity, user, pass string) error {
			return verify(user, pass)
		}), nil
	case sasl.Login:
		return newLoginServer(verify), nil
	}
	return nil, fmt.Errorf("unsupported mech: %s", mech)
}

// loginServer is a minimal SASL LOGIN responder (not provided by go-sasl).
type loginServer struct {
	verify func(user, pass string) error
	step   int
	user   string
}

func newLoginServer(verify func(user, pass string) error) sasl.Server {
	return &loginServer{verify: verify}
}

func (l *loginServer) Next(response []byte) (challenge []byte, done bool, err error) {
	switch l.step {
	case 0:
		// RFC 4954: client MAY send username as initial response.
		if len(response) > 0 {
			l.user = string(response)
			l.step = 2
			return []byte("Password:"), false, nil
		}
		l.step = 1
		return []byte("Username:"), false, nil
	case 1:
		l.user = string(response)
		l.step = 2
		return []byte("Password:"), false, nil
	case 2:
		if err := l.verify(l.user, string(response)); err != nil {
			return nil, true, err
		}
		return nil, true, nil
	}
	return nil, true, fmt.Errorf("login: unexpected step %d", l.step)
}

func (s *session) Mail(from string, _ *smtp.MailOptions) error {
	if s.opts.Auth != nil && !s.authed {
		return &smtp.SMTPError{Code: 530, Message: "authentication required"}
	}
	if s.opts.Auth != nil {
		if err := s.opts.Auth.CheckFromDomain(from); err != nil {
			s.logger.Warn("mail from rejected", "from", from, "err", err)
			return &smtp.SMTPError{Code: 550, Message: "sender domain not allowed"}
		}
	}
	if s.opts.Limiter != nil {
		key := s.user
		if key == "" {
			key = from
		}
		if !s.opts.Limiter.Allow(key) {
			s.logger.Warn("rate limited", "key", key)
			return &smtp.SMTPError{Code: 451, Message: "rate limit exceeded"}
		}
	}
	s.from = from
	return nil
}

func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	if s.opts.Auth != nil && !s.authed {
		return &smtp.SMTPError{Code: 530, Message: "authentication required"}
	}
	s.to = append(s.to, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	if len(s.to) == 0 {
		return &smtp.SMTPError{Code: 554, Message: "no recipients"}
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return &smtp.SMTPError{Code: 451, Message: "read data failed"}
	}
	raw := buf.Bytes()

	msg, err := parser.Parse(bytes.NewReader(raw), s.from, s.to)
	if err != nil {
		s.logger.Error("parse failed", "err", err)
		return &smtp.SMTPError{Code: 550, Message: "parse failed"}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := s.opts.Backend.Send(ctx, msg, raw)
	if err != nil {
		code := 451
		if be, ok := err.(*backend.SendError); ok && be.SMTPCode != 0 {
			code = be.SMTPCode
		}
		s.logger.Error("backend send failed", "err", err, "smtp_code", code)
		return &smtp.SMTPError{Code: code, Message: err.Error()}
	}
	s.logger.Info("delivered",
		"backend", s.opts.Backend.Name(),
		"id", res.ID,
		"delivered", res.Delivered,
		"queued", res.Queued,
		"bounced", res.Bounced,
	)
	return nil
}

func (s *session) Reset()        { s.from = ""; s.to = nil }
func (s *session) Logout() error { return nil }
