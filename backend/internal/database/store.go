package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"vault/internal/models"
	"vault/internal/services"
)

type Store struct{ Pool *pgxpool.Pool }

type Resource struct {
	Table, Columns, Order string
	Delete                bool
}

var Resources = map[string]Resource{
	"accounts":               {"accounts", "name,kind,opening_balance,opening_date,archived", "name,id", false},
	"categories":             {"categories", "name,kind,archived", "name,id", false},
	"transactions":           {"transactions", "kind,amount,date,source_account_id,destination_account_id,category_id,classification,merchant,description", "date DESC,created_at DESC,id", true},
	"investments":            {"investments", "account_id,name,kind,notes", "name,id", false},
	"valuations":             {"valuations", "investment_id,amount,date", "date DESC,id", true},
	"goals":                  {"goals", "name,kind,target,start_date,deadline", "deadline,id", true},
	"budgets":                {"budgets", "name,month,amount,category_id,unnecessary_only,warning_percent", "month DESC,name,id", true},
	"plans":                  {"plans", "name,start_date,end_date,annual_target,internship_conservative,internship_optimistic", "start_date,id", false},
	"phases":                 {"phases", "plan_id,name,start_date,end_date,monthly_savings,monthly_investments", "start_date,id", false},
	"recurring-transactions": {"recurring_transactions", "name,kind,amount,category_id,account_id,classification,frequency,start_date,end_date,next_due_date,active", "next_due_date,id", false},
}

var ErrInvalid = errors.New("invalid record or linked resource")
var ErrConflict = errors.New("the operation conflicts with existing records")

func (s Store) Initialize(ctx context.Context, owner string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "INSERT INTO vault_app.profiles(id) VALUES($1) ON CONFLICT DO NOTHING", owner)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	_, err = tx.Exec(ctx, `INSERT INTO vault_app.categories(user_id,kind,name)
 SELECT $1::uuid,'income',unnest(ARRAY['Pocket money','Internship salary','Freelancing','Gifts','Other income'])
 UNION ALL SELECT $1::uuid,'expense',unnest(ARRAY['Food delivery','Groceries','Snacks','Transport','Education','Gym and fitness','Health','Personal essentials','Entertainment','Subscriptions','Shopping','Other'])`, owner)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO vault_app.accounts(user_id,name,kind,opening_date)
 SELECT $1,name,kind,'1900-01-01' FROM (VALUES ('Spending','spending'),('Cash','cash'),('Savings','savings'),('Emergency fund','emergency')) a(name,kind)`, owner)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO vault_app.goals(user_id,name,kind,target,start_date,deadline) VALUES
 ($1,'2027 asset goal','assets',5000000,'2027-01-01','2027-12-31'),
 ($1,'Monthly contributions','monthly_contribution',200000,'2027-01-01','2027-12-31')`, owner)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH p AS (
 INSERT INTO vault_app.plans(user_id,name,start_date,end_date,annual_target,internship_conservative,internship_optimistic)
 VALUES($1,'2027 financial roadmap','2027-01-01','2027-12-31',5000000,2000000,4800000) RETURNING id)
 INSERT INTO vault_app.phases(user_id,plan_id,name,start_date,end_date,monthly_savings,monthly_investments)
 SELECT $1,p.id,x.name,x.start::date,x.finish::date,x.s,x.i FROM p CROSS JOIN (VALUES
 ('Build a savings base','2027-01-01','2027-03-31',200000,0),
 ('Start investing','2027-04-01','2027-06-30',100000,100000),
 ('Increase investments','2027-07-01','2027-12-31',50000,150000)) x(name,start,finish,s,i)`, owner)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s Store) Snapshot(ctx context.Context, owner string) (models.Snapshot, error) {
	var snapshot models.Snapshot
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return snapshot, err
	}
	defer tx.Rollback(ctx)
	fields := map[string]any{"accounts": &snapshot.Accounts, "categories": &snapshot.Categories, "transactions": &snapshot.Transactions, "investments": &snapshot.Investments, "valuations": &snapshot.Valuations, "goals": &snapshot.Goals, "budgets": &snapshot.Budgets, "plans": &snapshot.Plans, "phases": &snapshot.Phases, "recurring-transactions": &snapshot.Recurring}
	for name, target := range fields {
		r := Resources[name]
		query := fmt.Sprintf("SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]') FROM (SELECT id,%s FROM vault_app.%s WHERE user_id=$1 ORDER BY %s) t", r.Columns, r.Table, r.Order)
		var raw []byte
		if err = tx.QueryRow(ctx, query, owner).Scan(&raw); err != nil {
			return snapshot, err
		}
		if err = json.Unmarshal(raw, target); err != nil {
			return snapshot, err
		}
	}
	return snapshot, tx.Commit(ctx)
}

func (s Store) Mutate(ctx context.Context, owner, resource, id, method, key string, raw json.RawMessage) (json.RawMessage, error) {
	r, ok := Resources[resource]
	if !ok {
		return nil, ErrInvalid
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// The owner row serializes validation, duplicate detection and updates.
	if err = tx.QueryRow(ctx, "SELECT id FROM vault_app.profiles WHERE id=$1 FOR UPDATE", owner).Scan(new(string)); err != nil {
		return nil, err
	}
	fingerprint := method + " " + resource + "/" + id + " " + string(raw)
	var existing string
	var output json.RawMessage
	err = tx.QueryRow(ctx, "SELECT fingerprint,response FROM vault_app.operations WHERE user_id=$1 AND key=$2", owner, key).Scan(&existing, &output)
	if err == nil {
		if existing != fingerprint {
			return nil, ErrConflict
		}
		return output, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if method == "DELETE" {
		if !r.Delete {
			return nil, ErrInvalid
		}
		var deleted string
		err = tx.QueryRow(ctx, "DELETE FROM vault_app."+r.Table+" WHERE user_id=$1 AND id=$2 RETURNING id", owner, id).Scan(&deleted)
		output = json.RawMessage(`{"deleted":true}`)
	} else {
		if err = validate(ctx, tx, owner, resource, id, raw); err != nil {
			return nil, err
		}
		columns := strings.Split(r.Columns, ",")
		var selectColumns []string
		for _, column := range columns {
			selectColumns = append(selectColumns, "input."+column)
		}
		query := ""
		args := []any{owner, raw}
		if method == "POST" {
			query = fmt.Sprintf("WITH changed AS (INSERT INTO vault_app.%s(user_id,%s) SELECT $1,%s FROM jsonb_populate_record(NULL::vault_app.%s,$2::jsonb) input RETURNING id,%s) SELECT to_jsonb(changed) FROM changed", r.Table, r.Columns, strings.Join(selectColumns, ","), r.Table, r.Columns)
		} else {
			query = fmt.Sprintf("WITH changed AS (UPDATE vault_app.%s SET (%s)=(%s) FROM jsonb_populate_record(NULL::vault_app.%s,$2::jsonb) input WHERE %s.user_id=$1 AND %s.id=$3 RETURNING %s.id,%s) SELECT to_jsonb(changed) FROM changed", r.Table, r.Columns, strings.Join(selectColumns, ","), r.Table, r.Table, r.Table, r.Table, qualify(r.Table, columns))
			args = append(args, id)
		}
		err = tx.QueryRow(ctx, query, args...).Scan(&output)
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO vault_app.operations(user_id,key,fingerprint,response) VALUES ($1,$2,$3,$4)", owner, key, fingerprint, output); err != nil {
		return nil, err
	}
	return output, tx.Commit(ctx)
}

func qualify(table string, columns []string) string {
	out := make([]string, len(columns))
	for i, column := range columns {
		out[i] = table + "." + column
	}
	return strings.Join(out, ",")
}

func validate(ctx context.Context, tx pgx.Tx, owner, resource, id string, raw []byte) error {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return ErrInvalid
	}
	r := Resources[resource]
	for k := range m {
		if !strings.Contains(","+r.Columns+",", ","+k+",") {
			return ErrInvalid
		}
	}
	get := func(k string) string { var v string; _ = json.Unmarshal(m[k], &v); return v }
	for _, field := range []string{"date", "opening_date", "month", "start_date", "end_date", "deadline", "next_due_date"} {
		if !strings.Contains(","+r.Columns+",", ","+field+",") {
			continue
		}
		if resource == "recurring-transactions" && field == "end_date" && string(m[field]) == "null" {
			continue
		}
		value := get(field)
		if _, err := time.Parse("2006-01-02", value); err != nil || value < "1900-01-01" || value > "2200-12-31" {
			return ErrInvalid
		}
	}
	check := func(query string, args ...any) error {
		var valid bool
		if err := tx.QueryRow(ctx, query, append([]any{owner}, args...)...).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return ErrInvalid
		}
		return nil
	}
	account := func(a, kind, date string) error {
		return check(`SELECT EXISTS(SELECT 1 FROM vault_app.accounts WHERE user_id=$1 AND id=$2::uuid
   AND ($3='' OR (kind=$3)) AND ($4='' OR opening_date<=NULLIF($4,'')::date)
   AND (NOT archived OR EXISTS(SELECT 1 FROM vault_app.transactions WHERE user_id=$1 AND id=NULLIF($5,'')::uuid AND $2::uuid IN(source_account_id,destination_account_id))))`, a, kind, date, id)
	}
	category := func(c, k string) error {
		return check(`SELECT EXISTS(SELECT 1 FROM vault_app.categories WHERE user_id=$1 AND id=$2::uuid AND kind=$3
   AND (NOT archived OR EXISTS(SELECT 1 FROM vault_app.transactions WHERE user_id=$1 AND id=NULLIF($4,'')::uuid AND category_id=$2::uuid)))`, c, k, id)
	}
	switch resource {
	case "transactions":
		kind := get("kind")
		for _, field := range []string{"source_account_id", "destination_account_id"} {
			if a := get(field); a != "" {
				if err := account(a, "", get("date")); err != nil {
					return err
				}
				if kind != "transfer" {
					if err := check("SELECT EXISTS(SELECT 1 FROM vault_app.accounts WHERE user_id=$1 AND id=$2 AND kind<>'investment')", a); err != nil {
						return err
					}
				}
			}
		}
		if kind != "transfer" {
			return category(get("category_id"), kind)
		}
	case "accounts":
		if id != "" {
			return check(`SELECT EXISTS(SELECT 1 FROM vault_app.accounts a WHERE a.user_id=$1 AND a.id=$2 AND a.kind=$3
   AND NOT EXISTS(SELECT 1 FROM vault_app.transactions t WHERE t.user_id=$1 AND $2 IN(t.source_account_id,t.destination_account_id) AND t.date<$4::date)
   AND NOT EXISTS(SELECT 1 FROM vault_app.investments i JOIN vault_app.valuations v ON v.user_id=i.user_id AND v.investment_id=i.id WHERE i.user_id=$1 AND i.account_id=$2 AND v.date<$4::date))`, id, get("kind"), get("opening_date"))
		}
	case "categories":
		if id != "" {
			return check("SELECT EXISTS(SELECT 1 FROM vault_app.categories WHERE user_id=$1 AND id=$2 AND kind=$3)", id, get("kind"))
		}
	case "investments":
		if err := account(get("account_id"), "investment", ""); err != nil {
			return err
		}
		if id != "" {
			return check("SELECT EXISTS(SELECT 1 FROM vault_app.investments WHERE user_id=$1 AND id=$2 AND account_id=$3)", id, get("account_id"))
		}
	case "valuations":
		return check(`SELECT EXISTS(SELECT 1 FROM vault_app.investments i JOIN vault_app.accounts a ON a.user_id=i.user_id AND a.id=i.account_id
   WHERE i.user_id=$1 AND i.id=$2 AND a.opening_date<=$3::date)`, get("investment_id"), get("date"))
	case "budgets":
		if c := get("category_id"); c != "" {
			return category(c, "expense")
		}
	case "recurring-transactions":
		if err := category(get("category_id"), get("kind")); err != nil {
			return err
		}
		if err := account(get("account_id"), "", get("next_due_date")); err != nil {
			return err
		}
		return check("SELECT EXISTS(SELECT 1 FROM vault_app.accounts WHERE user_id=$1 AND id=$2 AND kind<>'investment')", get("account_id"))
	case "phases":
		return check(`SELECT EXISTS(SELECT 1 FROM vault_app.plans WHERE user_id=$1 AND id=$2 AND start_date<=$3::date AND end_date>=$4::date)
   AND NOT EXISTS(SELECT 1 FROM vault_app.phases WHERE user_id=$1 AND start_date<=$4::date AND end_date>=$3::date AND id IS DISTINCT FROM NULLIF($5,'')::uuid)`, get("plan_id"), get("start_date"), get("end_date"), id)
	case "plans":
		if id != "" {
			return check("SELECT NOT EXISTS(SELECT 1 FROM vault_app.phases WHERE user_id=$1 AND plan_id=$2 AND (start_date<$3::date OR end_date>$4::date))", id, get("start_date"), get("end_date"))
		}
	}
	return nil
}

func (s Store) Confirm(ctx context.Context, owner, id, due, today string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = tx.QueryRow(ctx, "SELECT id FROM vault_app.profiles WHERE id=$1 FOR UPDATE", owner).Scan(new(string)); err != nil {
		return err
	}
	var seen bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM vault_app.occurrences WHERE user_id=$1 AND recurring_id=$2 AND date=$3::date)", owner, id, due).Scan(&seen); err != nil {
		return err
	}
	if seen {
		return nil
	}
	var kind, category, account, anchor, frequency string
	var classification, end *string
	var amount int64
	err = tx.QueryRow(ctx, `SELECT r.kind,r.amount,r.category_id,r.account_id,r.classification,r.start_date::text,r.end_date::text,r.frequency
 FROM vault_app.recurring_transactions r JOIN vault_app.categories c ON c.user_id=r.user_id AND c.id=r.category_id
 JOIN vault_app.accounts a ON a.user_id=r.user_id AND a.id=r.account_id
 WHERE r.user_id=$1 AND r.id=$2 AND r.next_due_date=$3::date AND r.next_due_date<=$4::date
 AND r.active AND (r.end_date IS NULL OR r.next_due_date<=r.end_date)
 AND NOT c.archived AND c.kind=r.kind AND NOT a.archived AND a.kind<>'investment' AND a.opening_date<=r.next_due_date`, owner, id, due, today).Scan(&kind, &amount, &category, &account, &classification, &anchor, &end, &frequency)
	if err != nil {
		return err
	}
	next, err := services.NextDue(due, anchor, frequency)
	if err != nil {
		return err
	}
	var source, destination *string
	if kind == "income" {
		destination = &account
	} else {
		source = &account
	}
	_, err = tx.Exec(ctx, `INSERT INTO vault_app.transactions(user_id,kind,amount,date,source_account_id,destination_account_id,category_id,classification,recurring_id,occurrence_date)
 VALUES($1,$2,$3,$4::date,$5,$6,$7,$8,$9,$4::date)`, owner, kind, amount, due, source, destination, category, classification, id)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO vault_app.occurrences(user_id,recurring_id,date) VALUES($1,$2,$3::date)", owner, id, due); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE vault_app.recurring_transactions SET next_due_date=$3::date,active=$4 WHERE user_id=$1 AND id=$2", owner, id, next, end == nil || next <= *end); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
