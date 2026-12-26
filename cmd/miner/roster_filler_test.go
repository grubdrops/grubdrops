package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

func TestRoster_FillerFor(t *testing.T) {
	e := newRosterEnv(t)
	ctx := context.Background()
	mines := func(a gen.Account, game string) bool {
		return e.ro.fillerFor(a)(game)
	}
	a := e.account(t, "a1", 1, true)
	assert.False(t, mines(a, "Albion Online"), "off by default")

	require.NoError(t, e.ro.q.SetAccountFiller(ctx, gen.SetAccountFillerParams{Filler: 1, ID: "a1"}))
	a, err := e.ro.q.GetAccount(ctx, "a1")
	require.NoError(t, err)
	assert.True(t, mines(a, "Albion Online"))
	assert.False(t, mines(a, ""), "a campaign with no game name")
	require.NoError(t, store.SetDiscoverHidden(ctx, e.ro.q, "marbles-on-stream", "Marbles on Stream", true))
	assert.False(t, mines(a, "Marbles on Stream"), "hidden on Discover")
}
