package store

import (
	"context"
	"encoding/json"
	"time"
)

// Per-account settings for followed-channel sync and Prime renewal. They
// live in the settings key/value table, keyed by account ID.

func syncFollowsKey(id string) string  { return "account:" + id + ":sync_follows" }
func followSyncKey(id string) string   { return "account:" + id + ":follow_sync" }
func primeChannelKey(id string) string { return "account:" + id + ":prime_channel" }
func primeStateKey(id string) string   { return "account:" + id + ":prime_state" }

// SyncFollows reports whether the account adds the channels it follows to
// the Force watch list.
func (s *Settings) SyncFollows(ctx context.Context, accountID string) (bool, error) {
	v, err := s.getString(ctx, syncFollowsKey(accountID))
	return v == "1", err
}

func (s *Settings) SetSyncFollows(ctx context.Context, accountID string, on bool) error {
	return s.setBool(ctx, syncFollowsKey(accountID), on)
}

// FollowSyncState is what the follow sync did for one account: the
// channels it added (so it may take them away again) and the ones the user
// removed after (so it does not add them back).
type FollowSyncState struct {
	Added   []string  `json:"added"`
	Removed []string  `json:"removed"`
	At      time.Time `json:"at"`    // last successful sync; zero = never
	Error   string    `json:"error"` // last failure, cleared on success
}

func (s *Settings) FollowSync(ctx context.Context, accountID string) (FollowSyncState, error) {
	var st FollowSyncState
	v, err := s.getString(ctx, followSyncKey(accountID))
	if err != nil || v == "" {
		return st, err
	}
	err = json.Unmarshal([]byte(v), &st)
	return st, err
}

func (s *Settings) SetFollowSync(ctx context.Context, accountID string, st FollowSyncState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.setString(ctx, followSyncKey(accountID), string(b))
}

// PrimeChannel is the Twitch channel the account renews with its Prime
// credit; "" = off.
func (s *Settings) PrimeChannel(ctx context.Context, accountID string) (string, error) {
	return s.getString(ctx, primeChannelKey(accountID))
}

func (s *Settings) SetPrimeChannel(ctx context.Context, accountID, channel string) error {
	return s.setString(ctx, primeChannelKey(accountID), channel)
}

// PrimeState is the Prime renewal's last outcome for one account.
type PrimeState struct {
	LastSpend   time.Time `json:"last_spend"`   // last credit spent by GrubDrops
	LastChannel string    `json:"last_channel"` // channel of LastSpend
	Next        time.Time `json:"next"`         // next planned check; zero = none
	Status      string    `json:"status"`       // see subs.Status* in cmd/miner
	Error       string    `json:"error"`
	CheckedAt   time.Time `json:"checked_at"`
}

func (s *Settings) PrimeState(ctx context.Context, accountID string) (PrimeState, error) {
	var st PrimeState
	v, err := s.getString(ctx, primeStateKey(accountID))
	if err != nil || v == "" {
		return st, err
	}
	err = json.Unmarshal([]byte(v), &st)
	return st, err
}

func (s *Settings) SetPrimeState(ctx context.Context, accountID string, st PrimeState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.setString(ctx, primeStateKey(accountID), string(b))
}
