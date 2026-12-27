# VAULT

**A private personal finance dashboard for students.**

Track where your money goes, see what you have across accounts, and work toward savings goals in INR. VAULT starts with a configurable ₹50,000 asset goal for 2027 and a three-phase roadmap. On first sign-in, it creates empty accounts and default categories so you can start with your own numbers.

![VAULT dashboard showing balances, cash flow, goals, and recent transactions](docs/media/dashboard.png)

*Dashboard preview with sample data.*

## What you can do

- **Track money in and out.** Log income and expenses, mark spending as necessary or unnecessary, and filter transactions by date, category, or merchant.
- **Move money between accounts.** Track spending, cash, savings, and emergency funds. Transfers update both balances and stay out of income and expense totals.
- **Plan ahead.** Set monthly budgets, get spending warnings, edit savings goals, and track progress against the 2027 roadmap.
- **Track investments manually.** Record contributions, withdrawals, and valuations. Use the calculator to explore hypothetical returns.
- **Review your activity.** See monthly and yearly reports, and confirm recurring transactions when they’re due.

## Run VAULT on Windows

You’ll need **Docker Desktop**, a **Supabase project**, and a local copy of this repository.

1. In Supabase, go to **Authentication → Users**, create and confirm an email/password user for yourself, and copy its **User UID**. Turn off public sign-ups in Auth settings.
2. In **SQL Editor**, run [001_initial.sql](supabase/migrations/001_initial.sql), then [002_plan_scenarios.sql](supabase/migrations/002_plan_scenarios.sql). Run each migration once per project.
3. Open **Connect** and copy your project URL and publishable key. Choose **Direct → Session pooler** to copy the database URI with the password placeholder still in place.
4. Start Docker Desktop, open a terminal in the VAULT folder, and run:

   ```powershell
   powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\Start-VAULT.ps1
   ```

5. Enter the connection details when prompted. The launcher asks for the database password separately and saves the settings in your local, Git-ignored `.env` file.
6. Open [localhost:5173](http://localhost:5173) and sign in with the **Auth user’s email and password**. To check the full flow, add ₹100 of test income, verify your assets increased by ₹100, then delete the test entry.

### Start it again

From the VAULT folder, with Docker Desktop running:

```sh
docker compose up -d
```

Open [localhost:5173](http://localhost:5173). To stop the local containers, run `docker compose down`. Your records stay in Supabase.

### Other platforms

Copy [`.env.example`](.env.example) to `.env` and fill in the project URL, publishable key, owner UID, and complete database URI with TLS enabled. Run `docker compose up --build -d` from the repository root.

## How it fits together

React, TypeScript, Vite, Tailwind CSS, and Recharts power the dashboard. A Go REST API verifies the signed-in owner, applies the financial rules, and reads or writes records in PostgreSQL. Supabase handles sign-in and database hosting. Stored amounts use integer paise, and the app uses Asia/Kolkata for its local date.

| Area | Start here |
| --- | --- |
| API, data model, and access controls | [Architecture](docs/architecture.md) |
| Balances, targets, and projections | [Financial rules](docs/financial-rules.md) |
| Local development, tests, and deployment | [Developer guide](docs/deployment.md) |
| CSV exports, JSON backup and recovery | [Backup guide](docs/backup.md) |
| Supported features and limits | [Implementation status](docs/status.md) |

VAULT is designed for one authorized owner. Investment valuations are manual, and realized gains after withdrawals require cost-basis data beyond the current MVP.
