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

const primeStatusQuery = `query PrimeStatus($login:String!){ currentUser{ id hasPrime } user(login:$login){ id self{ canPrimeSubscribe } } }`

type primeStatusResp struct {
	CurrentUser *struct {
		ID       string `json:"id"`
		HasPrime bool   `json:"hasPrime"`
	} `json:"currentUser"`
	User *struct {
		ID   string `json:"id"`
		Self *struct {
			CanPrimeSubscribe bool `json:"canPrimeSubscribe"`
		} `json:"self"`
	} `json:"user"`
}

func (b *Backend) primeStatus(ctx context.Context, s platform.Session, channel string) (platform.PrimeStatus, string, error) {
	var resp primeStatusResp
	if err := b.c.gqlQuery(ctx, s.AccessToken, "PrimeStatus", primeStatusQuery,
		map[string]any{"login": strings.ToLower(channel)}, &resp); err != nil {
		return platform.PrimeStatus{}, "", fmt.Errorf("prime status: %w", err)
	}
	if resp.CurrentUser == nil {
		return platform.PrimeStatus{}, "", errors.New("prime status: no current user")
	}
	st := platform.PrimeStatus{HasPrime: resp.CurrentUser.HasPrime}
	if resp.User != nil {
		st.ChannelID = resp.User.ID
		st.CanSubscribe = resp.User.Self != nil && resp.User.Self.CanPrimeSubscribe
	}
	return st, resp.CurrentUser.ID, nil
}

// PrimeStatus reads whether the account has Prime and can spend its credit
// on channel now. Satisfies platform.PrimeSubscriber.
func (b *Backend) PrimeStatus(ctx context.Context, s platform.Session, channel string) (platform.PrimeStatus, error) {
	b.c.bind(s)
	st, _, err := b.primeStatus(ctx, s, channel)
	return st, err
}

const spendPrimeMutation = `mutation SpendPrimeCredit($input:SpendSubscriptionCreditInput!){
  spendSubscriptionCredit(input:$input){ error{ code } subscriptionBenefit{ endsAt } } }`

type spendPrimeResp struct {
	SpendSubscriptionCredit *struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
		SubscriptionBenefit *struct {
			EndsAt *string `json:"endsAt"`
		} `json:"subscriptionBenefit"`
	} `json:"spendSubscriptionCredit"`
}

// ErrPrimeUnavailable means the Prime credit cannot be spent on the channel
// now: it is used, the account has no Prime, or the channel takes no subs.
var ErrPrimeUnavailable = errors.New("prime credit unavailable")

// SpendPrimeCredit subscribes to channel with the Prime credit. It checks
// the credit first and returns ErrPrimeUnavailable without spending when it
// is not free. Satisfies platform.PrimeSubscriber.
func (b *Backend) SpendPrimeCredit(ctx context.Context, s platform.Session, channel string) (time.Time, error) {
	b.c.bind(s)
	st, userID, err := b.primeStatus(ctx, s, channel)
	if err != nil {
		return time.Time{}, err
	}
	if !st.HasPrime || !st.CanSubscribe || st.ChannelID == "" || userID == "" {
		return time.Time{}, ErrPrimeUnavailable
	}
	var resp spendPrimeResp
	if err := b.c.gqlQuery(ctx, s.AccessToken, "SpendPrimeCredit", spendPrimeMutation, map[string]any{
		"input": map[string]string{"broadcasterID": st.ChannelID, "userID": userID},
	}, &resp); err != nil {
		return time.Time{}, fmt.Errorf("spend prime credit: %w", err)
	}
	r := resp.SpendSubscriptionCredit
	if r == nil {
		return time.Time{}, errors.New("spend prime credit: no result")
	}
	if r.Error != nil && r.Error.Code != "" {
		return time.Time{}, fmt.Errorf("spend prime credit: refused: %s", r.Error.Code)
	}
	if r.SubscriptionBenefit == nil {
		return time.Time{}, nil
	}
	return parseTime(r.SubscriptionBenefit.EndsAt), nil
}

var (
	_ platform.FollowLister       = (*Backend)(nil)
	_ platform.SubscriptionLister = (*Backend)(nil)
	_ platform.PrimeSubscriber    = (*Backend)(nil)
)
