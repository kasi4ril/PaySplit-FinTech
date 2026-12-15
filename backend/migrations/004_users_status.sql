-- +goose Up
-- Administrative standing for a user account. Login is refused while a user is
-- SUSPENDED; existing sessions expire on their normal schedule.
ALTER TABLE users ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'
    CHECK (status IN ('ACTIVE', 'SUSPENDED'));

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS status;
