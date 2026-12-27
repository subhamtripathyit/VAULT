# Back up and restore VAULT

Open **Transactions** and choose **Export all transactions** to download your entire ledger as CSV. Open **Reports**, select a month or year, and choose **Export report CSV** to save the period totals and breakdowns. CSV files are for viewing and analysis. Use JSON for restoration.

## Make a backup

1. Open **Settings → Backup and recovery**.
2. Choose **Download JSON backup** and save the file somewhere only you can access.
3. Check the download completed. VAULT shows the last download initiated on this browser and for the current owner.

The versioned file includes accounts, categories, transactions, recurring templates and occurrence receipts, investments, valuations, plans, phases, goals and budgets. It includes identifiers and dates needed to preserve record links. It leaves out sign-in credentials, access tokens, infrastructure settings, and server-only operation receipts. Treat the file as private financial data.

## Restore a backup

1. Download a fresh backup of your current records before replacing them.
2. Choose the backup file under **Preview a VAULT backup**. Review the current and incoming counts for each record type.
3. Check **I want to replace my current records**, then click **Restore backup**.
4. Check the dashboard, account balances, and recurring entries after the refresh.

A preview runs database validation in a transaction that rolls back. A restore validates again and commits all the records together. If any current data changed after preview, upload the file again to review it against the new state. Existing logins and owner settings are retained. Restore supports version 1 files up to 8 MiB. Server-only mutation receipts already present on the target remain in place to block known request retries.

## API

- `GET /api/v1/backup` downloads an authenticated version 1 JSON backup.
- `POST /api/v1/backup/preview` accepts that file and returns record counts and a confirmation value.
- `POST /api/v1/backup/restore` accepts the same file with `Backup-Confirmation` set to the preview value.

The API accepts backup requests only from the authorized owner. The confirmation binds the file to the owner and current records. Browser access to the database stays disabled.
