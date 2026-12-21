package handler

import (
	"strings"
	"testing"
	"time"

	"github.com/riza/kast/internal/autodj"
	"github.com/riza/kast/internal/library"
)

func tr(ids ...string) []*library.Track {
	out := make([]*library.Track, len(ids))
	for i, id := range ids {
		out[i] = &library.Track{ID: id}
	}
	return out
}

func ids(ts []*library.Track) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}

func assertIDs(t *testing.T, got []*library.Track, want ...string) {
	t.Helper()
	g := ids(got)
	if len(g) != len(want) {
		t.Fatalf("got %v, want %v", g, want)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Fatalf("got %v, want %v", g, want)
		}
	}
}

func TestPredictUpcoming_SequentialWraps(t *testing.T) {
	got := predictUpcoming(tr("a", "b", "c"), nil, tr("b", "a"), "b", false, 5)
	assertIDs(t, got, "c", "a", "b")
}

func TestPredictUpcoming_Limit(t *testing.T) {
	got := predictUpcoming(tr("a", "b", "c", "d"), nil, tr("a"), "a", false, 2)
	assertIDs(t, got, "b", "c")
}

func TestPredictUpcoming_QueueFirst(t *testing.T) {
	got := predictUpcoming(tr("a", "b", "c"), tr("x"), tr("a"), "a", false, 3)
	assertIDs(t, got, "x", "b", "c")
}

func TestPredictUpcoming_JingleOnAirUsesLastPlaylistTrack(t *testing.T) {
	// "j" is a jingle (not in the playlist); the cursor is still after "b".
	got := predictUpcoming(tr("a", "b", "c"), nil, tr("j", "b", "a"), "j", false, 2)
	assertIDs(t, got, "c", "a")
}

func TestPredictUpcoming_ShuffleStopsAtEndOfPass(t *testing.T) {
	got := predictUpcoming(tr("a", "b", "c"), nil, tr("b"), "b", true, 5)
	assertIDs(t, got, "c")
}

func TestPredictUpcoming_NoHistoryStartsAtTop(t *testing.T) {
	got := predictUpcoming(tr("a", "b"), nil, nil, "", false, 5)
	assertIDs(t, got, "a", "b")
}

func TestPredictUpcoming_ZeroLimit(t *testing.T) {
	if got := predictUpcoming(tr("a"), tr("x"), nil, "", false, 0); len(got) != 0 {
		t.Fatalf("expected empty, got %v", ids(got))
	}
}

func trd(ms int64, ids ...string) []*library.Track {
	out := tr(ids...)
	for _, t := range out {
		t.DurationMs = ms
	}
	return out
}

func TestPredictHorizon_WrapsUntilCovered(t *testing.T) {
	// 3 tracks of 100s, 450s wanted: 5 entries, wrapping the playlist.
	got := predictHorizon(trd(100_000, "a", "b", "c"), nil, tr("a"), "a", 450_000, 100)
	assertIDs(t, got, "b", "c", "a", "b", "c")
}

func TestPredictHorizon_QueueCounts(t *testing.T) {
	got := predictHorizon(trd(100_000, "a", "b"), trd(100_000, "x"), tr("a"), "a", 200_000, 100)
	assertIDs(t, got, "x", "b")
}

func TestPredictHorizon_ItemCapWithUnknownDurations(t *testing.T) {
	got := predictHorizon(tr("a", "b"), nil, nil, "", 86_400_000, 7)
	if len(got) != 7 {
		t.Fatalf("expected 7 entries, got %d", len(got))
	}
}

func TestPredictHorizon_AlreadyCovered(t *testing.T) {
	if got := predictHorizon(trd(100_000, "a"), nil, nil, "", 0, 100); len(got) != 0 {
		t.Fatalf("expected empty, got %v", ids(got))
	}
}

// ── Jingles ──────────────────────────────────────────────────────────────────

func dur(min int, ts ...*library.Track) []*library.Track {
	for _, t := range ts {
		t.DurationMs = int64(min) * 60_000
	}
	return ts
}

// planWithJingles runs plan the way the handler does: np is history[0],
// started at t0, and the next pick happens when it ends.
func planWithJingles(
	tracks, queue, history, pool []*library.Track,
	everyTracks, everyMinutes, limit int,
) []string {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	np := history[0]
	cfg := autodj.JingleConfig{Tracks: pool, EveryTracks: everyTracks, EveryMinutes: everyMinutes}
	cad := newJingleCadence(cfg, history, np, t0)
	at := t0.Add(time.Duration(np.DurationMs) * time.Millisecond)
	got := plan(tracks, queue, history, np.ID, oneCycle, cad, at,
		func(n int, _ int64) bool { return n >= limit })
	out := make([]string, len(got))
	for i, p := range got {
		out[i] = p.track.ID
		if p.jingle {
			out[i] = "J:" + out[i]
		}
	}
	return out
}

func assertStrings(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlan_JingleEveryTracks_NoJingleInHistory(t *testing.T) {
	pl := tr("a", "b", "c")
	pool := tr("j1", "j2")
	// b on air after a: two tracks since the session (re)started.
	got := planWithJingles(pl, nil, []*library.Track{pl[1], pl[0]}, pool, 2, 0, 10)
	assertStrings(t, got, "J:j1", "c", "a", "J:j2", "b")
}

func TestPlan_JingleEveryTracks_ContinuesFromLastJingle(t *testing.T) {
	pl := tr("a", "b", "c")
	pool := tr("j1", "j2")
	// a on air, one track after j2: one more track, then j1 (pool rotates).
	got := planWithJingles(pl, nil, []*library.Track{pl[0], pool[1], pl[2]}, pool, 2, 0, 10)
	assertStrings(t, got, "b", "J:j1", "c", "a", "J:j2")
}

func TestPlan_JingleEveryMinutes(t *testing.T) {
	pl := dur(4, tr("a", "b", "c")...)
	pool := dur(1, tr("j1", "j2")...)
	// j1 started 1 min before a; the 10 min mark passes during c.
	got := planWithJingles(pl, nil, []*library.Track{pl[0], pool[0]}, pool, 0, 10, 5)
	assertStrings(t, got, "b", "c", "J:j2", "a")
}

func TestPlan_JingleOnAir(t *testing.T) {
	pl := tr("a", "b", "c")
	pool := tr("j")
	got := planWithJingles(pl, nil, []*library.Track{pool[0], pl[0]}, pool, 2, 0, 10)
	assertStrings(t, got, "b", "c", "J:j", "a")
}

func TestPlan_QueueSkipsJingleCheck(t *testing.T) {
	pl := tr("a", "b", "c")
	pool := tr("j")
	// The cadence is already due, but a queued insert still goes first.
	got := planWithJingles(pl, tr("x"), []*library.Track{pl[0], pool[0]}, pool, 1, 0, 3)
	assertStrings(t, got, "x", "J:j", "b")
}

func TestPlan_LimitCountsJingles(t *testing.T) {
	pl := tr("a", "b", "c")
	pool := tr("j")
	// Every track: a has played since j, so j is due straight away.
	got := planWithJingles(pl, nil, []*library.Track{pl[0], pool[0]}, pool, 1, 0, 3)
	assertStrings(t, got, "J:j", "b", "J:j")
}

// A plan made before midnight follows the rule of each day.
func TestPlan_JingleRuleChangesAtMidnight(t *testing.T) {
	songs := dur(10, tr("a", "b", "c", "d", "e", "f", "g", "h")...)
	pool := dur(0, tr("v", "spot")...)
	both := autodj.JingleConfig{Tracks: pool, EveryTracks: 2}
	none := autodj.JingleConfig{}
	midnight := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	run := func(before, after autodj.JingleConfig) []string {
		t0 := midnight.Add(-45 * time.Minute) // "a" starts; b, c, d, e start before midnight
		history := songs[:1]
		rule := func(at time.Time) autodj.JingleConfig {
			if at.Before(midnight) {
				return before
			}
			return after
		}
		cad := newJingleCadence(rule(t0), history, history[0], t0)
		cad.rule = rule
		var out []string
		for _, p := range plan(songs, nil, history, "a", oneCycle, cad, t0.Add(10*time.Minute), func(n int, _ int64) bool { return n >= 9 }) {
			out = append(out, p.track.ID)
		}
		return out
	}
	assertStrings(t, run(both, none), "b", "v", "c", "d", "spot", "e", "f", "g", "h")
	assertStrings(t, run(none, both), "b", "c", "d", "e", "v", "f", "g", "spot", "h")
	// The other day keeps only the vinheta, at its own frequency.
	assertStrings(t, run(both, autodj.JingleConfig{Tracks: pool[:1], EveryTracks: 3}), "b", "v", "c", "d", "spot", "e", "f", "g", "v")
}

// With an alternate pool, announcements and jingles take turns, as in the player.
func TestPlan_JingleAlternate(t *testing.T) {
	songs := tr("a", "b", "c", "d", "e", "f", "g", "h")
	spot, jingles := tr("spot"), tr("j1", "j2", "j3")
	cfg := autodj.JingleConfig{Tracks: spot, Alternate: jingles, EveryTracks: 2}
	run := func(history, last []*library.Track) []string {
		cad := newJingleCadence(cfg, history, history[0], time.Now())
		cad.resume(last)
		return ids(trackList(plan(songs, nil, history, history[0].ID, oneCycle, cad, time.Now(), func(n int, _ int64) bool { return n >= 9 })))
	}
	assertStrings(t, run(songs[:1], nil), "b", "spot", "c", "d", "j1", "e", "f", "spot", "g")
	// The jingle before the spot is too old for the history, but the player knows it.
	afterSpot := []*library.Track{songs[0], spot[0]}
	assertStrings(t, run(afterSpot, []*library.Track{spot[0], jingles[1]}), "b", "j3", "c", "d", "spot", "e", "f", "j1", "g")
	assertStrings(t, run([]*library.Track{songs[0], jingles[0]}, []*library.Track{jingles[0], spot[0]}), "b", "spot", "c", "d", "j2", "e", "f", "spot", "g")
}
