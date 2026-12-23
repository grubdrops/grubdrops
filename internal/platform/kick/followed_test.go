package kick

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

const followedURL = "https://kick.com/api/v2/channels/followed"

// followedKick has an open Rust campaign c1 and a restricted one c2 listing
// big and pal, so the category pool is [big pal]. The account follows friend
// and pal live on Rust, chatty live on another game and sleepy offline.
func followedKick(t *testing.T, followed fakeResp) (*Backend, *fakeDoer) {
	t.Helper()
	f := &fakeDoer{resp: map[string]fakeResp{
		"https://web.kick.com/api/v1/drops/campaigns": {200, `{"data":[
			{"id":"c1","category":{"id":13,"name":"Rust","slug":"rust"},"status":"active","rewards":[{"id":"b1","required_units":60}]},
			{"id":"c2","category":{"id":13,"name":"Rust","slug":"rust"},"status":"active",
			 "channels":[{"slug":"big","id":"1"},{"slug":"pal","id":"2"}],"rewards":[{"id":"b2","required_units":60}]}]}`},
		followedURL: followed,
	}}
	rustLive(f, "big", "pal", "friend")
	b := withFake(f)
	_, err := b.ListActiveCampaigns(context.Background(), sess("acc1"))
	require.NoError(t, err)
	return b, f
}

const followedBody = `{"channels":[
	{"channel_slug":"Friend","is_live":true,"viewer_count":3,"category_name":"Rust","category_slug":"rust"},
	{"channel_slug":"chatty","is_live":true,"viewer_count":900,"category_name":"Just Chatting","category_slug":"just-chatting"},
	{"channel_slug":"sleepy","is_live":false,"viewer_count":0,"category_name":"","category_slug":""},
	{"channel_slug":"pal","is_live":true,"viewer_count":5,"category_name":"Rust","category_slug":"rust"}]}`

func followedSess() platform.Session {
	s := sess("acc1")
	s.PreferFollowed = true
	return s
}

func channelsOf(out []platform.Stream) (names []string, followed []string) {
	for _, st := range out {
		names = append(names, st.Channel)
		if st.Followed {
			followed = append(followed, st.Channel)
		}
	}
	return names, followed
}

func followedCalls(f *fakeDoer) int {
	n := 0
	for _, c := range f.calls {
		if c.path == followedURL {
			n++
		}
	}
	return n
}

// An open campaign counts on any live channel of its game: followed ones on
// it go first, from outside the pool too, and the shared pool gains none.
func TestKickFollowed_OpenCampaign(t *testing.T) {
	b, f := followedKick(t, fakeResp{200, followedBody})
	out, err := b.ListEligibleChannels(context.Background(), followedSess(), platform.Campaign{ID: "c1", Game: "Rust"})
	require.NoError(t, err)
	names, followed := channelsOf(out)
	assert.Equal(t, []string{"friend", "pal", "big"}, names)
	assert.Equal(t, []string{"friend", "pal"}, followed)
	assert.Equal(t, 1, followedCalls(f))

	b.mu.Lock()
	pool := b.categoryChannels["Rust"]
	b.mu.Unlock()
	for _, ch := range pool {
		assert.NotEqual(t, "friend", ch.Slug)
	}
}

// A restricted campaign counts only on its own channels: a followed one
// outside them stays out, one inside moves first.
func TestKickFollowed_RestrictedCampaign(t *testing.T) {
	b, _ := followedKick(t, fakeResp{200, followedBody})
	out, err := b.ListEligibleChannels(context.Background(), followedSess(), platform.Campaign{ID: "c2", Game: "Rust"})
	require.NoError(t, err)
	names, followed := channelsOf(out)
	assert.Equal(t, []string{"pal", "big"}, names)
	assert.Equal(t, []string{"pal"}, followed)
}

// Off sends no followed request; a failed one leaves the pick as off has it.
func TestKickFollowed_OffAndFailed(t *testing.T) {
	b, f := followedKick(t, fakeResp{200, followedBody})
	out, err := b.ListEligibleChannels(context.Background(), sess("acc1"), platform.Campaign{ID: "c1", Game: "Rust"})
	require.NoError(t, err)
	off, offFollowed := channelsOf(out)
	assert.Equal(t, []string{"big", "pal"}, off)
	assert.Empty(t, offFollowed)
	assert.Zero(t, followedCalls(f))

	b, f = followedKick(t, fakeResp{500, `{}`})
	out, err = b.ListEligibleChannels(context.Background(), followedSess(), platform.Campaign{ID: "c1", Game: "Rust"})
	require.NoError(t, err)
	names, followed := channelsOf(out)
	assert.Equal(t, off, names)
	assert.Empty(t, followed)
	assert.Equal(t, 1, followedCalls(f))
}
