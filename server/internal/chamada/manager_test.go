package chamada_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/riza/kast/internal/chamada"
	"github.com/riza/kast/internal/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newManager(t *testing.T) (*chamada.Manager, string) {
	t.Helper()
	d, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	dir := t.TempDir()
	m, err := chamada.NewManager(d, dir, []string{".mp3", ".wav"})
	require.NoError(t, err)
	return m, dir
}

func file(name, body string) *chamada.File {
	return &chamada.File{Name: name, Body: strings.NewReader(body)}
}

func TestCreate_StoresFileAndUsers(t *testing.T) {
	m, _ := newManager(t)
	c, err := m.Create("/radio", chamada.Input{
		Name: "  Abertura ", Enabled: true,
		Users: []string{"B@x.com", "a@x.com", "b@x.com ", ""},
	}, file("hello.mp3", "audio"))
	require.NoError(t, err)

	assert.Equal(t, "Abertura", c.Name)
	assert.Equal(t, []string{"a@x.com", "b@x.com"}, c.Users)
	assert.Equal(t, "hello.mp3", c.FileName)
	assert.EqualValues(t, 5, c.FileSize)
	data, err := os.ReadFile(m.FilePath(c))
	require.NoError(t, err)
	assert.Equal(t, "audio", string(data))

	got, err := m.Get(c.ID)
	require.NoError(t, err)
	assert.Equal(t, c.Users, got.Users)
	assert.Equal(t, m.FilePath(c), m.FilePath(got))
}

func TestCreate_Validation(t *testing.T) {
	m, dir := newManager(t)
	_, err := m.Create("/radio", chamada.Input{Name: ""}, file("a.mp3", "x"))
	assert.ErrorIs(t, err, chamada.ErrInvalid)
	_, err = m.Create("/radio", chamada.Input{Name: "x"}, nil)
	assert.ErrorIs(t, err, chamada.ErrInvalid)
	_, err = m.Create("/radio", chamada.Input{Name: "x"}, file("a.exe", "x"))
	assert.ErrorIs(t, err, chamada.ErrInvalid)
	_, err = m.Create("/radio", chamada.Input{Name: "x"}, file("a.mp3", ""))
	assert.ErrorIs(t, err, chamada.ErrInvalid)
	_, err = m.Create("/radio", chamada.Input{Name: "x", Users: []string{"nope"}}, file("a.mp3", "x"))
	assert.ErrorIs(t, err, chamada.ErrInvalid)

	entries, _ := os.ReadDir(dir)
	assert.Empty(t, entries, "failed uploads must not leave files behind")
}

func TestUpdate_ReplacesFileAndUsers(t *testing.T) {
	m, dir := newManager(t)
	c, err := m.Create("/radio", chamada.Input{Name: "x", Enabled: true, Users: []string{"a@x.com"}}, file("a.mp3", "one"))
	require.NoError(t, err)
	oldPath := m.FilePath(c)

	// No file: keeps the current one.
	c2, err := m.Update(c.ID, chamada.Input{Name: "y", Enabled: false, Users: []string{"b@x.com"}}, nil)
	require.NoError(t, err)
	assert.Equal(t, "y", c2.Name)
	assert.False(t, c2.Enabled)
	assert.Equal(t, []string{"b@x.com"}, c2.Users)
	assert.Equal(t, oldPath, m.FilePath(c2))

	c3, err := m.Update(c.ID, chamada.Input{Name: "y", Users: []string{"b@x.com"}}, file("new.wav", "two"))
	require.NoError(t, err)
	assert.Equal(t, "new.wav", c3.FileName)
	_, err = os.Stat(oldPath)
	assert.True(t, os.IsNotExist(err), "old file removed")
	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 1)
	assert.Equal(t, filepath.Base(m.FilePath(c3)), entries[0].Name())

	_, err = m.Update("missing", chamada.Input{Name: "z"}, nil)
	assert.ErrorIs(t, err, chamada.ErrNotFound)
}

func TestForUser_OnlyEnabledAndAssigned(t *testing.T) {
	m, _ := newManager(t)
	a, _ := m.Create("/one", chamada.Input{Name: "A", Enabled: true, Users: []string{"u@x.com"}}, file("a.mp3", "1"))
	_, _ = m.Create("/one", chamada.Input{Name: "B", Enabled: false, Users: []string{"u@x.com"}}, file("b.mp3", "1"))
	_, _ = m.Create("/one", chamada.Input{Name: "C", Enabled: true, Users: []string{"other@x.com"}}, file("c.mp3", "1"))
	d, _ := m.Create("/two", chamada.Input{Name: "D", Enabled: true, Users: []string{"u@x.com", "other@x.com"}}, file("d.mp3", "1"))

	got, err := m.ForUser(" U@X.com ")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, a.ID, got[0].ID)
	assert.Equal(t, d.ID, got[1].ID)
	assert.Equal(t, []string{"other@x.com", "u@x.com"}, got[1].Users)

	none, err := m.ForUser("nobody@x.com")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestDeleteAndDeleteMount(t *testing.T) {
	m, dir := newManager(t)
	a, _ := m.Create("/one", chamada.Input{Name: "A", Users: []string{"u@x.com"}}, file("a.mp3", "1"))
	_, _ = m.Create("/one", chamada.Input{Name: "B"}, file("b.mp3", "1"))
	_, _ = m.Create("/two", chamada.Input{Name: "C"}, file("c.mp3", "1"))

	require.NoError(t, m.Delete(a.ID))
	assert.ErrorIs(t, m.Delete(a.ID), chamada.ErrNotFound)
	got, _ := m.ForUser("u@x.com")
	assert.Empty(t, got)

	require.NoError(t, m.DeleteMount("/one"))
	one, _ := m.List("/one")
	two, _ := m.List("/two")
	assert.Empty(t, one)
	assert.Len(t, two, 1)
	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 1)
}
