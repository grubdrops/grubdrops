-- +goose Up
-- 1 lets the account mine any other game once its own have no live drop.
ALTER TABLE accounts ADD COLUMN filler INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE accounts DROP COLUMN filler;
