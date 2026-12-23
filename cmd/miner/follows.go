package main

import (
	"context"

	"github.com/grubdrops/grubdrops/internal/api"
	"github.com/grubdrops/grubdrops/internal/platform"
)

// readFollows lists the channels accountID follows with its loaded session,
// until enough says so.
// Serves api.Deps.ReadFollows.
func (ro *roster) readFollows(ctx context.Context, accountID string, enough func([]string) bool) ([]string, error) {
	ls, ok := ro.loaded.get(accountID)
	if !ok {
		return nil, api.ErrNoSession
	}
	fl, ok := ls.backend.(platform.FollowLister)
	if !ok {
		return nil, api.ErrFollowsUnsupported
	}
	return fl.FollowedChannels(ctx, ls.session, enough)
}
