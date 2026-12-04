-- +goose Up
-- Named game lists replace the per-account own list. An account mines its
-- list, or the shared chosen list while list_id is NULL, minus its skips.
-- account_games stays: the 1.x import reads it after the migrations run.
-- +goose StatementBegin
CREATE TABLE game_lists (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE game_list_games (
    list_id TEXT NOT NULL REFERENCES game_lists(id) ON DELETE CASCADE,
    game_id TEXT NOT NULL REFERENCES games(id),
    rank    INTEGER NOT NULL,
    PRIMARY KEY (list_id, game_id)
);
-- +goose StatementEnd

CREATE INDEX idx_game_list_games_rank ON game_list_games(list_id, rank);

-- +goose StatementBegin
CREATE TABLE account_skips (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    game_id    TEXT NOT NULL REFERENCES games(id),
    PRIMARY KEY (account_id, game_id)
);
-- +goose StatementEnd

ALTER TABLE accounts ADD COLUMN list_id TEXT REFERENCES game_lists(id) ON DELETE SET NULL;

-- Each account on its own list gets a list named after it, its id derived
-- from the account id. A repeated name gets a number suffix.
-- +goose StatementBegin
INSERT INTO game_lists (id, name, created_at)
SELECT 'gl_' || lower(hex(id)),
       base || CASE WHEN n > 1 THEN ' ' || n ELSE '' END,
       created_at
FROM (
    SELECT id, created_at, COALESCE(NULLIF(custom_name, ''), display_name) AS base,
           ROW_NUMBER() OVER (
               PARTITION BY lower(COALESCE(NULLIF(custom_name, ''), display_name))
               ORDER BY sort_order, created_at, id
           ) AS n
    FROM accounts
    WHERE own_games = 1
);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO game_list_games (list_id, game_id, rank)
SELECT 'gl_' || lower(hex(ag.account_id)), ag.game_id, ag.rank
FROM account_games ag
JOIN accounts a ON a.id = ag.account_id
WHERE a.own_games = 1;
-- +goose StatementEnd

UPDATE accounts SET list_id = 'gl_' || lower(hex(id)) WHERE own_games = 1;

ALTER TABLE accounts DROP COLUMN own_games;

-- +goose Down
-- Best effort: an account on a list gets its own list back with that
-- list's games. Skips are lost.
ALTER TABLE accounts ADD COLUMN own_games INTEGER NOT NULL DEFAULT 0;

UPDATE accounts SET own_games = 1 WHERE list_id IS NOT NULL;

-- +goose StatementBegin
DELETE FROM account_games
WHERE account_id IN (SELECT id FROM accounts WHERE list_id IS NOT NULL);
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO account_games (account_id, game_id, rank)
SELECT a.id, lg.game_id, lg.rank
FROM accounts a
JOIN game_list_games lg ON lg.list_id = a.list_id;
-- +goose StatementEnd

ALTER TABLE accounts DROP COLUMN list_id;
DROP TABLE account_skips;
DROP INDEX idx_game_list_games_rank;
DROP TABLE game_list_games;
DROP TABLE game_lists;
