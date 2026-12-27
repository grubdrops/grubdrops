package steam

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testKey = "0123456789abcdef0123456789ABCDEF"
	testID  = "76561190000000001"
)

func TestParseProfile(t *testing.T) {
	for in, want := range map[string][2]string{
		testID: {testID, ""},
		"https://steamcommunity.com/profiles/" + testID + "/": {testID, ""},
		"steamcommunity.com/id/gabe":                          {"", "gabe"},
		"https://steamcommunity.com/id/gabe/games?tab=all":    {"", "gabe"},
		" gabe_1 ": {"", "gabe_1"},
	} {
		id, vanity, ok := ParseProfile(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, [2]string{id, vanity}, in)
	}
	for _, in := range []string{"", "https://steamcommunity.com/", "https://steamcommunity.com/app/730", "https://steamcommunity.com/profiles/12", "a b", "https://example.com/id/x"} {
		_, _, ok := ParseProfile(in)
		assert.False(t, ok, in)
	}
}

func client(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{HTTP: srv.Client(), Base: srv.URL}
}

func TestClient(t *testing.T) {
	body, status := "", http.StatusOK
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, testKey, r.Header.Get("x-webapi-key"))
		assert.NotContains(t, r.URL.String(), testKey)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	ctx := context.Background()

	body = `{"response":{"steamid":"` + testID + `","success":1}}`
	id, err := c.Resolve(ctx, testKey, "gabe")
	require.NoError(t, err)
	assert.Equal(t, testID, id)
	body = `{"response":{"success":42,"message":"No match"}}`
	_, err = c.Resolve(ctx, testKey, "gabe")
	assert.ErrorIs(t, err, ErrNotFound)

	body = `{"response":{"game_count":1,"games":[{"appid":252490,"name":"Rust","playtime_forever":90}]}}`
	games, err := c.OwnedGames(ctx, testKey, testID)
	require.NoError(t, err)
	assert.Equal(t, []Game{{Name: "Rust", Minutes: 90}}, games)
	body = `{"response":{"game_count":0}}`
	games, err = c.OwnedGames(ctx, testKey, testID)
	require.NoError(t, err)
	assert.Empty(t, games)
	body = `{"response":{}}`
	_, err = c.OwnedGames(ctx, testKey, testID)
	assert.ErrorIs(t, err, ErrPrivate)

	status = http.StatusForbidden
	_, err = c.OwnedGames(ctx, testKey, testID)
	assert.ErrorIs(t, err, ErrBadKey)
	status = http.StatusServiceUnavailable
	_, err = c.OwnedGames(ctx, testKey, testID)
	assert.ErrorIs(t, err, ErrUnavailable)
}

func TestClient_ErrorsNeverCarryTheKey(t *testing.T) {
	c := &Client{HTTP: http.DefaultClient, Base: "http://127.0.0.1:1"}
	_, err := c.OwnedGames(context.Background(), testKey, testID)
	require.ErrorIs(t, err, ErrUnavailable)
	assert.False(t, strings.Contains(err.Error(), testKey))
}
