package playdrops

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFind(t *testing.T) {
	steam := []string{
		"Sea of Thieves: 2026 Edition", "Tom Clancy's Rainbow Six® Siege X", "Rust", "Counter-Strike 2",
		"PUBG: BATTLEGROUNDS", "World of Tanks", "Delta Force", "Path of Exile", "Hunt: Showdown 1896",
		"Overwatch® 2", "ELDEN RING", "Sid Meier's Civilization VI", "Grand Theft Auto V Enhanced",
		"Warhammer 40,000: Darktide", "The Finals", "Marvel Rivals", "Pokémon Champions",
	}
	extra := []string{"world of warcraft", "gta 6", "tft", "Minecraft", "Leage of Legends", "黑神话：悟空"}
	var played []Played
	for _, n := range append(steam, extra...) {
		played = append(played, Played{Name: n})
	}
	m := newMatcher(played)

	for drop, want := range map[string]string{
		"Sea of Thieves":                 "Sea of Thieves: 2026 Edition",
		"Rainbow Six Siege":              "Tom Clancy's Rainbow Six® Siege X",
		"Tom Clancy's Rainbow Six Siege": "Tom Clancy's Rainbow Six® Siege X",
		"Rust":                           "Rust",
		"PUBG: Battlegrounds":            "PUBG: BATTLEGROUNDS",
		"PUBG: BATTLE GROUNDS":           "PUBG: BATTLEGROUNDS",
		"Counter-Strike 2":               "Counter-Strike 2",
		"Hunt: Showdown":                 "Hunt: Showdown 1896",
		"Overwatch":                      "Overwatch® 2",
		"Civilization VI":                "Sid Meier's Civilization VI",
		"Grand Theft Auto V":             "Grand Theft Auto V Enhanced",
		"THE FINALS":                     "The Finals",
		"Pokemon Champions":              "Pokémon Champions",
		"World of Warcraft: Forever":     "world of warcraft",
		"Grand Theft Auto VI (GTA)":      "gta 6",
		"Teamfight Tactics":              "tft",
		"League of Legends":              "Leage of Legends",
		"黑神话：悟空":                         "黑神话：悟空",
	} {
		p, ok := m.find(drop)
		assert.True(t, ok, drop)
		assert.Equal(t, want, p.Name, drop)
	}
	for _, drop := range []string{
		"Path of Exile 2", "World of Tanks Blitz", "Delta Force 2", "Civilization VII", "Grand Theft Auto IV",
		"Dust", "Trust", "Return Of The King", "Warhammer 40,000: Space Marine 2", "Marvel Snap",
		"ELDEN RING NIGHTREIGN", "Minecraft Dungeons", "Counter-Strike", "", "™",
	} {
		p, ok := m.find(drop)
		assert.False(t, ok, "%s matched %s", drop, p.Name)
	}
}

func TestFind_SequelsAndYears(t *testing.T) {
	for _, c := range []struct {
		played, drop string
		want         bool
	}{
		{"Final Fantasy XIV", "FINAL FANTASY XIV Online", false},
		{"Final Fantasy XIV Online", "Final Fantasy 14 Online", true},
		{"Final Fantasy XI", "Final Fantasy XIV", false},
		{"Final Fantasy XVI", "Final Fantasy XIV", false},
		{"Final Fantasy XVI", "Final Fantasy XV", false},
		{"Dragon Quest XI", "Dragon Quest X", false},
		{"Dragon Quest X", "Dragon Quest X", true},
		{"Mega Man X", "Mega Man 10", false},
		{"Battlefield", "Battlefield V", false},
		{"Battlefield V", "Battlefield 5", true},
		{"Civilization V", "Civilization VI", false},
		{"GTA V", "Grand Theft Auto V Legacy", true},
		{"Rainbow Six Siege", "Rainbow Six Siege X", true},
		{"Cyberpunk 2077", "Cyberpunk 2077: Ultimate Edition", true},
		{"Sea of Thieves", "Sea of Thieves: 2026 Edition", true},
	} {
		for _, v := range [][2]string{{c.played, c.drop}, {c.drop, c.played}} {
			_, ok := newMatcher([]Played{{Name: v[0]}}).find(v[1])
			assert.Equal(t, c.want, ok, "%s, %s", v[0], v[1])
		}
	}
}

func TestFind_KeepsMostPlayedEdition(t *testing.T) {
	m := newMatcher([]Played{{Name: "Skyrim", Minutes: 5}, {Name: "Skyrim Special Edition", Minutes: 900}})
	p, ok := m.find("Skyrim")
	assert.True(t, ok)
	assert.Equal(t, 900, p.Minutes)
}
