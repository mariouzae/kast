package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPI_AppListenHeartbeat(t *testing.T) {
	env := buildTestEnv(t)
	resp := env.do(t, "POST", "/api/mounts", jsonBody(map[string]any{
		"name": "/radio", "source_password": "password123",
	}), env.authHeaders())
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	beat := func(id string, playing bool) map[string]any {
		resp := env.do(t, "POST", "/api/mounts/radio/listen", jsonBody(map[string]any{
			"installation_id": id, "platform": "android", "playing": playing,
		}), env.authHeaders())
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return readJSON(t, resp.Body)
	}

	assert.EqualValues(t, 1, beat("install-aaaa", true)["app_listeners"])
	assert.EqualValues(t, 1, beat("install-aaaa", true)["app_listeners"], "same installation counts once")
	assert.EqualValues(t, 2, beat("install-bbbb", true)["app_listeners"], "another installation counts")

	resp = env.do(t, "GET", "/api/listeners/apps", nil, env.authHeaders())
	require.Equal(t, http.StatusOK, resp.StatusCode)
	raw, _ := io.ReadAll(resp.Body)
	var apps []map[string]any
	require.NoError(t, json.Unmarshal(raw, &apps))
	require.Len(t, apps, 2)
	assert.Equal(t, "/radio", apps[0]["mount"])
	assert.Equal(t, "android", apps[0]["platform"])

	assert.EqualValues(t, 1, beat("install-aaaa", false)["app_listeners"], "stop removes it")

	// Bad requests.
	resp = env.do(t, "POST", "/api/mounts/radio/listen", jsonBody(map[string]any{"installation_id": "x"}), env.authHeaders())
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp = env.do(t, "POST", "/api/mounts/nope/listen", jsonBody(map[string]any{"installation_id": "install-aaaa"}), env.authHeaders())
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp = env.do(t, "POST", "/api/mounts/radio/listen", jsonBody(map[string]any{"installation_id": "install-aaaa"}), nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
