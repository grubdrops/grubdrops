package kick

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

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

// FollowedChannels lists the slugs the account follows, in the order
// Kick's sidebar lists them (the reply carries no follow date). Satisfies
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
