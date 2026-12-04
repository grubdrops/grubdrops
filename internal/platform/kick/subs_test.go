package kick

import (
	"testing"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// Shape seen live 2026-12-04: a gifted sub sits in new_gifts.
const kickSubsBody = `{"subscriptions":[],"new_subscriptions":[],"new_gifts":[{"channel":{"id":1,"slug":"SomeChan","username":"SomeChan"},
"gifter":{"id":2,"username":"Giver","profile_pic":null},"provider":"stripe","status":"validated",
"created_at":"2026-11-19T21:05:55.040414Z","expires_at":"2026-12-20T21:05:55.038446Z"},
{"channel":{"slug":"old"},"status":"validated","expires_at":"2026-01-01T00:00:00Z"}]}`

func TestKickSubsFrom(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	subs, err := kickSubsFrom([]byte(kickSubsBody), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 {
		t.Fatalf("subs = %+v, want the expired one left out", subs)
	}
	s := subs[0]
	if s.Channel != "somechan" || s.Kind != platform.SubGift || s.Gifter != "Giver" || s.EndsAt.Day() != 20 {
		t.Fatalf("sub = %+v", s)
	}
}

func TestCursorString(t *testing.T) {
	for raw, want := range map[string]string{"": "", "null": "", `""`: "", "0": "", "25": "25", `"abc"`: "abc"} {
		if got := cursorString([]byte(raw)); got != want {
			t.Errorf("cursorString(%q) = %q, want %q", raw, got, want)
		}
	}
}
