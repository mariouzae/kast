package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAPI_Chamadas_Routes(t *testing.T) {
	env := buildTestEnv(t)

	// Dashboard endpoints sit behind the normal /api auth.
	resp := env.do(t, "GET", "/api/mounts/radio/chamadas", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp = env.do(t, "GET", "/api/mounts/radio/chamadas", nil, env.authHeaders())
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "mount does not exist")

	// App endpoints are disabled until a Firebase project ID is configured,
	// and never accept Kast admin credentials.
	resp = env.do(t, "GET", "/app/chamadas", nil, env.authHeaders())
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
}
