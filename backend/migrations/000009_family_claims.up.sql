ALTER TABLE members
    ADD COLUMN IF NOT EXISTS default_paid_from TEXT NOT NULL DEFAULT 'personal';

UPDATE members m
SET default_paid_from = 'family_checking'
WHERE m.id = (
    SELECT id FROM members m2
    WHERE m2.household_id = m.household_id
    ORDER BY created_at ASC, id ASC
    LIMIT 1
);

ALTER TABLE settlements
    ALTER COLUMN from_member_id DROP NOT NULL;

ALTER TABLE settlements
    ADD COLUMN IF NOT EXISTS from_account_id UUID REFERENCES accounts(id) ON DELETE RESTRICT;

ALTER TABLE settlements
    ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'member_transfer';
