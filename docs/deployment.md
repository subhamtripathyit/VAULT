# Deployment

Use the following steps when you are ready to deploy VAULT yourself.

1. Configure the owner and disable public registration in Supabase. Back up an existing target database before applying the versioned migrations. Use a direct database or session pooler connection with TLS. Use `sslmode=verify-full` and the project CA where your host requires a separate trust file.
2. Build the backend with `docker build -t vault-api ./backend`. Configure its database URL, Supabase project URL and publishable key, owner UUID, exact frontend origin, and host port. Publish the HTTP port through your host’s HTTPS ingress and set the health check to `/health`.
3. Import the repository into Vercel with the root directory set to `frontend`. Configure the three `VITE_*` variables from its environment template. Set `VITE_API_URL` to the HTTPS API origin and use the Vercel URL as `FRONTEND_ORIGIN` on the API.
4. Run the manual acceptance checks with the authorized account and verify logs omit passwords, tokens and financial payloads. The CI workflow checks source and container builds. Production deploy and migration actions are manual.

The migration does not expose the `vault_app` schema to browser access. If using a privileged PostgreSQL connection, protect and rotate its password through the backend host’s secret configuration. A dedicated server-only database role can be provisioned separately with access limited to `vault_app`; because the tables use RLS, that role also needs an appropriate backend-only policy or ownership strategy before it is used.

## Develop without Docker

Install Go 1.26 and Node 24. Set up Supabase as described in the [README](../README.md#run-vault-on-windows). Put the server settings in `.env` at the repository root and the browser settings in `frontend/.env.local` using the respective example files.

In PowerShell from the repository root, load the server settings and run the API:

```powershell
Get-Content .env | ForEach-Object {
  if ($_ -match '^([^#=]+)=(.*)$') {
    [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2], 'Process')
  }
}
Set-Location backend
go run ./cmd/api
```

In a second PowerShell window at the repository root, run:

```powershell
Set-Location frontend
npm.cmd ci
npm.cmd run dev
```

The UI is at [localhost:5173](http://localhost:5173), and the API health endpoint is at [localhost:8080/health](http://localhost:8080/health).

## Run the checks

| Directory | Commands |
| --- | --- |
| `backend` | `go vet ./...`, `go test ./...`, `go build ./...` |
| `frontend` | `npm run lint`, `npm run typecheck`, `npm test`, `npm run build` |
| `frontend` browser tests | `npx playwright install chromium`, then `npm run test:e2e` |

For the PostgreSQL integration test, prepare a fresh, disposable PostgreSQL database. Apply `supabase/test-bootstrap.sql` followed by the migrations in order, set `VAULT_TEST_DATABASE_URL` to the disposable instance, and run `go test ./... -count=1` from `backend`. The browser test simulates Auth and API responses.

## Manual acceptance

- Sign in as the owner and check that a second identity cannot access the records.
- Add, edit, and delete income and expenses. Compare the account balances and report totals.
- Transfer money to savings and from savings to investments. Check that cash flow stays the same and the second transfer leaves combined contribution progress unchanged.
- Record an investment contribution and a manual valuation. Check the assets total, then record a withdrawal and review its history.
- Cross a budget warning threshold, archive a category, and confirm its old transactions still appear.
- Edit a phase, budget, and goal. Check monthly and yearly reports. Confirm a due recurring occurrence twice and verify there is just one ledger entry.
- Repeat quick entry and navigation at a mobile viewport width.
