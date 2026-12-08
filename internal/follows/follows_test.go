package follows

import (
	"reflect"
	"testing"

	"github.com/grubdrops/grubdrops/internal/store"
)

func ok(string) bool { return true }

func ch(plat, name string, accts ...string) store.ForceChannel {
	if accts == nil {
		accts = []string{}
	}
	return store.ForceChannel{Platform: plat, Channel: name, Accounts: accts}
}

func TestApplyAppendsFollowedAtTheBottom(t *testing.T) {
	list := []store.ForceChannel{ch("twitch", "mine", "a"), ch("kick", "k1", "k")}
	got, st, changed := Apply(list, "a", "twitch", []string{"mine", "new1", "new2"}, store.FollowSyncState{}, ok, MaxSynced)
	if !changed {
		t.Fatal("want changed")
	}
	want := []store.ForceChannel{ch("twitch", "mine", "a"), ch("kick", "k1", "k"), ch("twitch", "new1", "a"), ch("twitch", "new2", "a")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("list = %+v, want %+v", got, want)
	}
	// "mine" was ticked by hand: not the sync's to take back.
	if !reflect.DeepEqual(st.Added, []string{"new1", "new2"}) {
		t.Fatalf("added = %v", st.Added)
	}
}

func TestApplyTicksExistingChannel(t *testing.T) {
	list := []store.ForceChannel{ch("twitch", "shared", "b")}
	got, st, changed := Apply(list, "a", "twitch", []string{"shared"}, store.FollowSyncState{}, ok, MaxSynced)
	if !changed || !reflect.DeepEqual(got, []store.ForceChannel{ch("twitch", "shared", "a", "b")}) {
		t.Fatalf("got %+v changed=%v", got, changed)
	}
	if !reflect.DeepEqual(st.Added, []string{"shared"}) {
		t.Fatalf("added = %v", st.Added)
	}
}

func TestApplyTakesBackUnfollowedOnly(t *testing.T) {
	list := []store.ForceChannel{
		ch("twitch", "gone", "a"),        // added by sync, now unfollowed: removed
		ch("twitch", "shared", "a", "b"), // added by sync, other account stays
		ch("twitch", "manual", "a"),      // ticked by hand, unfollowed: stays
		ch("twitch", "kept", "a"),        // added by sync, still followed
		ch("twitch", "other", "b"),
	}
	st := store.FollowSyncState{Added: []string{"gone", "shared", "kept"}}
	got, next, changed := Apply(list, "a", "twitch", []string{"kept"}, st, ok, MaxSynced)
	if !changed {
		t.Fatal("want changed")
	}
	want := []store.ForceChannel{ch("twitch", "shared", "b"), ch("twitch", "manual", "a"), ch("twitch", "kept", "a"), ch("twitch", "other", "b")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("list = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(next.Added, []string{"kept"}) {
		t.Fatalf("added = %v", next.Added)
	}
}

func TestApplyRespectsUserRemoval(t *testing.T) {
	st := store.FollowSyncState{Removed: []string{"nope", "unfollowed"}}
	got, next, changed := Apply(nil, "a", "twitch", []string{"nope", "yes"}, st, ok, MaxSynced)
	if !changed || !reflect.DeepEqual(got, []store.ForceChannel{ch("twitch", "yes", "a")}) {
		t.Fatalf("got %+v", got)
	}
	// "unfollowed" is no longer followed, so following it again re-adds it.
	if !reflect.DeepEqual(next.Removed, []string{"nope"}) {
		t.Fatalf("removed = %v", next.Removed)
	}
}

func TestApplyNoChange(t *testing.T) {
	list := []store.ForceChannel{ch("twitch", "x", "a")}
	_, _, changed := Apply(list, "a", "twitch", []string{"x"}, store.FollowSyncState{Added: []string{"x"}}, ok, MaxSynced)
	if changed {
		t.Fatal("want no change")
	}
}

func TestApplySkipsInvalidNames(t *testing.T) {
	got, _, changed := Apply(nil, "a", "twitch", []string{"bad name"}, store.FollowSyncState{}, func(s string) bool { return s != "bad name" }, MaxSynced)
	if changed || len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestNoteRemoved(t *testing.T) {
	old := []store.ForceChannel{ch("twitch", "x", "a"), ch("twitch", "y", "a"), ch("twitch", "z", "a", "b")}
	now := []store.ForceChannel{ch("twitch", "y", "a"), ch("twitch", "z", "b")}
	st, changed := NoteRemoved(old, now, "a", "twitch", store.FollowSyncState{Added: []string{"x", "y", "z"}})
	if !changed {
		t.Fatal("want changed")
	}
	if !reflect.DeepEqual(st.Added, []string{"y"}) || !reflect.DeepEqual(st.Removed, []string{"x", "z"}) {
		t.Fatalf("state = %+v", st)
	}
}

func TestApplyCapsSyncedChannels(t *testing.T) {
	ok := func(string) bool { return true }
	list := []store.ForceChannel{{Platform: "twitch", Channel: "hand", Accounts: []string{"a"}}}
	// "hand" is ticked by hand: it never counts toward the cap.
	got, st, changed := Apply(list, "a", "twitch", []string{"hand", "f1", "f2", "f3", "f4"}, store.FollowSyncState{}, ok, 2)
	if !changed || len(got) != 3 || got[1].Channel != "f1" || got[2].Channel != "f2" {
		t.Fatalf("list = %+v", got)
	}
	if len(st.Added) != 2 || st.Skipped != 2 {
		t.Fatalf("state = %+v", st)
	}
	// Unfollowing f1 frees a slot for f3 on the next sync.
	got, st, _ = Apply(got, "a", "twitch", []string{"hand", "f2", "f3", "f4"}, st, ok, 2)
	if len(got) != 3 || got[1].Channel != "f2" || got[2].Channel != "f3" || st.Skipped != 1 {
		t.Fatalf("after unfollow: list = %+v state = %+v", got, st)
	}
}
