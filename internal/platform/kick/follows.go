package kick

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// followedMaxPages bounds the followed-channels walk.
const followedMaxPages = 50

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
func (b *Backend) FollowedChannels(ctx context.Context, s platform.Session, enough func([]string) bool) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	cursor := ""
	for range followedMaxPages {
		chans, next, err := b.api.FollowedChannels(ctx, s, cursor)
		if err != nil {
			return nil, err
		}
		added := 0
		for _, c := range chans {
			slug := strings.ToLower(c.Slug)
			if slug == "" || seen[slug] {
				continue
			}
			seen[slug] = true
			out = append(out, slug)
			added++
		}
		if next == "" || next == cursor || added == 0 || (enough != nil && enough(out)) {
			return out, nil
		}
		cursor = next
	}
	return out, nil
}
