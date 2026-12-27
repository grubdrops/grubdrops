package main

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// The drops-for-games-I-play alerts leave out games on an account's lists,
// skipped ones too, but only where that account mines drops.
func TestRoster_ListedGames(t *testing.T) {
	e := newRosterEnv(t)
	all, err := e.q.ListAllGames(e.ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(all), 2)
	e.account(t, "on", 1, false)
	e.account(t, "off", 0, false)
	e.account(t, "points", 1, false)
	id := e.onList(t, []string{all[0].ID, all[1].ID}, "on", "off", "points")
	_, err = e.ro.lists.SetAccount(e.ctx, "on", sql.NullString{String: id, Valid: true}, []string{all[1].ID}, nil)
	require.NoError(t, err)
	e.setPoints(t, platform.PointsOnly, "points")

	for account, want := range map[string]int{"on": 2, "off": 0, "points": 0, "": 2} {
		got, err := e.ro.listedGames(e.ctx, "kick", account)
		require.NoError(t, err)
		assert.Len(t, got, want, "account %q", account)
	}
}
