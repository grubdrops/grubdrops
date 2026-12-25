package twitch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// OpChannelFollows lists the channels the token's user follows, a page at a
// time. Variables: limit, order, cursor. Hash checked live 2026-12-04.
var OpChannelFollows = Operation{
	Name: "ChannelFollows",
	Hash: "eecf815273d3d949e5cf0085cc5084cd8a1b5b7b6f7990cf43cb0beadf546907",
}

// followsMaxPages bounds the follows walk (100 per page).
const followsMaxPages = 50

type channelFollowsResp struct {
	User *struct {
		Follows *struct {
			Edges []struct {
				Cursor string `json:"cursor"`
				Node   *struct {
					Login string `json:"login"`
				} `json:"node"`
			} `json:"edges"`
			PageInfo struct {
				HasNextPage bool `json:"hasNextPage"`
			} `json:"pageInfo"`
		} `json:"follows"`
	} `json:"user"`
}

// FollowedChannels lists the logins the account follows, newest follow
// first. Satisfies platform.FollowLister.
func (b *Backend) FollowedChannels(ctx context.Context, s platform.Session, enough func([]string) bool) ([]string, error) {
	b.c.bind(s)
	var out []string
	cursor := ""
	for range followsMaxPages {
		vars := map[string]any{"limit": 100, "order": "DESC"}
		if cursor != "" {
			vars["cursor"] = cursor
		}
		var resp channelFollowsResp
		if err := b.c.gql(ctx, s.AccessToken, OpChannelFollows, vars, &resp); err != nil {
			return nil, fmt.Errorf("followed channels: %w", err)
		}
		if resp.User == nil || resp.User.Follows == nil {
			return nil, errors.New("followed channels: no follows in reply")
		}
		f := resp.User.Follows
		for _, e := range f.Edges {
			if e.Node != nil && e.Node.Login != "" {
				out = append(out, strings.ToLower(e.Node.Login))
			}
			cursor = e.Cursor
		}
		if !f.PageInfo.HasNextPage || cursor == "" || len(f.Edges) == 0 || (enough != nil && enough(out)) {
			return out, nil
		}
	}
	return out, nil
}
