package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const BackupVersion = 1
const BackupLimit = 8 << 20

type Backup struct {
	Version   int                        `json:"version"`
	CreatedAt time.Time                  `json:"created_at"`
	Records   map[string]json.RawMessage `json:"records"`
}
type BackupPreview struct {
	Incoming     map[string]int `json:"incoming"`
	Current      map[string]int `json:"current"`
	Confirmation string         `json:"confirmation"`
}

type backupTable struct{ name, columns, order string }

// Parent tables precede their children. Every exported field is explicitly selected.
var backupTables = func() []backupTable {
	resources := []string{"accounts", "categories", "plans", "recurring-transactions", "transactions", "investments", "valuations", "goals", "budgets", "phases"}
	tables := make([]backupTable, 0, len(resources)+1)
	for _, name := range resources {
		r := Resources[name]
		cols := "id," + r.Columns + ",created_at,updated_at"
		if name == "transactions" {
			cols += ",recurring_id,occurrence_date"
		}
		tables = append(tables, backupTable{r.Table, cols, "id"})
	}
	return append(tables, backupTable{"occurrences", "recurring_id,date,created_at", "recurring_id,date"})
}()

func readBackup(ctx context.Context, tx pgx.Tx, owner string) (Backup, error) {
	backup := Backup{Version: BackupVersion, CreatedAt: time.Now().UTC(), Records: map[string]json.RawMessage{}}
	for _, table := range backupTables {
		query := fmt.Sprintf("SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY %s),'[]') FROM (SELECT %s FROM vault_app.%s WHERE user_id=$1) t", table.order, table.columns, table.name)
		var raw json.RawMessage
		if err := tx.QueryRow(ctx, query, owner).Scan(&raw); err != nil {
			return Backup{}, err
		}
		backup.Records[table.name] = raw
	}
	return backup, nil
}

func (s Store) ExportBackup(ctx context.Context, owner string) (Backup, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Backup{}, err
	}
	defer tx.Rollback(context.Background())
	backup, err := readBackup(ctx, tx, owner)
	if err != nil {
		return Backup{}, err
	}
	return backup, tx.Commit(ctx)
}

func decodeBackup(raw []byte) (Backup, map[string]int, error) {
	var backup Backup
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&backup) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF ||
		backup.Version != BackupVersion || backup.CreatedAt.IsZero() || len(backup.Records) != len(backupTables) {
		return Backup{}, nil, ErrInvalid
	}
	counts := map[string]int{}
	for _, table := range backupTables {
		data := backup.Records[table.name]
		var rows []map[string]json.RawMessage
		if json.Unmarshal(data, &rows) != nil || rows == nil {
			return Backup{}, nil, ErrInvalid
		}
		columns := strings.Split(table.columns, ",")
		for _, row := range rows {
			if len(row) != len(columns) {
				return Backup{}, nil, ErrInvalid
			}
			for _, column := range columns {
				if _, ok := row[column]; !ok {
					return Backup{}, nil, ErrInvalid
				}
			}
			for _, field := range []string{"opening_date", "date", "month", "start_date", "end_date", "deadline", "next_due_date", "occurrence_date"} {
				value, ok := row[field]
				if !ok || string(value) == "null" {
					continue
				}
				var date string
				if json.Unmarshal(value, &date) != nil {
					return Backup{}, nil, ErrInvalid
				}
				if _, err := time.Parse("2006-01-02", date); err != nil || date < "1900-01-01" || date > "2200-12-31" {
					return Backup{}, nil, ErrInvalid
				}
			}
		}
		counts[table.name] = len(rows)
	}
	return backup, counts, nil
}

// An empty confirmation runs the same constraints as restoration and always rolls back.
// The confirmation binds the reviewed backup to the current owner data, detecting intervening writes.
func (s Store) RestoreBackup(ctx context.Context, owner string, raw []byte, confirmation string) (BackupPreview, error) {
	incoming, counts, err := decodeBackup(raw)
	if err != nil {
		return BackupPreview{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return BackupPreview{}, err
	}
	defer tx.Rollback(context.Background())
	if err = tx.QueryRow(ctx, "SELECT id FROM vault_app.profiles WHERE id=$1 FOR UPDATE", owner).Scan(new(string)); err != nil {
		return BackupPreview{}, err
	}
	current, err := readBackup(ctx, tx, owner)
	if err != nil {
		return BackupPreview{}, err
	}
	baseline, err := json.Marshal(current.Records)
	if err != nil {
		return BackupPreview{}, err
	}
	fingerprint := sha256.New()
	fingerprint.Write([]byte(owner))
	digest := sha256.Sum256(baseline)
	fingerprint.Write(digest[:])
	fingerprint.Write(raw)
	token := hex.EncodeToString(fingerprint.Sum(nil))
	if confirmation != "" && confirmation != token {
		return BackupPreview{}, ErrConflict
	}
	result := BackupPreview{Incoming: counts, Current: map[string]int{}, Confirmation: token}
	for name, records := range current.Records {
		var rows []json.RawMessage
		if err = json.Unmarshal(records, &rows); err != nil {
			return BackupPreview{}, err
		}
		result.Current[name] = len(rows)
	}
	for i := len(backupTables) - 1; i >= 0; i-- {
		if _, err = tx.Exec(ctx, "DELETE FROM vault_app."+backupTables[i].name+" WHERE user_id=$1", owner); err != nil {
			return BackupPreview{}, err
		}
	}
	for _, table := range backupTables {
		query := fmt.Sprintf("INSERT INTO vault_app.%s(user_id,%s) SELECT $1,%s FROM jsonb_populate_recordset(NULL::vault_app.%s,$2::jsonb)", table.name, table.columns, qualify("input", strings.Split(table.columns, ",")), table.name) + " input"
		if _, err = tx.Exec(ctx, query, owner, incoming.Records[table.name]); err != nil {
			return BackupPreview{}, err
		}
	}
	// Match business constraints that sit above the table checks. Archived historical
	// references are valid, but transaction dates and resource kinds must still match.
	var invalid bool
	err = tx.QueryRow(ctx, `SELECT
  EXISTS(SELECT 1 FROM vault_app.transactions t
   LEFT JOIN vault_app.accounts a ON a.user_id=t.user_id AND a.id=t.source_account_id
   LEFT JOIN vault_app.accounts b ON b.user_id=t.user_id AND b.id=t.destination_account_id
   LEFT JOIN vault_app.categories c ON c.user_id=t.user_id AND c.id=t.category_id
   WHERE t.user_id=$1 AND (t.date<a.opening_date OR t.date<b.opening_date OR
    (t.kind<>'transfer' AND ('investment' IN (a.kind,b.kind) OR c.kind<>t.kind)) OR
    ((t.recurring_id IS NULL)<>(t.occurrence_date IS NULL)) OR
    (t.recurring_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM vault_app.occurrences o WHERE o.user_id=t.user_id AND o.recurring_id=t.recurring_id AND o.date=t.occurrence_date))))
  OR EXISTS(SELECT 1 FROM vault_app.investments i JOIN vault_app.accounts a ON a.user_id=i.user_id AND a.id=i.account_id WHERE i.user_id=$1 AND a.kind<>'investment')
  OR EXISTS(SELECT 1 FROM vault_app.valuations v JOIN vault_app.investments i ON i.user_id=v.user_id AND i.id=v.investment_id JOIN vault_app.accounts a ON a.user_id=i.user_id AND a.id=i.account_id WHERE v.user_id=$1 AND v.date<a.opening_date)
  OR EXISTS(SELECT 1 FROM vault_app.budgets b JOIN vault_app.categories c ON c.user_id=b.user_id AND c.id=b.category_id WHERE b.user_id=$1 AND c.kind<>'expense')
  OR EXISTS(SELECT 1 FROM vault_app.phases p JOIN vault_app.plans plan ON plan.user_id=p.user_id AND plan.id=p.plan_id WHERE p.user_id=$1 AND (p.start_date<plan.start_date OR p.end_date>plan.end_date OR EXISTS(SELECT 1 FROM vault_app.phases other WHERE other.user_id=p.user_id AND other.id<>p.id AND other.start_date<=p.end_date AND other.end_date>=p.start_date)))
  OR EXISTS(SELECT 1 FROM vault_app.recurring_transactions r JOIN vault_app.categories c ON c.user_id=r.user_id AND c.id=r.category_id JOIN vault_app.accounts a ON a.user_id=r.user_id AND a.id=r.account_id WHERE r.user_id=$1 AND (c.kind<>r.kind OR a.kind='investment' OR r.next_due_date<a.opening_date OR EXISTS(SELECT 1 FROM vault_app.occurrences o WHERE o.user_id=r.user_id AND o.recurring_id=r.id AND o.date>=r.next_due_date)))`, owner).Scan(&invalid)
	if err != nil {
		return BackupPreview{}, err
	}
	if invalid {
		return BackupPreview{}, ErrInvalid
	}
	if confirmation == "" {
		return result, tx.Rollback(ctx)
	}
	return result, tx.Commit(ctx)
}
