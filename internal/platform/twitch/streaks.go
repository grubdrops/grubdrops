package twitch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// batchGetWatchStreaks is the BatchGetWatchStreaks response. The list is
// null for an anonymous call.
type batchGetWatchStreaks struct {
	BatchGetWatchStreaks *[]struct {
		Channel *struct {
			ID     string `json:"id"`
			Stream *struct {
				ID        string    `json:"id"`
				CreatedAt time.Time `json:"createdAt"`
			} `json:"stream"`
			Owner *struct {
				ID    string `json:"id"`
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"channel"`
		Value      int       `json:"value"`
		AchievedAt time.Time `json:"achievedAt"`
	} `json:"batchGetWatchStreaks"`
}

// WatchStreaks reads the account's watch streaks with one
// BatchGetWatchStreaks query. Satisfies platform.StreakReader.
func (b *Backend) WatchStreaks(ctx context.Context, s platform.Session) ([]platform.WatchStreak, error) {
	b.c.bind(s)
	return watchStreaks(ctx, b.c, s.AccessToken)
}

var _ platform.StreakReader = (*Backend)(nil)

func watchStreaks(ctx context.Context, c *client, token string) ([]platform.WatchStreak, error) {
	if token == "" {
		return nil, errors.New("watch streaks: access token is required")
	}
	var out batchGetWatchStreaks
	if err := c.gql(ctx, token, OpBatchGetWatchStreaks, map[string]any{"filter": "ALL"}, &out); err != nil {
		return nil, fmt.Errorf("watch streaks: %w", err)
	}
	if out.BatchGetWatchStreaks == nil {
		return nil, errors.New("watch streaks: no list (not signed in)")
	}
	rows := *out.BatchGetWatchStreaks
	res := make([]platform.WatchStreak, 0, len(rows))
	for _, row := range rows {
		if row.Channel == nil {
			continue
		}
		w := platform.WatchStreak{ChannelID: row.Channel.ID, Value: row.Value, AchievedAt: row.AchievedAt}
		if o := row.Channel.Owner; o != nil {
			w.Login = o.Login
			if w.ChannelID == "" {
				w.ChannelID = o.ID
			}
		}
		if st := row.Channel.Stream; st != nil {
			w.StreamID, w.StreamStart = st.ID, st.CreatedAt
		}
		res = append(res, w)
	}
	return res, nil
}
