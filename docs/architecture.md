# Architecture and API

```mermaid
flowchart LR
  Browser[React on Vercel] -->|Bearer token and JSON| API[Go container]
  Browser -->|Email and password| Auth[Supabase Auth]
  API -->|Verify access token| Auth
  API -->|Parameterized SQL and owner ID| DB[Supabase PostgreSQL]
```

The Go application separates HTTP handling, Auth verification, financial calculations, and PostgreSQL persistence. Supabase Auth verifies signatures at its user endpoint. Go checks the issuer, authenticated audience, expiration, returned subject, and configured owner. The frontend uses the Auth SDK for session renewal. The Go server limits concurrent requests and request bodies, uses exact origin matching, and omits sensitive request details from logs.

Financial tables live in the private `vault_app` schema. RLS is enabled and browser database roles are denied access. The backend uses a server-only database connection with access to that schema. A privileged connection can bypass RLS, so every statement involving financial data scopes it by the verified owner and the schema uses composite ownership foreign keys. Keep this connection on the backend and out of the frontend, logs, and CI settings.

Accounts and categories provide stable references for ledger rows. Investments link to a dedicated investment account and have dated manual valuations. Goals, budgets, plans and phases are independent of ledger history. Recurring confirmations write a ledger row and a durable occurrence receipt and advance the template in one transaction. Writes for an owner serialize on the owner profile row. The idempotency key receipt is written atomically with the mutation.

| Method and route under `/api/v1` | Result |
| --- | --- |
| GET `/snapshot` | Consistent owner-scoped records for editing and transaction filters |
| GET `/dashboard?month=YYYY-MM` | Monthly totals, month-end balances, goals, budgets, and yearly trend |
| GET `/analytics?month=YYYY-MM` | Month detail and trends for the selected year |
| GET `/reports?month=YYYY-MM&period=month\|year` | Monthly or annual report for the supplied date |
| POST `/{resource}`, PUT `/{resource}/{id}` | Create or replace a record using an `Idempotency-Key` UUID |
| DELETE `/{resource}/{id}` | Delete a transaction, valuation, goal, or budget using an `Idempotency-Key` UUID |
| POST `/recurring-transactions/{id}/confirm` | Confirm the supplied occurrence date. Repeating it leaves one ledger entry. |
| POST `/projection` | Calculate a hypothetical return from amount, duration, and rate inputs |

Backup and restore endpoints are described in the [backup guide](backup.md#api).

Resources are accounts, categories, transactions, investments, valuations, goals, budgets, plans, phases, and recurring-transactions. `GET /health` reports that the HTTP process is running. Errors return `{"error":{"message":"..."}}`. Account and category retirement uses archiving. Recurring templates can be paused. The client filters and pages the owner snapshot, a deliberate tradeoff for a small personal ledger.
