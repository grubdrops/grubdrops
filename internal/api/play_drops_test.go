package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/discover"
	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/playdrops"
	"github.com/grubdrops/grubdrops/internal/steam"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

const playKey = "0123456789abcdef0123456789abcdef"

func newPlayDropsEnv(t *testing.T, steamBody *string) (*settingsEnv, *gen.Queries) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	c, err := store.NewCryptor(testAgeKey)
	require.NoError(t, err)
	q := gen.New(db)
	st := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "PlayerSummaries") {
			_, _ = fmt.Fprint(w, `{"response":{"players":[{"personaname":"Coon"}]}}`)
			return
		}
		_, _ = fmt.Fprint(w, *steamBody)
	}))
	t.Cleanup(st.Close)
	s := &server{d: Deps{Q: q, PlayDrops: &playdrops.Service{
		Store: store.NewPlayDrops(q, c), Steam: &steam.Client{HTTP: st.Client(), Base: st.URL},
		Catalog: func(_ context.Context, p string) ([]platform.Campaign, error) {
			if p == "twitch" {
				return nil, discover.ErrNeedsAndroid
			}
			return []platform.Campaign{{ID: "1", Platform: p, Game: "Rust", Name: "Rust drops", Status: "active"}}, nil
		},
		Details:     func(_ context.Context, c platform.Campaign) (platform.Campaign, error) { return c, nil },
		Mined:       func(context.Context, string, string) ([]plan.Game, error) { return nil, nil },
		AccountName: func(context.Context, string) (string, bool, error) { return "Main", true, nil },
		Hidden:      func(context.Context) ([]store.HiddenGame, error) { return nil, nil },
		Notifier:    &fakeNotify{}, Lang: func(context.Context) string { return "en" },
	}}}
	r := chi.NewRouter()
	s.routesPlayDrops(r)
	return &settingsEnv{h: r, s: s}, q
}

func TestPlayDrops_RoundTrip(t *testing.T) {
	body := `{"response":{"game_count":1,"games":[{"name":"Rust","playtime_forever":600}]}}`
	e, q := newPlayDropsEnv(t, &body)
	get := func(b []byte) (out playDropsJSON) {
		require.NoError(t, json.Unmarshal(b, &out))
		return out
	}

	code, b := e.do("GET", "/play-drops", nil)
	require.Equal(t, 200, code)
	d := get(b)
	assert.False(t, d.Twitch || d.Kick)
	assert.Empty(t, d.Steam)
	assert.Equal(t, 1, d.MinHours)

	code, _ = e.do("POST", "/play-drops/steam", map[string]string{"profile": "76561190000000001", "key": playKey})
	require.Equal(t, 200, code)
	code, _ = e.do("PUT", "/play-drops", map[string]any{"twitch": true, "kick": true, "extra": []string{" Mine  craft ", "mine craft"}})
	require.Equal(t, 200, code)
	code, b = e.do("POST", "/play-drops/check", nil)
	require.Equal(t, 200, code)
	d = get(b)
	assert.Equal(t, []string{"Mine craft"}, d.Extra)
	assert.Equal(t, map[string]string{"twitch": "needs_android"}, d.Errors)
	assert.Equal(t, 1, d.Steam[0].Counted)
	assert.Equal(t, "Coon", d.Steam[0].Name)
	require.Len(t, d.Matches, 1)
	assert.Equal(t, 10, d.Matches[0].Hours)
	assert.Equal(t, "1", d.Matches[0].ID)

	// The key is encrypted at rest and never returned.
	assert.NotContains(t, string(b), playKey)
	raw, err := q.GetSettingString(context.Background(), "play_drops:config")
	require.NoError(t, err)
	assert.NotContains(t, string(raw), playKey)

	const one = "/play-drops/steam/76561190000000001"
	for id, p := range map[string]string{"k1": "kick", "t1": "twitch"} {
		_, err := q.CreateAccount(context.Background(), gen.CreateAccountParams{ID: id, Platform: p, DisplayName: id, Status: "idle", Enabled: 1, FingerprintJson: "{}", PointsMode: "off"})
		require.NoError(t, err)
	}
	code, b = e.do("PUT", one, map[string]string{"kick": "k1", "twitch": "none"})
	require.Equal(t, 200, code)
	assert.Equal(t, "k1", get(b).Steam[0].Kick)
	code, _ = e.do("PUT", one, map[string]string{"kick": "t1"})
	assert.Equal(t, 400, code, "a Twitch account is no Kick account")
	code, _ = e.do("PUT", "/play-drops/steam/1", map[string]string{"kick": "k1"})
	assert.Equal(t, 404, code)

	code, b = e.do("DELETE", one, nil)
	require.Equal(t, 200, code)
	assert.Empty(t, get(b).Steam)
}

func TestPlayDrops_Refusals(t *testing.T) {
	body := `{"response":{}}`
	e, _ := newPlayDropsEnv(t, &body)
	for _, c := range []struct {
		method, path string
		body         any
		want         string
	}{
		{"PUT", "/play-drops", map[string]any{"min_hours": -1}, "bad_request"},
		{"PUT", "/play-drops", map[string]any{"extra": []string{" "}}, "bad_request"},
		{"POST", "/play-drops/steam", map[string]string{"profile": "gabe", "key": "short"}, "bad_key"},
		{"POST", "/play-drops/steam", map[string]string{"profile": "gabe", "key": ""}, "bad_key"},
		{"POST", "/play-drops/steam", map[string]string{"profile": "a b", "key": playKey}, "not_found"},
		{"POST", "/play-drops/steam", map[string]string{"profile": "76561190000000001", "key": playKey}, "private"},
	} {
		code, b := e.do(c.method, c.path, c.body)
		assert.Equal(t, 400, code)
		assert.Contains(t, string(b), c.want)
	}
}
