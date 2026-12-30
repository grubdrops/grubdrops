package api

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/runner"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

func boolPtr(b bool) *bool { return &b }

// stubLive answers ForceLive from a "platform/login" map; absent = unknown.
func stubLive(m map[string]*bool) func(platform, login string) *bool {
	return func(platform, login string) *bool { return m[platform+"/"+login] }
}

func (e *resEnv) forceList() []store.ForceChannel {
	e.t.Helper()
	l, err := e.s.d.ForceWatch.List(context.Background())
	require.NoError(e.t, err)
	return l
}

func (e *resEnv) setForce(list []store.ForceChannel) {
	e.t.Helper()
	require.NoError(e.t, e.s.d.ForceWatch.Set(context.Background(), list))
}

func TestGetForceWatch(t *testing.T) {
	e := newResEnv(t, func(d *Deps) {
		d.ForceLive = stubLive(map[string]*bool{
			"twitch/keshaeuw": boolPtr(true),
			"kick/xqc":        boolPtr(false),
		})
	})
	e.setForce([]store.ForceChannel{
		{Platform: "twitch", Channel: "keshaeuw", Accounts: []string{"a1"}},
		{Platform: "kick", Channel: "xqc", Accounts: []string{"b2"}},
		{Platform: "twitch", Channel: "unseen"},
	})
	e.pool.snaps = []runner.Snapshot{
		{AccountID: "a1", Platform: "twitch", State: runner.StateForceWatching, Channel: "keshaeuw"},
		// Same channel name, other platform: not a watcher.
		{AccountID: "b2", Platform: "kick", State: runner.StateForceWatching, Channel: "unseen"},
	}
	resp, b := e.do("GET", "/api/force-watch", "", nil)
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"channels":[
		{"platform":"twitch","channel":"keshaeuw","live":true,"accounts":["a1"],"watching":["a1"]},
		{"platform":"kick","channel":"xqc","live":false,"accounts":["b2"],"watching":[]},
		{"platform":"twitch","channel":"unseen","live":null,"accounts":[],"watching":[]}
	]}`, noVersion(t, b))
}

func TestGetForceWatch_NilLiveAndEmpty(t *testing.T) {
	e := newResEnv(t, nil)
	resp, b := e.do("GET", "/api/force-watch", "", nil)
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"channels":[]}`, noVersion(t, b))

	e.setForce([]store.ForceChannel{{Platform: "twitch", Channel: "keshaeuw"}})
	resp, b = e.do("GET", "/api/force-watch", "", nil)
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"channels":[{"platform":"twitch","channel":"keshaeuw","live":null,"accounts":[],"watching":[]}]}`, noVersion(t, b))
}

func TestPutForceWatch_ReplacesAndNotifies(t *testing.T) {
	changed := 0
	e := newResEnv(t, func(d *Deps) {
		d.ForceChanged = func() { changed++ }
		d.ForceLive = stubLive(map[string]*bool{"kick/xqc": boolPtr(true)})
	})
	e.setForce([]store.ForceChannel{{Platform: "twitch", Channel: "old", Accounts: []string{"a1"}}})
	ch, cancel := e.s.d.Hub.Subscribe()
	defer cancel()
	_, tok := e.session()

	body := map[string]any{"channels": []map[string]any{
		{"platform": "kick", "channel": "xqc", "accounts": []string{"b2"}},
		{"platform": "twitch", "channel": "KeshaEUW", "accounts": []string{"a1"}},
	}}
	resp, b := e.do("PUT", "/api/force-watch", tok, body)
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"channels":[
		{"platform":"kick","channel":"xqc","live":true,"accounts":["b2"],"watching":[]},
		{"platform":"twitch","channel":"keshaeuw","live":null,"accounts":["a1"],"watching":[]}
	]}`, noVersion(t, b))
	assert.Equal(t, []store.ForceChannel{
		{Platform: "kick", Channel: "xqc", Accounts: []string{"b2"}},
		{Platform: "twitch", Channel: "keshaeuw", Accounts: []string{"a1"}},
	}, e.forceList())
	assert.Equal(t, 1, changed)
	select {
	case ev := <-ch:
		assert.Equal(t, EventForceWatch, ev.Name)
	case <-time.After(time.Second):
		t.Fatal("no force_watch event after PUT")
	}

	// An empty list clears it.
	resp, b = e.do("PUT", "/api/force-watch", tok, map[string]any{"channels": []any{}})
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"channels":[]}`, noVersion(t, b))
	assert.Empty(t, e.forceList())
	assert.Equal(t, 2, changed)
}

func TestPutForceWatch_RejectsPlatformMismatchAndDuplicate(t *testing.T) {
	changed := 0
	e := newResEnv(t, func(d *Deps) { d.ForceChanged = func() { changed++ } })
	before := []store.ForceChannel{{Platform: "twitch", Channel: "keep", Accounts: []string{"a1"}}}
	e.setForce(before)
	ch, cancel := e.s.d.Hub.Subscribe()
	defer cancel()
	_, tok := e.session()

	type row = map[string]any
	cases := map[string]any{
		"platform mismatch": row{"channels": []row{{"platform": "twitch", "channel": "keshaeuw", "accounts": []string{"b2"}}}},
		"duplicate": row{"channels": []row{
			{"platform": "twitch", "channel": "keshaeuw", "accounts": []string{"a1"}},
			{"platform": "twitch", "channel": "keshaeuw", "accounts": []string{}},
		}},
		"bad name":         row{"channels": []row{{"platform": "twitch", "channel": "a", "accounts": []string{"a1"}}}},
		"unknown platform": row{"channels": []row{{"platform": "youtube", "channel": "keshaeuw", "accounts": []string{}}}},
		"unknown account":  row{"channels": []row{{"platform": "twitch", "channel": "keshaeuw", "accounts": []string{"ghost"}}}},
		"missing list":     row{},
		"unknown field":    row{"channels": []row{}, "extra": 1},
	}
	for name, body := range cases {
		resp, b := e.do("PUT", "/api/force-watch", tok, body)
		assert.Equal(t, 400, resp.StatusCode, name)
		assert.JSONEq(t, `{"error":"bad_request"}`, string(b), name)
		assert.Equal(t, before, e.forceList(), name)
	}

	// No CSRF token: refused before the handler.
	resp, b := e.do("PUT", "/api/force-watch", "", map[string]any{"channels": []any{}})
	assert.Equal(t, 403, resp.StatusCode)
	assert.JSONEq(t, `{"error":"csrf"}`, string(b))
	assert.Equal(t, before, e.forceList())

	assert.Equal(t, 0, changed)
	select {
	case ev := <-ch:
		t.Fatalf("unexpected event %q", ev.Name)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestOverview_ForceWatch(t *testing.T) {
	live := map[string]*bool{}
	e := newResEnv(t, func(d *Deps) { d.ForceLive = stubLive(live) })

	m := e.overview()
	v, ok := m["force_watch"]
	require.True(t, ok, "force_watch key present")
	assert.Nil(t, v, "empty list gives null")

	e.setForce([]store.ForceChannel{
		{Platform: "twitch", Channel: "one", Accounts: []string{"a1"}},
		{Platform: "kick", Channel: "two", Accounts: []string{"b2"}},
		{Platform: "twitch", Channel: "three", Accounts: []string{"a1"}},
		{Platform: "kick", Channel: "four"},
		{Platform: "twitch", Channel: "five"},
	})

	// None live: empty lines, total still counts the list.
	m = e.overview()
	b, _ := json.Marshal(m["force_watch"])
	assert.JSONEq(t, `{"live":[],"more":0,"total":5,"points":null,"points_read":"none","points_at":null}`, string(b))

	// Four live, the third Points watched and the second drop watched: both
	// count as watched, watched first, then panel order, two max.
	for _, k := range []string{"twitch/one", "kick/two", "twitch/three", "kick/four"} {
		live[k] = boolPtr(true)
	}
	live["twitch/five"] = boolPtr(false)
	e.pool.snaps = []runner.Snapshot{
		{AccountID: "a1", Platform: "twitch", State: runner.StateForceWatching, Channel: "three"},
		{AccountID: "b2", Platform: "kick", State: runner.StateWatching, Channel: "two"},
	}
	m = e.overview()
	b, _ = json.Marshal(m["force_watch"])
	assert.JSONEq(t, `{"live":[
		{"platform":"kick","channel":"two","watchers":["Bob"],"balance":null,"read":"none"},
		{"platform":"twitch","channel":"three","watchers":["Alice"],"balance":null,"read":"none"}
	],"more":2,"total":5,"points":null,"points_read":"none","points_at":null}`, string(b))
}

func TestOverview_ForceWatchWatchedUnknownIsLive(t *testing.T) {
	e := newResEnv(t, nil) // no ForceLive: every channel unknown
	e.setForce([]store.ForceChannel{
		{Platform: "twitch", Channel: "one", Accounts: []string{"a1"}},
		{Platform: "kick", Channel: "two"},
	})
	e.pool.snaps = []runner.Snapshot{
		{AccountID: "a1", Platform: "twitch", State: runner.StateForceWatching, Channel: "one"},
	}
	b, _ := json.Marshal(e.overview()["force_watch"])
	assert.JSONEq(t, `{"live":[{"platform":"twitch","channel":"one","watchers":["Alice"],"balance":null,"read":"none"}],"more":0,"total":2,"points":null,"points_read":"none","points_at":null}`, string(b))
}

func TestOverview_NoGamesButForceWatch(t *testing.T) {
	e := newResEnv(t, nil)
	require.NoError(t, e.s.d.Chosen.Set(context.Background(), nil))
	state := func() string { return e.overview()["status"].(map[string]any)["state"].(string) }
	assert.Equal(t, "no_games", state(), "no games and no force list")

	// A force watching runner: not no_games, and not counted as mining.
	e.pool.snaps = []runner.Snapshot{
		{AccountID: "a1", Platform: "twitch", State: runner.StateForceWatching, Channel: "one"},
	}
	m := e.overview()
	st := m["status"].(map[string]any)
	assert.NotEqual(t, "no_games", st["state"])
	assert.EqualValues(t, 0, st["accounts_mining"])

	// A force list with nobody watching yet, assigned only to an account
	// with points off: it never force watches, so no_games.
	e.pool.snaps = nil
	e.setForce([]store.ForceChannel{{Platform: "twitch", Channel: "one", Accounts: []string{"a1"}}})
	assert.Equal(t, "no_games", state(), "only a points-off account assigned")

	// Points on, or points only (which needs no games): not no_games.
	for _, mode := range []platform.PointsMode{platform.PointsDropsPoints, platform.PointsOnly} {
		require.NoError(t, e.s.d.Q.SetAccountPointsMode(context.Background(), gen.SetAccountPointsModeParams{
			PointsMode: string(mode), UpdatedAt: time.Now().Unix(), ID: "a1",
		}))
		assert.NotEqual(t, "no_games", state(), mode)
	}

	// Channels no account is assigned to cannot be watched: no_games.
	e.setForce([]store.ForceChannel{
		{Platform: "twitch", Channel: "one"},
		{Platform: "kick", Channel: "two"},
	})
	assert.Equal(t, "no_games", state(), "no channel has an account")

	// Only a paused account assigned: still nothing to watch.
	e.setForce([]store.ForceChannel{{Platform: "twitch", Channel: "one", Accounts: []string{"a1"}}})
	require.NoError(t, e.s.d.Q.SetAccountEnabled(context.Background(), gen.SetAccountEnabledParams{ID: "a1", Enabled: 0}))
	assert.Equal(t, "no_games", state(), "only a paused account assigned")
}

// A Kick account force watches by its points mode, like a Twitch one: off
// leaves no games a stop, Drops + points does not.
func TestOverview_NoGamesKickForceWatchFollowsPointsMode(t *testing.T) {
	e := newResEnv(t, nil)
	ctx := context.Background()
	require.NoError(t, e.s.d.Chosen.Set(ctx, nil))
	state := func() string { return e.overview()["status"].(map[string]any)["state"].(string) }
	b2, err := e.s.d.Q.GetAccount(ctx, "b2")
	require.NoError(t, err)
	require.Equal(t, "off", b2.PointsMode)

	e.setForce([]store.ForceChannel{{Platform: "kick", Channel: "two", Accounts: []string{"b2"}}})
	assert.Equal(t, "no_games", state(), "points off: no Force watch")

	require.NoError(t, e.s.d.Q.SetAccountPointsMode(ctx, gen.SetAccountPointsModeParams{ID: "b2", PointsMode: "drops_points"}))
	assert.NotEqual(t, "no_games", state(), "points on: it may force watch")

	// Paused, it cannot.
	require.NoError(t, e.s.d.Q.SetAccountEnabled(ctx, gen.SetAccountEnabledParams{ID: "b2", Enabled: 0}))
	assert.Equal(t, "no_games", state(), "only a paused Kick account assigned")
}

func TestPutForceWatch_NormalizesPlatform(t *testing.T) {
	e := newResEnv(t, nil)
	_, tok := e.session()
	resp, b := e.do("PUT", "/api/force-watch", tok, map[string]any{"channels": []map[string]any{
		{"platform": " Twitch ", "channel": "keshaeuw", "accounts": []string{"a1"}},
	}})
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.Equal(t, []store.ForceChannel{{Platform: "twitch", Channel: "keshaeuw", Accounts: []string{"a1"}}}, e.forceList())
}

// A drop watch on a Points watch channel counts as watching it, like a
// Points watch; other states and other channels do not.
func TestForceWatchers_CountsDropWatches(t *testing.T) {
	got := forceWatchers([]runner.Snapshot{
		{AccountID: "a1", Platform: "kick", Channel: "somestreamer", State: runner.StateForceWatching},
		{AccountID: "a2", Platform: "kick", Channel: "somestreamer", State: runner.StateWatching},
		{AccountID: "a3", Platform: "kick", Channel: "somestreamer", State: runner.StateClaiming},
		{AccountID: "a4", Platform: "twitch", Channel: "somestreamer", State: runner.StateWatching},
		{AccountID: "a5", Platform: "kick", Channel: "", State: runner.StateWatching},
	})
	assert.Equal(t, map[string][]string{"kick/somestreamer": {"a1", "a2"}, "twitch/somestreamer": {"a4"}}, got)
}

// A Twitch Points watch's second channel counts as watched too.
func TestForceWatchers_CountsSecondChannel(t *testing.T) {
	got := forceWatchers([]runner.Snapshot{
		{AccountID: "a1", Platform: "twitch", Channel: "one", ExtraChannel: "two", State: runner.StateForceWatching},
		{AccountID: "a2", Platform: "twitch", Channel: "x", ExtraChannel: "two", State: runner.StateWatching},
	})
	assert.Equal(t, map[string][]string{"twitch/one": {"a1"}, "twitch/two": {"a1"}, "twitch/x": {"a2"}}, got)
}

// noVersion drops the list version from a force-watch reply, so the tests
// compare the channels only.
func noVersion(t *testing.T, b []byte) string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(b, &m))
	assert.NotEmpty(t, m["version"])
	delete(m, "version")
	out, err := json.Marshal(m)
	require.NoError(t, err)
	return string(out)
}

func TestPutForceWatch_StaleVersionConflicts(t *testing.T) {
	e := newResEnv(t, nil)
	e.setForce([]store.ForceChannel{{Platform: "twitch", Channel: "old", Accounts: []string{"a1"}}})
	_, tok := e.session()

	resp, b := e.do("GET", "/api/force-watch", "", nil)
	require.Equal(t, 200, resp.StatusCode, string(b))
	var got struct{ Version string }
	require.NoError(t, json.Unmarshal(b, &got))

	// The list changes under the page (another tab saves, or an import adds a channel).
	e.setForce([]store.ForceChannel{
		{Platform: "twitch", Channel: "old", Accounts: []string{"a1"}},
		{Platform: "twitch", Channel: "imported", Accounts: []string{"a1"}},
	})
	body := map[string]any{"version": got.Version, "channels": []map[string]any{
		{"platform": "twitch", "channel": "old", "accounts": []string{"a1"}},
	}}
	resp, b = e.do("PUT", "/api/force-watch", tok, body)
	require.Equal(t, 409, resp.StatusCode, string(b))
	assert.JSONEq(t, `{"error":"conflict"}`, string(b))
	assert.Len(t, e.forceList(), 2, "a stale save changes nothing")

	// The current version saves.
	resp, b = e.do("GET", "/api/force-watch", "", nil)
	require.NoError(t, json.Unmarshal(b, &got))
	body["version"] = got.Version
	resp, b = e.do("PUT", "/api/force-watch", tok, body)
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.Len(t, e.forceList(), 1)
}

func TestImportFollows(t *testing.T) {
	var asked string
	e := newResEnv(t, func(d *Deps) {
		d.ReadFollows = func(_ context.Context, id string, enough func([]string) bool) ([]string, error) {
			asked = id
			assert.False(t, enough([]string{"newest", "mine"}), "room for 29 more")
			return []string{"newest", "mine", "older"}, nil
		}
	})
	e.setForce([]store.ForceChannel{{Platform: "twitch", Channel: "mine", Accounts: []string{"a1"}}})
	_, tok := e.session()

	resp, b := e.do("POST", "/api/accounts/a1/import-follows", tok, nil)
	require.Equal(t, 200, resp.StatusCode, string(b))
	assert.Equal(t, "a1", asked)
	var got struct {
		Version string
		Added   int
		More    bool
		Max     int
	}
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, 2, got.Added)
	assert.False(t, got.More)
	assert.Equal(t, 30, got.Max)
	assert.NotEmpty(t, got.Version)
	assert.Equal(t, []store.ForceChannel{
		{Platform: "twitch", Channel: "mine", Accounts: []string{"a1"}},
		{Platform: "twitch", Channel: "newest", Accounts: []string{"a1"}},
		{Platform: "twitch", Channel: "older", Accounts: []string{"a1"}},
	}, e.forceList())
}

func TestImportFollows_Errors(t *testing.T) {
	var err error
	e := newResEnv(t, func(d *Deps) {
		d.ReadFollows = func(context.Context, string, func([]string) bool) ([]string, error) { return nil, err }
	})
	_, tok := e.session()
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrNoSession, 409, "not_running"},
		{ErrFollowsUnsupported, 400, "unsupported"},
		{errors.New("twitch down"), 502, "upstream"},
	} {
		err = c.err
		resp, b := e.do("POST", "/api/accounts/a1/import-follows", tok, nil)
		require.Equal(t, c.status, resp.StatusCode, string(b))
		assert.JSONEq(t, `{"error":"`+c.code+`"}`, string(b))
	}
	resp, _ := e.do("POST", "/api/accounts/nope/import-follows", tok, nil)
	assert.Equal(t, 404, resp.StatusCode)
	assert.Empty(t, e.forceList())
}
