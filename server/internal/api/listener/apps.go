package listener

import (
	"net"
	"regexp"
	"sync"
	"time"

	"github.com/phuslu/iploc"
)

// AppEntry is a snapshot of one app installation reporting that it is playing a mount.
type AppEntry struct {
	InstallationID string    `json:"installation_id"`
	Mount          string    `json:"mount"`
	Platform       string    `json:"platform"`
	AppVersion     string    `json:"app_version"`
	User           string    `json:"user"`
	IP             string    `json:"ip"`
	CountryCode    string    `json:"country_code"`
	UserAgent      string    `json:"user_agent"`
	ConnectedAt    time.Time `json:"connected_at"`
	LastSeen       time.Time `json:"last_seen"`
}

// AppHeartbeat is what an app sends while it plays a mount.
type AppHeartbeat struct {
	InstallationID string
	Platform       string
	AppVersion     string
	User           string
	IP             string
	UserAgent      string
}

var installationIDRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)

// ValidInstallationID reports whether id is acceptable as an installation key.
func ValidInstallationID(id string) bool { return installationIDRe.MatchString(id) }

// AppTracker counts app installations playing each mount. Apps play from a
// local cache, so they never fetch HLS segments: they report themselves with a
// periodic heartbeat instead, and an installation counts once per mount until
// its heartbeats stop for longer than the TTL.
type AppTracker struct {
	mu      sync.Mutex
	entries map[string]map[string]*AppEntry // mount → installation id → entry
	ttl     time.Duration
	now     func() time.Time
}

// NewAppTracker returns an AppTracker whose entries expire after ttl without a heartbeat.
func NewAppTracker(ttl time.Duration) *AppTracker {
	return &AppTracker{entries: make(map[string]map[string]*AppEntry), ttl: ttl, now: time.Now}
}

// Touch records a heartbeat from an installation playing mount. An installation
// plays one mount at a time, so it is removed from any other mount it was on.
// Returns the mount's current app-listener count.
func (t *AppTracker) Touch(mount string, hb AppHeartbeat) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for m, byID := range t.entries {
		if m != mount {
			delete(byID, hb.InstallationID)
		}
	}
	if t.entries[mount] == nil {
		t.entries[mount] = make(map[string]*AppEntry)
	}
	e := t.entries[mount][hb.InstallationID]
	if e == nil || now.Sub(e.LastSeen) > t.ttl {
		e = &AppEntry{InstallationID: hb.InstallationID, Mount: mount, ConnectedAt: now}
		t.entries[mount][hb.InstallationID] = e
	}
	e.Platform, e.AppVersion, e.User = hb.Platform, hb.AppVersion, hb.User
	e.IP, e.UserAgent, e.LastSeen = hb.IP, hb.UserAgent, now
	t.expireLocked(now)
	return len(t.entries[mount])
}

// Remove drops an installation from mount (the app stopped playing) and
// returns the mount's remaining app-listener count.
func (t *AppTracker) Remove(mount, installationID string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.entries[mount], installationID)
	t.expireLocked(t.now())
	return len(t.entries[mount])
}

// Count returns the number of live installations on mount.
func (t *AppTracker) Count(mount string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.expireLocked(t.now())
	return len(t.entries[mount])
}

// Sweep expires stale entries and returns mount → current count.
func (t *AppTracker) Sweep() map[string]int {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.expireLocked(t.now())
	counts := make(map[string]int, len(t.entries))
	for m, byID := range t.entries {
		counts[m] = len(byID)
	}
	return counts
}

// All returns a copy of every live entry.
func (t *AppTracker) All() []AppEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.expireLocked(t.now())
	out := []AppEntry{}
	for _, byID := range t.entries {
		for _, e := range byID {
			c := *e
			if ip := net.ParseIP(e.IP); ip != nil {
				c.CountryCode = iploc.Country(ip)
			}
			out = append(out, c)
		}
	}
	return out
}

// expireLocked drops entries older than the TTL; t.mu must be held.
func (t *AppTracker) expireLocked(now time.Time) {
	cutoff := now.Add(-t.ttl)
	for m, byID := range t.entries {
		for id, e := range byID {
			if e.LastSeen.Before(cutoff) {
				delete(byID, id)
			}
		}
		if len(byID) == 0 {
			delete(t.entries, m)
		}
	}
}
