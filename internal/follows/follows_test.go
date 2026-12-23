package follows

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/grubdrops/grubdrops/internal/store"
)

func valid(name string) bool { return name != "bad name" }

func TestImport(t *testing.T) {
	list := []store.ForceChannel{
		{Platform: "twitch", Channel: "mine", Accounts: []string{"a1"}},
		{Platform: "twitch", Channel: "other", Accounts: []string{"a2"}},
		{Platform: "kick", Channel: "new", Accounts: []string{"k1"}},
	}
	before := []string{"a2"}
	followed := []string{"new", "mine", "other", "bad name", "new", "older"}

	out, added, skipped := Import(list, "a1", "twitch", followed, valid, MaxImport)

	assert.Equal(t, []store.ForceChannel{
		{Platform: "twitch", Channel: "mine", Accounts: []string{"a1"}},
		{Platform: "twitch", Channel: "other", Accounts: []string{"a1", "a2"}},
		{Platform: "kick", Channel: "new", Accounts: []string{"k1"}},
		{Platform: "twitch", Channel: "new", Accounts: []string{"a1"}},
		{Platform: "twitch", Channel: "older", Accounts: []string{"a1"}},
	}, out, "ticked ones stay, others are ticked in place, new ones go to the bottom in follow order")
	assert.Equal(t, 3, added)
	assert.Equal(t, 0, skipped)
	assert.Equal(t, before, list[1].Accounts, "the input list is not changed")
}

func TestImportCap(t *testing.T) {
	list := []store.ForceChannel{{Platform: "twitch", Channel: "c0", Accounts: []string{"a1"}}}
	out, added, skipped := Import(list, "a1", "twitch", []string{"c0", "c1", "c2", "c3", "c4"}, valid, 2)
	assert.Equal(t, 2, added)
	assert.Equal(t, 2, skipped, "already ticked channels do not count")
	assert.Equal(t, []string{"c0", "c1", "c2"}, []string{out[0].Channel, out[1].Channel, out[2].Channel})
	assert.Len(t, out, 3)

	// Importing again adds the next ones, still at most max a click.
	out, added, skipped = Import(out, "a1", "twitch", []string{"c0", "c1", "c2", "c3", "c4"}, valid, 2)
	assert.Equal(t, 2, added)
	assert.Equal(t, 0, skipped)
	assert.Len(t, out, 5)
}
