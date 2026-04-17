package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/broven/smtp2cf/internal/auth"
	"github.com/broven/smtp2cf/internal/backend"
	cfbackend "github.com/broven/smtp2cf/internal/backend/cloudflare"
	devbackend "github.com/broven/smtp2cf/internal/backend/dev"
	"github.com/broven/smtp2cf/internal/config"
	"github.com/broven/smtp2cf/internal/db"
	"github.com/broven/smtp2cf/internal/server"
)

var version = "dev"

func main() {
	var (
		configPath   = flag.String("config", "config.yaml", "config file path")
		hashPassword = flag.String("hash", "", "print bcrypt hash for this plaintext password and exit")
		showVersion  = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}
	if *hashPassword != "" {
		h, err := db.HashPassword(*hashPassword)
		if err != nil {
			fail(err)
		}
		fmt.Println(h)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fail(err)
	}
	logger := buildLogger(cfg.Log)

	store, err := db.Open(cfg.DB.Path)
	if err != nil {
		fail(err)
	}
	defer store.Close()

	if envUsers := os.Getenv("SMTP_USERS"); envUsers != "" {
		users, err := config.ParseSMTPUsers(envUsers)
		if err != nil {
			fail(err)
		}
		if err := store.SeedFromMap(users); err != nil {
			fail(err)
		}
		logger.Info("seeded users from SMTP_USERS", "count", len(users))
	}

	be, err := buildBackend(cfg)
	if err != nil {
		fail(err)
	}
	defer be.Close()

	tlsCfg, err := buildTLS(cfg.SMTP.TLSCert, cfg.SMTP.TLSKey)
	if err != nil {
		fail(err)
	}

	srv := server.New(server.Options{
		Addr:              cfg.SMTP.Addr,
		Domain:            cfg.SMTP.Domain,
		ReadTimeout:       cfg.SMTP.ReadTimeout,
		WriteTimeout:      cfg.SMTP.WriteTimeout,
		MaxMessageBytes:   cfg.SMTP.MaxMessageBytes,
		MaxRecipients:     cfg.SMTP.MaxRecipients,
		TLSConfig:         tlsCfg,
		AllowInsecureAuth: cfg.SMTP.AllowInsecureAuth,
		Auth:              auth.New(store, cfg.Security.AllowedFromDomains),
		Backend:           be,
		Limiter:           server.NewRateLimiter(cfg.Security.RateLimitPerMin, cfg.Security.RateLimitWindow),
		Logger:            logger,
	})

	logger.Info("smtp2cf starting",
		"addr", cfg.SMTP.Addr,
		"domain", cfg.SMTP.Domain,
		"backend", be.Name(),
		"tls", tlsCfg != nil,
		"version", version,
	)

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server exited", "err", err)
			os.Exit(1)
		}
	case sig := <-sigCh:
		logger.Info("shutdown signal", "sig", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

func buildBackend(cfg *config.Config) (backend.Backend, error) {
	switch cfg.Backend.Type {
	case "", "dev":
		return devbackend.New(cfg.Dev.MaildropDir)
	case "cloudflare":
		return cfbackend.New(cfg.Cloudflare.Endpoint, cfg.Cloudflare.AccountID, cfg.Cloudflare.APIToken, cfg.Cloudflare.Timeout)
	}
	return nil, fmt.Errorf("unknown backend: %s", cfg.Backend.Type)
}

func buildTLS(cert, key string) (*tls.Config, error) {
	if cert == "" || key == "" {
		return nil, nil
	}
	c, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, fmt.Errorf("load tls: %w", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}, nil
}

func buildLogger(c config.LogConfig) *slog.Logger {
	var lvl slog.Level
	switch c.Level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	if c.Format == "text" {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(h)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "smtp2cf:", err)
	os.Exit(1)
}
