ALTER TABLE households
    ADD COLUMN default_monthly_contribution_satang BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN contribution_start_month DATE;

ALTER TABLE members
    ADD COLUMN monthly_contribution_satang BIGINT;

ALTER TABLE contributions
    ALTER COLUMN account_id DROP NOT NULL,
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'cash',
    ADD COLUMN note TEXT NOT NULL DEFAULT '';

ALTER TABLE contributions
    ADD CONSTRAINT contributions_kind_check CHECK (kind IN ('cash', 'debt'));

CREATE INDEX idx_contributions_household_month_member
    ON contributions (household_id, contribution_month, member_id);
