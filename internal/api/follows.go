package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/follows"
	"github.com/grubdrops/grubdrops/internal/store"
)

var (
	// ErrNoSession: the account has no session loaded (not running yet).
	ErrNoSession = errors.New("no session loaded")
	// ErrFollowsUnsupported: the login cannot list its follows (browser mode).
	ErrFollowsUnsupported = errors.New("follows not supported for this login")
)

const followsReadTimeout = 20 * time.Second

type importFollowsJSON struct {
	forceWatchJSON
	Added int  `json:"added"`
	More  bool `json:"more"` // followed channels were left out by the cap
	Max   int  `json:"max"`
}

// importFollows ticks the account on channels it follows and has not ticked
// yet, newest follow first, until it has follows.MaxImport ticked on its
// platform, once. The platform walk stops as soon as it has enough names for
// the list as it was; the list is then read again, changed and saved under its
// edit lock, so a panel save made during the walk is kept.
func (s *server) importFollows(w http.ResponseWriter, r *http.Request) {
	if s.d.ForceWatch == nil || s.d.ReadFollows == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	acc, ok := s.account(w, r, id)
	if !ok {
		return
	}
	if acc.Platform != "twitch" && acc.Platform != "kick" {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	ctx := r.Context()
	fw := s.d.ForceWatch
	before, err := fw.List(ctx)
	if err != nil {
		slog.Error("import follows: list failed", "kind", "error", "account", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	valid := func(name string) bool { return store.ValidForceChannel(acc.Platform, name) }
	enough := func(names []string) bool {
		_, _, more := follows.Import(before, id, acc.Platform, names, valid, follows.MaxImport)
		return more
	}
	rctx, cancel := context.WithTimeout(ctx, followsReadTimeout)
	followed, err := s.d.ReadFollows(rctx, id, enough)
	cancel()
	switch {
	case errors.Is(err, ErrNoSession):
		writeErr(w, http.StatusConflict, "not_running")
		return
	case errors.Is(err, ErrFollowsUnsupported):
		writeErr(w, http.StatusBadRequest, "unsupported")
		return
	case err != nil:
		slog.Warn("import follows: read failed", "kind", "error", "account", id, "err", err)
		writeErr(w, http.StatusBadGateway, "upstream")
		return
	}

	fw.Edit.Lock()
	list, err := fw.List(ctx)
	var next []store.ForceChannel
	added, more := 0, false
	if err == nil {
		next, added, more = follows.Import(list, id, acc.Platform, followed, valid, follows.MaxImport)
		if added > 0 {
			if err = fw.Set(ctx, next); err == nil {
				list, err = fw.List(ctx)
			}
		}
	}
	fw.Edit.Unlock()
	if err != nil {
		slog.Error("import follows: save failed", "kind", "error", "account", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if added > 0 {
		slog.Info("import follows: channels added", "account", id, "followed", len(followed), "added", added, "more", more)
		if s.d.ForceChanged != nil {
			s.d.ForceChanged()
		}
		if s.d.Hub != nil {
			s.d.Hub.Publish(Event{Name: EventForceWatch, Data: struct{}{}})
		}
	}
	writeJSON(w, http.StatusOK, importFollowsJSON{forceWatchJSON: s.forceView(list), Added: added, More: more, Max: follows.MaxImport})
}
