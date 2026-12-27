// Package playdrops alerts the user to new drops for games they play, on
// Steam or from their own list, that no account mines.
package playdrops

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/grubdrops/grubdrops/internal/i18n"
	"github.com/grubdrops/grubdrops/internal/notify"
	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/steam"
	"github.com/grubdrops/grubdrops/internal/store"
)

const (
	// DefaultEvery is how often new drops are looked for.
	DefaultEvery = time.Hour
	libraryTTL   = 24 * time.Hour
	// seenTTL keeps a campaign handled for this long after it was last listed.
	seenTTL = 60 * 24 * time.Hour
)

// Platforms are the platforms with a switch.
var Platforms = []string{"twitch", "kick"}

// Match is a live campaign of a game the user plays and does not mine.
type Match struct {
	Campaign platform.Campaign
	Played   Played
	// AccountID and AccountName are the account that should mine it; empty =
	// any account of the platform.
	AccountID, AccountName string
}

// Status is the outcome of the last check.
type Status struct {
	At        time.Time
	Steam     map[string]error // failed reads, by SteamID64
	Platforms map[string]error // failed reads, by platform
	Matches   []Match
}

// Service runs the checks.
type Service struct {
	Store *store.PlayDrops
	Steam *steam.Client
	// Catalog lists every campaign on a platform.
	Catalog func(ctx context.Context, platform string) ([]platform.Campaign, error)
	// Details completes a listed campaign with its rewards.
	Details func(ctx context.Context, c platform.Campaign) (platform.Campaign, error)
	// Listed lists the games on one account's lists, those it skips included, or
	// with an empty id those of every account of the platform. An account that
	// mines no drops lists none.
	Listed func(ctx context.Context, platform, accountID string) ([]plan.Game, error)
	// AccountName names an account; ok is false when it is gone.
	AccountName func(ctx context.Context, id string) (name string, ok bool, err error)
	// Hidden lists the games hidden from Discover, which stay silent here too.
	Hidden   func(ctx context.Context) ([]store.HiddenGame, error)
	Notifier notify.Notifier
	Lang     func(ctx context.Context) string
	Now      func() time.Time // nil = time.Now

	checkMu sync.Mutex // one check at a time
	// mu guards the stored settings and the fields below. It is never held
	// across a request, so a settings change does not wait on a slow check.
	mu   sync.Mutex
	gen  int // counts settings changes
	last Status

	wakeOnce sync.Once
	wake     chan struct{} // see wakeC
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// wakeC is the channel Update uses to wake Run.
func (s *Service) wakeC() chan struct{} {
	s.wakeOnce.Do(func() { s.wake = make(chan struct{}, 1) })
	return s.wake
}

// Last is the last check's outcome; At is zero before the first.
func (s *Service) Last() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Run checks at start, every interval and after a settings change.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.Check(ctx, false); err != nil && ctx.Err() == nil {
			slog.Warn("play drops: check failed", "kind", "error", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wakeC():
		}
	}
}

// Update changes the settings. The drops live at that moment are then listed
// without an alert, so setting this up never sends a pile of them.
func (s *Service) Update(ctx context.Context, change func(*store.PlayDropsConfig) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.Store.Config(ctx)
	if err != nil {
		return err
	}
	if err := change(&cfg); err != nil {
		return err
	}
	cfg.Seeded = nil
	s.gen++
	if err := s.Store.SetConfig(ctx, cfg); err != nil {
		return err
	}
	select {
	case s.wakeC() <- struct{}{}:
	default: // one is pending already
	}
	return nil
}

// ErrTooMany means MaxSteam accounts are connected already.
var ErrTooMany = errors.New("playdrops: too many steam accounts")

// MaxSteam is how many Steam accounts can be connected.
const MaxSteam = 20

// ConnectSteam checks a profile with Steam and saves it with its games. An
// empty key uses the saved one; a new key replaces it for every account.
func (s *Service) ConnectSteam(ctx context.Context, profile, key string) error {
	if key == "" {
		cfg, err := s.Store.Config(ctx)
		if err != nil {
			return err
		}
		key = cfg.SteamKey
	}
	if !steam.ValidKey(key) {
		return steam.ErrBadKey
	}
	id, err := s.Steam.Resolve(ctx, key, profile)
	if err != nil {
		return err
	}
	games, err := s.Steam.OwnedGames(ctx, key, id)
	if err != nil {
		return err
	}
	name, err := s.Steam.Name(ctx, key, id)
	if err != nil {
		return err
	}
	name = cmp.Or(strings.TrimSpace(name), id)
	return s.Update(ctx, func(c *store.PlayDropsConfig) error {
		c.SteamKey = key
		if i := slices.IndexFunc(c.Steam, func(a store.SteamAccount) bool { return a.ID == id }); i >= 0 {
			c.Steam[i].Name = name
		} else if len(c.Steam) >= MaxSteam {
			return ErrTooMany
		} else {
			c.Steam = append(c.Steam, store.SteamAccount{ID: id, Name: name})
		}
		libs, err := s.Store.Libraries(ctx)
		if err != nil {
			return err
		}
		libs[id] = store.SteamLibrary{At: s.now(), Games: games}
		return s.Store.SetLibraries(ctx, libs)
	})
}

// DisconnectSteam forgets a Steam account and its games, and the key with the last one.
func (s *Service) DisconnectSteam(ctx context.Context, id string) error {
	return s.Update(ctx, func(c *store.PlayDropsConfig) error {
		c.Steam = slices.DeleteFunc(c.Steam, func(a store.SteamAccount) bool { return a.ID == id })
		if len(c.Steam) == 0 {
			c.SteamKey = ""
		}
		libs, err := s.Store.Libraries(ctx)
		if err != nil {
			return err
		}
		delete(libs, id)
		return s.Store.SetLibraries(ctx, libs)
	})
}

// Check looks for live drops of played games and alerts to each new one.
// refresh reads the Steam games again even when they are recent. With both
// platforms off it contacts nobody.
func (s *Service) Check(ctx context.Context, refresh bool) error {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	for {
		fresh, stale, err := s.check(ctx, refresh)
		if err != nil {
			return err
		}
		if stale {
			refresh = false // the games just read are saved
			continue
		}
		for _, h := range fresh {
			if c, err := s.Details(ctx, h.Campaign); err != nil {
				slog.Warn("play drops: rewards read failed", "kind", "error", "game", h.Campaign.Game, "err", err)
			} else {
				h.Campaign = c
			}
			if err := s.Notifier.Notify(ctx, notify.EventPlayDrops, s.fields(ctx, h)); err != nil {
				slog.Warn("play drops: notify failed", "kind", "error", "game", h.Campaign.Game, "err", err)
			}
		}
		return nil
	}
}

// check is one pass. fresh are the matches to alert to; stale means the
// settings changed meanwhile, and nothing was saved.
func (s *Service) check(ctx context.Context, refresh bool) (fresh []Match, stale bool, err error) {
	s.mu.Lock()
	gen := s.gen
	cfg, err := s.Store.Config(ctx)
	s.mu.Unlock()
	if err != nil {
		return nil, false, err
	}
	st := Status{At: s.now(), Steam: map[string]error{}, Platforms: map[string]error{}}
	if !cfg.Twitch && !cfg.Kick {
		s.mu.Lock()
		s.last = st
		s.mu.Unlock()
		return nil, false, nil
	}
	libs, err := s.libraries(ctx, cfg, refresh, st)
	if err != nil {
		return nil, false, err
	}
	hidden := map[string]bool{}
	hs, err := s.Hidden(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, h := range hs {
		hidden[h.Key] = true
	}
	seen, err := s.Store.Seen(ctx)
	if err != nil {
		return nil, false, err
	}
	prior := maps.Clone(seen)
	seeded := map[string]bool{}
	maps.Copy(seeded, cfg.Seeded)
	for _, p := range Platforms {
		if !cfg.On(p) {
			continue
		}
		camps, err := s.Catalog(ctx, p)
		if err != nil {
			st.Platforms[p] = err
			continue
		}
		targets, err := s.targets(ctx, p, cfg, libs)
		if err != nil {
			return nil, false, err
		}
		for _, c := range camps {
			if !live(c, st.At) {
				continue
			}
			named := false
			for _, t := range targets {
				// The targets with an account come first. One that takes the
				// drop makes the alert for any account a repeat.
				pl, ok := t.played.find(c.Game)
				if !ok {
					continue
				}
				// Recorded before the checks below, so a campaign that was
				// hidden or on a list is not new once it no longer is.
				id := p + ":" + c.ID
				if t.id != "" {
					id += ":" + t.id
				}
				known := handled(prior, id)
				seen[id] = st.At.Unix()
				if hidden[store.DiscoverKey(c.Game)] || (t.id == "" && named) {
					continue
				}
				if _, ok := plan.Match(t.listed, c.Game); ok {
					continue
				}
				named = named || t.id != ""
				hit := Match{Campaign: c, Played: pl, AccountID: t.id, AccountName: t.name}
				st.Matches = append(st.Matches, hit)
				if !known && cfg.Seeded[p] {
					fresh = append(fresh, hit)
				}
			}
		}
		seeded[p] = true
	}
	slices.SortStableFunc(st.Matches, func(a, b Match) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Campaign.Game), strings.ToLower(b.Campaign.Game)),
			cmp.Compare(a.Campaign.Platform, b.Campaign.Platform), cmp.Compare(a.Campaign.Name, b.Campaign.Name))
	})
	maps.DeleteFunc(seen, func(_ string, at int64) bool { return st.At.Unix()-at > int64(seenTTL/time.Second) })
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return nil, true, nil
	}
	// Saved before the sends: a restart in between must not repeat them.
	if err := s.Store.SetSeen(ctx, seen); err != nil {
		return nil, false, err
	}
	if !maps.Equal(seeded, cfg.Seeded) {
		cfg.Seeded = seeded
		if err := s.Store.SetConfig(ctx, cfg); err != nil {
			return nil, false, err
		}
	}
	s.last = st
	return fresh, false, nil
}

// handled reports whether a campaign was seen before. One seen for an account
// counts for any account too: that is what a link to a removed account becomes.
func handled(seen map[string]int64, id string) bool {
	if _, ok := seen[id]; ok {
		return true
	}
	for k := range seen {
		if strings.HasPrefix(k, id+":") {
			return true
		}
	}
	return false
}

// steamReads is how many Steam accounts are read at once.
const steamReads = 4

// libraries returns every connected account's games, reading those older than
// a day again and saving what it read. A failed read keeps the last games.
func (s *Service) libraries(ctx context.Context, cfg store.PlayDropsConfig, refresh bool, st Status) (map[string]store.SteamLibrary, error) {
	libs, err := s.Store.Libraries(ctx)
	if err != nil {
		return nil, err
	}
	var (
		g    errgroup.Group
		mu   sync.Mutex // guards read and st.Steam
		read = map[string]store.SteamLibrary{}
	)
	g.SetLimit(steamReads)
	for _, a := range cfg.Steam {
		if !refresh && st.At.Sub(libs[a.ID].At) < libraryTTL {
			continue
		}
		g.Go(func() error {
			games, err := s.Steam.OwnedGames(ctx, cfg.SteamKey, a.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				st.Steam[a.ID] = err
				slog.Warn("play drops: steam read failed", "kind", "error", "steam", a.Name, "err", err)
				return nil
			}
			read[a.ID] = store.SteamLibrary{At: st.At, Games: games}
			return nil
		})
	}
	_ = g.Wait()

	// Onto what is stored now: an account may have come or gone meanwhile.
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg, err = s.Store.Config(ctx); err != nil {
		return nil, err
	}
	if libs, err = s.Store.Libraries(ctx); err != nil {
		return nil, err
	}
	stored := len(libs)
	maps.Copy(libs, read)
	maps.DeleteFunc(libs, func(id string, _ store.SteamLibrary) bool {
		return !slices.ContainsFunc(cfg.Steam, func(a store.SteamAccount) bool { return a.ID == id })
	})
	if len(read) > 0 || len(libs) != stored {
		err = s.Store.SetLibraries(ctx, libs)
	}
	return libs, err
}

// target is who a set of played games is for on one platform.
type target struct {
	id, name string // empty = any account
	played   matcher
	listed   []plan.Game
}

// targets groups the played games by the account they are for, any account
// last. A link to an account that is gone counts as any account.
func (s *Service) targets(ctx context.Context, p string, cfg store.PlayDropsConfig, libs map[string]store.SteamLibrary) ([]target, error) {
	games, names := map[string][]Played{}, map[string]string{}
	for _, n := range cfg.Extra {
		games[""] = append(games[""], Played{Name: n})
	}
	for _, a := range cfg.Steam {
		id := a.Link(p)
		if id == store.LinkNone {
			continue
		}
		if id != "" {
			name, ok, err := s.AccountName(ctx, id)
			if err != nil {
				return nil, err
			}
			if ok {
				names[id] = name
			} else {
				id = ""
			}
		}
		for _, g := range libs[a.ID].Games {
			if cfg.Counts(g) {
				games[id] = append(games[id], Played{Name: g.Name, Steam: a.Name, Minutes: g.Minutes})
			}
		}
	}
	var out []target
	for _, id := range slices.SortedFunc(maps.Keys(games), func(a, b string) int { return cmp.Compare(b, a) }) {
		listed, err := s.Listed(ctx, p, id)
		if err != nil {
			return nil, err
		}
		out = append(out, target{id: id, name: names[id], played: newMatcher(games[id]), listed: listed})
	}
	return out, nil
}

func live(c platform.Campaign, now time.Time) bool {
	return !c.Upcoming(now) && (c.EndsAt.IsZero() || c.EndsAt.After(now))
}

// maxRewards is how many rewards an alert names.
const maxRewards = 5

func (s *Service) fields(ctx context.Context, h Match) map[string]any {
	c := h.Campaign
	var names []string
	for _, b := range c.Benefits {
		if b.Name != "" && !slices.Contains(names, b.Name) {
			names = append(names, b.Name)
		}
	}
	if len(names) > maxRewards {
		names = append(names[:maxRewards], "…")
	}
	lang := s.Lang(ctx)
	f := map[string]any{
		"title":    strings.ReplaceAll(i18n.T(lang, "play_drops.title"), "%s", c.Game),
		"game":     c.Game,
		"platform": c.Platform,
		"campaign": c.Name,
		"image":    c.BoxArtURL,
		"msg":      strings.Join(names, ", "),
	}
	if h.AccountID != "" {
		f["account"], f["account_label"] = h.AccountID, h.AccountName
	}
	return f
}
