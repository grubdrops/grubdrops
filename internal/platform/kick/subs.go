package kick

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// followedMaxPages bounds the followed-channels walk.
const followedMaxPages = 50

// followedResp is the /api/v2/channels/followed reply, the list behind the
// web sidebar. nextCursor is read when present; with few follows Kick sends
// none. Shape checked live 2026-12-04.
type followedResp struct {
	Channels []struct {
		Slug string `json:"channel_slug"`
	} `json:"channels"`
	NextCursor json.RawMessage `json:"nextCursor"`
}

// cursorString turns a JSON cursor (number, string or null) into a query
// value; "" means no next page.
func cursorString(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` || s == "0" {
		return ""
	}
	return strings.Trim(s, `"`)
}

// FollowedChannels lists the slugs the account follows. Satisfies
// platform.FollowLister.
func (b *Backend) FollowedChannels(ctx context.Context, s platform.Session) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	cursor := ""
	for range followedMaxPages {
		u := discoveryBase + "/api/v2/channels/followed"
		if cursor != "" {
			u += "?cursor=" + url.QueryEscape(cursor)
		}
		body, status, err := b.api.d.do(ctx, s, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, &statusError{what: "followed channels", status: status}
		}
		var resp followedResp
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("decode followed channels: %w", err)
		}
		added := 0
		for _, c := range resp.Channels {
			slug := strings.ToLower(c.Slug)
			if slug == "" || seen[slug] {
				continue
			}
			seen[slug] = true
			out = append(out, slug)
			added++
		}
		next := cursorString(resp.NextCursor)
		if next == "" || next == cursor || added == 0 {
			return out, nil
		}
		cursor = next
	}
	return out, nil
}

// kickSubEntry is one entry of /api/v2/user/subscriptions. Gifts carry a
// gifter; bought subs are assumed to share the shape (none seen live yet).
type kickSubEntry struct {
	Channel *struct {
		Slug     string `json:"slug"`
		Username string `json:"username"`
	} `json:"channel"`
	Gifter *struct {
		Username string `json:"username"`
	} `json:"gifter"`
	Status    string `json:"status"`
	ExpiresAt string `json:"expires_at"`
}

// kickSubsResp is the /api/v2/user/subscriptions reply (checked live
// 2026-12-04: a gifted sub sat in new_gifts).
type kickSubsResp struct {
	Subscriptions    []kickSubEntry `json:"subscriptions"`
	NewSubscriptions []kickSubEntry `json:"new_subscriptions"`
	NewGifts         []kickSubEntry `json:"new_gifts"`
}

// Subscriptions lists the account's active subscriptions, gifted ones
// included. Satisfies platform.SubscriptionLister.
func (b *Backend) Subscriptions(ctx context.Context, s platform.Session) ([]platform.Subscription, error) {
	body, status, err := b.api.d.do(ctx, s, http.MethodGet, discoveryBase+"/api/v2/user/subscriptions", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, &statusError{what: "subscriptions", status: status}
	}
	return kickSubsFrom(body, time.Now())
}

func kickSubsFrom(body []byte, now time.Time) ([]platform.Subscription, error) {
	var resp kickSubsResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode subscriptions: %w", err)
	}
	out := []platform.Subscription{}
	seen := map[string]bool{}
	add := func(list []kickSubEntry, gift bool) {
		for _, e := range list {
			if e.Channel == nil || e.Channel.Slug == "" {
				continue
			}
			switch strings.ToLower(e.Status) {
			case "", "active", "validated":
			default:
				continue
			}
			sub := platform.Subscription{
				Channel:     strings.ToLower(e.Channel.Slug),
				DisplayName: e.Channel.Username,
				Kind:        platform.SubPaid,
			}
			if t, err := time.Parse(time.RFC3339Nano, e.ExpiresAt); err == nil {
				if !t.After(now) {
					continue
				}
				sub.EndsAt = t
			}
			if gift || e.Gifter != nil {
				sub.Kind = platform.SubGift
				if e.Gifter != nil {
					sub.Gifter = e.Gifter.Username
				}
			}
			if seen[sub.Channel] {
				continue
			}
			seen[sub.Channel] = true
			out = append(out, sub)
		}
	}
	add(resp.Subscriptions, false)
	add(resp.NewSubscriptions, false)
	add(resp.NewGifts, true)
	return out, nil
}

var (
	_ platform.FollowLister       = (*Backend)(nil)
	_ platform.SubscriptionLister = (*Backend)(nil)
)
