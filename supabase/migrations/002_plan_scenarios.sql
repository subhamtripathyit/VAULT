BEGIN;
ALTER TABLE vault_app.plans
 ADD COLUMN internship_conservative bigint NOT NULL DEFAULT 0 CHECK(internship_conservative BETWEEN 0 AND 1000000000000),
 ADD COLUMN internship_optimistic bigint NOT NULL DEFAULT 0 CHECK(internship_optimistic BETWEEN 0 AND 1000000000000),
 ADD CONSTRAINT plan_scenario_order CHECK(internship_optimistic >= internship_conservative);
COMMIT;
