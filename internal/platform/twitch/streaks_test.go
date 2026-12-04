package twitch

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// BatchGetWatchStreaks rows decode into WatchStreaks; a live channel whose
// streak was earned before the broadcast started is owed, one earned this
// broadcast or offline is not.
func TestWatchStreaks_DecodeAndOwed(t *testing.T) {
	srv, seen := pointsServer(t, map[string]string{
		"BatchGetWatchStreaks": `{"data":{"batchGetWatchStreaks":[
			{"channel":{"id":"1","displayName":"Owed","stream":{"id":"s1","createdAt":"2026-11-30T18:00:00Z"},"owner":{"id":"1","login":"owed","profileImageURL":"x"}},"value":4,"achievedAt":"2026-11-29T18:05:00Z","isSuspended":false,"state":"ACTIVE","expiresAt":null},
			{"channel":{"id":"2","displayName":"Earned","stream":{"id":"s2","createdAt":"2026-11-30T18:00:00Z"},"owner":{"id":"2","login":"earned","profileImageURL":"x"}},"value":7,"achievedAt":"2026-11-30T18:04:00Z","isSuspended":false,"state":"ACTIVE","expiresAt":null},
			{"channel":{"id":"3","displayName":"Off","stream":null,"owner":{"id":"3","login":"off","profileImageURL":"x"}},"value":1,"achievedAt":"2023-01-01T00:00:00Z","isSuspended":false,"state":"NONE","expiresAt":null}
		]}}`,
	})
	b := newForTest(srv.URL)
	got, err := b.WatchStreaks(context.Background(), platform.Session{AccessToken: "tok"})
	require.NoError(t, err)
	require.Len(t, got, 3)
	start := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	assert.Equal(t, platform.WatchStreak{
		ChannelID: "1", Login: "owed", Value: 4,
		AchievedAt: time.Date(2026, 11, 29, 18, 5, 0, 0, time.UTC),
		StreamID:   "s1", StreamStart: start,
	}, got[0])
	assert.True(t, got[0].Owed())
	assert.False(t, got[1].Owed(), "earned this broadcast")
	assert.False(t, got[2].Owed(), "offline")
	assert.Empty(t, got[2].StreamID)

	reqs := seen()
	require.Len(t, reqs, 1)
	assert.Equal(t, OpBatchGetWatchStreaks.Hash, reqs[0].Hash)
	assert.Equal(t, map[string]any{"filter": "ALL"}, reqs[0].Variables)
}

// An anonymous reply (null list) is an error, not an empty list: the
// runner must fall back rather than read "no streaks anywhere".
func TestWatchStreaks_NullListErrors(t *testing.T) {
	srv, _ := pointsServer(t, map[string]string{
		"BatchGetWatchStreaks": `{"data":{"batchGetWatchStreaks":null}}`,
	})
	b := newForTest(srv.URL)
	_, err := b.WatchStreaks(context.Background(), platform.Session{AccessToken: "tok"})
	require.Error(t, err)
}

// points-earned with reason WATCH_STREAK on community-points-user-v1
// reaches OnWatchStreak; plain WATCH points and other types do not.
func TestPubSub_DispatchWatchStreak(t *testing.T) {
	var got []string
	p := NewPubSubClient("", PubSubHandlers{OnWatchStreak: func(channelID string) { got = append(got, channelID) }})
	topic := TopicCommunityPointsUser(491062114)
	assert.Equal(t, "community-points-user-v1.491062114", topic)
	p.dispatch(topic, []byte(`{"type":"points-earned","data":{"timestamp":"2026-11-30T18:04:00Z","channel_id":"133220545","point_gain":{"user_id":"491062114","channel_id":"133220545","total_points":350,"baseline_points":350,"reason_code":"WATCH_STREAK","multipliers":[]},"balance":{"user_id":"491062114","channel_id":"133220545","balance":1210}}}`))
	p.dispatch(topic, []byte(`{"type":"points-earned","data":{"channel_id":"133220545","point_gain":{"channel_id":"133220545","total_points":10,"reason_code":"WATCH"}}}`))
	p.dispatch(topic, []byte(`{"type":"claim-available","data":{"claim":{"channel_id":"133220545"}}}`))
	p.dispatch(topic, []byte(`not json`))
	assert.Equal(t, []string{"133220545"}, got)
}

// The direct backend passes OnWatchStreak into its PubSub handlers.
func TestBackend_WatchStreakHookWired(t *testing.T) {
	b := &Backend{}
	var fired string
	b.SetAccountPubSubHooks("acct", platform.PubSubHooks{OnWatchStreak: func(id string) { fired = id }})
	require.NotNil(t, b.pubsubHandlers.OnWatchStreak)
	b.pubsubHandlers.OnWatchStreak("9")
	assert.Equal(t, "9", fired)
}
