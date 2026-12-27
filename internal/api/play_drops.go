package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/collect"
	"github.com/grubdrops/grubdrops/internal/discover"
	"github.com/grubdrops/grubdrops/internal/playdrops"
	"github.com/grubdrops/grubdrops/internal/steam"
	"github.com/grubdrops/grubdrops/internal/store"
)

const (
	maxPlayDropsExtra    = 100
	maxPlayDropsName     = 100
	maxPlayDropsMinHours = 1000
)

type playDropsSteamJSON struct {
	// SteamID is public: it is in the profile's address.
	SteamID string `json:"steam_id"`
	Name    string `json:"name"`
	// Twitch and Kick are an account id, "none", or "" for any account.
	Twitch string `json:"twitch"`
	Kick   string `json:"kick"`
	// Games is the size of the library, Counted those with enough playtime.
	Games   int `json:"games"`
	Counted int `json:"counted"`
	// Error is "" or bad_key, not_found, private or unavailable.
	Error string `json:"error"`
}

type playDropsMatchJSON struct {
	// ID is the campaign's, as GET /campaigns/{platform}/{id} takes it.
	ID       string `json:"id"`
	Platform string `json:"platform"`
	Game     string `json:"game"`
	Campaign string `json:"campaign"`
	// LinkURL is where to link the game account; empty = no need to.
	LinkURL string `json:"link_url"`
	// PlayedAs is the game's name on Steam or in the user's own list.
	PlayedAs string `json:"played_as"`
	Hours    int    `json:"hours"`
	// SteamName is the Steam account that plays it; empty for the own list.
	SteamName string `json:"steam_name"`
	// AccountID and AccountName are the account it is for; empty = any.
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
}

type playDropsJSON struct {
	Twitch   bool                 `json:"twitch"`
	Kick     bool                 `json:"kick"`
	MinHours int                  `json:"min_hours"`
	Extra    []string             `json:"extra"`
	Steam    []playDropsSteamJSON `json:"steam"`
	// CheckedAt is null until the first check since the miner started.
	CheckedAt *string `json:"checked_at"`
	// Errors holds needs_android, timeout or failed per platform.
	Errors map[string]string `json:"errors"`
	// Matches are the live drops of played games no account mines.
	Matches []playDropsMatchJSON `json:"matches"`
}

func (s *server) routesPlayDrops(r chi.Router) {
	r.Route("/play-drops", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if s.d.PlayDrops == nil {
					writeErr(w, http.StatusServiceUnavailable, "unavailable")
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/", s.getPlayDrops)
		r.Put("/", s.putPlayDrops)
		r.Post("/steam", s.linkSteam)
		r.Put("/steam/{id}", s.putSteam)
		r.Delete("/steam/{id}", s.unlinkSteam)
		r.Post("/check", s.checkPlayDrops)
	})
}

func (s *server) getPlayDrops(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.d.PlayDrops.Store.Config(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	libs, err := s.d.PlayDrops.Store.Libraries(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	last := s.d.PlayDrops.Last()
	out := playDropsJSON{
		Twitch: cfg.Twitch, Kick: cfg.Kick, MinHours: cfg.MinHours, Extra: cfg.Extra,
		Steam:     []playDropsSteamJSON{},
		CheckedAt: rfc3339(last.At), Errors: map[string]string{}, Matches: []playDropsMatchJSON{},
	}
	if out.Extra == nil {
		out.Extra = []string{}
	}
	for _, a := range cfg.Steam {
		row := playDropsSteamJSON{
			SteamID: a.ID, Name: a.Name, Twitch: a.Twitch, Kick: a.Kick,
			Games: len(libs[a.ID].Games), Error: steam.ErrCode(last.Steam[a.ID]),
		}
		for _, g := range libs[a.ID].Games {
			if cfg.Counts(g) {
				row.Counted++
			}
		}
		out.Steam = append(out.Steam, row)
	}
	for p, err := range last.Platforms {
		out.Errors[p] = discover.ErrCode(err)
	}
	for _, m := range last.Matches {
		c := m.Campaign
		link := collect.SafeLinkURL(c.AccountLinkURL)
		if !campaignNeedsLink(c, link) {
			link = ""
		}
		out.Matches = append(out.Matches, playDropsMatchJSON{
			ID: c.ID, LinkURL: link, AccountID: m.AccountID,
			Platform: c.Platform, Game: c.Game, Campaign: c.Name,
			PlayedAs: m.Played.Name, Hours: m.Played.Minutes / 60,
			SteamName: m.Played.Steam, AccountName: m.AccountName,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// updatePlayDrops saves a change and answers with the new state. The lists in
// it are the last check's; the client asks for a new one.
func (s *server) updatePlayDrops(w http.ResponseWriter, r *http.Request, change func(*store.PlayDropsConfig) error) {
	err := s.d.PlayDrops.Update(r.Context(), change)
	if errors.Is(err, errNoSteamAccount) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		slog.Warn("api: save play drops failed", "kind", "error", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.getPlayDrops(w, r)
}

func (s *server) putPlayDrops(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Twitch   *bool     `json:"twitch"`
		Kick     *bool     `json:"kick"`
		MinHours *int      `json:"min_hours"`
		Extra    *[]string `json:"extra"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var extra []string
	if req.Extra != nil {
		have := map[string]bool{}
		for _, n := range *req.Extra {
			n = strings.Join(strings.Fields(n), " ")
			if n == "" || len([]rune(n)) > maxPlayDropsName {
				writeErr(w, http.StatusBadRequest, "bad_request")
				return
			}
			if k := strings.ToLower(n); !have[k] {
				have[k] = true
				extra = append(extra, n)
			}
		}
	}
	if len(extra) > maxPlayDropsExtra || (req.MinHours != nil && (*req.MinHours < 0 || *req.MinHours > maxPlayDropsMinHours)) {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	s.updatePlayDrops(w, r, func(c *store.PlayDropsConfig) error {
		if req.Twitch != nil {
			c.Twitch = *req.Twitch
		}
		if req.Kick != nil {
			c.Kick = *req.Kick
		}
		if req.MinHours != nil {
			c.MinHours = *req.MinHours
		}
		if req.Extra != nil {
			c.Extra = extra
		}
		return nil
	})
}

// linkSteam connects a Steam account once Steam has confirmed it.
func (s *server) linkSteam(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile string `json:"profile"`
		// Key replaces the saved key; empty keeps it.
		Key string `json:"key"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	err := s.d.PlayDrops.ConnectSteam(r.Context(), req.Profile, strings.TrimSpace(req.Key))
	switch {
	case err == nil:
		s.getPlayDrops(w, r)
	case errors.Is(err, playdrops.ErrTooMany):
		writeErr(w, http.StatusConflict, "too_many")
	case errors.Is(err, steam.ErrBadKey), errors.Is(err, steam.ErrNotFound), errors.Is(err, steam.ErrPrivate):
		writeErr(w, http.StatusBadRequest, steam.ErrCode(err))
	default:
		slog.Warn("api: steam link failed", "kind", "error", "err", err)
		writeErr(w, http.StatusBadGateway, "unavailable")
	}
}

var errNoSteamAccount = errors.New("no such steam account")

// putSteam sets which accounts a Steam account's games are for.
func (s *server) putSteam(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Twitch *string `json:"twitch"`
		Kick   *string `json:"kick"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	for p, id := range map[string]*string{"twitch": req.Twitch, "kick": req.Kick} {
		if id == nil || *id == "" || *id == store.LinkNone {
			continue
		}
		a, err := s.d.Q.GetAccount(r.Context(), *id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusInternalServerError, "internal")
			return
		}
		if err != nil || a.Platform != p {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	id := chi.URLParam(r, "id")
	s.updatePlayDrops(w, r, func(c *store.PlayDropsConfig) error {
		i := slices.IndexFunc(c.Steam, func(a store.SteamAccount) bool { return a.ID == id })
		if i < 0 {
			return errNoSteamAccount
		}
		if req.Twitch != nil {
			c.Steam[i].Twitch = *req.Twitch
		}
		if req.Kick != nil {
			c.Steam[i].Kick = *req.Kick
		}
		return nil
	})
}

func (s *server) unlinkSteam(w http.ResponseWriter, r *http.Request) {
	if err := s.d.PlayDrops.DisconnectSteam(r.Context(), chi.URLParam(r, "id")); err != nil {
		slog.Warn("api: disconnect steam failed", "kind", "error", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.getPlayDrops(w, r)
}

// checkPlayDrops runs a check now; refresh=1 also reads Steam again. Leaving
// the page does not stop it.
func (s *server) checkPlayDrops(w http.ResponseWriter, r *http.Request) {
	if err := s.d.PlayDrops.Check(context.WithoutCancel(r.Context()), r.URL.Query().Get("refresh") == "1"); err != nil {
		slog.Warn("api: play drops check failed", "kind", "error", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.getPlayDrops(w, r)
}
