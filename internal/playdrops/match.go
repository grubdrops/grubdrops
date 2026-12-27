package playdrops

import (
	"regexp"
	"strings"
)

// Steam, Twitch and Kick name the same game differently: "Sea of Thieves:
// 2026 Edition", "Tom Clancy's Rainbow Six Siege X", "Grand Theft Auto VI
// (GTA)". nameKey brings those to one form, and matcher.find allows a little
// more. Sequels must never match each other, so a number is never dropped.

var (
	parensRe  = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	wordRe    = regexp.MustCompile(`[\p{L}\p{N}]+`)
	editionRe = regexp.MustCompile(`( (19|20)\d\d| (standard|deluxe|premium|ultimate|definitive|enhanced|complete|gold|legacy|anniversary|special|game of the year|goty))? edition$`)
	subRe     = regexp.MustCompile(`\s*(?::|\s[-–—])\s`)
)

var (
	dropper = strings.NewReplacer("'", "", "’", "", "`", "", "™", "", "®", "", "©", "", "&", " and ",
		"é", "e", "è", "e", "ê", "e", "ö", "o", "ü", "u", "ä", "a", "á", "a", "à", "a", "ó", "o", "í", "i", "ñ", "n", "ç", "c")
	// roman turns sequel numbers into digits, which must be equal to match. A
	// lone X is often just a letter ("Siege X", "Mega Man X"), so it gets
	// digits of its own: equal to another X, and to no other number.
	roman = map[string]string{
		"ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6", "vii": "7", "viii": "8", "ix": "9", "x": "x0",
		"xi": "11", "xii": "12", "xiii": "13", "xiv": "14", "xv": "15", "xvi": "16", "xvii": "17", "xviii": "18", "xix": "19", "xx": "20",
	}
	prefixes = []string{"tom clancys ", "sid meiers ", "the "}
	// aliases are renames and the short names people type, in words form.
	aliases = map[string]string{
		"rainbow six siege x0":            "rainbow six siege",
		"rainbow 6 siege":                 "rainbow six siege",
		"r6":                              "rainbow six siege",
		"hunt showdown 1896":              "hunt showdown",
		"counter strike global offensive": "counter strike 2",
		"csgo":                            "counter strike 2",
		"cs go":                           "counter strike 2",
		"cs2":                             "counter strike 2",
		"overwatch 2":                     "overwatch",
		"playerunknowns battlegrounds":    "pubg battlegrounds",
		"pubg":                            "pubg battlegrounds",
		"gta 5":                           "grand theft auto 5",
		"grand theft auto 5 legacy":       "grand theft auto 5",
		"grand theft auto 5 enhanced":     "grand theft auto 5",
		"gta 6":                           "grand theft auto 6",
		"wow":                             "world of warcraft",
		"lol":                             "league of legends",
		"tft":                             "teamfight tactics",
		"poe 2":                           "path of exile 2",
		"dbd":                             "dead by daylight",
	}
)

// words is name in lower case words, without marks, brackets, a publisher
// prefix or an edition suffix.
func words(name string) string {
	s := parensRe.ReplaceAllString(dropper.Replace(strings.ToLower(name)), " ")
	ws := wordRe.FindAllString(s, -1)
	for i, w := range ws {
		// A leading "VI" is a word, not a sequel number.
		if n, ok := roman[w]; ok && i > 0 {
			ws[i] = n
		}
	}
	out := strings.Join(ws, " ")
	for _, p := range prefixes {
		out = strings.TrimPrefix(out, p)
	}
	if cut := editionRe.ReplaceAllString(out, ""); cut != "" {
		out = cut
	}
	if a, ok := aliases[out]; ok {
		return a
	}
	return out
}

// nameKey is words without the spaces, so "Battle Grounds" is "Battlegrounds".
func nameKey(name string) string { return strings.ReplaceAll(words(name), " ", "") }

// Played is one game the user plays.
type Played struct {
	Name    string
	Steam   string // the Steam account's name; empty for the own list
	Minutes int
}

// matcher maps each played game's nameKey to it.
type matcher map[string]Played

func newMatcher(played []Played) matcher {
	m := make(matcher, len(played))
	for _, p := range played {
		k := nameKey(p.Name)
		if k == "" {
			continue
		}
		// Two editions of one game: keep the most played.
		if old, ok := m[k]; !ok || p.Minutes > old.Minutes {
			m[k] = p
		}
	}
	return m
}

// find returns the played game a drop game belongs to: the same name, then
// the name before a subtitle ("World of Warcraft: Forever"), then a name one
// typo away.
func (m matcher) find(game string) (Played, bool) {
	key := nameKey(game)
	if key == "" {
		return Played{}, false
	}
	if p, ok := m[key]; ok {
		return p, true
	}
	if loc := subRe.FindStringIndex(game); loc != nil {
		if head := nameKey(game[:loc[0]]); len(head) >= 4 {
			if p, ok := m[head]; ok {
				return p, true
			}
		}
	}
	best, found := Played{}, false
	for k, p := range m {
		// On a tie the name decides, so a match never changes between runs.
		if nearKey(k, key) && (!found || p.Minutes > best.Minutes || (p.Minutes == best.Minutes && p.Name < best.Name)) {
			best, found = p, true
		}
	}
	return best, found
}

// minNear keeps short names exact: "rust" is one letter from "just".
const minNear = 9

// nearKey reports whether a and b differ by one letter added, dropped,
// changed or swapped with its neighbour. Digits must be equal.
func nearKey(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) < minNear || len(y)-len(x) > 1 || digits(a) != digits(b) {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) < len(y) {
		return string(x[i:]) == string(y[i+1:])
	}
	if i == len(x) || string(x[i+1:]) == string(y[i+1:]) {
		return true
	}
	return i+1 < len(x) && x[i] == y[i+1] && x[i+1] == y[i] && string(x[i+2:]) == string(y[i+2:])
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
