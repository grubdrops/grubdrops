// Package follows keeps an account's followed channels in the Force watch
// list. Followed channels go to the bottom of the list with the account
// ticked, so channels the user placed keep their rank. The sync only takes
// back what it added: a followed channel the user removed stays removed
// until it is unfollowed and followed again, and an unfollowed channel the
// user ticked by hand stays.
package follows

import (
	"slices"

	"github.com/grubdrops/grubdrops/internal/store"
)

// MaxSynced caps the channels the sync keeps ticked for one account, so an
// account that follows hundreds of channels does not fill the list (each
// channel on it is looked up every few minutes).
const MaxSynced = 30

// Apply merges followed, the channels account acct follows on plat, into
// list. valid rejects names the list cannot hold. At most max channels stay
// synced for the account, in follow order; the rest are counted in the
// state's Skipped. It returns the new list, the new sync state and whether
// the list changed.
func Apply(list []store.ForceChannel, acct, plat string, followed []string, st store.FollowSyncState, valid func(string) bool, max int) ([]store.ForceChannel, store.FollowSyncState, bool) {
	isFollowed := map[string]bool{}
	for _, f := range followed {
		isFollowed[f] = true
	}
	wasAdded := map[string]bool{}
	for _, a := range st.Added {
		wasAdded[a] = true
	}
	// A removal only holds while the channel is followed: following it
	// again later adds it back.
	removed := map[string]bool{}
	var keepRemoved []string
	for _, r := range st.Removed {
		if isFollowed[r] && !removed[r] {
			removed[r] = true
			keepRemoved = append(keepRemoved, r)
		}
	}

	changed := false
	added := map[string]bool{}
	out := make([]store.ForceChannel, 0, len(list)+len(followed))
	inList := map[string]int{}
	for _, c := range list {
		c.Accounts = slices.Clone(c.Accounts)
		if c.Platform == plat {
			has := slices.Contains(c.Accounts, acct)
			switch {
			case has && wasAdded[c.Channel] && !isFollowed[c.Channel]:
				// Unfollowed: take back what the sync added.
				c.Accounts = slices.DeleteFunc(c.Accounts, func(id string) bool { return id == acct })
				changed = true
				if len(c.Accounts) == 0 {
					continue
				}
			case has && wasAdded[c.Channel]:
				added[c.Channel] = true
			}
		}
		out = append(out, c)
		if c.Platform == plat {
			inList[c.Channel] = len(out) - 1
		}
	}

	skipped := 0
	for _, f := range followed {
		if removed[f] || added[f] || !valid(f) {
			continue
		}
		if i, ok := inList[f]; ok && slices.Contains(out[i].Accounts, acct) {
			continue // the user ticked it already: theirs, not ours
		}
		if len(added) >= max {
			skipped++
			continue
		}
		if i, ok := inList[f]; ok {
			out[i].Accounts = append(out[i].Accounts, acct)
			slices.Sort(out[i].Accounts)
		} else {
			out = append(out, store.ForceChannel{Platform: plat, Channel: f, Accounts: []string{acct}})
			inList[f] = len(out) - 1
		}
		added[f] = true
		changed = true
	}

	next := store.FollowSyncState{Removed: keepRemoved, Skipped: skipped, At: st.At, Error: st.Error}
	for _, c := range out {
		if c.Platform == plat && added[c.Channel] {
			next.Added = append(next.Added, c.Channel)
		}
	}
	return out, next, changed
}

// NoteRemoved records in st the channels the sync added for account acct on
// plat that the user took off between old and now, so the sync leaves them
// out. It reports whether st changed.
func NoteRemoved(old, now []store.ForceChannel, acct, plat string, st store.FollowSyncState) (store.FollowSyncState, bool) {
	if len(st.Added) == 0 {
		return st, false
	}
	ticked := func(list []store.ForceChannel, ch string) bool {
		for _, c := range list {
			if c.Platform == plat && c.Channel == ch {
				return slices.Contains(c.Accounts, acct)
			}
		}
		return false
	}
	changed := false
	var keep []string
	for _, a := range st.Added {
		if ticked(old, a) && !ticked(now, a) {
			if !slices.Contains(st.Removed, a) {
				st.Removed = append(st.Removed, a)
			}
			changed = true
			continue
		}
		keep = append(keep, a)
	}
	if changed {
		st.Added = keep
	}
	return st, changed
}
