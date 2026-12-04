package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// AccountGames is one account's own ranked game list. It is used only while
// the account's own_games flag is on (GamesOwn), or as the games left out of
// the global chosen list (GamesExcept); otherwise the account mines the
// global chosen list.
type AccountGames struct {
	DB *sql.DB
	Q  *gen.Queries
}

func NewAccountGames(db *sql.DB, q *gen.Queries) *AccountGames { return &AccountGames{DB: db, Q: q} }

// List returns the account's own games in rank order, whether or not the
// flag is on.
func (a *AccountGames) List(ctx context.Context, accountID string) ([]ChosenGame, error) {
	rows, err := a.Q.ListAccountGames(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := make([]ChosenGame, 0, len(rows))
	for _, r := range rows {
		out = append(out, ChosenGame{ID: r.ID, Name: r.Name, Slug: r.Slug, TwitchGameID: r.TwitchGameID, TwitchName: r.TwitchName})
	}
	return out, nil
}

// GamesMode is which games an account mines, stored in accounts.own_games.
type GamesMode int64

const (
	// GamesShared mines the global chosen list.
	GamesShared GamesMode = 0
	// GamesOwn mines the account's own list.
	GamesOwn GamesMode = 1
	// GamesExcept mines the global chosen list without the games on the
	// account's list, so games added to the shared list reach it too.
	GamesExcept GamesMode = 2
)

// String is the API name of m.
func (m GamesMode) String() string {
	switch m {
	case GamesOwn:
		return "own"
	case GamesExcept:
		return "except"
	}
	return "shared"
}

// ParseGamesMode reads an API name; ok is false for an unknown one.
func ParseGamesMode(s string) (GamesMode, bool) {
	switch s {
	case "shared":
		return GamesShared, true
	case "own":
		return GamesOwn, true
	case "except":
		return GamesExcept, true
	}
	return GamesShared, false
}

// Except returns chosen without the games in excluded, by ID, in order.
func Except(chosen, excluded []ChosenGame) []ChosenGame {
	skip := make(map[string]bool, len(excluded))
	for _, g := range excluded {
		skip[g.ID] = true
	}
	out := make([]ChosenGame, 0, len(chosen))
	for _, g := range chosen {
		if !skip[g.ID] {
			out = append(out, g)
		}
	}
	return out
}

// Set writes the flag and, when gameIDs is not nil, replaces the list, in
// one transaction. A nil gameIDs keeps the stored list, so turning the flag
// off and on again brings it back. A repeated game ID keeps its first
// position; an unknown one fails on the foreign key and changes nothing.
func (a *AccountGames) Set(ctx context.Context, accountID string, own bool, gameIDs []string) error {
	mode := GamesShared
	if own {
		mode = GamesOwn
	}
	return a.SetMode(ctx, accountID, mode, gameIDs)
}

// SetMode is Set with a games mode: with GamesExcept the list holds the
// games left out of the shared list.
func (a *AccountGames) SetMode(ctx context.Context, accountID string, mode GamesMode, gameIDs []string) error {
	tx, err := a.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := a.Q.WithTx(tx)
	flag := int64(mode)
	if err := q.SetAccountOwnGames(ctx, gen.SetAccountOwnGamesParams{OwnGames: flag, UpdatedAt: time.Now().Unix(), ID: accountID}); err != nil {
		return err
	}
	if gameIDs != nil {
		if err := q.ClearAccountGames(ctx, accountID); err != nil {
			return err
		}
		seen := make(map[string]bool, len(gameIDs))
		for _, id := range gameIDs {
			if seen[id] {
				continue
			}
			if err := q.AddAccountGame(ctx, gen.AddAccountGameParams{AccountID: accountID, GameID: id, Rank: int64(len(seen))}); err != nil {
				return err
			}
			seen[id] = true
		}
	}
	return tx.Commit()
}
