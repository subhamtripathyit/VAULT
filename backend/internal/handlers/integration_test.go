package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"vault/internal/auth"
	"vault/internal/database"
	"vault/internal/models"
	"vault/internal/services"
)

func TestHealthAndAccessControl(t *testing.T) {
	h := New(database.Store{}, auth.Verifier{}, "https://frontend.example")
	for _, test := range []struct {
		path, origin string
		status       int
	}{
		{"/health", "", 200}, {"/api/v1/snapshot", "", 401}, {"/api/v1/snapshot", "https://other.example", 403},
	} {
		request := httptest.NewRequest("GET", test.path, nil)
		request.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request)
		if w.Code != test.status {
			t.Fatalf("%s: %d", test.path, w.Code)
		}
	}
}

func TestPostgreSQLLedger(t *testing.T) {
	dsn := os.Getenv("VAULT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with migration installed")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const owner = "00000000-0000-4000-8000-000000000001"
	const outsider = "00000000-0000-4000-8000-000000000002"
	if _, err := pool.Exec(ctx, "INSERT INTO auth.users(id) VALUES($1),($2) ON CONFLICT DO NOTHING", owner, outsider); err != nil {
		t.Fatal(err)
	}
	verified := owner
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/user" || r.Header.Get("apikey") != "test" {
			http.Error(w, "invalid", 401)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": verified})
	}))
	defer provider.Close()
	store := database.Store{Pool: pool}
	h := New(store, auth.Verifier{URL: provider.URL, Owner: owner, Key: "test", Client: provider.Client()}, "http://localhost:5173")
	token := func(subject string) string {
		claims, _ := json.Marshal(map[string]any{"sub": subject, "aud": "authenticated", "iss": provider.URL + "/auth/v1", "exp": time.Now().Add(time.Hour).Unix()})
		return "Bearer header." + base64.RawURLEncoding.EncodeToString(claims) + ".mock"
	}
	backupConfirmationHeader := ""
	call := func(method, path, key, body string, status int) []byte {
		t.Helper()
		request := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		request.Header.Set("Authorization", token(verified))
		if backupConfirmationHeader != "" {
			request.Header.Set("Backup-Confirmation", backupConfirmationHeader)
		}
		if key != "" {
			request.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w.Body.Bytes()
	}
	key := func(i int) string { return fmt.Sprintf("00000000-0000-4000-8001-%012d", i) }
	verified = outsider
	call("GET", "snapshot", "", "", 403)
	verified = owner
	var snapshot models.Snapshot
	if err = json.Unmarshal(call("GET", "snapshot", "", "", 200), &snapshot); err != nil {
		t.Fatal(err)
	}
	var cash, savings, income, expense string
	for _, a := range snapshot.Accounts {
		switch a.Kind {
		case "spending":
			cash = a.ID
		case "savings":
			savings = a.ID
		}
	}
	for _, c := range snapshot.Categories {
		switch c.Kind {
		case "income":
			income = c.ID
		case "expense":
			expense = c.ID
		}
	}
	if cash == "" || savings == "" || income == "" || expense == "" {
		t.Fatal("missing defaults")
	}
	record := func(kind string, amount int, source, destination, category, class string) string {
		nullable := func(s string) any {
			if s == "" {
				return nil
			}
			return s
		}
		raw, _ := json.Marshal(map[string]any{"kind": kind, "amount": amount, "date": "2027-01-04", "source_account_id": nullable(source), "destination_account_id": nullable(destination), "category_id": nullable(category), "classification": nullable(class), "merchant": "", "description": ""})
		return string(raw)
	}
	deposit := record("income", 100000, "", cash, income, "")
	first := call("POST", "transactions", key(1), deposit, 201)
	if string(first) != string(call("POST", "transactions", key(1), deposit, 201)) {
		t.Fatal("retry returned a different transaction")
	}
	call("POST", "transactions", key(1), record("income", 200000, "", cash, income, ""), 409)
	purchase := call("POST", "transactions", key(2), record("expense", 10000, cash, "", expense, "necessary"), 201)
	var transaction models.Transaction
	if err = json.Unmarshal(purchase, &transaction); err != nil {
		t.Fatal(err)
	}
	call("POST", "transactions", key(3), record("transfer", 20000, cash, savings, "", ""), 201)
	call("POST", "transactions", key(4), record("transfer", 20000, cash, cash, "", ""), 422)
	call("POST", "transactions", key(5), record("income", -1, "", cash, income, ""), 422)
	call("PUT", "transactions/"+transaction.ID, key(6), record("expense", 15000, cash, "", expense, "unnecessary"), 200)
	var report services.Report
	if err = json.Unmarshal(call("GET", "dashboard?month=2027-01", "", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	if report.Assets != 85000 || report.Income != 100000 || report.Expenses != 15000 || report.Spending != 65000 || report.Contributions != 20000 || report.Unnecessary != 15000 {
		t.Fatalf("unexpected report: %+v", report)
	}
	call("DELETE", "transactions/"+transaction.ID, key(7), "", 200)
	call("POST", "transactions", key(2), record("expense", 10000, cash, "", expense, "necessary"), 201)
	if err = json.Unmarshal(call("GET", "dashboard?month=2027-01", "", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	if report.Assets != 100000 || report.Expenses != 0 {
		t.Fatalf("deleted transaction resurrected: %+v", report)
	}
	if err = store.Initialize(ctx, outsider); err != nil {
		t.Fatal(err)
	}
	other, err := store.Snapshot(ctx, outsider)
	if err != nil || len(other.Accounts) == 0 || len(other.Transactions) != 0 {
		t.Fatalf("unexpected other user's data: %v", err)
	}
	call("POST", "transactions", key(8), record("transfer", 500, cash, other.Accounts[0].ID, "", ""), 422)
	date := "2020-01-01"
	recurrence := fmt.Sprintf(`{"name":"Pocket money","kind":"income","amount":1000,"category_id":%q,"account_id":%q,"classification":null,"frequency":"monthly","start_date":%q,"end_date":null,"next_due_date":%q,"active":true}`, income, cash, date, date)
	var template models.Recurring
	if err = json.Unmarshal(call("POST", "recurring-transactions", key(9), recurrence, 201), &template); err != nil {
		t.Fatal(err)
	}
	confirm := fmt.Sprintf(`{"date":%q}`, date)
	call("POST", "recurring-transactions/"+template.ID+"/confirm", "", confirm, 200)
	call("POST", "recurring-transactions/"+template.ID+"/confirm", "", confirm, 200)
	stored, err := store.Snapshot(ctx, owner)
	if err != nil || len(stored.Transactions) != 3 {
		t.Fatalf("occurrence was duplicated or not inserted: %v, %d", err, len(stored.Transactions))
	}
	accountJSON := call("POST", "accounts", key(10), `{"name":"Index fund","kind":"investment","opening_balance":0,"opening_date":"2027-01-01","archived":false}`, 201)
	var account models.Account
	if err = json.Unmarshal(accountJSON, &account); err != nil {
		t.Fatal(err)
	}
	holdingJSON := call("POST", "investments", key(11), fmt.Sprintf(`{"account_id":%q,"name":"Index fund","kind":"mutual_fund","notes":""}`, account.ID), 201)
	var holding models.Investment
	if err = json.Unmarshal(holdingJSON, &holding); err != nil {
		t.Fatal(err)
	}
	call("POST", "transactions", key(12), record("transfer", 10000, savings, account.ID, "", ""), 201)
	call("POST", "valuations", key(13), fmt.Sprintf(`{"investment_id":%q,"amount":14000,"date":"2027-01-04"}`, holding.ID), 201)
	call("POST", "budgets", key(14), `{"name":"Overall","month":"2027-01-01","amount":10000,"category_id":null,"unnecessary_only":false,"warning_percent":80}`, 201)
	if err = json.Unmarshal(call("GET", "dashboard?month=2027-01", "", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	if report.Investments != 14000 || report.Gain != 4000 || report.Contributions != 20000 || len(report.Budgets) != 1 {
		t.Fatalf("investment or budget write not reflected in report: %+v", report)
	}
	call("POST", "valuations", key(15), fmt.Sprintf(`{"investment_id":%q,"amount":1,"date":"infinity"}`, holding.ID), 422)
	backup := call("GET", "backup", "", "", 200)
	if strings.Contains(string(backup), owner) || strings.Contains(string(backup), "\"operations\"") {
		t.Fatal("backup exposed owner metadata or operational receipts")
	}
	call("POST", "backup/restore", "", string(backup), 400)
	var preview database.BackupPreview
	previewFile := func() {
		if err = json.Unmarshal(call("POST", "backup/preview", "", string(backup), 200), &preview); err != nil {
			t.Fatal(err)
		}
	}
	previewFile()
	before := call("GET", "snapshot", "", "", 200)
	broken := strings.Replace(string(backup), holding.ID, other.Accounts[0].ID, 1)
	call("POST", "backup/preview", "", broken, 409)
	if string(before) != string(call("GET", "snapshot", "", "", 200)) {
		t.Fatal("preview changed data")
	}
	call("POST", "transactions", key(16), record("expense", 1000, cash, "", expense, "necessary"), 201)
	backupConfirmationHeader = preview.Confirmation
	call("POST", "backup/restore", "", string(backup), 409)
	previewFile()
	if preview.Current["transactions"] != preview.Incoming["transactions"]+1 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	backupConfirmationHeader = preview.Confirmation
	call("POST", "backup/restore", "", string(backup), 200)
	call("POST", "recurring-transactions/"+template.ID+"/confirm", "", confirm, 200)
	if string(before) != string(call("GET", "snapshot", "", "", 200)) {
		t.Fatal("restored data mismatch or recurring occurrence duplicated")
	}
	otherAfter, err := store.Snapshot(ctx, outsider)
	if err != nil || len(otherAfter.Accounts) != len(other.Accounts) || len(otherAfter.Transactions) != 0 {
		t.Fatal("restore changed another owner's data")
	}
	verified = outsider
	call("GET", "backup", "", "", 403)
}
