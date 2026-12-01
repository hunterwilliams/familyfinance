DROP INDEX IF EXISTS idx_contributions_household_month_member;

ALTER TABLE contributions DROP CONSTRAINT IF EXISTS contributions_kind_check;
ALTER TABLE contributions DROP COLUMN IF EXISTS kind;
ALTER TABLE contributions DROP COLUMN IF EXISTS note;

ALTER TABLE members DROP COLUMN IF EXISTS monthly_contribution_satang;

ALTER TABLE households DROP COLUMN IF EXISTS default_monthly_contribution_satang;
ALTER TABLE households DROP COLUMN IF EXISTS contribution_start_month;
