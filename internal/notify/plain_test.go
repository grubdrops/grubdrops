package notify

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// An alert to a played game's drops has no single drop: its title leads on
// every service.
func TestPlayDrops_TitleLeads(t *testing.T) {
	f := map[string]any{"title": "New drops: Rust", "game": "Rust", "platform": "kick", "campaign": "Rustmas", "msg": "Hat"}
	title, body := plainText(EventPlayDrops, f)
	assert.Equal(t, "New drops: Rust", title)
	assert.Contains(t, body, "Rust · Kick")
	assert.Contains(t, buildTelegramText(EventPlayDrops, f), "<b>New drops: Rust</b>")
	assert.Equal(t, "New drops: Rust", buildEmbed(EventPlayDrops, f)["title"])
}
