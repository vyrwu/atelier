package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vyrwu/atelier/internal/core"
)

func writeStatus(t *testing.T, session, body string) {
	t.Helper()
	path := filepath.Join(core.CacheDir(), "agents", session)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Status is what the overlay glyph and the attention badge are drawn from.
func TestStatus(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	if got := Status("never-seen", false); got != core.StatusGone {
		t.Errorf("dead session = %q, want gone", got)
	}
	// A live session with no status file yet has simply not reported — idle, not
	// gone, or a just-created space would render as dead.
	if got := Status("never-seen", true); got != core.StatusIdle {
		t.Errorf("live session with no status file = %q, want idle", got)
	}

	writeStatus(t, "blocked-one", fmt.Sprintf("blocked\n%d\n", time.Now().Unix()))
	if got := Status("blocked-one", true); got != core.StatusBlocked {
		t.Errorf("blocked session = %q", got)
	}
	// A dead window wins over whatever the file last said.
	if got := Status("blocked-one", false); got != core.StatusGone {
		t.Errorf("dead session with a stored status = %q, want gone", got)
	}
}

// A turn that dies without its Stop hook (crash, kill, hang) would otherwise
// claim to be working forever. It settles to idle after workingStaleAfter, and
// the next tool event restores it.
func TestStatusStaleWorkingDecays(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	fresh := time.Now().Add(-workingStaleAfter / 2).Unix()
	writeStatus(t, "fresh", fmt.Sprintf("working\n%d\n", fresh))
	if got := Status("fresh", true); got != core.StatusWorking {
		t.Errorf("recent working = %q, want working", got)
	}

	stale := time.Now().Add(-workingStaleAfter - time.Minute).Unix()
	writeStatus(t, "stale", fmt.Sprintf("working\n%d\n", stale))
	if got := Status("stale", true); got != core.StatusIdle {
		t.Errorf("stale working = %q, want it decayed to idle", got)
	}

	// Only "working" decays — a blocked agent is waiting on the user for as long
	// as it takes, and must keep the badge lit.
	writeStatus(t, "old-blocked", fmt.Sprintf("blocked\n%d\n", stale))
	if got := Status("old-blocked", true); got != core.StatusBlocked {
		t.Errorf("old blocked = %q, want blocked", got)
	}
}

func TestReadStatusMalformed(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	writeStatus(t, "no-ts", "working\n")
	if st, ts := readStatus("no-ts"); st != core.StatusWorking || !ts.IsZero() {
		t.Errorf("no timestamp: (%q, %v)", st, ts)
	}
	// No parsable timestamp means no decay — better to trust the status than to
	// silently call a working agent idle.
	if got := Status("no-ts", true); got != core.StatusWorking {
		t.Errorf("working with no timestamp = %q, want working", got)
	}

	writeStatus(t, "junk-ts", "working\nnot-a-number\n")
	if st, ts := readStatus("junk-ts"); st != core.StatusWorking || !ts.IsZero() {
		t.Errorf("junk timestamp: (%q, %v)", st, ts)
	}

	writeStatus(t, "blank", "")
	if st, _ := readStatus("blank"); st != "" {
		t.Errorf("blank file = %q, want empty", st)
	}
}

func TestReportRoundTrip(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	reportLogged(t, "sess", to(core.StatusBlocked))
	st, ts := readStatus("sess")
	if st != core.StatusBlocked {
		t.Errorf("status = %q, want blocked", st)
	}
	if time.Since(ts) > time.Minute {
		t.Errorf("timestamp = %v, want ~now", ts)
	}
	if p := reportLogged(t, "sess", to(core.StatusIdle)); p != (pushed{core.StatusBlocked, core.StatusIdle}) {
		t.Errorf("overwrite pushed %+v, want blocked → idle", p)
	}
	if st, _ := readStatus("sess"); st != core.StatusIdle {
		t.Errorf("status after overwrite = %q, want idle", st)
	}
}

// pushed is what a report showed: the status recorded before and after it.
type pushed struct{ before, after core.AgentStatus }

func reportLogged(t *testing.T, session string, next func(core.AgentStatus) core.AgentStatus) pushed {
	t.Helper()
	var p pushed
	if err := report(session, next, func(b, a core.AgentStatus) { p = pushed{b, a} }); err != nil {
		t.Fatal(err)
	}
	return p
}

func to(st core.AgentStatus) func(core.AgentStatus) core.AgentStatus {
	return func(core.AgentStatus) core.AgentStatus { return st }
}

// The bar shows a status only when one is pushed, and it never decays on its
// own: a change is judged against the status recorded, not the one displayed.
// Judged against the decayed one, a Stop after a long turn read as idle → idle,
// pushed nothing, and left the bar on working for good.
func TestReportJudgesChangeByTheRecordedStatus(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	old := time.Now().Add(-workingStaleAfter - time.Minute).Unix()
	writeStatus(t, "long-turn", fmt.Sprintf("working\n%d\n", old))

	var prior core.AgentStatus
	p := reportLogged(t, "long-turn", func(st core.AgentStatus) core.AgentStatus { prior = st; return core.StatusIdle })
	if prior != core.StatusIdle {
		t.Errorf("a stale working reached next as %q, want idle", prior)
	}
	if p != (pushed{core.StatusWorking, core.StatusIdle}) {
		t.Errorf("pushed %+v, want working → idle", p)
	}

	// A stale working is settled even when the event leaves the status alone.
	writeStatus(t, "dead-turn", fmt.Sprintf("working\n%d\n", old))
	if p := reportLogged(t, "dead-turn", to("")); p != (pushed{core.StatusWorking, core.StatusIdle}) {
		t.Errorf("settling pushed %+v, want working → idle", p)
	}
	if st, _ := readStatus("dead-turn"); st != core.StatusIdle {
		t.Errorf("settled status = %q, want idle", st)
	}

	// A space that has never reported keeps no status file for a no-op, so
	// it does not count as touched (LastEvent).
	reportLogged(t, "silent", to(""))
	if !LastEvent("silent").IsZero() {
		t.Error("a no-op report created a status file")
	}

	// Nothing to record: nothing written, the same status shown.
	writeStatus(t, "quiet", fmt.Sprintf("blocked\n%d\n", old))
	if p := reportLogged(t, "quiet", to("")); p != (pushed{core.StatusBlocked, core.StatusBlocked}) {
		t.Errorf("a no-op pushed %+v", p)
	}
	if _, at := readStatus("quiet"); at.Unix() != old {
		t.Error("a no-op rewrote the status")
	}
}

// Hooks run as separate processes, and a background subagent's fire while the
// main agent's do. Every report must see the status the previous one left and
// push before the next one reads, or the bar is left on an older status than
// the file.
func TestReportSerialisesReporters(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var mu sync.Mutex
	var log []pushed
	var wg sync.WaitGroup
	for i := range 40 {
		st := core.StatusWorking
		if i%2 == 0 {
			st = core.StatusIdle
		}
		wg.Go(func() {
			err := report("busy", func(core.AgentStatus) core.AgentStatus {
				time.Sleep(time.Millisecond) // widen the window between read and write
				return st
			}, func(b, a core.AgentStatus) {
				mu.Lock()
				log = append(log, pushed{b, a})
				mu.Unlock()
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for i := 1; i < len(log); i++ {
		if log[i].before != log[i-1].after {
			t.Fatalf("report %d saw %q, but the one before it left %q", i, log[i].before, log[i-1].after)
		}
	}
	if st, _ := readStatus("busy"); st != log[len(log)-1].after {
		t.Errorf("file holds %q, last push showed %q", st, log[len(log)-1].after)
	}
}

func TestReportRejectsAnInvalidSession(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := report("../escape", to(core.StatusIdle), func(_, _ core.AgentStatus) {}); err == nil {
		t.Error("an invalid session name was recorded")
	}
}

func TestBlockedCount(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Now().Unix()
	writeStatus(t, "a", fmt.Sprintf("blocked\n%d\n", now))
	writeStatus(t, "b", fmt.Sprintf("working\n%d\n", now))
	writeStatus(t, "c", fmt.Sprintf("blocked\n%d\n", now))

	if got := BlockedCount([]string{"a", "b", "c", "never-seen"}); got != 2 {
		t.Errorf("BlockedCount = %d, want 2", got)
	}
	if got := BlockedCount(nil); got != 0 {
		t.Errorf("BlockedCount(nil) = %d, want 0", got)
	}
}

func TestSlowAttentionRecountQueuesOneFreshCount(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	finish := lockAttention()
	if finish == nil {
		t.Fatal("could not start the first recount")
	}
	// Hold the first count before publication while two more changes arrive.
	counts := make(chan int, 2)
	var wg sync.WaitGroup
	for _, session := range []string{"a", "b"} {
		writeStatus(t, session, "blocked\n")
		wg.Go(func() {
			unlock := lockAttention()
			if unlock == nil {
				counts <- -1
				return
			}
			defer unlock()
			counts <- BlockedCount([]string{"a", "b"})
		})
	}
	select {
	case got := <-counts:
		if got != -1 {
			t.Errorf("a second recount published %d before the first finished", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("both callers waited behind the slow recount")
	}
	finish()
	wg.Wait()
	if got := <-counts; got != 2 {
		t.Errorf("queued recount saw %d blocked spaces, want 2", got)
	}
}

// Only blocked draws attention; gone shows no marker at all (a dead space must
// not paint the status bar).
func TestStatusMarker(t *testing.T) {
	if got := StatusMarker(core.StatusGone); got != "" {
		t.Errorf("gone marker = %q, want empty", got)
	}
	for _, st := range []core.AgentStatus{core.StatusBlocked, core.StatusWorking, core.StatusIdle} {
		if StatusMarker(st) == "" {
			t.Errorf("%q has no marker", st)
		}
	}
	if !strings.Contains(StatusMarker(core.StatusBlocked), "●") {
		t.Error("blocked marker lost its attention glyph")
	}
}
