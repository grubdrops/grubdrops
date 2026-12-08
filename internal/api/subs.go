package api

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/store"
)

// SubJSON is one active subscription.
type SubJSON struct {
	Channel     string  `json:"channel"`
	DisplayName string  `json:"display_name"`
	Tier        string  `json:"tier"`
	Kind        string  `json:"kind"` // paid, prime, gift
	Gifter      string  `json:"gifter"`
	EndsAt      *string `json:"ends_at"`
	RenewsAt    *string `json:"renews_at"`
}

// FollowSyncJSON is an account's followed-channel sync.
type FollowSyncJSON struct {
	On      bool    `json:"on"`
	Added   int     `json:"added"`
	Skipped int     `json:"skipped"` // followed channels left out by the cap
	Max     int     `json:"max"`     // the cap: most channels synced per account
	At      *string `json:"at"`
	Error   string  `json:"error"`
}

// AccountSubsJSON is one account's subscriptions and follow sync.
type AccountSubsJSON struct {
	AccountID string         `json:"account_id"`
	Platform  string         `json:"platform"`
	Subs      []SubJSON      `json:"subs"`
	Error     string         `json:"error"` // "" or why the list could not be read
	FetchedAt *string        `json:"fetched_at"`
	Follow    FollowSyncJSON `json:"follow"`
}

// SubsService reads subscriptions and runs the follow sync.
type SubsService interface {
	// Subscriptions lists every enabled Twitch and Kick account; refresh
	// reads the platforms again instead of the short-lived cache.
	Subscriptions(ctx context.Context, refresh bool) []AccountSubsJSON
	SetSyncFollows(ctx context.Context, accountID string, on bool) error
	// ForceEdited is told about each panel save of the Force watch list.
	ForceEdited(ctx context.Context, old, now []store.ForceChannel)
}

func (s *server) routesSubs(r chi.Router) {
	r.Get("/subscriptions", s.getSubs)
	r.Put("/accounts/{id}/sync-follows", s.putSyncFollows)
}

func (s *server) getSubs(w http.ResponseWriter, r *http.Request) {
	if s.d.Subs == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	refresh := r.URL.Query().Get("refresh") == "1"
	writeJSON(w, http.StatusOK, map[string]any{"accounts": s.d.Subs.Subscriptions(r.Context(), refresh)})
}

func (s *server) putSyncFollows(w http.ResponseWriter, r *http.Request) {
	if s.d.Subs == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	var body struct {
		On *bool `json:"on"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.On == nil {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	acc, ok := s.account(w, r, id)
	if !ok {
		return
	}
	if acc.Platform != "twitch" && acc.Platform != "kick" {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err := s.d.Subs.SetSyncFollows(r.Context(), id, *body.On); err != nil {
		slog.Error("follow sync: save failed", "kind", "error", "account", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
