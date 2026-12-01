CREATE TABLE contribution_targets (
    household_id UUID NOT NULL REFERENCES households(id) ON DELETE CASCADE,
    member_id UUID NOT NULL REFERENCES members(id) ON DELETE CASCADE,
    contribution_month DATE NOT NULL,
    amount_satang BIGINT NOT NULL,
    PRIMARY KEY (household_id, member_id, contribution_month)
);

CREATE INDEX idx_contribution_targets_household_month
    ON contribution_targets (household_id, contribution_month);
