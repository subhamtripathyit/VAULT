BEGIN;
CREATE SCHEMA IF NOT EXISTS vault_app;
REVOKE ALL ON SCHEMA vault_app FROM PUBLIC, anon, authenticated;

CREATE TABLE vault_app.profiles (
 id uuid PRIMARY KEY REFERENCES auth.users(id), timezone text NOT NULL DEFAULT 'Asia/Kolkata' CHECK(timezone='Asia/Kolkata'),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE vault_app.accounts (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id),
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100),
 kind text NOT NULL CHECK(kind IN ('spending','cash','savings','emergency','investment')),
 opening_balance bigint NOT NULL DEFAULT 0 CHECK(opening_balance BETWEEN 0 AND 1000000000000),
 opening_date date NOT NULL, archived boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id), UNIQUE(user_id,name)
);
CREATE TABLE vault_app.categories (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id),
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100), kind text NOT NULL CHECK(kind IN ('income','expense')), archived boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id), UNIQUE(user_id,kind,name)
);
CREATE TABLE vault_app.recurring_transactions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id),
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100), kind text NOT NULL CHECK(kind IN ('income','expense')),
 amount bigint NOT NULL CHECK(amount BETWEEN 1 AND 1000000000000), category_id uuid NOT NULL, account_id uuid NOT NULL,
 classification text CHECK(classification IN ('necessary','unnecessary')), frequency text NOT NULL CHECK(frequency IN ('weekly','monthly','yearly')),
 start_date date NOT NULL, end_date date, next_due_date date NOT NULL, active boolean NOT NULL DEFAULT true,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id),
 FOREIGN KEY(user_id,category_id) REFERENCES vault_app.categories(user_id,id), FOREIGN KEY(user_id,account_id) REFERENCES vault_app.accounts(user_id,id),
 CHECK(end_date IS NULL OR end_date>=start_date), CHECK(next_due_date>=start_date), CHECK(kind<>'expense' OR classification IS NOT NULL)
);
CREATE TABLE vault_app.transactions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id),
 kind text NOT NULL CHECK(kind IN ('income','expense','transfer')), amount bigint NOT NULL CHECK(amount BETWEEN 1 AND 1000000000000), date date NOT NULL,
 source_account_id uuid, destination_account_id uuid, category_id uuid, classification text CHECK(classification IN ('necessary','unnecessary')),
 merchant text NOT NULL DEFAULT '' CHECK(length(merchant)<=120), description text NOT NULL DEFAULT '' CHECK(length(description)<=1000),
 recurring_id uuid, occurrence_date date,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id), UNIQUE(user_id,recurring_id,occurrence_date),
 FOREIGN KEY(user_id,source_account_id) REFERENCES vault_app.accounts(user_id,id), FOREIGN KEY(user_id,destination_account_id) REFERENCES vault_app.accounts(user_id,id),
 FOREIGN KEY(user_id,category_id) REFERENCES vault_app.categories(user_id,id), FOREIGN KEY(user_id,recurring_id) REFERENCES vault_app.recurring_transactions(user_id,id),
 CHECK((kind='income' AND source_account_id IS NULL AND destination_account_id IS NOT NULL AND category_id IS NOT NULL AND classification IS NULL)
 OR (kind='expense' AND source_account_id IS NOT NULL AND destination_account_id IS NULL AND category_id IS NOT NULL AND classification IS NOT NULL)
 OR (kind='transfer' AND source_account_id IS NOT NULL AND destination_account_id IS NOT NULL AND source_account_id<>destination_account_id AND category_id IS NULL AND classification IS NULL))
);
CREATE TABLE vault_app.investments (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id), account_id uuid NOT NULL,
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100), kind text NOT NULL CHECK(kind IN ('mutual_fund','stock','fixed_deposit','recurring_deposit','other')),
 notes text NOT NULL DEFAULT '' CHECK(length(notes)<=1000), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(user_id,id), UNIQUE(user_id,account_id), FOREIGN KEY(user_id,account_id) REFERENCES vault_app.accounts(user_id,id)
);
CREATE TABLE vault_app.valuations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id), investment_id uuid NOT NULL,
 amount bigint NOT NULL CHECK(amount BETWEEN 0 AND 1000000000000), date date NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id), UNIQUE(user_id,investment_id,date),
 FOREIGN KEY(user_id,investment_id) REFERENCES vault_app.investments(user_id,id)
);
CREATE TABLE vault_app.goals (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id),
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100), kind text NOT NULL CHECK(kind IN ('assets','monthly_contribution','emergency')),
 target bigint NOT NULL CHECK(target BETWEEN 1 AND 1000000000000), start_date date NOT NULL, deadline date NOT NULL CHECK(deadline>=start_date),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id)
);
CREATE TABLE vault_app.budgets (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id), name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100),
 month date NOT NULL CHECK(extract(day FROM month)=1), amount bigint NOT NULL CHECK(amount BETWEEN 1 AND 1000000000000), category_id uuid,
 unnecessary_only boolean NOT NULL DEFAULT false, warning_percent integer NOT NULL DEFAULT 80 CHECK(warning_percent BETWEEN 1 AND 99),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id), FOREIGN KEY(user_id,category_id) REFERENCES vault_app.categories(user_id,id)
);
CREATE TABLE vault_app.plans (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id), name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100),
 start_date date NOT NULL, end_date date NOT NULL CHECK(end_date>=start_date), annual_target bigint NOT NULL CHECK(annual_target BETWEEN 1 AND 1000000000000),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id)
);
CREATE TABLE vault_app.phases (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES vault_app.profiles(id), plan_id uuid NOT NULL,
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 100), start_date date NOT NULL, end_date date NOT NULL CHECK(end_date>=start_date),
 monthly_savings bigint NOT NULL CHECK(monthly_savings BETWEEN 0 AND 1000000000000), monthly_investments bigint NOT NULL CHECK(monthly_investments BETWEEN 0 AND 1000000000000),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,id), FOREIGN KEY(user_id,plan_id) REFERENCES vault_app.plans(user_id,id)
);
-- A durable operation receipt survives deletion of its transaction, preventing retry resurrection.
CREATE TABLE vault_app.operations (
 user_id uuid NOT NULL REFERENCES vault_app.profiles(id), key uuid NOT NULL, fingerprint text NOT NULL,
 response jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,key)
);
CREATE TABLE vault_app.occurrences (
 user_id uuid NOT NULL REFERENCES vault_app.profiles(id), recurring_id uuid NOT NULL, date date NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,recurring_id,date), FOREIGN KEY(user_id,recurring_id) REFERENCES vault_app.recurring_transactions(user_id,id)
);
CREATE INDEX transactions_user_date ON vault_app.transactions(user_id,date DESC);
CREATE INDEX transactions_source ON vault_app.transactions(user_id,source_account_id);
CREATE INDEX transactions_destination ON vault_app.transactions(user_id,destination_account_id);
CREATE INDEX valuations_history ON vault_app.valuations(user_id,investment_id,date DESC);
CREATE FUNCTION vault_app.touch_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.updated_at=now(); RETURN NEW; END $$;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['profiles','accounts','categories','transactions','investments','valuations','goals','budgets','plans','phases','recurring_transactions','operations','occurrences'] LOOP
  EXECUTE format('ALTER TABLE vault_app.%I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('REVOKE ALL ON vault_app.%I FROM PUBLIC, anon, authenticated',t);
  IF t NOT IN ('operations','occurrences') THEN EXECUTE format('CREATE TRIGGER touch BEFORE UPDATE ON vault_app.%I FOR EACH ROW EXECUTE FUNCTION vault_app.touch_updated_at()',t); END IF;
 END LOOP;
END $$;
COMMIT;
