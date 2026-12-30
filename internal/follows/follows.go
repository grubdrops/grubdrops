// Package follows imports an account's followed channels into the Points
// watch list, once, when the user asks.
package follows

import (
	"slices"

	"github.com/grubdrops/grubdrops/internal/store"
)

// MaxImport caps the channels an import leaves an account with on a
// platform: every Points watch channel is looked up every few minutes, so an
// account that follows hundreds of channels must not fill the list. Add
// channel is not capped.
const MaxImport = 30

// Import ticks account acct on followed, the channels it follows on plat in
// the order to take them, until it has limit channels ticked on plat. A
// channel already on the list keeps its rank; a new one goes to the bottom.
// valid rejects names the list cannot hold. It returns the new list, how many
// channels it ticked and whether followed has more it left out for the cap.
func Import(list []store.ForceChannel, acct, plat string, followed []string, valid func(string) bool, limit int) (out []store.ForceChannel, added int, more bool) {
	out = make([]store.ForceChannel, len(list), len(list)+max(limit, 0))
	at := map[string]int{}
	room := limit
	for i, c := range list {
		c.Accounts = slices.Clone(c.Accounts)
		out[i] = c
		if c.Platform == plat {
			at[c.Channel] = i
			if slices.Contains(c.Accounts, acct) {
				room--
			}
		}
	}
	seen := map[string]bool{}
	for _, f := range followed {
		if seen[f] || !valid(f) {
			continue
		}
		seen[f] = true
		i, ok := at[f]
		if ok && slices.Contains(out[i].Accounts, acct) {
			continue
		}
		if added >= room {
			return out, added, true
		}
		if ok {
			out[i].Accounts = append(out[i].Accounts, acct)
			slices.Sort(out[i].Accounts)
		} else {
			out = append(out, store.ForceChannel{Platform: plat, Channel: f, Accounts: []string{acct}})
			at[f] = len(out) - 1
		}
		added++
	}
	return out, added, false
}
