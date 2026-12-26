package plan

import (
	"testing"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
)

func fillerCamp(id, game string, minutes int, ends time.Time) platform.Campaign {
	return platform.Campaign{
		ID: id, Game: game, Status: "active", EndsAt: ends, AccountLinkURL: "https://example.com/link", Platform: "twitch",
		Benefits: []platform.DropBenefit{{ID: id + "-b", CampaignID: id, RequiredMinutes: minutes}},
	}
}

func TestBuild_FillerAfterChosen(t *testing.T) {
	now := time.Now()
	in := Input{
		Games:  []Game{{Name: "Rust", Slug: "rust"}, {Name: "Minecraft", Slug: "minecraft"}},
		Filler: func(g string) bool { return g != "SMITE" },
		Campaigns: []platform.Campaign{
			fillerCamp("x", "Albion Online", 10, now.Add(time.Hour)),
			fillerCamp("s", "SMITE", 5, now.Add(time.Hour)),
			fillerCamp("m", "Minecraft", 200, now.Add(48*time.Hour)),
			fillerCamp("r", "Rust", 300, now.Add(72*time.Hour)),
		},
	}
	ids := func(r Result) string {
		s := ""
		for _, q := range r.Queue {
			s += q.Campaign.ID
		}
		return s
	}
	if got := ids(Build(in)); got != "rmx" {
		t.Fatalf("ordered queue=%q, want rmx", got)
	}
	in.Priority = PriorityEndingSoonest
	if got := ids(Build(in)); got != "mrx" {
		t.Fatalf("ending soonest queue=%q, want mrx", got)
	}
	in.Filler = nil
	if got := ids(Build(in)); got != "mr" {
		t.Fatalf("filler off queue=%q, want mr", got)
	}
}
