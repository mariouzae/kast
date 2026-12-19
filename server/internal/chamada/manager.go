// Package chamada manages "Chamadas": audio announcements that belong to a
// mount and are assigned to one or more mobile-app users (identified by their
// Firebase e-mail). The mobile app fetches the Chamadas assigned to its user
// and downloads each audio file to play it.
package chamada

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotFound is returned when a Chamada ID does not exist.
	ErrNotFound = errors.New("chamada not found")
	// ErrInvalid wraps validation failures; its message is safe to show users.
	ErrInvalid = errors.New("invalid chamada")
)

// Chamada is one announcement. Users holds the assigned app users' e-mails.
type Chamada struct {
	ID        string    `json:"id"`
	Mount     string    `json:"mount"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	Users     []string  `json:"users"`
	FileName  string    `json:"file_name"` // original upload name
	FileSize  int64     `json:"file_size"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	stored string // file name inside the manager's directory
}

// Input carries the editable fields of a Chamada.
type Input struct {
	Name    string
	Enabled bool
	Users   []string
}

// File is an uploaded audio file.
type File struct {
	Name string // original file name, used for its extension and display
	Body io.Reader
}

// Manager stores Chamadas in SQLite and their audio files in dir.
type Manager struct {
	db   *sql.DB
	dir  string
	exts map[string]bool
}

// NewManager returns a Manager that keeps audio files in dir (created if
// missing) and accepts uploads with the given extensions (e.g. ".mp3").
func NewManager(db *sql.DB, dir string, audioExts []string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("chamada: create dir: %w", err)
	}
	exts := make(map[string]bool, len(audioExts))
	for _, e := range audioExts {
		exts[strings.ToLower(e)] = true
	}
	return &Manager{db: db, dir: dir, exts: exts}, nil
}

// FilePath returns the on-disk path of c's audio file.
func (m *Manager) FilePath(c *Chamada) string { return filepath.Join(m.dir, c.stored) }

const selectCols = `id, mount, name, enabled, file_name, file_stored, file_size, created_at, updated_at`

// List returns the Chamadas of a mount, ordered by name.
func (m *Manager) List(mount string) ([]*Chamada, error) {
	return m.query(`SELECT `+selectCols+` FROM chamadas WHERE mount = ? ORDER BY name COLLATE NOCASE`, mount)
}

// ForUser returns the enabled Chamadas assigned to email, on any mount.
func (m *Manager) ForUser(email string) ([]*Chamada, error) {
	return m.query(`SELECT `+selectCols+` FROM chamadas
		WHERE enabled = 1 AND id IN (SELECT chamada_id FROM chamada_users WHERE email = ?)
		ORDER BY mount, name COLLATE NOCASE`, normalizeEmail(email))
}

// Get returns one Chamada.
func (m *Manager) Get(id string) (*Chamada, error) {
	list, err := m.query(`SELECT `+selectCols+` FROM chamadas WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return list[0], nil
}

// Create stores a new Chamada on mount. The audio file is required.
func (m *Manager) Create(mount string, in Input, f *File) (*Chamada, error) {
	in, err := m.validate(in)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, fmt.Errorf("%w: an audio file is required", ErrInvalid)
	}
	now := time.Now().UTC()
	c := &Chamada{
		ID: uuid.NewString(), Mount: mount, Name: in.Name, Enabled: in.Enabled, Users: in.Users,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := m.saveFile(c, f); err != nil {
		return nil, err
	}
	if err := m.write(c, true); err != nil {
		m.removeFile(c.stored)
		return nil, err
	}
	return c, nil
}

// Update replaces the fields of an existing Chamada and, when f is not nil,
// its audio file.
func (m *Manager) Update(id string, in Input, f *File) (*Chamada, error) {
	in, err := m.validate(in)
	if err != nil {
		return nil, err
	}
	c, err := m.Get(id)
	if err != nil {
		return nil, err
	}
	oldStored := c.stored
	c.Name, c.Enabled, c.Users, c.UpdatedAt = in.Name, in.Enabled, in.Users, time.Now().UTC()
	if f != nil {
		if err := m.saveFile(c, f); err != nil {
			return nil, err
		}
	}
	if err := m.write(c, false); err != nil {
		if f != nil {
			m.removeFile(c.stored)
		}
		return nil, err
	}
	if f != nil && oldStored != c.stored {
		m.removeFile(oldStored)
	}
	return c, nil
}

// Delete removes a Chamada and its audio file.
func (m *Manager) Delete(id string) error {
	c, err := m.Get(id)
	if err != nil {
		return err
	}
	if _, err := m.db.Exec(`DELETE FROM chamadas WHERE id = ?`, id); err != nil {
		return fmt.Errorf("chamada: delete: %w", err)
	}
	m.removeFile(c.stored)
	return nil
}

// DeleteMount removes every Chamada of a mount (used when the mount is deleted).
func (m *Manager) DeleteMount(mount string) error {
	list, err := m.List(mount)
	if err != nil {
		return err
	}
	for _, c := range list {
		if err := m.Delete(c.ID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// ── internals ────────────────────────────────────────────────────────────────

func (m *Manager) validate(in Input) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, fmt.Errorf("%w: name is required", ErrInvalid)
	}
	if len(in.Name) > 200 {
		return in, fmt.Errorf("%w: name is too long", ErrInvalid)
	}
	seen := make(map[string]bool, len(in.Users))
	users := make([]string, 0, len(in.Users))
	for _, u := range in.Users {
		e := normalizeEmail(u)
		if e == "" || seen[e] {
			continue
		}
		if !strings.Contains(e, "@") || len(e) > 254 {
			return in, fmt.Errorf("%w: invalid e-mail %q", ErrInvalid, u)
		}
		seen[e] = true
		users = append(users, e)
	}
	sort.Strings(users)
	in.Users = users
	return in, nil
}

// saveFile writes f into the directory and sets c's file fields. The stored
// name is new on every upload, so a replaced file never clobbers the old one
// before the database row points at the new one.
func (m *Manager) saveFile(c *Chamada, f *File) error {
	name := filepath.Base(strings.ReplaceAll(f.Name, "\\", "/"))
	ext := strings.ToLower(filepath.Ext(name))
	if !m.exts[ext] {
		return fmt.Errorf("%w: unsupported audio format %q", ErrInvalid, ext)
	}
	tmp, err := os.CreateTemp(m.dir, ".upload-*")
	if err != nil {
		return fmt.Errorf("chamada: create file: %w", err)
	}
	size, err := io.Copy(tmp, f.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("chamada: write file: %w", err)
	}
	if size == 0 {
		os.Remove(tmp.Name())
		return fmt.Errorf("%w: the audio file is empty", ErrInvalid)
	}
	stored := c.ID + "-" + uuid.NewString()[:8] + ext
	if err := os.Rename(tmp.Name(), filepath.Join(m.dir, stored)); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("chamada: store file: %w", err)
	}
	c.FileName, c.FileSize, c.stored = name, size, stored
	return nil
}

func (m *Manager) removeFile(stored string) {
	if stored == "" {
		return
	}
	if err := os.Remove(filepath.Join(m.dir, stored)); err != nil && !os.IsNotExist(err) {
		slog.Warn("chamada: remove file", "file", stored, "err", err)
	}
}

func (m *Manager) write(c *Chamada, insert bool) error {
	tx, err := m.db.Begin()
	if err != nil {
		return fmt.Errorf("chamada: begin: %w", err)
	}
	defer tx.Rollback()
	enabled := 0
	if c.Enabled {
		enabled = 1
	}
	if insert {
		_, err = tx.Exec(`INSERT INTO chamadas (`+selectCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, c.Mount, c.Name, enabled, c.FileName, c.stored, c.FileSize,
			c.CreatedAt.Format(time.RFC3339), c.UpdatedAt.Format(time.RFC3339))
	} else {
		_, err = tx.Exec(`UPDATE chamadas SET name = ?, enabled = ?, file_name = ?, file_stored = ?, file_size = ?, updated_at = ? WHERE id = ?`,
			c.Name, enabled, c.FileName, c.stored, c.FileSize, c.UpdatedAt.Format(time.RFC3339), c.ID)
	}
	if err != nil {
		return fmt.Errorf("chamada: save: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM chamada_users WHERE chamada_id = ?`, c.ID); err != nil {
		return fmt.Errorf("chamada: save users: %w", err)
	}
	for _, e := range c.Users {
		if _, err := tx.Exec(`INSERT INTO chamada_users (chamada_id, email) VALUES (?, ?)`, c.ID, e); err != nil {
			return fmt.Errorf("chamada: save users: %w", err)
		}
	}
	return tx.Commit()
}

func (m *Manager) query(q string, args ...any) ([]*Chamada, error) {
	rows, err := m.db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("chamada: query: %w", err)
	}
	var out []*Chamada
	byID := map[string]*Chamada{}
	for rows.Next() {
		var c Chamada
		var enabled int
		var created, updated string
		if err := rows.Scan(&c.ID, &c.Mount, &c.Name, &enabled, &c.FileName, &c.stored, &c.FileSize, &created, &updated); err != nil {
			rows.Close()
			return nil, fmt.Errorf("chamada: scan: %w", err)
		}
		c.Enabled = enabled != 0
		c.CreatedAt, _ = time.Parse(time.RFC3339, created)
		c.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		c.Users = []string{}
		out = append(out, &c)
		byID[c.ID] = &c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return []*Chamada{}, nil
	}
	// Single connection (SQLite): the users query must run after rows is closed.
	ids := make([]any, 0, len(out))
	for _, c := range out {
		ids = append(ids, c.ID)
	}
	urows, err := m.db.Query(`SELECT chamada_id, email FROM chamada_users WHERE chamada_id IN (?`+
		strings.Repeat(", ?", len(ids)-1)+`) ORDER BY email`, ids...)
	if err != nil {
		return nil, fmt.Errorf("chamada: query users: %w", err)
	}
	defer urows.Close()
	for urows.Next() {
		var id, email string
		if err := urows.Scan(&id, &email); err != nil {
			return nil, fmt.Errorf("chamada: scan users: %w", err)
		}
		if c := byID[id]; c != nil {
			c.Users = append(c.Users, email)
		}
	}
	return out, urows.Err()
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }
