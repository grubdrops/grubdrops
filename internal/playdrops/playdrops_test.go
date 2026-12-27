package playdrops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grubdrops/grubdrops/internal/notify"
	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/steam"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

type rig struct {
	*Service
	now        time.Time
	steamBody  string
	steamCode  int
	steamCalls atomic.Int32 // accounts are read in parallel
	catCalls   int
	details    int
	camps      map[string][]platform.Campaign
	catErr     map[string]error
	listed     map[string][]plan.Game // by account; "" = every account
	names      map[string]string
	hidden     []store.HiddenGame
	sent       []map[string]any
}

func (r *rig) Notify(_ context.Context, e notify.Event, f map[string]any) error {
	if e == notify.EventPlayDrops {
		r.sent = append(r.sent, f)
	}
	return nil
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	key, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	c, err := store.NewCryptor(key.String())
	require.NoError(t, err)
	r := &rig{
		now: time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), steamCode: 200,
		steamBody: `{"response":{"game_count":2,"games":[{"name":"Rust","playtime_forever":600},{"name":"Dota 2","playtime_forever":10}]}}`,
		camps:     map[string][]platform.Campaign{}, catErr: map[string]error{},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.steamCalls.Add(1)
		w.WriteHeader(r.steamCode)
		if strings.Contains(q.URL.Path, "PlayerSummaries") {
			_, _ = fmt.Fprint(w, `{"response":{"players":[{"personaname":"Coon"}]}}`)
			return
		}
		_, _ = fmt.Fprint(w, r.steamBody)
	}))
	t.Cleanup(srv.Close)
	r.Service = &Service{
		Store: store.NewPlayDrops(gen.New(db), c),
		Steam: &steam.Client{HTTP: srv.Client(), Base: srv.URL},
		Catalog: func(_ context.Context, p string) ([]platform.Campaign, error) {
			r.catCalls++
			return r.camps[p], r.catErr[p]
		},
		Details: func(_ context.Context, c platform.Campaign) (platform.Campaign, error) {
			r.details++
			c.Benefits = []platform.DropBenefit{{Name: "Hat"}, {Name: "Hat"}, {Name: "Door"}}
			return c, nil
		},
		Listed:      func(_ context.Context, _, id string) ([]plan.Game, error) { return r.listed[id], nil },
		AccountName: func(_ context.Context, id string) (string, bool, error) { n, ok := r.names[id]; return n, ok, nil },
		Hidden:      func(context.Context) ([]store.HiddenGame, error) { return r.hidden, nil },
		Notifier:    r, Lang: func(context.Context) string { return "en" },
		Now: func() time.Time { return r.now },
	}
	return r
}

func (r *rig) camp(p, id, game string) platform.Campaign {
	return platform.Campaign{ID: id, Platform: p, Game: game, Name: game + " " + id, Status: "active",
		StartsAt: r.now.Add(-time.Hour), EndsAt: r.now.Add(72 * time.Hour),
	}
}

func (r *rig) set(t *testing.T, f func(*store.PlayDropsConfig)) {
	t.Helper()
	require.NoError(t, r.Update(context.Background(), func(c *store.PlayDropsConfig) error { f(c); return nil }))
}

func (r *rig) check(t *testing.T) Status {
	t.Helper()
	require.NoError(t, r.Check(context.Background(), false))
	return r.Last()
}

func linked(c *store.PlayDropsConfig) {
	c.Twitch, c.Kick, c.SteamKey = true, true, "k"
	c.Steam = []store.SteamAccount{{ID: "76561190000000001", Name: "Coon"}}
}

func TestCheck_OffContactsNobody(t *testing.T) {
	r := newRig(t)
	r.set(t, func(c *store.PlayDropsConfig) { linked(c); c.Twitch, c.Kick = false, false })
	r.check(t)
	assert.Zero(t, r.steamCalls.Load())
	assert.Zero(t, r.catCalls)
}

func TestCheck_AlertsOncePerNewCampaign(t *testing.T) {
	r := newRig(t)
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	r.set(t, linked)

	// What is live at setup is listed, not sent.
	assert.Len(t, r.check(t).Matches, 1)
	assert.Empty(t, r.sent)

	r.camps["kick"] = append(r.camps["kick"], r.camp("kick", "b", "Rust"), r.camp("kick", "c", "Dota 2"), r.camp("kick", "d", "Fortnite"))
	st := r.check(t)
	assert.Len(t, st.Matches, 2, "Dota 2 is under the playtime")
	require.Len(t, r.sent, 1)
	assert.Equal(t, "Rust b", r.sent[0]["campaign"])
	assert.Equal(t, "New drops: Rust", r.sent[0]["title"])
	assert.Equal(t, "Hat, Door", r.sent[0]["msg"])
	r.check(t)
	assert.Len(t, r.sent, 1)
	assert.Equal(t, 1, r.details, "rewards are read for alerts only")
	assert.EqualValues(t, 1, r.steamCalls.Load(), "one read a day")
	r.now = r.now.Add(25 * time.Hour)
	r.check(t)
	assert.EqualValues(t, 2, r.steamCalls.Load())
}

func TestCheck_PlatformSwitches(t *testing.T) {
	r := newRig(t)
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	r.camps["twitch"] = []platform.Campaign{r.camp("twitch", "a", "Rust")}
	for _, on := range []string{"twitch", "kick"} {
		r.set(t, func(c *store.PlayDropsConfig) { linked(c); c.Twitch, c.Kick = on == "twitch", on == "kick" })
		st := r.check(t)
		require.Len(t, st.Matches, 1)
		assert.Equal(t, on, st.Matches[0].Campaign.Platform)
	}
}

func TestCheck_SkipsMinedHiddenAndNotLive(t *testing.T) {
	r := newRig(t)
	up, over := r.camp("kick", "up", "Apex Legends"), r.camp("kick", "over", "Apex Legends")
	up.StartsAt, over.EndsAt = r.now.Add(time.Hour), r.now.Add(-time.Minute)
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust"), r.camp("kick", "b", "Minecraft"), up, over}
	r.listed = map[string][]plan.Game{"": {{Name: "Rust", Slug: "rust"}}}
	r.hidden = []store.HiddenGame{{Key: "minecraft", Name: "Minecraft"}}
	r.set(t, func(c *store.PlayDropsConfig) { linked(c); c.Extra = []string{"Minecraft", "Apex Legends"} })
	assert.Empty(t, r.check(t).Matches)
}

func TestCheck_SteamDownKeepsLastGames(t *testing.T) {
	r := newRig(t)
	r.set(t, linked)
	r.check(t)
	r.steamCode, r.now = 503, r.now.Add(25*time.Hour)
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	st := r.check(t)
	assert.ErrorIs(t, st.Steam["76561190000000001"], steam.ErrUnavailable)
	assert.Len(t, r.sent, 1)
}

const (
	coon = "76561190000000001"
	fox  = "76561190000000002"
	key  = "0123456789abcdef0123456789abcdef"
)

// Connecting saves the games at once, so the first check never depends on a
// second read that could fail.
func TestConnectSteam(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	require.ErrorIs(t, r.ConnectSteam(ctx, coon, ""), steam.ErrBadKey)
	require.NoError(t, r.ConnectSteam(ctx, coon, key))
	require.NoError(t, r.ConnectSteam(ctx, fox, ""), "the saved key serves every account")
	require.NoError(t, r.ConnectSteam(ctx, coon, ""), "again is no second row")
	r.set(t, func(c *store.PlayDropsConfig) { c.Kick = true })
	calls := r.steamCalls.Load()
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	st := r.check(t)
	assert.Equal(t, calls, r.steamCalls.Load())
	require.Len(t, st.Matches, 1)
	assert.Equal(t, "Coon", st.Matches[0].Played.Steam)

	cfg, err := r.Store.Config(ctx)
	require.NoError(t, err)
	assert.Len(t, cfg.Steam, 2)
	require.NoError(t, r.DisconnectSteam(ctx, coon))
	require.NoError(t, r.DisconnectSteam(ctx, fox))
	cfg, err = r.Store.Config(ctx)
	require.NoError(t, err)
	assert.Empty(t, cfg.SteamKey, "the key goes with the last account")
	libs, err := r.Store.Libraries(ctx)
	require.NoError(t, err)
	assert.Empty(t, libs)
}

func TestCheck_LinkedAccounts(t *testing.T) {
	r := newRig(t)
	r.names = map[string]string{"k1": "Kick one", "k2": "Kick two"}
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	r.camps["twitch"] = []platform.Campaign{r.camp("twitch", "a", "Rust")}
	// k1 mines Rust, so the games of every account together hold it too.
	rust := []plan.Game{{Name: "Rust", Slug: "rust"}}
	r.listed = map[string][]plan.Game{"": rust, "k1": rust}
	link := func(a, b string) []Match {
		r.set(t, func(c *store.PlayDropsConfig) {
			linked(c)
			c.Steam = []store.SteamAccount{{ID: coon, Name: "Coon", Twitch: store.LinkNone, Kick: a}, {ID: fox, Name: "Fox", Twitch: store.LinkNone, Kick: b}}
		})
		return r.check(t).Matches
	}
	assert.Empty(t, link("k1", ""), "k1 mines it, and so does some account")
	got := link("k1", "k2")
	require.Len(t, got, 1, "k2 does not mine it")
	assert.Equal(t, "k2", got[0].AccountID)
	assert.Equal(t, "Fox", got[0].Played.Steam)
	assert.Empty(t, link("gone", ""), "a removed account counts as any")

	// Nobody mines it: one alert per account, none for "any" on top.
	r.listed = nil
	assert.Len(t, link("k1", "k2"), 2)
	assert.Len(t, link("k1", ""), 1)
	assert.Len(t, link("", ""), 1)
	assert.Empty(t, link(store.LinkNone, store.LinkNone))

	link("k1", "k2")
	r.camps["kick"] = append(r.camps["kick"], r.camp("kick", "b", "Rust"))
	r.check(t)
	r.check(t)
	require.Len(t, r.sent, 2)
	assert.ElementsMatch(t, []any{"Kick one", "Kick two"}, []any{r.sent[0]["account_label"], r.sent[1]["account_label"]})
}

func TestCheck_CatalogErrorIsPerPlatform(t *testing.T) {
	r := newRig(t)
	r.catErr["twitch"] = errors.New("needs android")
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	r.set(t, linked)
	st := r.check(t)
	assert.Error(t, st.Platforms["twitch"])
	assert.NoError(t, st.Platforms["kick"])
	assert.Len(t, st.Matches, 1)
	// Twitch's live drops were never recorded, so its first good read is silent.
	r.catErr["twitch"], r.camps["twitch"] = nil, []platform.Campaign{r.camp("twitch", "t", "Rust")}
	assert.Len(t, r.check(t).Matches, 2)
	assert.Empty(t, r.sent)
}

// Settings changed while a check runs are kept, and the check runs again.
func TestCheck_SettingsChangedMeanwhile(t *testing.T) {
	r := newRig(t)
	r.set(t, linked)
	cat, once := r.Catalog, false
	r.Catalog = func(ctx context.Context, p string) ([]platform.Campaign, error) {
		if !once {
			once = true
			r.set(t, func(c *store.PlayDropsConfig) { c.Extra = []string{"Minecraft"} })
		}
		return cat(ctx, p)
	}
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Minecraft")}
	assert.Len(t, r.check(t).Matches, 1)
	cfg, err := r.Store.Config(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"Minecraft"}, cfg.Extra)
}

// A change is checked without a client asking, so drops that go live after it
// alert even when nobody has Settings open.
func TestRun_ChecksAfterSettingsChange(t *testing.T) {
	r := newRig(t)
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust")}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); r.Run(ctx, time.Hour) }()
	require.Eventually(t, func() bool { return !r.Last().At.IsZero() }, 5*time.Second, 5*time.Millisecond)
	r.set(t, linked)
	assert.Eventually(t, func() bool { return len(r.Last().Matches) == 1 }, 5*time.Second, 5*time.Millisecond)
	cancel()
	<-done
}

// Only a campaign that starts is new, not one that stops being hidden, listed
// or linked.
func TestCheck_OldCampaignsStaySilent(t *testing.T) {
	r := newRig(t)
	r.names = map[string]string{"k1": "Kick one"}
	r.set(t, func(c *store.PlayDropsConfig) {
		linked(c)
		c.Extra = []string{"Minecraft", "Apex Legends"}
		c.Steam[0].Kick = "k1"
	})
	r.check(t)
	r.listed = map[string][]plan.Game{"": {{Name: "Minecraft", Slug: "minecraft"}}}
	r.hidden = []store.HiddenGame{{Key: store.DiscoverKey("Apex Legends"), Name: "Apex Legends"}}
	r.camps["kick"] = []platform.Campaign{r.camp("kick", "a", "Rust"), r.camp("kick", "b", "Minecraft"), r.camp("kick", "c", "Apex Legends")}
	require.Len(t, r.check(t).Matches, 1)
	require.Len(t, r.sent, 1, "Rust, for k1")

	r.listed, r.hidden, r.names = nil, nil, nil
	assert.Len(t, r.check(t).Matches, 3)
	assert.Len(t, r.sent, 1)
	r.camps["kick"] = append(r.camps["kick"], r.camp("kick", "d", "Rust"))
	r.check(t)
	assert.Len(t, r.sent, 2, "a new one still alerts")
}
