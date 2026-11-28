package listener

import (
	"testing"
	"time"
)

func TestAppTracker(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	tr := NewAppTracker(11 * time.Minute)
	tr.now = func() time.Time { return now }

	if n := tr.Touch("/radio", AppHeartbeat{InstallationID: "install-a"}); n != 1 {
		t.Fatalf("first touch = %d, want 1", n)
	}
	// Same installation again does not double-count.
	if n := tr.Touch("/radio", AppHeartbeat{InstallationID: "install-a"}); n != 1 {
		t.Fatalf("repeat touch = %d, want 1", n)
	}
	// A different installation on the same radio counts.
	if n := tr.Touch("/radio", AppHeartbeat{InstallationID: "install-b"}); n != 2 {
		t.Fatalf("second installation = %d, want 2", n)
	}
	// Switching mounts moves the installation.
	tr.Touch("/other", AppHeartbeat{InstallationID: "install-b"})
	if got := tr.Count("/radio"); got != 1 {
		t.Fatalf("after switch /radio = %d, want 1", got)
	}

	// install-a keeps beating every 5 min; install-b goes silent and expires.
	now = now.Add(6 * time.Minute)
	tr.Touch("/radio", AppHeartbeat{InstallationID: "install-a"})
	now = now.Add(6 * time.Minute)
	counts := tr.Sweep()
	if counts["/radio"] != 1 || counts["/other"] != 0 {
		t.Fatalf("sweep = %v, want /radio:1 /other:0", counts)
	}

	// ConnectedAt survives heartbeats.
	all := tr.All()
	if len(all) != 1 || !all[0].ConnectedAt.Equal(now.Add(-12*time.Minute)) {
		t.Fatalf("connected_at not kept across heartbeats: %+v", all)
	}

	if n := tr.Remove("/radio", "install-a"); n != 0 {
		t.Fatalf("after remove = %d, want 0", n)
	}
}

func TestValidInstallationID(t *testing.T) {
	for id, want := range map[string]bool{
		"3f2b9c1e-8a4d-4e7f-9b1a-0c2d3e4f5a6b": true,
		"short":                                false,
		"has space in it":                      false,
		"":                                     false,
	} {
		if got := ValidInstallationID(id); got != want {
			t.Errorf("ValidInstallationID(%q) = %v, want %v", id, got, want)
		}
	}
}
