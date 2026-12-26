package runner

import (
	"testing"

	"github.com/grubdrops/grubdrops/internal/plan"
	"github.com/grubdrops/grubdrops/internal/platform"
	"github.com/grubdrops/grubdrops/internal/platform/platformtest"
)

// fillerSetup watches Rust as a filler game with two chosen games listed.
// The top one, Valorant, has a campaign and no stream.
func fillerSetup(t *testing.T) (*platformtest.Fake, *Runner) {
	t.Helper()
	old := rescanEvery
	t.Cleanup(func() { rescanEvery = old })
	f := platformtest.NewFake()
	r := watching(t, f, func(c *Config) {
		c.Games = []plan.Game{{Name: "Valorant", Slug: "valorant"}, {Name: "Minecraft", Slug: "minecraft"}}
		c.Filler = func(game string) bool { return game != "SMITE" }
		c.Preempt = func() bool { return true }
	})
	if c := r.Snapshot().Current; c == nil || c.Campaign.Game != "Rust" {
		t.Fatalf("current=%+v, want the filler game", c)
	}
	f.Mu.Lock()
	f.Campaigns = append(f.Campaigns, camp("c0", "Valorant", "v1"))
	f.Mu.Unlock()
	rescanEvery = 0
	return f, r
}

func TestRunner_FillerYieldsToChosenBelowOfflineTop(t *testing.T) {
	f, r := fillerSetup(t)
	steps(t, r, 1)
	if r.switchNow.Load() {
		t.Fatal("left the filler for a game with no stream")
	}
	f.Mu.Lock()
	f.Campaigns = append(f.Campaigns, camp("c9", "Minecraft", "m1"))
	f.Streams["c9"] = []platform.Stream{{Channel: "m", ChannelID: "idm", ViewerCount: 5}}
	f.Mu.Unlock()
	steps(t, r, 1)
	if !r.switchNow.Load() || r.preemptTo != "c9" {
		t.Fatalf("switch=%v to=%q, want c9", r.switchNow.Load(), r.preemptTo)
	}
}

func TestRunner_FillerNeverYieldsToFiller(t *testing.T) {
	f, r := fillerSetup(t)
	other := camp("c8", "Albion Online", "a1")
	other.AllowedChannels = []string{"a"} // restricted campaigns sort first
	f.Mu.Lock()
	f.Campaigns = append(f.Campaigns, other)
	f.Streams["c8"] = []platform.Stream{{Channel: "a", ChannelID: "ida", ViewerCount: 5}}
	f.Mu.Unlock()
	steps(t, r, 1)
	if r.switchNow.Load() {
		t.Fatal("hopped between filler games")
	}
}

func TestNew_FillerFilter(t *testing.T) {
	filler := func(game string) bool { return game != "SMITE" }
	r := New(Config{Backend: platformtest.NewFake(), Games: []plan.Game{{Name: "Rust", Slug: "rust"}}, Filler: filler})
	s := r.cfg.Session
	if !s.GameFilter("Rust") || !s.GameFilter("Albion Online") || s.GameFilter("SMITE") {
		t.Fatal("game filter wrong")
	}
	if s.Optional("Rust") || !s.Optional("Albion Online") {
		t.Fatal("optional wrong")
	}
	// No list, as after a failed read: nothing is mined.
	if r := New(Config{Backend: platformtest.NewFake(), Filler: filler}); r.mines("Albion Online") {
		t.Fatal("filler on with no chosen games")
	}
}
