package djmanager

import (
	"testing"
	"time"

	"github.com/riza/kast/internal/db"
	"github.com/riza/kast/internal/library"
	"github.com/riza/kast/internal/mount"
	"github.com/riza/kast/internal/playlist"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJingleSchedule_Days(t *testing.T) {
	d, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	m := minimalManager()
	m.mounts, err = mount.NewManager(d)
	require.NoError(t, err)
	m.playlists, err = playlist.NewManager(d)
	require.NoError(t, err)
	_, err = m.mounts.Create(mount.CreateRequest{Name: "/radio", SourcePassword: "password123"})
	require.NoError(t, err)
	spots, err := m.playlists.Create(playlist.CreateRequest{Name: "spots", TrackPaths: []string{"v.mp3", "spot.mp3"}})
	require.NoError(t, err)
	vinhetas, err := m.playlists.Create(playlist.CreateRequest{Name: "vinhetas", TrackPaths: []string{"v.mp3"}})
	require.NoError(t, err)
	byPath := map[string]*library.Track{"v.mp3": {ID: "v", Path: "v.mp3"}, "spot.mp3": {ID: "spot", Path: "spot.mp3"}}

	monday := 1 << time.Monday
	rule := mount.JingleConfigUpdate{
		PlaylistID: spots.ID, EveryTracks: 4, Days: &monday, Timezone: "America/Sao_Paulo",
		OffPlaylistID: vinhetas.ID, OffEveryTracks: 3, OffEveryMinutes: 20,
	}
	require.NoError(t, m.mounts.UpdateJingleConfig("/radio", rule))
	sunday := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC) // 23:00 in Brasília

	s := m.JingleSchedule("/radio", byPath)
	off, on := s.At(sunday), s.At(sunday.Add(2*time.Hour))
	require.Len(t, off.Tracks, 1)
	assert.Equal(t, 3, off.EveryTracks)
	assert.Equal(t, 20, off.EveryMinutes)
	require.Len(t, on.Tracks, 2)
	assert.Equal(t, 4, on.EveryTracks)

	// Without an off rule, the other days have no jingles.
	rule.OffPlaylistID = ""
	require.NoError(t, m.mounts.UpdateJingleConfig("/radio", rule))
	assert.False(t, m.JingleSchedule("/radio", byPath).At(sunday).Enabled())

	// No days: every day.
	every := 0
	rule.Days = &every
	require.NoError(t, m.mounts.UpdateJingleConfig("/radio", rule))
	assert.True(t, m.JingleSchedule("/radio", byPath).At(sunday).Enabled())

	// A period alone also brings back the off rule.
	rule.OffPlaylistID, rule.Until = vinhetas.ID, sunday.Unix()
	require.NoError(t, m.mounts.UpdateJingleConfig("/radio", rule))
	s = m.JingleSchedule("/radio", byPath)
	assert.Len(t, s.At(sunday.Add(-time.Second)).Tracks, 2)
	assert.Len(t, s.At(sunday).Tracks, 1)
}
