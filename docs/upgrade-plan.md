# VAULT upgrade plan

The existing MVP covers single-owner sign-in, INR ledger and transfers, savings, investments, budgets, goals, roadmap, recurring confirmations, and monthly and yearly reporting. It has a responsive UI and automated ledger and browser tests. CSV export, recovery, the financial intelligence modules, lifestyle modules, and PWA installation are additions.

| Release | Work order | Verification gate |
| --- | --- | --- |
| 1.0 | Audit existing flows, add CSV exports, then versioned backup and recovery | Browser and isolated database tests. Verify export completeness, failed restore rollback, stale preview rejection, and recurring duplicate prevention. |
| 1.1 | Add health, allowance, heatmap, forecasts, simulator and monthly review | Reuse ledger calculation logic and test missing data, calendar boundaries and forecast isolation. |
| 1.2 | Add calendar, wishlist, subscriptions, challenges, journal and debt | Keep expected events separate from ledger entries. Test purchase and repayment cash movements and owner-scoped references. |
| 1.3 | Add PWA installation and surface high-value metrics on the dashboard | Verify mobile installation, offline behavior, session isolation and responsive layouts. |

## Risks and migration strategy

- The report snapshot omits recurring occurrence receipts and mutation receipts. Recovery needs its own explicitly versioned data contract and a safe strategy for stale retries.
- Require an owner-scoped preview and explicit confirmation before any replacement. Revalidate against the latest records in the same transaction that restores them. Test against a disposable database before live acceptance.
- Account movements need a single definition across health, allowance, reviews and forecasting. Debt accounting needs explicit cash and liability or receivable entries to avoid inflating income, spending or net worth.
- The current transaction history filters and pages in the browser. Measure the owner snapshot and report sizes before replacing those endpoints.
- Add only the tables needed by each release with owner scoping, constraints and RLS. Existing financial records and migrations stay in place. Validate upgrades against a disposable database with pre-existing records.
- Keep app shell caching separate from authenticated responses. Offline writes are outside scope.

## Current status

Transaction and report CSV export and versioned JSON recovery are implemented in the 1.0 work. See the [backup guide](backup.md). Releases 1.1 through 1.3 remain planned.
