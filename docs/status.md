# Implementation status

VAULT includes owner sign-in, account and category setup, a ledger with income, expenses and transfers, savings and emergency accounts, manual investment valuations, editable goals and budgets, the 2027 roadmap, reporting, projections, and confirmable recurring entries. The repository includes SQL migrations, Dockerfiles, Compose, Vercel settings, and GitHub Actions.

```text
vault/
  frontend/             React UI, browser tests, Vite and Vercel
  backend/              Go API, financial services and integration tests
  supabase/migrations/ Versioned database schema
  docs/                 Design, rules and deployment
  .github/workflows/    CI checks
```

The foundation uses a single ledger row for both sides of a transfer. Holdings each have an investment account, and historical market value comes from the latest eligible valuation and subsequent transfers. The recurring schedule preserves an anchor date, with short months clamped to their last day. A durable receipt prevents a repeated submission from reviving a deleted ledger entry. Budget warning configuration controls the approaching-limit percentage. Reaching or exceeding 100% has fixed semantics.

Local verification covers financial calculations, budget thresholds, owner authorization, category setup, transaction writes and retries, cross-owner reference rejection, recurring duplicates, valuation and budget writes, and the mobile quick-add flow. The browser test uses simulated Auth and API responses. PostgreSQL integration uses the same migration files on a disposable local instance with test Auth identities.

Live Supabase, Vercel, the production container host and GitHub-hosted CI still need acceptance in their target environments. Use the [manual acceptance checklist](deployment.md#manual-acceptance) after configuring the owner and environment. Production service setup is outside the local verification.

The current release does not compute realized post-withdrawal gains without lot-level cost basis. Transaction paging and filtering are client-side over a consistent single-owner snapshot. Investment history uses manual valuations at period end, and report portfolio gain is cumulative through the selected period end. The emergency fund target is optional and can be created in Goals.
