package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"vault/internal/auth"
	"vault/internal/database"
	"vault/internal/handlers"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}
func run() error {
	supabase := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	key := os.Getenv("SUPABASE_PUBLISHABLE_KEY")
	owner := os.Getenv("VAULT_OWNER_ID")
	origin := os.Getenv("FRONTEND_ORIGIN")
	db := os.Getenv("DATABASE_URL")
	u, err := url.Parse(supabase)
	o, originErr := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
		originErr != nil || o.Host == "" || o.User != nil || o.Path != "" || o.RawQuery != "" || o.Fragment != "" ||
		(o.Scheme != "https" && !(o.Scheme == "http" && (o.Hostname() == "localhost" || o.Hostname() == "127.0.0.1"))) ||
		key == "" || db == "" || !handlers.UUID.MatchString(owner) {
		return errors.New("invalid or missing Supabase, database, owner or origin configuration")
	}
	cfg, err := pgxpool.ParseConfig(db)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	cfg.MaxConns = 8
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	start, closeStart := context.WithTimeout(ctx, 10*time.Second)
	defer closeStart()
	pool, err := pgxpool.NewWithConfig(start, cfg)
	if err != nil {
		return errors.New("could not initialize database pool")
	}
	defer pool.Close()
	if pool.Ping(start) != nil {
		return errors.New("could not connect to database")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	server := &http.Server{Addr: ":" + port, Handler: handlers.New(database.Store{Pool: pool}, auth.Verifier{URL: supabase, Key: key, Owner: owner, Client: client}, origin), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 16 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	slog.Info("VAULT API listening", "port", port)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return errors.New("HTTP server failed")
		}
		return nil
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
