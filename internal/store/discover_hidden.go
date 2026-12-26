package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"github.com/grubdrops/grubdrops/internal/gameslug"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

// DiscoverHiddenPrefix keys a game hidden from Discover in kv. The rest of
// the key is the game's Discover group key; the value is its display name.
const DiscoverHiddenPrefix = "discover_hidden:"

// HiddenGame is one game hidden from Discover.
type HiddenGame struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ListDiscoverHidden returns the hidden games, A to Z by name.
func ListDiscoverHidden(ctx context.Context, q *gen.Queries) ([]HiddenGame, error) {
	rows, err := q.ListKVByPrefix(ctx, sql.NullString{String: DiscoverHiddenPrefix, Valid: true})
	if err != nil {
		return nil, err
	}
	out := []HiddenGame{}
	for _, kv := range rows {
		// LIKE treats "_" as a wildcard, so check the prefix exactly.
		key, ok := strings.CutPrefix(kv.Key, DiscoverHiddenPrefix)
		if !ok || key == "" {
			continue
		}
		out = append(out, HiddenGame{Key: key, Name: string(kv.Value)})
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); a != b {
			return a < b
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

// DiscoverHidden reports whether game, a campaign's game name, is hidden from
// Discover.
func DiscoverHidden(ctx context.Context, q *gen.Queries, game string) (bool, error) {
	_, err := q.GetSettingString(ctx, DiscoverHiddenPrefix+gameslug.Slug(game))
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SetDiscoverHidden hides the game with group key from Discover, or with
// hidden false shows it again.
func SetDiscoverHidden(ctx context.Context, q *gen.Queries, key, name string, hidden bool) error {
	if !hidden {
		return q.DeleteKV(ctx, DiscoverHiddenPrefix+key)
	}
	return q.UpsertSettingString(ctx, gen.UpsertSettingStringParams{Key: DiscoverHiddenPrefix + key, Value: []byte(name)})
}
