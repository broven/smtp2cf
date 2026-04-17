package auth

import (
	"errors"
	"strings"

	"github.com/broven/smtp2cf/internal/db"
)

var (
	ErrAuthFailed        = errors.New("authentication failed")
	ErrDomainNotAllowed  = errors.New("sender domain not allowed")
)

type Authenticator struct {
	store          *db.Store
	allowedDomains map[string]struct{} // lowercased; empty = allow all
}

func New(store *db.Store, allowedDomains []string) *Authenticator {
	set := make(map[string]struct{}, len(allowedDomains))
	for _, d := range allowedDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" {
			set[d] = struct{}{}
		}
	}
	return &Authenticator{store: store, allowedDomains: set}
}

// Verify checks plaintext credentials against the user store.
func (a *Authenticator) Verify(username, password string) error {
	if a.store == nil {
		return ErrAuthFailed
	}
	if err := a.store.Verify(username, password); err != nil {
		return ErrAuthFailed
	}
	return nil
}

// CheckFromDomain returns nil if the sender's domain is permitted.
func (a *Authenticator) CheckFromDomain(from string) error {
	if len(a.allowedDomains) == 0 {
		return nil
	}
	at := strings.LastIndex(from, "@")
	if at < 0 || at == len(from)-1 {
		return ErrDomainNotAllowed
	}
	domain := strings.ToLower(from[at+1:])
	if _, ok := a.allowedDomains[domain]; !ok {
		return ErrDomainNotAllowed
	}
	return nil
}
