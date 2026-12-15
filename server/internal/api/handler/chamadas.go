package handler

import (
	"errors"
	"log/slog"
	"mime/multipart"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/riza/kast/internal/api/respond"
	"github.com/riza/kast/internal/chamada"
	"github.com/riza/kast/internal/firebaseauth"
	"github.com/riza/kast/internal/mount"
)

// Chamadas serves the dashboard's per-mount Chamadas CRUD (under /api) and the
// mobile app's read-only view of its own Chamadas (under /app).
type Chamadas struct {
	Manager  *chamada.Manager
	Mounts   *mount.Manager
	Verifier *firebaseauth.Verifier
}

// ── Dashboard (admin) ────────────────────────────────────────────────────────

// List godoc: GET /api/mounts/:name/chamadas
func (h *Chamadas) List(c *fiber.Ctx) error {
	name, ok := h.mount(c)
	if !ok {
		return errMountNotFound(c)
	}
	list, err := h.Manager.List(name)
	if err != nil {
		return respond.Error(c, fiber.StatusInternalServerError, "failed to list chamadas")
	}
	return respond.OK(c, list)
}

// Create godoc: POST /api/mounts/:name/chamadas (multipart: name, enabled,
// users (repeated), file)
func (h *Chamadas) Create(c *fiber.Ctx) error {
	name, ok := h.mount(c)
	if !ok {
		return errMountNotFound(c)
	}
	in, file, closeFile, err := parseChamadaForm(c)
	if err != nil {
		return respond.Error(c, fiber.StatusBadRequest, err.Error())
	}
	defer closeFile()
	ch, err := h.Manager.Create(name, in, file)
	if err != nil {
		return chamadaError(c, err)
	}
	return respond.Created(c, ch)
}

// Update godoc: PUT /api/mounts/:name/chamadas/:id (same form as Create; the
// file is optional and replaces the current one when given)
func (h *Chamadas) Update(c *fiber.Ctx) error {
	if h.owned(c) == nil {
		return errChamadaNotFound(c)
	}
	in, file, closeFile, err := parseChamadaForm(c)
	if err != nil {
		return respond.Error(c, fiber.StatusBadRequest, err.Error())
	}
	defer closeFile()
	ch, err := h.Manager.Update(c.Params("id"), in, file)
	if err != nil {
		return chamadaError(c, err)
	}
	return respond.OK(c, ch)
}

// Delete godoc: DELETE /api/mounts/:name/chamadas/:id
func (h *Chamadas) Delete(c *fiber.Ctx) error {
	if h.owned(c) == nil {
		return errChamadaNotFound(c)
	}
	if err := h.Manager.Delete(c.Params("id")); err != nil {
		return chamadaError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// File godoc: GET /api/mounts/:name/chamadas/:id/file — preview in the dashboard.
func (h *Chamadas) File(c *fiber.Ctx) error {
	ch := h.owned(c)
	if ch == nil {
		return errChamadaNotFound(c)
	}
	return h.sendFile(c, ch)
}

// ── Mobile app (Firebase ID token) ───────────────────────────────────────────

// AppAuth requires "Authorization: Bearer <Firebase ID token>" and stores the
// verified e-mail in c.Locals("app_email").
func (h *Chamadas) AppAuth(c *fiber.Ctx) error {
	if !h.Verifier.Configured() {
		return respond.Error(c, fiber.StatusServiceUnavailable, "Firebase is not configured on this server")
	}
	raw := strings.TrimSpace(c.Get("Authorization"))
	tok, ok := strings.CutPrefix(raw, "Bearer ")
	if !ok || strings.TrimSpace(tok) == "" {
		c.Set("WWW-Authenticate", `Bearer realm="kast-app"`)
		return respond.Error(c, fiber.StatusUnauthorized, "missing Firebase ID token")
	}
	t, err := h.Verifier.Verify(c.UserContext(), strings.TrimSpace(tok))
	if err != nil {
		slog.Debug("app auth: rejected token", "err", err, "ip", c.IP())
		c.Set("WWW-Authenticate", `Bearer realm="kast-app", error="invalid_token"`)
		return respond.Error(c, fiber.StatusUnauthorized, "invalid Firebase ID token")
	}
	c.Locals("app_email", t.Email)
	return c.Next()
}

// appChamada is what the mobile app sees: no assignment list, plus where to
// download the audio.
type appChamada struct {
	ID          string    `json:"id"`
	Mount       string    `json:"mount"`
	Name        string    `json:"name"`
	FileName    string    `json:"file_name"`
	FileSize    int64     `json:"file_size"`
	UpdatedAt   time.Time `json:"updated_at"`
	DownloadURL string    `json:"download_url"`
}

// AppList godoc: GET /app/chamadas — the caller's enabled Chamadas.
func (h *Chamadas) AppList(c *fiber.Ctx) error {
	email := c.Locals("app_email").(string)
	list, err := h.Manager.ForUser(email)
	if err != nil {
		return respond.Error(c, fiber.StatusInternalServerError, "failed to list chamadas")
	}
	base := c.BaseURL()
	out := make([]appChamada, 0, len(list))
	for _, ch := range list {
		out = append(out, appChamada{
			ID: ch.ID, Mount: ch.Mount, Name: ch.Name, FileName: ch.FileName, FileSize: ch.FileSize,
			UpdatedAt: ch.UpdatedAt, DownloadURL: base + "/app/chamadas/" + ch.ID + "/file",
		})
	}
	return respond.OK(c, fiber.Map{"email": email, "chamadas": out})
}

// AppFile godoc: GET /app/chamadas/:id/file — the audio, only for a caller the
// Chamada is assigned to, and only while it is enabled.
func (h *Chamadas) AppFile(c *fiber.Ctx) error {
	email := c.Locals("app_email").(string)
	ch, err := h.Manager.Get(c.Params("id"))
	if err != nil || !ch.Enabled || !contains(ch.Users, email) {
		// Same answer for "missing" and "not yours", so IDs can't be probed.
		return errChamadaNotFound(c)
	}
	return h.sendFile(c, ch)
}

// ── helpers ──────────────────────────────────────────────────────────────────

// mount resolves :name to an existing mount name ("/foo").
func (h *Chamadas) mount(c *fiber.Ctx) (string, bool) {
	name := "/" + c.Params("name")
	_, err := h.Mounts.Get(name)
	return name, err == nil
}

// owned returns the Chamada :id if it belongs to mount :name, else nil.
func (h *Chamadas) owned(c *fiber.Ctx) *chamada.Chamada {
	ch, err := h.Manager.Get(c.Params("id"))
	if err != nil || ch.Mount != "/"+c.Params("name") {
		return nil
	}
	return ch
}

func errMountNotFound(c *fiber.Ctx) error {
	return respond.Error(c, fiber.StatusNotFound, "mount not found")
}

func errChamadaNotFound(c *fiber.Ctx) error {
	return respond.Error(c, fiber.StatusNotFound, "chamada not found")
}

func (h *Chamadas) sendFile(c *fiber.Ctx, ch *chamada.Chamada) error {
	path := h.Manager.FilePath(ch)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		slog.Warn("chamada: file missing", "id", ch.ID, "path", path, "err", err)
		return respond.Error(c, fiber.StatusNotFound, "chamada file not found")
	}
	c.Set("Cache-Control", "private, no-cache")
	if c.Query("download") != "" {
		return c.Download(path, ch.FileName)
	}
	return c.SendFile(path, false)
}

// parseChamadaForm reads the multipart fields shared by Create and Update.
// The returned close func must be called once the file has been consumed.
func parseChamadaForm(c *fiber.Ctx) (chamada.Input, *chamada.File, func(), error) {
	noop := func() {}
	form, err := c.MultipartForm()
	if err != nil {
		return chamada.Input{}, nil, noop, errors.New("expected a multipart form")
	}
	in := chamada.Input{
		Name:    first(form.Value["name"]),
		Enabled: first(form.Value["enabled"]) != "false",
		Users:   form.Value["users"],
	}
	files := form.File["file"]
	if len(files) == 0 {
		return in, nil, noop, nil
	}
	if len(files) > 1 {
		return in, nil, noop, errors.New("only one file is allowed")
	}
	f, err := files[0].Open()
	if err != nil {
		return in, nil, noop, errors.New("failed to read the uploaded file")
	}
	return in, &chamada.File{Name: files[0].Filename, Body: f}, func() { closeQuietly(f) }, nil
}

func chamadaError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, chamada.ErrNotFound):
		return respond.Error(c, fiber.StatusNotFound, "chamada not found")
	case errors.Is(err, chamada.ErrInvalid):
		return respond.Error(c, fiber.StatusBadRequest, strings.TrimPrefix(err.Error(), chamada.ErrInvalid.Error()+": "))
	default:
		slog.Error("chamada", "err", err)
		return respond.Error(c, fiber.StatusInternalServerError, "failed to save chamada")
	}
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func closeQuietly(f multipart.File) { _ = f.Close() }
