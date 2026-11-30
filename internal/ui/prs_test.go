package ui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/vyrwu/atelier/internal/core"
)

// The spinner ticks only while something is in flight. A view that keeps
// ticking on idle burns a redraw every 100ms in a popup that is usually just
// sitting there.
func TestSpinnerStopsWhenNothingIsLoading(t *testing.T) {
	m := Model{spin: spinner.New(), wt: map[string][]core.Worktree{}}
	if _, cmd := m.Update(spinner.TickMsg{}); cmd != nil {
		t.Error("idle view kept the spinner ticking")
	}
	m.wtLoading = true
	if _, cmd := m.Update(spinner.TickMsg{}); cmd == nil {
		t.Error("spinner stopped while freshness was in flight")
	}
}

// Worktree rows are drawn from what the filesystem already gave us; nothing
// shells out on the path that builds the model.
func TestWorktreesListedWithoutFreshness(t *testing.T) {
	ws := &core.Workspace{Slug: "s", Session: "s"}
	m := Model{curWS: ws, wt: map[string][]core.Worktree{"s": {
		{Repo: "o/r", Branch: "old", Path: "/tmp/a", Created: time.Now().Add(-time.Hour)},
		{Repo: "o/r", Branch: "new", Path: "/tmp/b", Created: time.Now()},
	}}}
	m.listWorktrees()

	if len(m.wtEntries) != 2 {
		t.Fatalf("entries = %d, want 2", len(m.wtEntries))
	}
	if m.wtEntries[0].wt.Branch != "new" {
		t.Errorf("order = %q first, want newest", m.wtEntries[0].wt.Branch)
	}
	for _, e := range m.wtEntries {
		if e.okFresh {
			t.Errorf("%q claims freshness before it was computed", e.wt.Branch)
		}
	}
}

// A sweep that lands after the overlay moved to another space is dropped rather
// than painted onto the wrong rows.
func TestFreshnessAppliesToTheRightSpace(t *testing.T) {
	ws := &core.Workspace{Slug: "s", Session: "s"}
	m := Model{curWS: ws, wt: map[string][]core.Worktree{"s": {{Repo: "o/r", Branch: "b", Path: "/tmp/a"}}}}
	m.listWorktrees()

	m.applyFreshness(wtFreshMsg{slug: "other", fresh: map[string]wtFresh{"/tmp/a": {ahead: 9, ok: true}}})
	if m.wtEntries[0].okFresh {
		t.Error("applied another space's sweep")
	}
	m.applyFreshness(wtFreshMsg{slug: "s", fresh: map[string]wtFresh{"/tmp/a": {ahead: 3, behind: 1, ok: true}}})
	e := m.wtEntries[0]
	if !e.okFresh || e.ahead != 3 || e.behind != 1 {
		t.Errorf("entry = %+v, want 3 ahead / 1 behind", e)
	}
}

// M-h from inside an overlay: the popup owns the keyboard while it is open, so
// the tmux binding never sees the key — the overlay has to make the move
// itself, or M-h is simply dead wherever you actually are.
func TestOverlayHandlesGoHome(t *testing.T) {
	m := Model{screen: scrActive, filter: textinput.New(), wt: map[string][]core.Worktree{}}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}, Alt: true})
	// With no tmux to switch (as here), it surfaces why; with one, it quits the
	// overlay. Silence on both counts is the bug: an unhandled key.
	if cmd == nil && next.(Model).err == "" {
		t.Fatal("M-h did nothing and said nothing")
	}
	// Either way it leaves the overlay rather than navigating inside it.
	if s := next.(Model).screen; s != scrActive {
		t.Errorf("screen changed to %v; M-h should close the overlay, not navigate it", s)
	}
}

// The worktree spinner rises only when a sweep will run. With no worktrees no
// result ever arrives to lower it, and "checking branches…" spun forever.
func TestWorktreeSpinnerOnlyWhenASweepRuns(t *testing.T) {
	empty := Model{screen: scrActive, curWS: &core.Workspace{Slug: "s", Session: "s"},
		filter: textinput.New(), wt: map[string][]core.Worktree{}}
	next, _ := empty.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}, Alt: true})
	if next.(Model).wtLoading {
		t.Error("spinner raised for a space with no worktrees — nothing will lower it")
	}

	withOne := empty
	withOne.wt = map[string][]core.Worktree{"s": {{Repo: "r", Branch: "b", Path: t.TempDir()}}}
	withOne.listWorktrees()
	next, cmd := withOne.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}, Alt: true})
	if !next.(Model).wtLoading || cmd == nil {
		t.Error("a space with worktrees should show the sweep in flight")
	}
}

// A PR the agent registers while a refresh is in flight is not in that
// refresh's result. Landing it must not erase the registration from disk.
// The overlay never queries GitHub: the status job keeps the cache fresh, and
// the overlay re-reads it every second. A PR with a state change in flight
// keeps its optimistic state until that change lands.
func TestCacheTickAppliesTheCache(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "s", Session: "s", PRs: []core.PR{
			{Repo: "o/r", Number: 1, State: core.PROpen, CI: core.CIPass},
			{Repo: "o/r", Number: 2, State: core.PROpen},
			{Repo: "o/r", Number: 3, State: core.PROpen},
		}})
	}); err != nil {
		t.Fatal(err)
	}
	m := Model{all: []core.Workspace{{Slug: "s", Session: "s", PRs: []core.PR{
		{Repo: "o/r", Number: 1, State: core.PROpen, CI: core.CIPending},
		{Repo: "o/r", Number: 2, State: core.PRClosed}, // M-c in flight
	}}}, prPending: map[string]bool{prKey("o/r", 2): true}, filter: textinput.New(), wt: map[string][]core.Worktree{}}
	m.curWS = &m.all[0]

	next, cmd := m.Update(cacheTickMsg{})
	if cmd == nil {
		t.Error("the tick did not re-arm")
	}
	got := map[int]core.PR{}
	for _, pr := range next.(Model).curWS.PRs {
		got[pr.Number] = pr
	}
	if got[1].CI != core.CIPass {
		t.Errorf("#1 not refreshed from the cache: %+v", got[1])
	}
	if got[2].State != core.PRClosed {
		t.Errorf("#2 lost its in-flight state: %+v", got[2])
	}
	if _, ok := got[3]; !ok {
		t.Error("#3, new in the cache, not shown")
	}
}

// The cache can reorder the list under the cursor — a new PR, a state change.
// The selection follows the PR, not the row, so M-c never lands on a neighbour.
func TestCacheTickKeepsTheSelection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	old := time.Now().Add(-time.Hour)
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "s", Session: "s", PRs: []core.PR{
			{Repo: "o/r", Number: 7, State: core.PROpen, CreatedAt: old},
			{Repo: "o/r", Number: 9, State: core.PROpen, CreatedAt: time.Now()}, // new, sorts first
		}})
	}); err != nil {
		t.Fatal(err)
	}
	m := Model{screen: scrPRs, all: []core.Workspace{{Slug: "s", Session: "s", PRs: []core.PR{
		{Repo: "o/r", Number: 7, State: core.PROpen, CreatedAt: old},
	}}}, prPending: map[string]bool{}, filter: textinput.New(), wt: map[string][]core.Worktree{}}
	m.curWS = &m.all[0]

	next, _ := m.Update(cacheTickMsg{})
	got := next.(Model)
	if flat := got.flatPRs(); got.prSel >= len(flat) || flat[got.prSel].Number != 7 {
		t.Errorf("selection moved off #7: prSel=%d over %+v", got.prSel, flat)
	}
}

// A state change's result is saved to the cache, so the next tick shows it.
func TestSavePRWritesTheCache(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "s", PRs: []core.PR{{Repo: "o/r", Number: 1, State: core.PROpen}}})
	}); err != nil {
		t.Fatal(err)
	}
	if err := savePR("s", core.PR{Repo: "o/r", Number: 1, State: core.PRClosed}); err != nil {
		t.Fatal(err)
	}
	if got := core.Load().Find("s").PRs[0].State; got != core.PRClosed {
		t.Errorf("state on disk = %q, want closed", got)
	}
}

// prsModel is the PR view of one space, saved to a scratch state file so M-A
// has a space to save its choice on.
func prsModel(t *testing.T, prs ...core.PR) Model {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "s", Session: "s", PRs: prs})
	}); err != nil {
		t.Fatal(err)
	}
	m := Model{w: 120, h: 40, screen: scrPRs, all: []core.Workspace{{Slug: "s", Session: "s", PRs: prs}},
		prPending: map[string]bool{}, filter: textinput.New(), wt: map[string][]core.Worktree{}}
	m.curWS = &m.all[0]
	return m
}

func listed(m Model) []int {
	var nums []int
	for _, p := range m.flatPRs() {
		nums = append(nums, p.Number)
	}
	return nums
}

var keyActive = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}, Alt: true}

// M-A lists only what is still open or in draft. A repo left with nothing to
// list drops out, while a listed repo's header still counts what is hidden.
func TestActiveHidesFinishedPRs(t *testing.T) {
	gone := prState(4, core.PRMerged, 1)
	gone.Repo = "o/all-merged"
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PRMerged, 20),
		prState(3, core.PRClosed, 30), prState(5, core.PRDraft, 40), gone)

	if got := listed(m); len(got) != 5 {
		t.Fatalf("all PRs listed = %v, want 5", got)
	}
	next, _ := m.Update(keyActive) // through the router, as the key arrives
	m = next.(Model)
	if got := listed(m); !reflect.DeepEqual(got, []int{1, 5}) {
		t.Errorf("active listed = %v, want [1 5]", got)
	}
	groups := m.visiblePRs()
	if len(groups) != 1 {
		t.Fatalf("active sections = %d, want only the repo with open PRs", len(groups))
	}
	head := m.renderRepoHeader(groups[0])
	for _, want := range []string{"1" + iconPROpen, "1" + iconPRDraft, "1" + iconPRMerged, "1" + iconPRClosed} {
		if !strings.Contains(ansiRe.ReplaceAllString(head, ""), want) {
			t.Errorf("header %q lacks %q", head, want)
		}
	}

	next, _ = m.updatePRs(keyActive)
	if got := listed(next.(Model)); len(got) != 5 {
		t.Errorf("M-A again listed %v, want all 5 back", got)
	}
}

// M-A is the space's choice: saved, so the PR view opens the same way next
// time, and only for that space. A space that never chose lists every PR.
func TestActiveIsSavedPerSpace(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PRMerged, 20))
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "other", Session: "other"})
	}); err != nil {
		t.Fatal(err)
	}
	if m.curWS.PRsActive {
		t.Fatal("a new space lists only active PRs; want all")
	}
	next, _ := m.updatePRs(keyActive)
	if st := core.Load(); !st.Find("s").PRsActive || st.Find("other").PRsActive {
		t.Errorf("after M-A: s=%v other=%v, want only s active", st.Find("s").PRsActive, st.Find("other").PRsActive)
	}
	next, _ = next.(Model).updatePRs(keyActive)
	if core.Load().Find("s").PRsActive || next.(Model).curWS.PRsActive {
		t.Error("M-A again: still active, want all saved")
	}
}

// A space deleted since the overlay opened gets an error, not a choice saved
// for nothing, and its list is left as it was.
func TestActiveOnAMissingSpace(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PRMerged, 20))
	if err := core.Update(func(s *core.State) { s.Workspaces = nil }); err != nil {
		t.Fatal(err)
	}
	next, _ := m.updatePRs(keyActive)
	got := next.(Model)
	if !strings.Contains(got.err, "no longer exists") || got.curWS.PRsActive {
		t.Errorf("err=%q PRsActive=%v, want the error and the list unchanged", got.err, got.curWS.PRsActive)
	}
}

// Toggling keeps the cursor on its PR, even when hidden rows above it shift
// its index: here a merged base under an open tip.
func TestActiveKeepsTheSelection(t *testing.T) {
	base := pr(10, "a", "main", 20)
	base.State = core.PRMerged
	m := prsModel(t, base, pr(11, "b", "a", 10))
	m.prSel = 1
	if listed(m)[1] != 11 {
		t.Fatalf("setup: listed %v, want #11 second", listed(m))
	}

	next, _ := m.updatePRs(keyActive)
	m = next.(Model)
	if flat := m.flatPRs(); m.prSel != 0 || flat[0].Number != 11 {
		t.Errorf("active: prSel=%d over %v, want #11 at 0", m.prSel, listed(m))
	}
	next, _ = m.updatePRs(keyActive)
	if m = next.(Model); m.prSel != 1 {
		t.Errorf("all again: prSel=%d, want #11 back at 1", m.prSel)
	}
}

// A selected PR that M-A hides takes the cursor with it no further than the
// last row left, so an action never points past the end of the list.
func TestActiveClampsAHiddenSelection(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PROpen, 20), prState(3, core.PRClosed, 30))
	m.prSel = 2
	next, _ := m.updatePRs(keyActive)
	if m = next.(Model); m.prSel != 1 {
		t.Errorf("prSel = %d over %v, want the last row, 1", m.prSel, listed(m))
	}
}

// Closing the last row of the active list takes it off the list at once; the
// cursor moves up onto a row that is still there instead of pointing past the end.
func TestCloseInActiveViewKeepsACursor(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PROpen, 20))
	m.all[0].PRsActive = true
	m.prSel = 1

	next, cmd := m.updatePRs(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}, Alt: true})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("M-c fired no state change")
	}
	if got := listed(m); !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("listed %v after closing #2, want [1]", got)
	}
	if m.prSel != 0 {
		t.Errorf("prSel = %d, want 0", m.prSel)
	}
}

// The header's counts sit at the rows' right edge, and a long repo name is cut
// rather than wrapping the line.
func TestRepoHeaderFitsTheRow(t *testing.T) {
	for _, w := range []int{120, 40} {
		m := Model{w: w}
		g := prGroup{repo: "wawafertility/a-very-long-repository-name-indeed", prs: []core.PR{{State: core.PROpen}}}
		head := m.renderRepoHeader(g)
		if got := visibleWidth(head); got != m.rowWidth() {
			t.Errorf("w=%d: header width %d, want %d: %q", w, got, m.rowWidth(), head)
		}
		if !strings.HasSuffix(ansiRe.ReplaceAllString(head, ""), "1"+iconPROpen) {
			t.Errorf("w=%d: counts not at the right edge: %q", w, head)
		}
	}
	if got := (Model{w: 120}).renderRepoHeader(prGroup{repo: "o/r"}); ansiRe.ReplaceAllString(got, "") != "o/r" {
		t.Errorf("no PRs: header = %q, want the bare repo", got)
	}
}

// M-A belongs to the PR view. Anywhere else it is swallowed, or a filter
// would take it as an "A".
func TestActiveKeyIsSwallowedOffThePRView(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10))
	m.screen = scrActive
	m.filter.Focus()
	next, _ := m.Update(keyActive)
	got := next.(Model)
	if got.filter.Value() != "" || got.curWS.PRsActive {
		t.Errorf("M-A in Spaces: filter=%q PRsActive=%v, want it swallowed", got.filter.Value(), got.curWS.PRsActive)
	}
}

// Active mode blames itself for an empty list only when showing finished PRs
// would fill it — not when the filter matches nothing at all.
func TestActiveEmptyStateNamesTheCause(t *testing.T) {
	m := prsModel(t, prState(1, core.PRMerged, 10))
	m.all[0].PRsActive = true
	if v := ansiRe.ReplaceAllString(m.viewPRs(), ""); !strings.Contains(v, "M-A shows merged") {
		t.Errorf("only merged PRs: want the M-A hint, got %q", v)
	}
	m.filter.SetValue("zzz")
	if v := ansiRe.ReplaceAllString(m.viewPRs(), ""); strings.Contains(v, "M-A shows merged") {
		t.Errorf("filter matching nothing: blamed active mode: %q", v)
	}
}

// The all │ active switch never wraps the title line: a wrapped line is one
// listHeight doesn't count, and the frame's top border falls off the popup.
// The space's title gives way, and the switch keeps the rows' right edge.
func TestActiveTitleStaysOneLine(t *testing.T) {
	// A full list, so a wrapped title line has no spare row to take.
	var prs []core.PR
	for i := 1; i <= 40; i++ {
		prs = append(prs, prState(i, core.PROpen, i))
	}
	m := prsModel(t, prs...)
	m.w, m.h, m.all[0].PRsActive = 64, 30, true
	// Wide characters take two cells each, and an emoji's variation selector
	// widens it in lipgloss's count: a cut by runes would still wrap.
	for _, title := range []string{
		"a space title long enough to run past the popup edge easily",
		"日本語のとても長いスペースのタイトルがここにあります日本語",
		strings.Repeat("⚠️ fix ", 20),
	} {
		m.all[0].Title = title
		head, _, _ := strings.Cut(m.viewPRs(), "\n")
		if got := lipgloss.Width(head); got > m.w-4 {
			t.Errorf("title line is %d cells, wider than the %d-cell content: %q", got, m.w-4, head)
		}
		if !strings.HasSuffix(head, "all │ active") || lipgloss.Width(head) != m.rowWidth() {
			t.Errorf("switch not at the rows' right edge (%d cells): %q", m.rowWidth(), head)
		}
		if got := lipgloss.Height(m.View()); got != m.h {
			t.Errorf("View is %d lines, want the popup's %d", got, m.h)
		}
	}
}
