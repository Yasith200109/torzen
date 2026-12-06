// Command torzen-api serves the TORZEN HTTP API.
//
//	torzen-api                      run the server
//	torzen-api -healthcheck         probe a running server and exit
//	torzen-api create-admin EMAIL   create an administrator (password from TORZEN_ADMIN_PASSWORD)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"torzen/backend/internal/api"
	"torzen/backend/internal/argon2id"
	"torzen/backend/internal/auth"
	"torzen/backend/internal/mail"
	"torzen/backend/internal/pgstore"
)

var version = "dev"

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe a running server and exit")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr := env("TORZEN_ADDR", ":8080")
	var run func() error
	switch {
	case *healthcheck:
		run = func() error { return probe(addr) }
	case flag.Arg(0) == "create-admin":
		run = func() error { return createAdmin(log, flag.Arg(1)) }
	default:
		run = func() error { return serve(addr, log) }
	}
	if err := run(); err != nil {
		log.Error("fatal", "error", err)
		os.Exit(1)
	}
}

// buildAuth connects to PostgreSQL, migrates, and wires the account service.
func buildAuth(ctx context.Context, log *slog.Logger) (*auth.Service, *pgstore.Store, error) {
	url := os.Getenv("TORZEN_DATABASE_URL")
	if url == "" {
		return nil, nil, nil
	}
	store, err := pgstore.Open(ctx, url)
	if err != nil {
		return nil, nil, err
	}
	if err := store.Migrate(ctx); err != nil {
		store.Close()
		return nil, nil, err
	}
	var mailer auth.Mailer = mail.Disabled{Log: log}
	switch {
	case os.Getenv("TORZEN_SMTP_ADDR") != "":
		m, err := mail.NewSMTP(os.Getenv("TORZEN_SMTP_ADDR"), os.Getenv("TORZEN_SMTP_USER"), os.Getenv("TORZEN_SMTP_PASSWORD"), os.Getenv("TORZEN_SMTP_FROM"))
		if err != nil {
			store.Close()
			return nil, nil, err
		}
		mailer = m
	case os.Getenv("TORZEN_DEV_MAIL_LOG") == "true":
		mailer = mail.Log{Log: log}
	}
	svc, err := auth.NewService(store, argon2id.New(4), mailer, env("TORZEN_PUBLIC_URL", "http://localhost:8080"), log)
	if err != nil {
		store.Close()
		return nil, nil, err
	}
	return svc, store, nil
}

func createAdmin(log *slog.Logger, email string) error {
	if email == "" || os.Getenv("TORZEN_ADMIN_PASSWORD") == "" || os.Getenv("TORZEN_DATABASE_URL") == "" {
		return errors.New("usage: TORZEN_DATABASE_URL=… TORZEN_ADMIN_PASSWORD=… torzen-api create-admin EMAIL")
	}
	ctx := context.Background()
	svc, store, err := buildAuth(ctx, log)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := svc.CreateAdmin(ctx, email, os.Getenv("TORZEN_ADMIN_PASSWORD")); err != nil {
		return err
	}
	log.Info("administrator created (nothing happens if the address already had an account)")
	return nil
}

func serve(addr string, log *slog.Logger) error {
	maxUpload, err := positive("TORZEN_MAX_UPLOAD_BYTES", 4<<20)
	if err != nil {
		return err
	}
	rate, err := positive("TORZEN_RATE_PER_SECOND", 5)
	if err != nil {
		return err
	}
	burst, err := positive("TORZEN_RATE_BURST", 20)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc, store, err := buildAuth(ctx, log)
	if err != nil {
		return err
	}
	if store != nil {
		defer store.Close()
		go func() {
			for t := time.NewTicker(time.Hour); ; {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if err := store.PurgeExpired(ctx, time.Now()); err != nil {
						log.Error("purge expired", "error", err)
					}
				}
			}
		}()
	} else {
		log.Warn("TORZEN_DATABASE_URL is not set: accounts are disabled")
	}

	srv := &http.Server{
		Addr: addr,
		Handler: api.New(api.Config{
			Version:        version,
			MaxUploadBytes: maxUpload,
			RatePerSecond:  float64(rate),
			RateBurst:      int(burst),
			TrustProxy:     os.Getenv("TORZEN_TRUST_PROXY") == "true",
			Auth:           svc,
			CookieSecure:   os.Getenv("TORZEN_COOKIE_SECURE") != "false",
		}, log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", addr, "version", version, "accounts", svc != nil)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func probe(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s", res.Status)
	}
	return nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func positive(key string, fallback int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}
