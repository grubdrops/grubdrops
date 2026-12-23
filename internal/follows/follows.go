// Package follows imports an account's followed channels into the Points
// watch list, once, when the user asks.
package follows

import (
	"slices"

	"github.com/grubdrops/grubdrops/internal/store"
)

// MaxImport caps the channels one import adds for an account: every Points
// watch channel is looked up every few minutes, so an account that follows
// hundreds of channels must not fill the list.
const MaxImport = 30

// Import ticks account acct on up to max of followed, the channels it
// follows on plat in the order to take them, that it has not ticked yet. A
// channel already on the list keeps its rank; a new one goes to the bottom.
// valid rejects names the list cannot hold. It returns the new list, how many
// channels it ticked and how many it left out because of max.
func Import(list []store.ForceChannel, acct, plat string, followed []string, valid func(string) bool, max int) (out []store.ForceChannel, added, skipped int) {
	out = make([]store.ForceChannel, len(list), len(list)+max)
	at := map[string]int{}
	for i, c := range list {
		c.Accounts = slices.Clone(c.Accounts)
		out[i] = c
		if c.Platform == plat {
			at[c.Channel] = i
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
		if added >= max {
			skipped++
			continue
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
	return out, added, skipped
}
