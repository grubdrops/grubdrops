package twitch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// followsServer answers ChannelFollows with pages[cursor] ("" for the first)
// and records each request's variables.
func followsServer(t *testing.T, pages map[string]string) (*httptest.Server, func() []map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var seen []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OperationName string         `json:"operationName"`
			Variables     map[string]any `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, "ChannelFollows", req.OperationName)
		mu.Lock()
		seen = append(seen, req.Variables)
		mu.Unlock()
		cursor, _ := req.Variables["cursor"].(string)
		body, ok := pages[cursor]
		if !ok {
			t.Errorf("unexpected cursor %q", cursor)
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any(nil), seen...)
	}
}

func followsPage(next bool, edges ...[2]string) string {
	var es []string
	for _, e := range edges {
		es = append(es, fmt.Sprintf(`{"cursor":%q,"node":{"login":%q}}`, e[0], e[1]))
	}
	b, _ := json.Marshal(next)
	return fmt.Sprintf(`{"data":{"user":{"follows":{"edges":[%s],"pageInfo":{"hasNextPage":%s}}}}}`, strings.Join(es, ","), b)
}

// The walk asks for the newest follows first, takes the next cursor from the
// last edge and stops when hasNextPage is false.
func TestFollowedChannels_Pages(t *testing.T) {
	srv, seen := followsServer(t, map[string]string{
		"":   followsPage(true, [2]string{"c1", "Newest"}, [2]string{"c2", "second"}),
		"c2": followsPage(false, [2]string{"c3", "oldest"}),
	})
	got, err := newForTest(srv.URL).FollowedChannels(context.Background(), platform.Session{AccessToken: "tok"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"newest", "second", "oldest"}, got)

	reqs := seen()
	require.Len(t, reqs, 2)
	assert.Equal(t, map[string]any{"limit": float64(100), "order": "DESC"}, reqs[0])
	assert.Equal(t, map[string]any{"limit": float64(100), "order": "DESC", "cursor": "c2"}, reqs[1])
}

// enough stops the walk after the page that satisfies it.
func TestFollowedChannels_StopsWhenEnough(t *testing.T) {
	srv, seen := followsServer(t, map[string]string{
		"": followsPage(true, [2]string{"c1", "a"}, [2]string{"c2", "b"}),
	})
	got, err := newForTest(srv.URL).FollowedChannels(context.Background(), platform.Session{AccessToken: "tok"},
		func(names []string) bool { return len(names) >= 2 })
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, got)
	assert.Len(t, seen(), 1, "no second page once enough")
}
