package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccounts_Filler(t *testing.T) {
	e, c := accountsEnv(t)
	id := e.createAccount("twitch", "Alpha")
	_, tok := e.session()
	listed := func() bool {
		t.Helper()
		_, body := e.do("GET", "/api/accounts", "", nil)
		var list []map[string]any
		unmarshal(t, body, &list)
		require.Len(t, list, 1)
		v, ok := list[0]["filler"].(bool)
		require.True(t, ok, "filler missing: %v", list[0])
		return v
	}
	assert.False(t, listed(), "off by default")

	before := len(c.changedList())
	resp, b := e.do("PUT", "/api/accounts/"+id+"/filler", tok, map[string]bool{"filler": true})
	require.Equal(t, 204, resp.StatusCode, string(b))
	assert.True(t, listed())
	assert.Equal(t, []string{id}, c.changedList()[before:], "the runner is rebuilt")

	resp, _ = e.do("PUT", "/api/accounts/"+id+"/filler", tok, map[string]bool{"filler": false})
	require.Equal(t, 204, resp.StatusCode)
	assert.False(t, listed())

	resp, _ = e.do("PUT", "/api/accounts/"+id+"/filler", tok, map[string]any{})
	assert.Equal(t, 400, resp.StatusCode)
	resp, _ = e.do("PUT", "/api/accounts/nope/filler", tok, map[string]bool{"filler": true})
	assert.Equal(t, 404, resp.StatusCode)
	resp, _ = e.do("PUT", "/api/accounts/"+id+"/filler", "", map[string]bool{"filler": true})
	assert.Equal(t, 403, resp.StatusCode)
}
