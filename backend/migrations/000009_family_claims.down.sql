ALTER TABLE settlements DROP COLUMN IF EXISTS kind;
ALTER TABLE settlements DROP COLUMN IF EXISTS from_account_id;
ALTER TABLE settlements ALTER COLUMN from_member_id SET NOT NULL;
ALTER TABLE members DROP COLUMN IF EXISTS default_paid_from;
