package store

import (
	"context"
	"path/filepath"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// After a master key change the settings still load and save, without the
// Steam key, so the user can enter it again.
func TestPlayDrops_UnreadableSteamKey(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	open := func() *PlayDrops {
		k, err := age.GenerateX25519Identity()
		require.NoError(t, err)
		c, err := NewCryptor(k.String())
		require.NoError(t, err)
		return NewPlayDrops(gen.New(db), c)
	}
	require.NoError(t, open().SetConfig(ctx, PlayDropsConfig{Kick: true, SteamKey: "old"}))

	s := open()
	cfg, err := s.Config(ctx)
	require.NoError(t, err)
	assert.True(t, cfg.Kick)
	assert.Empty(t, cfg.SteamKey)
	cfg.SteamKey = "new"
	require.NoError(t, s.SetConfig(ctx, cfg))
	cfg, err = s.Config(ctx)
	require.NoError(t, err)
	assert.Equal(t, "new", cfg.SteamKey)
}
