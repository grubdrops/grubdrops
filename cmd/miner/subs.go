package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/grubdrops/grubdrops/internal/api"
	"github.com/grubdrops/grubdrops/internal/follows"
	"github.com/grubdrops/grubdrops/internal/notify"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/platform/twitch"
	"github.com/grubdrops/grubdrops/internal/store"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// Follow sync and Prime renewal timings.
const (
	followSyncEvery = 6 * time.Hour
	followSyncFirst = 2 * time.Minute
	primeFirst      = time.Minute
	subsCacheFor    = 10 * time.Minute
	subsReadTimeout = 20 * time.Second
	// primeAfterEnd is how long after the Prime sub ends the renewal tries.
	primeAfterEnd = 2 * time.Minute
	// primeRetry is the wait after the expected renewal time passed and
	// Twitch still says no, or after an error.
	primeRetry = time.Hour
	// primeIdle is the wait when nothing is planned (no Prime, the channel
	// takes no Prime subs, no session yet...).
	primeIdle = 6 * time.Hour
	// primeNoSession is the wait while the account has no loaded session.
	primeNoSession = 5 * time.Minute
	// primeMinGap stops a second spend this soon after one, whatever
	// Twitch says.
	primeMinGap = 24 * time.Hour
)

// Prime renewal states shown in the panel.
const (
	primeOff         = "off"
	primeWaiting     = "waiting"     // a Prime sub runs; renewal planned when it ends
	primeRetrying    = "retrying"    // expected time passed, credit not back yet
	primeUnavailable = "unavailable" // no Prime sub running and the credit cannot be spent on the channel
	primeNoPrime     = "no_prime"
	primeNoChannel   = "no_channel"
	primeRenewed     = "renewed"
	primeError       = "error"
	primeNoLogin     = "no_session"
)

type subsCacheEntry struct {
	subs []platform.Subscription
	err  string
	at   time.Time
}

// subsService runs the followed-channel sync and the Prime renewal and
// serves the subscriptions panel.
type subsService struct {
	ro       *roster
	settings *store.Settings
	notifier api.Notifier // nil = no notifications

	syncNow  chan string // account ID; "" = every account
	primeNow chan string // account ID; "" = every account

	mu     sync.Mutex
	cache  map[string]subsCacheEntry
	timers map[string]*time.Timer
	now    func() time.Time
}

func (ro *roster) newSubsService(settings *store.Settings, n api.Notifier) *subsService {
	return &subsService{
		ro: ro, settings: settings, notifier: n,
		syncNow:  make(chan string, 16),
		primeNow: make(chan string, 16),
		cache:    map[string]subsCacheEntry{},
		timers:   map[string]*time.Timer{},
		now:      time.Now,
	}
}

// Run serves sync and renewal requests until ctx ends. Both start shortly
// after boot so the runners have loaded their sessions.
func (sv *subsService) Run(ctx context.Context) {
	firstSync := time.NewTimer(followSyncFirst)
	firstPrime := time.NewTimer(primeFirst)
	tick := time.NewTicker(followSyncEvery)
	defer firstSync.Stop()
	defer firstPrime.Stop()
	defer tick.Stop()
	defer sv.stopTimers()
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
		case <-firstPrime.C:
			sv.primeAll(ctx)
		case id := <-sv.primeNow:
			if id == "" {
				sv.primeAll(ctx)
			} else {
				sv.primeAccount(ctx, id)
			}
		}
	}
}

func (sv *subsService) stopTimers() {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for id, t := range sv.timers {
		t.Stop()
		delete(sv.timers, id)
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

func (sv *subsService) syncAccount(ctx context.Context, id string) {
	on, err := sv.settings.SyncFollows(ctx, id)
	if err != nil || !on || sv.ro.force == nil {
		return
	}
	acc, err := sv.ro.q.GetAccount(ctx, id)
	if err != nil || acc.Enabled == 0 {
		return
	}
	st, err := sv.settings.FollowSync(ctx, id)
	if err != nil {
		sv.log().Warn("follow sync: read state failed", "kind", "error", "account", id, "err", err)
		st = store.FollowSyncState{}
	}
	fail := func(err error) {
		st.Error = err.Error()
		_ = sv.settings.SetFollowSync(ctx, id, st)
		sv.log().Warn("follow sync failed", "kind", "error", "account", id, "err", err)
	}
	ls, ok := sv.ro.loaded.get(id)
	if !ok {
		fail(errors.New("no session loaded yet"))
		return
	}
	fl, ok := ls.backend.(platform.FollowLister)
	if !ok {
		return
	}
	rctx, cancel := context.WithTimeout(ctx, subsReadTimeout)
	followed, err := fl.FollowedChannels(rctx, ls.session)
	cancel()
	if err != nil {
		fail(err)
		return
	}

	fw := sv.ro.force
	fw.Edit.Lock()
	list, err := fw.List(ctx)
	if err != nil {
		fw.Edit.Unlock()
		fail(err)
		return
	}
	valid := func(name string) bool { return store.ValidForceChannel(acc.Platform, name) }
	next, nst, changed := follows.Apply(list, id, acc.Platform, followed, st, valid)
	if changed {
		err = fw.Set(ctx, next)
	}
	fw.Edit.Unlock()
	if err != nil {
		fail(err)
		return
	}
	nst.At = sv.now()
	nst.Error = ""
	if err := sv.settings.SetFollowSync(ctx, id, nst); err != nil {
		sv.log().Warn("follow sync: save state failed", "kind", "error", "account", id, "err", err)
	}
	if changed {
		sv.log().Info("follow sync: force watch list updated", "account", id, "followed", len(followed), "synced", len(nst.Added))
		sv.ro.forceChanged()
		sv.ro.hub.Publish(api.Event{Name: api.EventForceWatch, Data: struct{}{}})
	}
}

// ForceEdited records the synced channels the user took off in a panel
// save, so the sync does not add them back. Satisfies api.SubsService.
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

// SetSyncFollows turns the sync on or off. Turning it off takes back
// nothing: synced channels stay as ordinary list entries. Satisfies
// api.SubsService.
func (sv *subsService) SetSyncFollows(ctx context.Context, id string, on bool) error {
	if err := sv.settings.SetSyncFollows(ctx, id, on); err != nil {
		return err
	}
	if !on {
		// Forget what it added: those channels are the user's now.
		st, _ := sv.settings.FollowSync(ctx, id)
		st.Added, st.Removed, st.Error = nil, nil, ""
		return sv.settings.SetFollowSync(ctx, id, st)
	}
	select {
	case sv.syncNow <- id:
	default:
	}
	return nil
}

// ---- Prime renewal ----

func (sv *subsService) primeAll(ctx context.Context) {
	for _, a := range sv.enabledAccounts(ctx) {
		if ctx.Err() != nil {
			return
		}
		if a.Platform == "twitch" {
			sv.primeAccount(ctx, a.ID)
		}
	}
}

// SetPrimeChannel sets the channel the Prime credit renews; "" = off. It
// replans at once. Satisfies api.SubsService.
func (sv *subsService) SetPrimeChannel(ctx context.Context, id, channel string) error {
	if err := sv.settings.SetPrimeChannel(ctx, id, channel); err != nil {
		return err
	}
	select {
	case sv.primeNow <- id:
	default:
	}
	return nil
}

// arm schedules the next renewal check of id after d.
func (sv *subsService) arm(id string, d time.Duration) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if t := sv.timers[id]; t != nil {
		t.Stop()
	}
	sv.timers[id] = time.AfterFunc(d, func() {
		select {
		case sv.primeNow <- id:
		default:
		}
	})
}

func (sv *subsService) disarm(id string) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if t := sv.timers[id]; t != nil {
		t.Stop()
		delete(sv.timers, id)
	}
}

// latestPrimeEnd is when the newest Prime sub in subs ends; zero = none.
func latestPrimeEnd(subs []platform.Subscription) time.Time {
	var end time.Time
	for _, s := range subs {
		if s.Kind == platform.SubPrime && s.EndsAt.After(end) {
			end = s.EndsAt
		}
	}
	return end
}

// primeAccount checks id's Prime credit, spends it on the chosen channel
// when it is free, and arms the next check: when the running Prime sub
// ends, so a restart only recomputes the same time.
func (sv *subsService) primeAccount(ctx context.Context, id string) {
	now := sv.now()
	st, _ := sv.settings.PrimeState(ctx, id)
	channel, err := sv.settings.PrimeChannel(ctx, id)
	if err != nil {
		return
	}
	acc, aerr := sv.ro.q.GetAccount(ctx, id)
	if channel == "" || aerr != nil || acc.Enabled == 0 || acc.Platform != "twitch" {
		sv.disarm(id)
		if st.Status != primeOff || !st.Next.IsZero() {
			st.Status, st.Next, st.Error = primeOff, time.Time{}, ""
			_ = sv.settings.SetPrimeState(ctx, id, st)
		}
		return
	}
	save := func(status string, wait time.Duration, err error) {
		st.Status = status
		st.CheckedAt = now
		st.Error = ""
		if err != nil {
			st.Error = err.Error()
		}
		st.Next = now.Add(wait)
		if serr := sv.settings.SetPrimeState(ctx, id, st); serr != nil {
			sv.log().Warn("prime renewal: save state failed", "kind", "error", "account", id, "err", serr)
		}
		sv.arm(id, wait)
	}

	ls, ok := sv.ro.loaded.get(id)
	if !ok {
		save(primeNoLogin, primeNoSession, nil)
		return
	}
	ps, ok := ls.backend.(platform.PrimeSubscriber)
	if !ok {
		save(primeError, primeIdle, errors.New("this Twitch login cannot use Prime"))
		return
	}
	rctx, cancel := context.WithTimeout(ctx, subsReadTimeout)
	defer cancel()
	pst, err := ps.PrimeStatus(rctx, ls.session, channel)
	switch {
	case err != nil:
		save(primeError, primeRetry, err)
		return
	case !pst.HasPrime:
		save(primeNoPrime, primeIdle, nil)
		return
	case pst.ChannelID == "":
		save(primeNoChannel, primeIdle, nil)
		return
	}

	if pst.CanSubscribe {
		if since := now.Sub(st.LastSpend); !st.LastSpend.IsZero() && since < primeMinGap {
			save(primeRetrying, primeMinGap-since, nil)
			return
		}
		ends, err := ps.SpendPrimeCredit(rctx, ls.session, channel)
		if err != nil {
			if errors.Is(err, twitch.ErrPrimeUnavailable) {
				save(primeRetrying, primeRetry, nil)
			} else {
				save(primeError, primeRetry, err)
				sv.notifyPrime(ctx, acc, channel, err)
			}
			return
		}
		st.LastSpend, st.LastChannel = now, channel
		sv.forgetSubs(id)
		sv.log().Info("prime renewal: subscribed with Prime", "account", id, "channel", channel, "ends", ends)
		sv.notifyPrime(ctx, acc, channel, nil)
		wait := primeIdle
		if !ends.IsZero() && ends.After(now) {
			wait = ends.Sub(now) + primeAfterEnd
		}
		save(primeRenewed, wait, nil)
		return
	}

	// Credit not free now: plan for when the running Prime sub ends.
	var end time.Time
	if sl, ok := ls.backend.(platform.SubscriptionLister); ok {
		if subs, err := sl.Subscriptions(rctx, ls.session); err == nil {
			sv.storeSubs(id, subs, nil)
			end = latestPrimeEnd(subs)
		}
	}
	switch {
	case end.After(now):
		save(primeWaiting, end.Sub(now)+primeAfterEnd, nil)
	case !end.IsZero() || (!st.LastSpend.IsZero() && now.Sub(st.LastSpend) < 40*24*time.Hour):
		save(primeRetrying, primeRetry, nil)
	default:
		save(primeUnavailable, primeIdle, nil)
	}
}

func (sv *subsService) notifyPrime(ctx context.Context, acc gen.Account, channel string, err error) {
	if sv.notifier == nil {
		return
	}
	name := sv.ro.accountName(acc.ID)
	fields := map[string]any{
		"account": acc.ID, "account_label": name, "name": name,
		"platform": "twitch", "channel": channel,
		"game": "Twitch Prime", "drop": "Prime sub: " + channel,
	}
	event := notify.EventClaim
	if err != nil {
		event = notify.EventError
		fields["drop"] = "Prime renewal failed: " + channel
		fields["msg"] = err.Error()
	} else {
		fields["msg"] = "Subscribed with the Prime credit"
	}
	if nerr := sv.notifier.Notify(ctx, string(event), fields); nerr != nil {
		sv.log().Warn("prime renewal: notify failed", "kind", "error", "err", nerr)
	}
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
		row.Follow = api.FollowSyncJSON{On: on, Added: len(fs.Added), At: optTime(fs.At), Error: fs.Error}
		if a.Platform == "twitch" {
			ch, _ := sv.settings.PrimeChannel(ctx, a.ID)
			ps, _ := sv.settings.PrimeState(ctx, a.ID)
			status := ps.Status
			if ch == "" {
				status = primeOff
			}
			row.Prime = &api.PrimeJSON{
				Channel: ch, Status: status, Error: ps.Error, Next: optTime(ps.Next),
				LastSpend: optTime(ps.LastSpend), LastChannel: ps.LastChannel, CheckedAt: optTime(ps.CheckedAt),
			}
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
