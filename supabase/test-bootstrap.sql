-- Run only in disposable PostgreSQL. Managed Supabase already provides these objects.
CREATE ROLE anon;
CREATE ROLE authenticated;
CREATE SCHEMA auth;
CREATE TABLE auth.users (id uuid PRIMARY KEY);
