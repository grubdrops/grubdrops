package store

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// Migration 0040 moves a Twitch canary left on alveussanctuary to alveus,
// its new name, and leaves a channel the user picked alone.
func TestMigration0040MovesOldCanaryOnly(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"alveussanctuary", "alveus"},
		{"somechannel", "somechannel"},
	} {
		t.Run(tc.before, func(t *testing.T) {
			ctx := context.Background()
			db := migratedTo(t, 39)
			_, err := db.ExecContext(ctx, `INSERT INTO kv (key, value) VALUES ('settings:canary_twitch_channel', ?)`, []byte(tc.before))
			require.NoError(t, err)
			require.NoError(t, goose.UpToContext(ctx, db, "migrations", 40))
			var got []byte
			require.NoError(t, db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = 'settings:canary_twitch_channel'`).Scan(&got))
			require.Equal(t, tc.after, string(got))
		})
	}
}
