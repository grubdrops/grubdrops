package kick

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCursorString(t *testing.T) {
	for raw, want := range map[string]string{"": "", "null": "", `""`: "", "0": "", "25": "25", `"abc"`: "abc"} {
		if got := cursorString([]byte(raw)); got != want {
			t.Errorf("cursorString(%q) = %q, want %q", raw, got, want)
		}
	}
}

// followsPages is three pages: a numeric cursor, a string one, then none. The
// second page repeats a slug of the first.
func followsPages() *fakeDoer {
	return &fakeDoer{resp: map[string]fakeResp{
		followedURL:                 {200, `{"nextCursor":25,"channels":[{"channel_slug":"First"},{"channel_slug":"second"}]}`},
		followedURL + "?cursor=25":  {200, `{"nextCursor":"a b","channels":[{"channel_slug":"second"},{"channel_slug":"third"}]}`},
		followedURL + "?cursor=a+b": {200, `{"nextCursor":null,"channels":[{"channel_slug":"last"}]}`},
	}}
}

func callPaths(f *fakeDoer) []string {
	var out []string
	for _, c := range f.calls {
		out = append(out, c.path)
	}
	return out
}

// The walk follows nextCursor page by page, keeps Kick's order, drops repeats
// and stops at the page without a cursor.
func TestFollowedChannels_Pages(t *testing.T) {
	f := followsPages()
	got, err := withFake(f).FollowedChannels(context.Background(), sess("acc1"), nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"first", "second", "third", "last"}, got)
	assert.Equal(t, []string{followedURL, followedURL + "?cursor=25", followedURL + "?cursor=a+b"}, callPaths(f))
}

// enough stops the walk after the page that satisfies it.
func TestFollowedChannels_StopsWhenEnough(t *testing.T) {
	f := followsPages()
	got, err := withFake(f).FollowedChannels(context.Background(), sess("acc1"),
		func(names []string) bool { return len(names) >= 3 })
	require.NoError(t, err)
	assert.Equal(t, []string{"first", "second", "third"}, got)
	assert.Len(t, f.calls, 2, "no third page once enough")
}

// A page that fails fails the walk, so a partial list is never imported.
func TestFollowedChannels_PageFails(t *testing.T) {
	f := followsPages()
	f.resp[followedURL+"?cursor=25"] = fakeResp{500, `{}`}
	got, err := withFake(f).FollowedChannels(context.Background(), sess("acc1"), nil)
	require.Error(t, err)
	assert.Nil(t, got)
}
