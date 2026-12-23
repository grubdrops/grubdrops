package kick

import "testing"

func TestCursorString(t *testing.T) {
	for raw, want := range map[string]string{"": "", "null": "", `""`: "", "0": "", "25": "25", `"abc"`: "abc"} {
		if got := cursorString([]byte(raw)); got != want {
			t.Errorf("cursorString(%q) = %q, want %q", raw, got, want)
		}
	}
}
