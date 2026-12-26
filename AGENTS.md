# VAULT contributor guide

Single-owner personal finance app. Approved stack: React/TypeScript/Vite/Tailwind/Recharts, Go REST modular monolith, Supabase PostgreSQL and Auth. No additional infrastructure or automatic deployments.

Amounts are integer paise; opening balances are not income. Derive balances from the ledger. Transfers are atomic ledger rows, never income or expenses. Investment accounts represent exactly one holding; replace their ledger balance with the latest manual valuation plus subsequent net transfers for asset totals. Never add both. Transfers between savings, emergency and investment accounts are excluded from aggregate net contributions. Never seed financial activity.

Backend owns calculations and validation. All database operations require the verified owner ID. Composite foreign keys prevent cross-owner references. RLS is enabled with no direct client financial access. Do not expose database secrets to Vite. Auth must fail closed; never add a demo authentication bypass. Do not log tokens or financial payloads.

Preserve existing changes. Keep handlers, services and repository code separate. Use parameterized SQL, bounded requests, contexts and deterministic calculations. Run gofmt, go vet, Go tests, frontend lint/typecheck/tests/build after relevant changes. Add tests for financial and security behavior. Update docs and work status honestly; never claim unexecuted integration checks passed. Production migrations and deployment require explicit user approval.
