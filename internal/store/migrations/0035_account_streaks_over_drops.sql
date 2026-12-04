-- +goose Up
-- 1 = a Twitch drop watch may leave for a Points watch channel owed its
-- watch streak, then come back. Off for every existing account.
ALTER TABLE accounts ADD COLUMN streaks_over_drops INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE accounts DROP COLUMN streaks_over_drops;
