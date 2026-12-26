# Deployment

Use the following steps when you are ready to deploy VAULT yourself.

1. Configure the owner and disable public registration in Supabase. Back up an existing target database before applying the versioned migrations. Use a direct database or session pooler connection with TLS. Use `sslmode=verify-full` and the project CA where your host requires a separate trust file.
2. Build the backend with `docker build -t vault-api ./backend`. Configure its database URL, Supabase project URL and publishable key, owner UUID, exact frontend origin, and host port. Publish the HTTP port through your host’s HTTPS ingress and set the health check to `/health`.
3. Import the repository into Vercel with the root directory set to `frontend`. Configure the three `VITE_*` variables from its environment template. Set `VITE_API_URL` to the HTTPS API origin and use the Vercel URL as `FRONTEND_ORIGIN` on the API.
4. Run the manual acceptance checks with the authorized account and verify logs omit passwords, tokens and financial payloads. The CI workflow checks source and container builds. Production deploy and migration actions are manual.

The migration does not expose the `vault_app` schema to browser access. If using a privileged PostgreSQL connection, protect and rotate its password through the backend host’s secret configuration. A dedicated server-only database role can be provisioned separately with access limited to `vault_app`; because the tables use RLS, that role also needs an appropriate backend-only policy or ownership strategy before it is used.
