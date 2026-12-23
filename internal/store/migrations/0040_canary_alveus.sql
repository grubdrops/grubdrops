-- +goose Up
-- Twitch renamed the default canary channel alveussanctuary to alveus. Move
-- the setting only while it holds the old name; a picked channel stays.
UPDATE kv SET value = CAST('alveus' AS BLOB)
WHERE key = 'settings:canary_twitch_channel'
  AND CAST(value AS TEXT) = 'alveussanctuary';

-- +goose Down
UPDATE kv SET value = CAST('alveussanctuary' AS BLOB)
WHERE key = 'settings:canary_twitch_channel'
  AND CAST(value AS TEXT) = 'alveus';
