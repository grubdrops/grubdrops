package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/grubdrops/grubdrops/internal/steam"
	"github.com/grubdrops/grubdrops/internal/store/gen"
)

const (
	keyPlayDrops        = "play_drops:config"
	keyPlayDropsLibrary = "play_drops:library"
	keyPlayDropsSeen    = "play_drops:seen"
)

// PlayDropsConfig sets which drops the user hears about for games they play
// but do not mine.
type PlayDropsConfig struct {
	Twitch bool `json:"twitch"`
	Kick   bool `json:"kick"`
	// Steam are the connected Steam accounts.
	Steam []SteamAccount `json:"steam"`
	// SteamKey is the user's Steam Web API key; one key reads every public
	// profile. It is a secret: stored age-encrypted, never logged or returned.
	SteamKey string `json:"-"`
	// MinHours is the playtime a Steam game needs to count.
	MinHours int `json:"min_hours"`
	// Extra are games played outside Steam.
	Extra []string `json:"extra"`
	// Seeded are the platforms whose live drops were recorded without an
	// alert since the last change here.
	Seeded map[string]bool `json:"seeded"`
}

// LinkNone keeps a Steam account's games out of one platform's alerts.
const LinkNone = "none"

// SteamAccount is one connected Steam profile. Twitch and Kick say which
// account its games are for: an account id, LinkNone, or "" for any account.
type SteamAccount struct {
	ID     string `json:"id"` // SteamID64
	Name   string `json:"name"`
	Twitch string `json:"twitch"`
	Kick   string `json:"kick"`
}

// Link is the account the games are for on a platform.
func (a SteamAccount) Link(platform string) string {
	if platform == "twitch" {
		return a.Twitch
	}
	return a.Kick
}

// On reports whether alerts for a platform are on.
func (c PlayDropsConfig) On(platform string) bool {
	return (platform == "twitch" && c.Twitch) || (platform == "kick" && c.Kick)
}

// Counts reports whether a Steam game was played enough.
func (c PlayDropsConfig) Counts(g steam.Game) bool { return g.Minutes >= c.MinHours*60 }

// SteamLibrary is the last games list Steam sent for one account.
type SteamLibrary struct {
	At    time.Time    `json:"at"`
	Games []steam.Game `json:"games"`
}

type playDropsRow struct {
	PlayDropsConfig
	KeyCipher []byte `json:"steam_key_cipher,omitempty"`
}

// PlayDrops stores the settings and state of the drops-for-games-I-play alerts.
type PlayDrops struct {
	Q *gen.Queries
	C *Cryptor
}

func NewPlayDrops(q *gen.Queries, c *Cryptor) *PlayDrops { return &PlayDrops{Q: q, C: c} }

func (s *PlayDrops) load(ctx context.Context, key string, out any) error {
	v, err := s.Q.GetSettingString(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(v, out)
}

func (s *PlayDrops) save(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Q.UpsertSettingString(ctx, gen.UpsertSettingStringParams{Key: key, Value: b})
}

// Config returns the settings. Defaults: both platforms off, 1 hour.
func (s *PlayDrops) Config(ctx context.Context) (PlayDropsConfig, error) {
	row := playDropsRow{PlayDropsConfig: PlayDropsConfig{MinHours: 1}}
	if err := s.load(ctx, keyPlayDrops, &row); err != nil {
		return PlayDropsConfig{MinHours: 1}, err
	}
	if len(row.KeyCipher) > 0 {
		// A changed master key must not lock the user out of these settings:
		// they can then enter the Steam key again.
		if plain, err := s.C.Decrypt(row.KeyCipher); err != nil {
			slog.Warn("play drops: saved Steam key can't be decrypted, enter it again", "kind", "error", "err", err)
		} else {
			row.SteamKey = string(plain)
		}
	}
	return row.PlayDropsConfig, nil
}

func (s *PlayDrops) SetConfig(ctx context.Context, c PlayDropsConfig) error {
	row := playDropsRow{PlayDropsConfig: c}
	if c.SteamKey != "" {
		ct, err := s.C.Encrypt([]byte(c.SteamKey))
		if err != nil {
			return err
		}
		row.KeyCipher = ct
	}
	return s.save(ctx, keyPlayDrops, row)
}

// Libraries maps each Steam account's SteamID64 to its games.
func (s *PlayDrops) Libraries(ctx context.Context) (map[string]SteamLibrary, error) {
	m := map[string]SteamLibrary{}
	err := s.load(ctx, keyPlayDropsLibrary, &m)
	return m, err
}

func (s *PlayDrops) SetLibraries(ctx context.Context, m map[string]SteamLibrary) error {
	return s.save(ctx, keyPlayDropsLibrary, m)
}

// Seen maps each campaign already handled, as "platform:id" or
// "platform:id:account", to the unix time
// it was last listed.
func (s *PlayDrops) Seen(ctx context.Context) (map[string]int64, error) {
	m := map[string]int64{}
	err := s.load(ctx, keyPlayDropsSeen, &m)
	return m, err
}

func (s *PlayDrops) SetSeen(ctx context.Context, m map[string]int64) error {
	return s.save(ctx, keyPlayDropsSeen, m)
}
