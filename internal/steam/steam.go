// Package steam reads a public Steam profile's games through the Steam Web
// API, with the user's own API key.
package steam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// apiBase is a variable so a dev build can point it at a stand-in with
// -ldflags "-X".
var apiBase = "https://api.steampowered.com"

// maxBody bounds an answer; a library of 30,000 games is about 6 MB.
const maxBody = 32 << 20

var (
	ErrBadKey      = errors.New("steam: key refused")
	ErrNotFound    = errors.New("steam: no such profile")
	ErrPrivate     = errors.New("steam: game details are not public")
	ErrUnavailable = errors.New("steam: unavailable")
)

// Game is one owned game.
type Game struct {
	Name    string `json:"name"`
	Minutes int    `json:"playtime_forever"`
}

// Client calls the Steam Web API. The key goes in a header, never in a URL,
// so it can't end up in an error or a proxy's log.
type Client struct {
	HTTP *http.Client
	Base string // tests; empty = the real API
}

// New builds a client. transport is the outbound proxy's, or nil.
func New(transport *http.Transport) *Client {
	c := &http.Client{Timeout: 30 * time.Second}
	if transport != nil {
		c.Transport = transport
	}
	return &Client{HTTP: c}
}

var (
	keyRe    = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
	id64Re   = regexp.MustCompile(`^7656119[0-9]{10}$`)
	vanityRe = regexp.MustCompile(`^[A-Za-z0-9_-]{2,32}$`)
)

// ValidKey reports whether key has the shape of a Steam Web API key.
func ValidKey(key string) bool { return keyRe.MatchString(key) }

// ParseProfile reads a profile URL, a custom URL name or a SteamID64. Exactly
// one of id and vanity is set when ok.
func ParseProfile(raw string) (id, vanity string, ok bool) {
	v := strings.TrimSpace(raw)
	if i := strings.Index(strings.ToLower(v), "steamcommunity.com/"); i >= 0 {
		parts := strings.Split(strings.SplitN(v[i+len("steamcommunity.com/"):], "?", 2)[0], "/")
		if len(parts) < 2 {
			return "", "", false
		}
		v = parts[1]
		switch strings.ToLower(parts[0]) {
		case "id":
			return "", v, vanityRe.MatchString(v)
		case "profiles":
			return v, "", id64Re.MatchString(v)
		}
		return "", "", false
	}
	if id64Re.MatchString(v) {
		return v, "", true
	}
	return "", v, vanityRe.MatchString(v)
}

// Resolve turns a profile as the user typed it into a SteamID64.
func (c *Client) Resolve(ctx context.Context, key, profile string) (string, error) {
	id, vanity, ok := ParseProfile(profile)
	if !ok {
		return "", ErrNotFound
	}
	if id != "" {
		return id, nil
	}
	var out struct {
		Response struct {
			Success int    `json:"success"`
			SteamID string `json:"steamid"`
		} `json:"response"`
	}
	if err := c.get(ctx, key, "/ISteamUser/ResolveVanityURL/v1/", url.Values{"vanityurl": {vanity}}, &out); err != nil {
		return "", err
	}
	if out.Response.Success != 1 || !id64Re.MatchString(out.Response.SteamID) {
		return "", ErrNotFound
	}
	return out.Response.SteamID, nil
}

// Name is the profile's display name.
func (c *Client) Name(ctx context.Context, key, id string) (string, error) {
	var out struct {
		Response struct {
			Players []struct {
				Name string `json:"personaname"`
			} `json:"players"`
		} `json:"response"`
	}
	if err := c.get(ctx, key, "/ISteamUser/GetPlayerSummaries/v2/", url.Values{"steamids": {id}}, &out); err != nil {
		return "", err
	}
	if len(out.Response.Players) == 0 {
		return "", ErrNotFound
	}
	return out.Response.Players[0].Name, nil
}

// OwnedGames lists the profile's games, free ones it has played included.
// ErrPrivate means the profile hides them.
func (c *Client) OwnedGames(ctx context.Context, key, id string) ([]Game, error) {
	var out struct {
		Response struct {
			Count *int   `json:"game_count"`
			Games []Game `json:"games"`
		} `json:"response"`
	}
	q := url.Values{"steamid": {id}, "include_appinfo": {"1"}, "include_played_free_games": {"1"}}
	if err := c.get(ctx, key, "/IPlayerService/GetOwnedGames/v1/", q, &out); err != nil {
		return nil, err
	}
	// A hidden library answers with an empty object, an empty one with 0.
	if out.Response.Count == nil {
		return nil, ErrPrivate
	}
	return out.Response.Games, nil
}

func (c *Client) get(ctx context.Context, key, path string, q url.Values, out any) error {
	base := c.Base
	if base == "" {
		base = apiBase
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("x-webapi-key", key)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrBadKey
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: %s", ErrUnavailable, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

// ErrCode is the API error code for a Steam error: "" for nil.
func ErrCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrBadKey):
		return "bad_key"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrPrivate):
		return "private"
	default:
		return "unavailable"
	}
}
