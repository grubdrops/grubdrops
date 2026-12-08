package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/grubdrops/grubdrops/internal/api"
	"github.com/grubdrops/grubdrops/internal/follows"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// Follow sync timings.
const (
	followSyncEvery = 6 * time.Hour
	followSyncFirst = 2 * time.Minute
	subsCacheFor    = 10 * time.Minute
	subsReadTimeout = 20 * time.Second
)

// errSyncUnsupported is the follow sync's error for a login that cannot
// list its follows (a browser-mode login).
var errSyncUnsupported = errors.New("not supported for this login")

type subsCacheEntry struct {
	subs []platform.Subscription
	err  string
	at   time.Time
}

// subsService runs the followed-channel sync and serves the subscriptions
// panel.
type subsService struct {
	ro       *roster
	settings *store.Settings

	syncNow chan string // account ID; "" = every account

	mu    sync.Mutex
	cache map[string]subsCacheEntry
	now   func() time.Time
}

func (ro *roster) newSubsService(settings *store.Settings) *subsService {
	return &subsService{
		ro: ro, settings: settings,
		syncNow: make(chan string, 16),
		cache:   map[string]subsCacheEntry{},
		now:     time.Now,
	}
}

// Run serves sync requests until ctx ends. The first sync runs shortly
// after boot so the runners have loaded their sessions.
func (sv *subsService) Run(ctx context.Context) {
	firstSync := time.NewTimer(followSyncFirst)
	tick := time.NewTicker(followSyncEvery)
	defer firstSync.Stop()
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-firstSync.C:
			sv.syncAll(ctx)
		case <-tick.C:
			sv.syncAll(ctx)
		case id := <-sv.syncNow:
			if id == "" {
				sv.syncAll(ctx)
			} else {
				sv.syncAccount(ctx, id)
			}
		}
	}
}

func (sv *subsService) log() *slog.Logger { return sv.ro.log() }

func (sv *subsService) enabledAccounts(ctx context.Context) []gen.Account {
	accts, err := sv.ro.q.ListEnabledAccounts(ctx)
	if err != nil {
		sv.log().Warn("subs: list accounts failed", "kind", "error", "err", err)
		return nil
	}
	return accts
}

// ---- followed-channel sync ----

func (sv *subsService) syncAll(ctx context.Context) {
	for _, a := range sv.enabledAccounts(ctx) {
		if ctx.Err() != nil {
			return
		}
		sv.syncAccount(ctx, a.ID)
	}
}

// syncAccount reads the channels id follows and merges them into the
// Points watch list. The list and the sync state are read, changed and
// saved under the list's edit lock, after the fetch, so a panel save or a
// switch flip made during the fetch is not undone.
func (sv *subsService) syncAccount(ctx context.Context, id string) {
	on, err := sv.settings.SyncFollows(ctx, id)
	if err != nil || !on || sv.ro.force == nil {
		return
	}
	acc, err := sv.ro.q.GetAccount(ctx, id)
	if err != nil || acc.Enabled == 0 {
		return
	}
	ls, ok := sv.ro.loaded.get(id)
	if !ok {
		sv.syncFailed(ctx, id, errors.New("no session loaded yet"))
		return
	}
	fl, ok := ls.backend.(platform.FollowLister)
	if !ok {
		sv.syncFailed(ctx, id, errSyncUnsupported)
		return
	}
	rctx, cancel := context.WithTimeout(ctx, subsReadTimeout)
	followed, err := fl.FollowedChannels(rctx, ls.session)
	cancel()
	if err != nil {
		sv.syncFailed(ctx, id, err)
		return
	}

	fw := sv.ro.force
	fw.Edit.Lock()
	changed, synced, err := sv.applyFollows(ctx, id, acc.Platform, followed)
	fw.Edit.Unlock()
	if err != nil {
		sv.syncFailed(ctx, id, err)
		return
	}
	if changed {
		sv.log().Info("follow sync: force watch list updated", "account", id, "followed", len(followed), "synced", synced)
		sv.ro.forceChanged()
		sv.ro.hub.Publish(api.Event{Name: api.EventForceWatch, Data: struct{}{}})
	}
}

// applyFollows merges followed into the list for account id. The caller
// holds the list's edit lock. It rechecks the switch, which may have gone
// off during the fetch.
func (sv *subsService) applyFollows(ctx context.Context, id, plat string, followed []string) (changed bool, synced int, err error) {
	if on, err := sv.settings.SyncFollows(ctx, id); err != nil || !on {
		return false, 0, err
	}
	st, err := sv.settings.FollowSync(ctx, id)
	if err != nil {
		sv.log().Warn("follow sync: read state failed", "kind", "error", "account", id, "err", err)
		st = store.FollowSyncState{}
	}
	fw := sv.ro.force
	list, err := fw.List(ctx)
	if err != nil {
		return false, 0, err
	}
	valid := func(name string) bool { return store.ValidForceChannel(plat, name) }
	next, nst, changed := follows.Apply(list, id, plat, followed, st, valid, follows.MaxSynced)
	if changed {
		if err := fw.Set(ctx, next); err != nil {
			return false, 0, err
		}
	}
	nst.At = sv.now()
	nst.Error = ""
	if err := sv.settings.SetFollowSync(ctx, id, nst); err != nil {
		sv.log().Warn("follow sync: save state failed", "kind", "error", "account", id, "err", err)
	}
	return changed, len(nst.Added), nil
}

// syncFailed records why the last sync of id failed, under the list's
// edit lock like every other write of the sync state.
func (sv *subsService) syncFailed(ctx context.Context, id string, cause error) {
	sv.log().Warn("follow sync failed", "kind", "error", "account", id, "err", cause)
	fw := sv.ro.force
	fw.Edit.Lock()
	defer fw.Edit.Unlock()
	st, _ := sv.settings.FollowSync(ctx, id)
	st.Error = cause.Error()
	_ = sv.settings.SetFollowSync(ctx, id, st)
}

// ForceEdited records the synced channels the user took off in a panel
// save, so the sync does not add them back. The API calls it with the
// list's edit lock held. Satisfies api.SubsService.
func (sv *subsService) ForceEdited(ctx context.Context, old, now []store.ForceChannel) {
	accts, err := sv.ro.q.ListAllAccounts(ctx)
	if err != nil {
		return
	}
	for _, a := range accts {
		st, err := sv.settings.FollowSync(ctx, a.ID)
		if err != nil || len(st.Added) == 0 {
			continue
		}
		if nst, changed := follows.NoteRemoved(old, now, a.ID, a.Platform, st); changed {
			if err := sv.settings.SetFollowSync(ctx, a.ID, nst); err != nil {
				sv.log().Warn("follow sync: save removals failed", "kind", "error", "account", a.ID, "err", err)
			}
		}
	}
}

// SetSyncFollows turns the sync on or off, under the list's edit lock.
// Turning it off takes back nothing: synced channels stay as ordinary list
// entries. The channels the user removed are kept, so turning it back on
// does not add them again. Satisfies api.SubsService.
func (sv *subsService) SetSyncFollows(ctx context.Context, id string, on bool) error {
	if fw := sv.ro.force; fw != nil {
		fw.Edit.Lock()
		defer fw.Edit.Unlock()
	}
	if err := sv.settings.SetSyncFollows(ctx, id, on); err != nil {
		return err
	}
	if !on {
		// Forget what it added: those channels are the user's now.
		st, _ := sv.settings.FollowSync(ctx, id)
		st.Added, st.Skipped, st.Error = nil, 0, ""
		return sv.settings.SetFollowSync(ctx, id, st)
	}
	select {
	case sv.syncNow <- id:
	default:
	}
	return nil
}

// ---- subscriptions panel ----

func (sv *subsService) storeSubs(id string, subs []platform.Subscription, err error) {
	e := subsCacheEntry{subs: subs, at: sv.now()}
	if err != nil {
		e.err = err.Error()
	}
	sv.mu.Lock()
	sv.cache[id] = e
	sv.mu.Unlock()
}

func (sv *subsService) forgetSubs(id string) {
	sv.mu.Lock()
	delete(sv.cache, id)
	sv.mu.Unlock()
}

func (sv *subsService) cached(id string) (subsCacheEntry, bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	e, ok := sv.cache[id]
	return e, ok
}

// Subscriptions lists every enabled Twitch and Kick account. Satisfies
// api.SubsService.
func (sv *subsService) Subscriptions(ctx context.Context, refresh bool) []api.AccountSubsJSON {
	out := []api.AccountSubsJSON{}
	for _, a := range sv.enabledAccounts(ctx) {
		if a.Platform != "twitch" && a.Platform != "kick" {
			continue
		}
		e, ok := sv.cached(a.ID)
		if refresh || !ok || sv.now().Sub(e.at) > subsCacheFor || e.err != "" {
			e = sv.readSubs(ctx, a.ID)
		}
		row := api.AccountSubsJSON{AccountID: a.ID, Platform: a.Platform, Subs: []api.SubJSON{}, Error: e.err}
		if !e.at.IsZero() {
			row.FetchedAt = optTime(e.at)
		}
		for _, s := range e.subs {
			row.Subs = append(row.Subs, api.SubJSON{
				Channel: s.Channel, DisplayName: s.DisplayName, Tier: s.Tier, Kind: string(s.Kind),
				Gifter: s.Gifter, EndsAt: optTime(s.EndsAt), RenewsAt: optTime(s.RenewsAt),
			})
		}
		on, _ := sv.settings.SyncFollows(ctx, a.ID)
		fs, _ := sv.settings.FollowSync(ctx, a.ID)
		row.Follow = api.FollowSyncJSON{
			On: on, Added: len(fs.Added), Skipped: fs.Skipped, Max: follows.MaxSynced,
			At: optTime(fs.At), Error: fs.Error,
		}
		out = append(out, row)
	}
	return out
}

func (sv *subsService) readSubs(ctx context.Context, id string) subsCacheEntry {
	ls, ok := sv.ro.loaded.get(id)
	if !ok {
		return subsCacheEntry{err: "no session loaded yet"}
	}
	sl, ok := ls.backend.(platform.SubscriptionLister)
	if !ok {
		return subsCacheEntry{err: "not supported for this login"}
	}
	rctx, cancel := context.WithTimeout(ctx, subsReadTimeout)
	defer cancel()
	subs, err := sl.Subscriptions(rctx, ls.session)
	sv.storeSubs(id, subs, err)
	e, _ := sv.cached(id)
	return e
}

func optTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

var _ api.SubsService = (*subsService)(nil)
