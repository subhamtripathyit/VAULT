package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"vault/internal/auth"
	"vault/internal/database"
	"vault/internal/services"
)

var UUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type API struct {
	Store      database.Store
	Auth       auth.Verifier
	Origin     string
	now        func() time.Time
	concurrent atomic.Int32
}

func New(store database.Store, verifier auth.Verifier, origin string) http.Handler {
	a := &API{Store: store, Auth: verifier, Origin: origin, now: time.Now}
	return http.HandlerFunc(a.serve)
}
func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func failure(w http.ResponseWriter, status int, message string) {
	write(w, status, map[string]any{"error": map[string]string{"message": message}})
}
func respondError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		failure(w, 504, "Request timed out")
	case errors.Is(err, pgx.ErrNoRows):
		failure(w, 404, "Record does not exist or is unavailable")
	case errors.Is(err, database.ErrConflict):
		failure(w, 409, "Idempotency key was already used for a different operation")
	case errors.Is(err, database.ErrInvalid):
		failure(w, 422, "Check the record and its linked accounts, categories or dates")
	case errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "22"):
		failure(w, 422, "Check input types, dates and numeric ranges")
	case errors.As(err, &pgErr) && (pgErr.Code == "23505" || pgErr.Code == "23503"):
		failure(w, 409, "A duplicate or dependent record exists")
	case errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "23"):
		failure(w, 422, "Required values are missing or invalid")
	default:
		if pgErr != nil {
			slog.Error("database request failed", "sqlstate", pgErr.Code)
		} else {
			slog.Error("request failed", "type", "internal")
		}
		failure(w, 500, "Could not complete request")
	}
}
func (a *API) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if origin := r.Header.Get("Origin"); origin != "" {
		w.Header().Set("Vary", "Origin")
		if origin != a.Origin {
			failure(w, 403, "Origin is not allowed")
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", a.Origin)
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, Backup-Confirmation")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	}
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/health" && r.Method == "GET" {
		write(w, 200, map[string]string{"status": "ok"})
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
		failure(w, 404, "Unknown endpoint")
		return
	}
	defer a.concurrent.Add(-1)
	if a.concurrent.Add(1) > 16 {
		failure(w, 429, "Too many concurrent requests")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	owner, err := a.Auth.Verify(ctx, r.Header.Get("Authorization"))
	if err != nil {
		status := 401
		if errors.Is(err, auth.ErrForbidden) {
			status = 403
		}
		if errors.Is(err, auth.ErrUnavailable) {
			status = 503
		}
		failure(w, status, err.Error())
		return
	}
	if err = a.Store.Initialize(ctx, owner); err != nil {
		respondError(w, err)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
	zone := time.FixedZone("Asia/Kolkata", 19800)
	today := a.now().In(zone).Format("2006-01-02")
	resource := parts[0]
	if resource == "backup" {
		a.backup(w, r.WithContext(ctx), owner, parts)
		return
	}
	if len(parts) == 1 && r.Method == "GET" {
		switch resource {
		case "snapshot", "dashboard", "analytics", "reports":
			snapshot, err := a.Store.Snapshot(ctx, owner)
			if err != nil {
				respondError(w, err)
				return
			}
			if resource == "snapshot" {
				write(w, 200, snapshot)
				return
			}
			month := r.URL.Query().Get("month")
			if month == "" {
				month = today[:7]
			}
			report, err := services.BuildReport(snapshot, month)
			if err != nil {
				failure(w, 422, err.Error())
				return
			}
			if resource == "reports" && r.URL.Query().Get("period") == "year" {
				report = services.BuildAnnual(snapshot, month[:4], report.Trend)
			}
			write(w, 200, report)
			return
		}
	}
	var raw json.RawMessage
	if r.Method == "POST" || r.Method == "PUT" {
		body := http.MaxBytesReader(w, r.Body, 16384)
		data, err := io.ReadAll(body)
		if err != nil || !json.Valid(data) {
			failure(w, 400, "Expected a JSON body under 16 KiB")
			return
		}
		raw = data
	}
	if len(parts) == 1 && resource == "projection" && r.Method == "POST" {
		var input services.ProjectionInput
		if json.Unmarshal(raw, &input) != nil {
			failure(w, 422, "Invalid calculator inputs")
			return
		}
		result, err := services.Calculate(input)
		if err != nil {
			failure(w, 422, err.Error())
			return
		}
		write(w, 200, result)
		return
	}
	if len(parts) == 3 && resource == "recurring-transactions" && parts[2] == "confirm" && UUID.MatchString(parts[1]) && r.Method == "POST" {
		var payload struct {
			Date string `json:"date"`
		}
		if json.Unmarshal(raw, &payload) != nil {
			failure(w, 422, "Invalid occurrence date")
			return
		}
		if _, err = time.Parse("2006-01-02", payload.Date); err != nil {
			failure(w, 422, "Invalid occurrence date")
			return
		}
		if err = a.Store.Confirm(ctx, owner, parts[1], payload.Date, today); err != nil {
			respondError(w, err)
			return
		}
		write(w, 200, map[string]bool{"confirmed": true})
		return
	}
	if _, ok := database.Resources[resource]; !ok {
		failure(w, 404, "Unknown resource")
		return
	}
	id := ""
	if len(parts) == 2 {
		id = parts[1]
	}
	if !(len(parts) == 1 && r.Method == "POST" || len(parts) == 2 && UUID.MatchString(id) && (r.Method == "PUT" || r.Method == "DELETE")) {
		failure(w, 405, "Unsupported method or resource path")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if !UUID.MatchString(key) {
		failure(w, 400, "Idempotency-Key must be a lowercase UUID")
		return
	}
	result, err := a.Store.Mutate(ctx, owner, resource, id, r.Method, key, raw)
	if err != nil {
		respondError(w, err)
		return
	}
	status := 200
	if r.Method == "POST" {
		status = 201
	}
	write(w, status, result)
}
