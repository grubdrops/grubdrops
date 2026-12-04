package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/grubdrops/grubdrops/internal/store"
)

func (s *server) routesLists(r chi.Router) {
	r.Get("/lists", s.getLists)
	r.Post("/lists", s.postList)
	r.Put("/lists/{id}", s.putList)
	r.Delete("/lists/{id}", s.deleteList)
}

// Limits on named lists.
const (
	maxListNameRunes = 40
	maxListGames     = 100
	maxLists         = 50
)

// sharedListName is the shared list's name, which no named list may take.
const sharedListName = "Shared list"

type listGameJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type gameListJSON struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Games []listGameJSON `json:"games"`
}

// listBody is a POST or PUT body. A game with no id is matched by name.
type listBody struct {
	Name  string         `json:"name"`
	Games []listGameJSON `json:"games"`
}

func listView(l store.GameList) gameListJSON {
	out := gameListJSON{ID: l.ID, Name: l.Name, Games: make([]listGameJSON, 0, len(l.Games))}
	for _, g := range l.Games {
		out.Games = append(out.Games, listGameJSON{ID: g.ID, Name: g.Name})
	}
	return out
}

func (s *server) getLists(w http.ResponseWriter, r *http.Request) {
	if s.d.Lists == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	lists, err := s.d.Lists.All(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	out := struct {
		Lists []gameListJSON `json:"lists"`
	}{Lists: make([]gameListJSON, 0, len(lists))}
	for _, l := range lists {
		out.Lists = append(out.Lists, listView(l))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) postList(w http.ResponseWriter, r *http.Request) {
	if s.d.Lists == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	var in listBody
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	name, ok := s.checkListName(ctx, w, in.Name, "", true)
	if !ok {
		return
	}
	ids, ok := s.resolveListGames(ctx, w, in.Games)
	if !ok {
		return
	}
	l, err := s.d.Lists.Create(ctx, name, ids)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.publish(EventLists)
	writeJSON(w, http.StatusCreated, listView(l))
}

func (s *server) putList(w http.ResponseWriter, r *http.Request) {
	if s.d.Lists == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	var in listBody
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	old, err := s.d.Lists.Get(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	name, ok := s.checkListName(ctx, w, in.Name, id, false)
	if !ok {
		return
	}
	ids, ok := s.resolveListGames(ctx, w, in.Games)
	if !ok {
		return
	}
	l, err := s.d.Lists.Update(ctx, id, name, ids)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	if !slices.Equal(gameIDsOf(old.Games), gameIDsOf(l.Games)) {
		accts, err := s.d.Lists.Accounts(ctx, id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal")
			return
		}
		s.listChanged(accts)
	}
	s.publish(EventLists)
	s.publish(EventAccounts)
	writeJSON(w, http.StatusOK, listView(l))
}

func (s *server) deleteList(w http.ResponseWriter, r *http.Request) {
	if s.d.Lists == nil {
		writeErr(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	moved, err := s.d.Lists.Delete(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return
	}
	s.listChanged(moved)
	s.publish(EventLists)
	s.publish(EventAccounts)
	w.WriteHeader(http.StatusNoContent)
}

func gameIDsOf(gs []store.ChosenGame) []string {
	out := make([]string, len(gs))
	for i, g := range gs {
		out[i] = g.ID
	}
	return out
}

// checkListName trims name and checks it: 1 to 40 runes, else 400; not the
// shared list's name nor another list's, ignoring case, else 409. self is the
// list being renamed, "" on create. A create past maxLists is a 400.
func (s *server) checkListName(ctx context.Context, w http.ResponseWriter, name, self string, create bool) (string, bool) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > maxListNameRunes {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return "", false
	}
	lists, err := s.d.Q.ListGameLists(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return "", false
	}
	if create && len(lists) >= maxLists {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return "", false
	}
	if strings.EqualFold(name, sharedListName) {
		writeErr(w, http.StatusConflict, "name_taken")
		return "", false
	}
	for _, l := range lists {
		if l.ID != self && strings.EqualFold(l.Name, name) {
			writeErr(w, http.StatusConflict, "name_taken")
			return "", false
		}
	}
	return name, true
}

// resolveListGames turns a list body's games into game ids in order. A game
// with an id must be in the games table; one with only a name is matched to a
// stored row or added to the games table, like the Games page does, but never
// to the shared list. Any failure writes the error and returns false.
func (s *server) resolveListGames(ctx context.Context, w http.ResponseWriter, games []listGameJSON) ([]string, bool) {
	if len(games) > maxListGames {
		writeErr(w, http.StatusBadRequest, "bad_request")
		return nil, false
	}
	all, err := s.d.Q.ListAllGames(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal")
		return nil, false
	}
	known := make(map[string]bool, len(all))
	for _, g := range all {
		known[g.ID] = true
	}
	ids := make([]string, 0, len(games))
	var add []listGameJSON
	for _, g := range games {
		if g.ID != "" {
			if !known[g.ID] {
				writeErr(w, http.StatusBadRequest, "bad_request")
				return nil, false
			}
			ids = append(ids, g.ID)
			continue
		}
		id, ok := gameRowID(g.Name)
		if !ok {
			writeErr(w, http.StatusBadRequest, "bad_request")
			return nil, false
		}
		id, exists := matchGameRow(all, id, g.Name)
		if !exists && !known[id] {
			add = append(add, listGameJSON{ID: id, Name: g.Name})
			known[id] = true
		}
		ids = append(ids, id)
	}
	for _, g := range add {
		if err := s.insertGame(ctx, g.ID, g.Name); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal")
			return nil, false
		}
	}
	return ids, true
}

// listChanged reloads the accounts of a changed or deleted list.
func (s *server) listChanged(accountIDs []string) {
	if s.d.ListChanged != nil && len(accountIDs) > 0 {
		s.d.ListChanged(accountIDs)
	}
}

func (s *server) publish(name string) {
	if s.d.Hub != nil {
		s.d.Hub.Publish(Event{Name: name, Data: struct{}{}})
	}
}
