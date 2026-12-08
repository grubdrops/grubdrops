package twitch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

// FollowedChannels lists the logins the account follows. Satisfies
// platform.FollowLister.
func (b *Backend) FollowedChannels(ctx context.Context, s platform.Session) ([]string, error) {
	b.c.bind(s)
	var out []string
	cursor := ""
	for range followsMaxPages {
		vars := map[string]any{"limit": 100, "order": "ASC"}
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
		if !f.PageInfo.HasNextPage || cursor == "" || len(f.Edges) == 0 {
			return out, nil
		}
	}
	return out, nil
}

const subsQuery = `query UserSubscriptions{ currentUser{ subscriptionBenefits(first:100,criteria:{}){ edges{ node{
  tier purchasedWithPrime endsAt renewsAt gift{ isGift gifter{ login displayName } } user{ login displayName } } } } } }`

type subsResp struct {
	CurrentUser *struct {
		SubscriptionBenefits *struct {
			Edges []struct {
				Node *struct {
					Tier               string  `json:"tier"`
					PurchasedWithPrime bool    `json:"purchasedWithPrime"`
					EndsAt             *string `json:"endsAt"`
					RenewsAt           *string `json:"renewsAt"`
					Gift               *struct {
						IsGift bool `json:"isGift"`
						Gifter *struct {
							Login       string `json:"login"`
							DisplayName string `json:"displayName"`
						} `json:"gifter"`
					} `json:"gift"`
					User *struct {
						Login       string `json:"login"`
						DisplayName string `json:"displayName"`
					} `json:"user"`
				} `json:"node"`
			} `json:"edges"`
		} `json:"subscriptionBenefits"`
	} `json:"currentUser"`
}

func parseTime(s *string) time.Time {
	if s == nil || *s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Subscriptions lists the account's active subscriptions, gifted ones
// included. Satisfies platform.SubscriptionLister.
func (b *Backend) Subscriptions(ctx context.Context, s platform.Session) ([]platform.Subscription, error) {
	b.c.bind(s)
	var resp subsResp
	if err := b.c.gqlQuery(ctx, s.AccessToken, "UserSubscriptions", subsQuery, nil, &resp); err != nil {
		return nil, fmt.Errorf("subscriptions: %w", err)
	}
	return subsFrom(resp)
}

func subsFrom(resp subsResp) ([]platform.Subscription, error) {
	if resp.CurrentUser == nil || resp.CurrentUser.SubscriptionBenefits == nil {
		return nil, errors.New("subscriptions: no subscriptions in reply")
	}
	out := []platform.Subscription{}
	for _, e := range resp.CurrentUser.SubscriptionBenefits.Edges {
		n := e.Node
		if n == nil || n.User == nil || n.User.Login == "" {
			continue
		}
		sub := platform.Subscription{
			Channel:     strings.ToLower(n.User.Login),
			DisplayName: n.User.DisplayName,
			Tier:        n.Tier,
			Kind:        platform.SubPaid,
			EndsAt:      parseTime(n.EndsAt),
			RenewsAt:    parseTime(n.RenewsAt),
		}
		switch {
		case n.Gift != nil && n.Gift.IsGift:
			sub.Kind = platform.SubGift
			if g := n.Gift.Gifter; g != nil {
				sub.Gifter = g.DisplayName
				if sub.Gifter == "" {
					sub.Gifter = g.Login
				}
			}
		case n.PurchasedWithPrime:
			sub.Kind = platform.SubPrime
		}
		out = append(out, sub)
	}
	return out, nil
}

var (
	_ platform.FollowLister       = (*Backend)(nil)
	_ platform.SubscriptionLister = (*Backend)(nil)
)
