package dev

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/broven/smtp2cf/internal/backend"
	"github.com/broven/smtp2cf/internal/parser"
)

type Backend struct {
	dir string
}

func New(dir string) (*Backend, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", dir, err)
	}
	return &Backend{dir: dir}, nil
}

func (b *Backend) Name() string { return "dev" }

func (b *Backend) Send(ctx context.Context, msg *parser.Message, raw []byte) (*backend.SendResult, error) {
	id := uuid.NewString()
	ts := time.Now().UTC().Format("20060102T150405Z")
	name := fmt.Sprintf("%s_%s.eml", ts, id)
	path := filepath.Join(b.dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return nil, backend.Temp(fmt.Sprintf("write eml: %v", err))
	}
	return &backend.SendResult{
		ID:        id,
		Delivered: append(append([]string(nil), msg.To...), msg.Cc...),
	}, nil
}

func (b *Backend) Close() error { return nil }
