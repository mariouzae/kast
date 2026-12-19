package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riza/kast/internal/api/handler"
	"github.com/riza/kast/internal/chamada"
	"github.com/riza/kast/internal/db"
	"github.com/riza/kast/internal/firebaseauth"
	"github.com/riza/kast/internal/firebaseauth/firebaseauthtest"
	"github.com/riza/kast/internal/mount"
)

type chamadasEnv struct {
	app *fiber.App
	iss *firebaseauthtest.Issuer
}

func newChamadasEnv(t *testing.T) *chamadasEnv {
	t.Helper()
	d, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	mounts, err := mount.NewManager(d)
	require.NoError(t, err)
	_, err = mounts.Create(mount.CreateRequest{Name: "/radio", SourcePassword: "password123"})
	require.NoError(t, err)
	mgr, err := chamada.NewManager(d, t.TempDir(), []string{".mp3"})
	require.NoError(t, err)
	iss := firebaseauthtest.New(t, "proj")

	h := &handler.Chamadas{Manager: mgr, Mounts: mounts, Verifier: firebaseauth.New("proj", firebaseauth.WithCertsURL(iss.CertsURL))}
	app := fiber.New()
	app.Get("/api/mounts/:name/chamadas", h.List)
	app.Post("/api/mounts/:name/chamadas", h.Create)
	app.Put("/api/mounts/:name/chamadas/:id", h.Update)
	app.Delete("/api/mounts/:name/chamadas/:id", h.Delete)
	app.Get("/api/mounts/:name/chamadas/:id/file", h.File)
	app.Get("/app/chamadas", h.AppAuth, h.AppList)
	app.Get("/app/chamadas/:id/file", h.AppAuth, h.AppFile)
	return &chamadasEnv{app: app, iss: iss}
}

func chamadaForm(t *testing.T, fields map[string][]string, fileName, fileBody string) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, vs := range fields {
		for _, v := range vs {
			require.NoError(t, w.WriteField(k, v))
		}
	}
	if fileName != "" {
		fw, err := w.CreateFormFile("file", fileName)
		require.NoError(t, err)
		_, _ = fw.Write([]byte(fileBody))
	}
	require.NoError(t, w.Close())
	return &buf, w.FormDataContentType()
}

func (e *chamadasEnv) do(t *testing.T, method, path string, body io.Reader, contentType, bearer string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := e.app.Test(req, -1)
	require.NoError(t, err)
	return resp
}

func decode[T any](t *testing.T, r io.Reader) T {
	t.Helper()
	var v T
	require.NoError(t, json.NewDecoder(r).Decode(&v))
	return v
}

func TestChamadas_AdminCRUDAndAppAccess(t *testing.T) {
	e := newChamadasEnv(t)

	// Create
	body, ct := chamadaForm(t, map[string][]string{
		"name": {"Abertura"}, "enabled": {"true"}, "users": {"ana@x.com", "bia@x.com"},
	}, "abertura.mp3", "AUDIO")
	resp := e.do(t, "POST", "/api/mounts/radio/chamadas", body, ct, "")
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	created := decode[chamada.Chamada](t, resp.Body)
	assert.Equal(t, "/radio", created.Mount)
	assert.Equal(t, []string{"ana@x.com", "bia@x.com"}, created.Users)

	// List
	resp = e.do(t, "GET", "/api/mounts/radio/chamadas", nil, "", "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Len(t, decode[[]chamada.Chamada](t, resp.Body), 1)

	// Dashboard preview
	resp = e.do(t, "GET", "/api/mounts/radio/chamadas/"+created.ID+"/file", nil, "", "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data, _ := io.ReadAll(resp.Body)
	assert.Equal(t, "AUDIO", string(data))

	// App: assigned user sees it and can download it
	ana := e.iss.Token(t, "Ana@x.com", nil)
	resp = e.do(t, "GET", "/app/chamadas", nil, "", ana)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	appList := decode[struct {
		Email    string `json:"email"`
		Chamadas []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DownloadURL string `json:"download_url"`
		} `json:"chamadas"`
	}](t, resp.Body)
	assert.Equal(t, "ana@x.com", appList.Email)
	require.Len(t, appList.Chamadas, 1)
	assert.Equal(t, "Abertura", appList.Chamadas[0].Name)
	assert.Contains(t, appList.Chamadas[0].DownloadURL, "/app/chamadas/"+created.ID+"/file")

	resp = e.do(t, "GET", "/app/chamadas/"+created.ID+"/file", nil, "", ana)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	data, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "AUDIO", string(data))

	// App: someone else sees nothing and can't download it
	carl := e.iss.Token(t, "carl@x.com", nil)
	resp = e.do(t, "GET", "/app/chamadas", nil, "", carl)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, mustRead(t, resp.Body), `"chamadas":[]`)
	resp = e.do(t, "GET", "/app/chamadas/"+created.ID+"/file", nil, "", carl)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Update without a file: disable and drop bia
	body, ct = chamadaForm(t, map[string][]string{"name": {"Abertura 2"}, "enabled": {"false"}, "users": {"ana@x.com"}}, "", "")
	resp = e.do(t, "PUT", "/api/mounts/radio/chamadas/"+created.ID, body, ct, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	updated := decode[chamada.Chamada](t, resp.Body)
	assert.False(t, updated.Enabled)
	assert.Equal(t, "abertura.mp3", updated.FileName)

	// Disabled: hidden from the app
	resp = e.do(t, "GET", "/app/chamadas/"+created.ID+"/file", nil, "", ana)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Wrong mount in the path
	resp = e.do(t, "DELETE", "/api/mounts/other/chamadas/"+created.ID, nil, "", "")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Delete
	resp = e.do(t, "DELETE", "/api/mounts/radio/chamadas/"+created.ID, nil, "", "")
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp = e.do(t, "GET", "/api/mounts/radio/chamadas", nil, "", "")
	assert.Len(t, decode[[]chamada.Chamada](t, resp.Body), 0)
}

func TestChamadas_CreateErrors(t *testing.T) {
	e := newChamadasEnv(t)

	body, ct := chamadaForm(t, map[string][]string{"name": {"x"}}, "", "")
	resp := e.do(t, "POST", "/api/mounts/radio/chamadas", body, ct, "")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "file is required")

	body, ct = chamadaForm(t, map[string][]string{"name": {"x"}}, "a.txt", "x")
	resp = e.do(t, "POST", "/api/mounts/radio/chamadas", body, ct, "")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "audio only")

	body, ct = chamadaForm(t, map[string][]string{"name": {"x"}}, "a.mp3", "x")
	resp = e.do(t, "POST", "/api/mounts/missing/chamadas", body, ct, "")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestChamadas_AppAuth(t *testing.T) {
	e := newChamadasEnv(t)
	resp := e.do(t, "GET", "/app/chamadas", nil, "", "")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp = e.do(t, "GET", "/app/chamadas", nil, "", "garbage")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func mustRead(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	require.NoError(t, err)
	return string(b)
}
