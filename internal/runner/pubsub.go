package runner

import (
	"context"
	"log/slog"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform"
)

// Real backends copy the hooks into their PubSub client once, at the
// account's first bootstrap, and ignore later SetAccountPubSubHooks calls.
// So each (backend, account) gets one trampoline, registered once, whose
// hooks forward to whichever Runner currently owns the account.
type hookKey struct {
	backend   platform.PubSubAware
	accountID string
}

type trampoline struct {
	cur atomic.Pointer[Runner] // nil = drop pushes
}

var (
	trampMu sync.Mutex
	tramps  = map[hookKey]*trampoline{}
)

func (t *trampoline) hooks() platform.PubSubHooks {
	return platform.PubSubHooks{
		OnDropProgress: func(dropID string, curMin, reqMin int64) {
			if r := t.cur.Load(); r != nil {
				r.onDropProgress(dropID, curMin, reqMin)
			}
		},
		OnDropClaim: func(dropID, instanceID string) {
			if r := t.cur.Load(); r != nil {
				r.onDropClaim(dropID, instanceID)
			}
		},
		OnStreamDown: func(channelID string) {
			if r := t.cur.Load(); r != nil {
				r.onStreamDown(channelID)
			}
		},
		OnStreamUp: func(string) {},
		OnRewardCode: func(notificationID, code, title string) {
			if r := t.cur.Load(); r != nil {
				r.onRewardCode(notificationID, code, title)
			}
		},
		OnRaid: func(channelID, raidID string) {
			if r := t.cur.Load(); r != nil {
				r.onRaid(channelID, raidID)
			}
		},
		OnWatchStreak: func(channelID string) {
			if r := t.cur.Load(); r != nil {
				r.onWatchStreak(channelID)
			}
		},
	}
}

// registerPubSub points the account's trampoline at r, registering it with
// the backend the first time. New calls it before any backend call so a lazy
// PubSub bootstrap captures the trampoline. Hooks fire from the backend's
// goroutine, so they take r.mu briefly and never hold it across backend,
// store or notifier calls.
func (r *Runner) registerPubSub() {
	pa, ok := r.cfg.Backend.(platform.PubSubAware)
	if !ok {
		return
	}
	if !reflect.TypeOf(pa).Comparable() {
		// Cannot key the registry; register directly (hooks freeze at bootstrap).
		pa.SetAccountPubSubHooks(r.cfg.AccountID, r.directHooks())
		return
	}
	key := hookKey{backend: pa, accountID: r.cfg.AccountID}
	trampMu.Lock()
	defer trampMu.Unlock()
	t := tramps[key]
	if t == nil {
		t = &trampoline{}
		tramps[key] = t
		pa.SetAccountPubSubHooks(r.cfg.AccountID, t.hooks())
	}
	t.cur.Store(r)
	r.tramp = t
}

func (r *Runner) directHooks() platform.PubSubHooks {
	return platform.PubSubHooks{
		OnDropProgress: r.onDropProgress,
		OnDropClaim:    r.onDropClaim,
		OnStreamDown:   r.onStreamDown,
		OnStreamUp:     func(string) {},
		OnRewardCode:   r.onRewardCode,
		OnRaid:         r.onRaid,
		OnWatchStreak:  r.onWatchStreak,
	}
}

// Release stops PubSub pushes reaching r. It only unhooks the account if r
// still owns it, so releasing a replaced Runner leaves its successor wired.
// Pool calls it when a Runner leaves the roster.
func (r *Runner) Release() {
	if r.tramp != nil {
		r.tramp.cur.CompareAndSwap(r, nil)
		return
	}
	if pa, ok := r.cfg.Backend.(platform.PubSubAware); ok {
		pa.SetAccountPubSubHooks(r.cfg.AccountID, platform.PubSubHooks{})
	}
}

// onDropProgress records pushed minutes for the current benefit so the
// snapshot moves without waiting for the next inventory poll.
func (r *Runner) onDropProgress(dropID string, curMin, _ int64) {
	r.mu.Lock()
	if r.current == nil || r.current.Benefit.ID != dropID {
		r.mu.Unlock()
		return
	}
	if int(curMin) > r.lastMin {
		r.noAdvance = 0
	}
	r.lastMin = int(curMin)
	r.minutes = int(curMin)
	r.current.Minutes = int(curMin)
	r.noProgress = 0
	r.mu.Unlock()
	r.changed()
}

// onDropClaim captures the instance ID and fast-paths to claiming.
func (r *Runner) onDropClaim(dropID, instanceID string) {
	r.mu.Lock()
	if r.current == nil || r.current.Benefit.ID != dropID {
		r.mu.Unlock()
		return
	}
	if instanceID != "" {
		r.current.Benefit.InstanceID = instanceID
	}
	r.mu.Unlock()
	r.setState(context.Background(), StateClaiming)
}

// onStreamDown swaps channel at once when the watched stream ends. A force
// watch has no target to restart, so it re-picks.
func (r *Runner) onStreamDown(channelID string) {
	r.mu.Lock()
	if r.stream == nil || r.stream.ChannelID != channelID || r.handle == nil {
		r.mu.Unlock()
		return
	}
	next := StateStarting
	if r.state == StateForceWatching {
		next = StatePicking
	}
	r.mu.Unlock()
	r.stopWatch(context.Background())
	r.setState(context.Background(), next)
}

// onWatchStreak takes Twitch's confirmation that the account's watch streak
// on channelID landed. The broadcast the watch or the second watch has on
// that channel counts as served. A running streak watch there ends now:
// the force recheck runs at once and goes back to the list order, or to
// the drop it left.
func (r *Runner) onWatchStreak(channelID string) {
	if channelID == "" {
		return
	}
	now := time.Now()
	r.mu.Lock()
	streaking, overDrop, channel := false, r.streakOverDrop, ""
	if r.stream != nil && r.handle != nil && r.stream.ChannelID == channelID {
		channel = r.channel
		streaking = r.streakKey != "" && r.state == StateForceWatching
		r.markStreakLocked(streakKey(r.channel, *r.stream), now)
		if streaking {
			r.streakKey = ""
		}
	}
	extra := ""
	if r.extraChannelID == channelID && r.extraKey != "" {
		extra = r.extraChannel
		r.markStreakLocked(r.extraKey, now)
	}
	r.mu.Unlock()
	if extra != "" {
		slog.Info("runner watch streak confirmed by Twitch on the second watch", "kind", "state",
			"account", r.cfg.AccountID, "channel", extra)
	}
	if channel == "" {
		return
	}
	if !streaking {
		slog.Info("runner watch streak confirmed by Twitch", "kind", "state",
			"account", r.cfg.AccountID, "channel", channel)
		return
	}
	back := "list"
	if overDrop {
		back = "drop"
	}
	slog.Info("runner watch streak confirmed by Twitch; ending streak watch", "kind", "state",
		"account", r.cfg.AccountID, "channel", channel, "back_to", back)
	r.Rescan()
}

// onRewardCode logs a redemption code and stores it against the target the
// runner last claimed, if that claim is under rewardCodeWindow old. It never
// uses current: after a claim, current is already the next drop. Each claim
// takes at most one code, so a second code in the window is not recorded.
func (r *Runner) onRewardCode(notificationID, code, body string) {
	r.mu.Lock()
	var claimed *plan.Target
	if r.lastClaimed != nil && time.Since(r.lastClaimedAt) <= rewardCodeWindow {
		t := *r.lastClaimed
		claimed = &t
		r.lastClaimed = nil
	}
	r.mu.Unlock()
	if claimed == nil {
		slog.Info("runner reward code with no recent claim; not recorded", "kind", "claim",
			"account", r.cfg.AccountID, "notification_id", notificationID)
		return
	}
	benefit := claimed.Benefit
	slog.Info("runner reward code captured", "kind", "claim", "account", r.cfg.AccountID,
		"notification_id", notificationID,
		"benefit_id", benefit.ID, "benefit_name", benefit.Name)
	if r.cfg.Claims == nil || benefit.ID == "" {
		return
	}
	// Detached: the hook has no run ctx.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.cfg.Claims.RecordClaim(ctx, r.cfg.AccountID, *claimed, code); err != nil {
		slog.Warn("runner record claim with code failed", "kind", "error",
			"account", r.cfg.AccountID, "benefit", benefit.ID, "err", err)
	}
}
