package ui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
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
	if err := savePR(core.PR{Repo: "o/r", Number: 1, State: core.PRClosed}); err != nil {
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

var keyScope = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}, Alt: true}

// A space lists only what is still open or in draft until it asks for all
// (M-A). A repo with nothing to list drops out, while a listed repo's header
// still counts what is hidden.
func TestActiveIsTheDefault(t *testing.T) {
	gone := prState(4, core.PRMerged, 1)
	gone.Repo = "o/all-merged"
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PRMerged, 20),
		prState(3, core.PRClosed, 30), prState(5, core.PRDraft, 40), gone)

	if got := listed(m); !reflect.DeepEqual(got, []int{1, 5}) {
		t.Errorf("default listed = %v, want the active [1 5]", got)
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

	next, _ := m.Update(keyScope) // through the router, as the key arrives
	m = next.(Model)
	if got := listed(m); len(got) != 5 {
		t.Errorf("M-A listed %v, want all 5", got)
	}
	next, _ = m.updatePRs(keyScope)
	if got := listed(next.(Model)); !reflect.DeepEqual(got, []int{1, 5}) {
		t.Errorf("M-A again listed %v, want the active [1 5] back", got)
	}
}

// M-A is the space's choice: saved, so the PR view opens the same way next
// time, and only for that space.
func TestScopeIsSavedPerSpace(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PRMerged, 20))
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "other", Session: "other"})
	}); err != nil {
		t.Fatal(err)
	}
	m.err = "stale"
	next, _ := m.updatePRs(keyScope)
	if got := next.(Model).err; got != "" {
		t.Errorf("err = %q after a saved M-A, want it cleared", got)
	}
	if st := core.Load(); !st.Find("s").PRsAll || st.Find("other").PRsAll {
		t.Errorf("after M-A: s=%v other=%v, want only s listing all", st.Find("s").PRsAll, st.Find("other").PRsAll)
	}
	next, _ = next.(Model).updatePRs(keyScope)
	if core.Load().Find("s").PRsAll || next.(Model).curWS.PRsAll {
		t.Error("M-A again: still all, want active saved")
	}
}

// A space deleted since the overlay opened gets an error, not a choice saved
// for nothing, and its list is left as it was.
func TestScopeOnAMissingSpace(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PRMerged, 20))
	if err := core.Update(func(s *core.State) { s.Workspaces = nil }); err != nil {
		t.Fatal(err)
	}
	next, _ := m.updatePRs(keyScope)
	got := next.(Model)
	if !strings.Contains(got.err, "no longer exists") || got.curWS.PRsAll {
		t.Errorf("err=%q PRsAll=%v, want the error and the list unchanged", got.err, got.curWS.PRsAll)
	}
}

// Switching keeps the cursor on its PR, even when hidden rows above it shift
// its index: here a merged base under an open tip.
func TestScopeKeepsTheSelection(t *testing.T) {
	base := pr(10, "a", "main", 20)
	base.State = core.PRMerged
	m := prsModel(t, base, pr(11, "b", "a", 10))
	if got := listed(m); !reflect.DeepEqual(got, []int{11}) {
		t.Fatalf("setup: listed %v, want only #11", got)
	}

	next, _ := m.updatePRs(keyScope)
	m = next.(Model)
	if flat := m.flatPRs(); m.prSel != 1 || flat[1].Number != 11 {
		t.Errorf("all: prSel=%d over %v, want #11 at 1", m.prSel, listed(m))
	}
	next, _ = m.updatePRs(keyScope)
	if m = next.(Model); m.prSel != 0 {
		t.Errorf("active again: prSel=%d, want #11 back at 0", m.prSel)
	}
}

// A selected PR that M-A hides takes the cursor with it no further than the
// last row left, so an action never points past the end of the list.
func TestActiveClampsAHiddenSelection(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PROpen, 20), prState(3, core.PRClosed, 30))
	m.all[0].PRsAll = true
	m.prSel = 2
	next, _ := m.updatePRs(keyScope)
	if m = next.(Model); m.prSel != 1 {
		t.Errorf("prSel = %d over %v, want the last row, 1", m.prSel, listed(m))
	}
}

var (
	keyOpen  = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}, Alt: true}
	keyClose = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}, Alt: true}
)

// M-o and M-c keep the cursor on the PR they act on wherever it re-sorts to,
// so the next key acts on the same PR, never on one that slid into its row.
func TestActingOnAPRKeepsTheCursorOnIt(t *testing.T) {
	selected := func(m Model) int { return m.flatPRs()[m.prSel].Number }

	// Ready for review: the draft re-sorts among the open PRs, newest first.
	draft := prState(3, core.PRDraft, 5)
	m := prsModel(t, prState(1, core.PROpen, 30), prState(2, core.PROpen, 40), draft)
	m.prSel = 2
	next, cmd := m.updatePRs(keyOpen)
	if m = next.(Model); cmd == nil || selected(m) != 3 || !reflect.DeepEqual(listed(m), []int{3, 1, 2}) {
		t.Errorf("M-o: cursor on #%d over %v, want #3 at the top", selected(m), listed(m))
	}
	// GitHub's answer can re-sort it again; the cursor still follows.
	next, _ = m.Update(prMutatedMsg{repo: draft.Repo, number: 3, pr: draft})
	if m = next.(Model); selected(m) != 3 {
		t.Errorf("reconciled back to draft: cursor on #%d over %v, want #3", selected(m), listed(m))
	}

	// Closing in the full list sends the PR to the bottom, with the cursor.
	m = prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PROpen, 20), prState(3, core.PROpen, 30))
	m.all[0].PRsAll = true
	next, _ = m.updatePRs(keyClose)
	if m = next.(Model); selected(m) != 1 || !reflect.DeepEqual(listed(m), []int{2, 3, 1}) {
		t.Errorf("M-c in all: cursor on #%d over %v, want #1 at the bottom", selected(m), listed(m))
	}

	// Closing in the active view keeps the closed row under the cursor, its
	// change in flight, until the cursor moves on.
	m = prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PROpen, 20))
	m.prSel = 1
	next, _ = m.updatePRs(keyClose)
	if m = next.(Model); selected(m) != 2 || !reflect.DeepEqual(listed(m), []int{1, 2}) {
		t.Errorf("M-c in active: cursor on #%d over %v, want the closed #2 still under it", selected(m), listed(m))
	}
	next, _ = m.updatePRs(tea.KeyMsg{Type: tea.KeyUp})
	if m = next.(Model); selected(m) != 1 || !reflect.DeepEqual(listed(m), []int{1}) {
		t.Errorf("moved off: cursor on #%d over %v, want #1 alone", selected(m), listed(m))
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
	next, _ := m.Update(keyScope)
	got := next.(Model)
	if got.filter.Value() != "" || got.curWS.PRsAll {
		t.Errorf("M-A in Spaces: filter=%q PRsAll=%v, want it swallowed", got.filter.Value(), got.curWS.PRsAll)
	}
}

// Active mode blames itself for an empty list only when showing finished PRs
// would fill it — not when the filter matches nothing at all.
func TestActiveEmptyStateNamesTheCause(t *testing.T) {
	m := prsModel(t, prState(1, core.PRMerged, 10))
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
	m.w, m.h = 64, 30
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

// A PR that merges under the cursor stays listed there, merged, so M-c can't
// land on the neighbour that would slide into its row. Once the cursor moves
// off it, the active view lets it go and the cursor stays where it moved.
func TestMergeUnderTheCursorKeepsIt(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10), prState(2, core.PROpen, 20), prState(3, core.PROpen, 30))
	m.prSel = 1
	if err := core.Update(func(s *core.State) { s.Find("s").PRs[1].State = core.PRMerged }); err != nil {
		t.Fatal(err)
	}
	next, _ := m.Update(cacheTickMsg{})
	m = next.(Model)
	if flat := m.flatPRs(); m.prSel >= len(flat) || flat[m.prSel].Number != 2 {
		t.Fatalf("after the merge landed: prSel=%d over %v, want #2 still selected", m.prSel, listed(m))
	}
	next, cmd := m.updatePRs(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}, Alt: true})
	if cmd != nil || !strings.Contains(next.(Model).err, "merged") {
		t.Errorf("M-c on the merged row: cmd=%v err=%q, want the merged notice and nothing sent", cmd != nil, next.(Model).err)
	}
	// It stays through later ticks while the cursor is on it.
	next, _ = m.Update(cacheTickMsg{})
	m = next.(Model)
	if !m.lists(prKey("wawafertility/infrastructure", 2)) {
		t.Fatalf("a later tick dropped the merged #2 from under the cursor: %v", listed(m))
	}

	next, _ = m.updatePRs(tea.KeyMsg{Type: tea.KeyUp})
	m = next.(Model)
	if got := listed(m); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Errorf("after moving off: listed %v, want [1 3]", got)
	}
	if flat := m.flatPRs(); flat[m.prSel].Number != 3 {
		t.Errorf("cursor on #%d, want #3 where it moved", flat[m.prSel].Number)
	}
}

// keptModel is a PR view whose cursor sat on #2 when it merged: #1 and #2 in
// one repo, #3 in an older one, so the kept row has a row on either side.
func keptModel(t *testing.T) Model {
	t.Helper()
	third := prState(3, core.PROpen, 30)
	third.Repo = "o/older"
	m := prsModel(t, prState(1, core.PROpen, 5), prState(2, core.PROpen, 10), third)
	m.filter.Focus()
	m.prSel = 1
	if err := core.Update(func(s *core.State) { s.Find("s").PRs[1].State = core.PRMerged }); err != nil {
		t.Fatal(err)
	}
	next, _ := m.Update(cacheTickMsg{})
	m = next.(Model)
	if got := listed(m); !reflect.DeepEqual(got, []int{1, 2, 3}) || m.prSel != 1 {
		t.Fatalf("setup: listed %v prSel %d, want #2 kept at 1", got, m.prSel)
	}
	return m
}

// The kept row goes only when the cursor leaves it or the list is rebuilt —
// never on a key that does neither, which would slide a neighbour under M-c.
func TestKeptPRLeavesWithTheCursor(t *testing.T) {
	alt := func(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: true} }
	for name, k := range map[string]tea.KeyMsg{
		"left": {Type: tea.KeyLeft}, "tab": {Type: tea.KeyTab}, "pgdown": {Type: tea.KeyPgDown},
		"alt+d": alt('d'),
	} {
		m := keptModel(t)
		next, _ := m.Update(k)
		if got := next.(Model); got.selectedPR() != prKey("wawafertility/infrastructure", 2) {
			t.Errorf("%s: cursor on %q over %v, want the kept #2", name, got.selectedPR(), listed(got))
		}
	}

	leaves := map[string]func(Model) Model{
		"down": func(m Model) Model { n, _ := m.updatePRs(tea.KeyMsg{Type: tea.KeyDown}); return n.(Model) },
		"typing": func(m Model) Model {
			n, _ := m.updatePRs(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
			return n.(Model)
		},
		"esc": func(m Model) Model {
			m.filter.SetValue("pr")
			n, _ := m.updatePRs(tea.KeyMsg{Type: tea.KeyEsc})
			return n.(Model)
		},
		"M-A twice": func(m Model) Model {
			n, _ := m.updatePRs(keyScope)
			n, _ = n.(Model).updatePRs(keyScope)
			return n.(Model)
		},
		"M-p": func(m Model) Model { n, _ := m.Update(alt('p')); return n.(Model) },
	}
	for name, leave := range leaves {
		if got := leave(keptModel(t)); got.lists(prKey("wawafertility/infrastructure", 2)) {
			t.Errorf("%s: merged #2 still listed: %v", name, listed(got))
		}
	}
	// Leaving by a move holds the cursor on the row it moved to.
	m := leaves["down"](keptModel(t))
	if got := m.selectedPR(); got != prKey("o/older", 3) {
		t.Errorf("down: cursor on %q, want #3", got)
	}
}

// Reopening a kept closed PR keeps the cursor on it; if the reopen fails and
// it closes again, it is still the row under the cursor, not one left listed
// while the cursor is elsewhere.
func TestReopeningAKeptPRKeepsTheCursorOnIt(t *testing.T) {
	kept := prKey("wawafertility/infrastructure", 2)
	m := keptModel(t)
	if err := core.Update(func(s *core.State) { s.Find("s").PRs[1].State = core.PRClosed }); err != nil {
		t.Fatal(err)
	}
	next, _ := m.Update(cacheTickMsg{})
	next, cmd := next.(Model).updatePRs(keyOpen)
	m = next.(Model)
	if cmd == nil || m.selectedPR() != kept {
		t.Fatalf("M-o on the kept row: cmd=%v cursor on %q, want a reopen sent and #2 selected", cmd != nil, m.selectedPR())
	}
	// The reopen fails, and the next re-read puts it back to closed.
	next, _ = m.Update(prMutatedMsg{repo: "wawafertility/infrastructure", number: 2, err: errors.New("denied")})
	next, _ = next.(Model).Update(cacheTickMsg{})
	if m = next.(Model); m.selectedPR() != kept {
		t.Errorf("after a failed reopen: cursor on %q over %v, want #2", m.selectedPR(), listed(m))
	}
}

// The cursor's PR is read before a state change touches what is listed: a
// stale kept PR above the cursor that M-c releases must not shift the rows
// and hand the cursor to the neighbour below.
func TestActingReadsTheCursorBeforeTheListChanges(t *testing.T) {
	stale, newest := prState(1, core.PRMerged, 2), prState(4, core.PROpen, 1)
	stale.Repo, newest.Repo = "o/a", "o/a"
	m := prsModel(t, stale, newest, prState(2, core.PROpen, 10), prState(3, core.PROpen, 20))
	m.prKept = prKey("o/a", 1)
	m.prSel = 2
	if got := listed(m); !reflect.DeepEqual(got, []int{4, 1, 2, 3}) {
		t.Fatalf("setup: listed %v, want the stale #1 kept above #2", got)
	}
	next, _ := m.updatePRs(keyClose)
	if m = next.(Model); m.selectedPR() != prKey("wawafertility/infrastructure", 2) {
		t.Errorf("after M-c on #2: cursor on %q over %v, want #2", m.selectedPR(), listed(m))
	}
}

// A kept PR that leaves the cache (its worktree removed, say) is no longer
// kept: if it comes back, it is not listed while the cursor is elsewhere.
func TestKeptPRGoneFromTheCacheIsLetGo(t *testing.T) {
	m := keptModel(t)
	var gone core.PR
	if err := core.Update(func(s *core.State) {
		prs := s.Find("s").PRs
		gone = prs[1]
		s.Find("s").PRs = append(prs[:1:1], prs[2])
	}); err != nil {
		t.Fatal(err)
	}
	next, _ := m.Update(cacheTickMsg{})
	if m = next.(Model); m.prKept != "" {
		t.Errorf("#2 left the cache, still kept as %q", m.prKept)
	}
	if err := core.Update(func(s *core.State) { s.Find("s").PRs = append(s.Find("s").PRs, gone) }); err != nil {
		t.Fatal(err)
	}
	next, _ = m.Update(cacheTickMsg{})
	if m = next.(Model); m.lists(prKey("wawafertility/infrastructure", 2)) {
		t.Errorf("merged #2 back in the cache is listed away from the cursor (on %q): %v", m.selectedPR(), listed(m))
	}
}

var (
	keyRebase     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}, Alt: true}
	keyMerge      = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}, Alt: true}
	keyForceMerge = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}, Alt: true}
)

// M-m and M-M refuse PRs that cannot be merged in their current state, with a
// one-line hint; M-M still opens on an already-queued PR to bypass the queue.
func TestMergeKeyGuards(t *testing.T) {
	cases := []struct {
		name  string
		pr    core.PR
		key   tea.KeyMsg
		error string
	}{
		{"merged", prState(1, core.PRMerged, 10), keyMerge, "already merged"},
		{"closed", prState(2, core.PRClosed, 10), keyMerge, "closed"},
		{"draft", prState(3, core.PRDraft, 10), keyMerge, "draft"},
		{"force draft", prState(4, core.PRDraft, 10), keyForceMerge, "draft"},
		{"already queued normal", func() core.PR { p := prState(5, core.PROpen, 10); p.Queued = true; return p }(), keyMerge, "M-M"},
	}
	for _, c := range cases {
		m := prsModel(t, c.pr)
		m.all[0].PRsAll = true
		next, cmd := m.updatePRs(c.key)
		got := next.(Model)
		if cmd != nil || got.screen != scrPRs || got.confirmMerge != nil || !strings.Contains(got.err, c.error) {
			t.Errorf("%s: screen=%v confirm=%v err=%q, want scrPRs with %q", c.name, got.screen, got.confirmMerge != nil, got.err, c.error)
		}
	}

	// M-M on an already-queued PR opens force-merge confirm to bypass the queue.
	queued := prState(6, core.PROpen, 10)
	queued.Queued = true
	queued.MergeQueue = true
	queued.MergeMethods = []core.MergeMethod{core.MergeCommit, core.MergeRebase}
	m := prsModel(t, queued)
	next, _ := m.updatePRs(keyForceMerge)
	got := next.(Model)
	if got.screen != scrConfirm || got.confirmMerge == nil || !got.confirmMerge.force || got.confirmMerge.method() != core.MergeCommit {
		t.Errorf("M-M on queued PR: screen=%v confirm=%+v, want force merge with merge commit", got.screen, got.confirmMerge)
	}

	// An in-flight mutation ignores merge keys until it settles.
	open := prState(7, core.PROpen, 10)
	m = prsModel(t, open)
	m.prPending[prKey(open.Repo, open.Number)] = true
	next, _ = m.updatePRs(keyMerge)
	if got := next.(Model); got.screen != scrPRs || got.confirmMerge != nil {
		t.Errorf("in-flight PR opened confirm: screen=%v confirm=%+v", got.screen, got.confirmMerge)
	}
}

// M-m / M-M confirm before merging, cycle allowed methods with Tab, cancel back
// to PRs cleanly, and on confirm keep the row pending until GitHub answers.
func TestMergeConfirmFlow(t *testing.T) {
	p1 := prState(1, core.PROpen, 10)
	p1.MergeMethods = []core.MergeMethod{core.MergeSquash, core.MergeRebase}
	p2 := prState(2, core.PROpen, 20)
	m := prsModel(t, p1, p2)

	// Open confirm with M-m; Tab cycles only the repo's allowed methods.
	next, _ := m.Update(keyMerge)
	m = next.(Model)
	if m.screen != scrConfirm || m.confirmMerge == nil || m.confirmMerge.force || m.confirmMerge.method() != core.MergeSquash {
		t.Fatalf("after M-m: screen=%v confirm=%+v", m.screen, m.confirmMerge)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.confirmMerge.method() != core.MergeRebase {
		t.Fatalf("after Tab: method=%q, want rebase", m.confirmMerge.method())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.confirmMerge.method() != core.MergeSquash {
		t.Fatalf("after 2nd Tab: method=%q, want wrap back to squash", m.confirmMerge.method())
	}

	// Cancel with n returns to scrPRs without firing a command.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = next.(Model)
	if m.screen != scrPRs || m.confirmMerge != nil || cmd != nil {
		t.Fatalf("after cancel: screen=%v confirm=%+v cmd=%v", m.screen, m.confirmMerge, cmd != nil)
	}

	// Confirmation immediately shows the merged row under the cursor.
	next, _ = m.Update(keyMerge)
	next, cmd = next.(Model).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(Model)
	k := prKey(p1.Repo, p1.Number)
	if m.screen != scrPRs || m.confirmMerge != nil || cmd == nil || !m.prPending[k] || m.prKept != k {
		t.Fatalf("after confirm: screen=%v confirm=%v cmd=%v pending=%v kept=%q", m.screen, m.confirmMerge != nil, cmd != nil, m.prPending[k], m.prKept)
	}
	next, _ = m.Update(cacheTickMsg{})
	m = next.(Model)
	if m.selectedPR() != k || prGlyph(m.flatPRs()[m.prSel]) != prStateGlyph(core.PRMerged) {
		t.Errorf("pending merge: cursor=%q PR=%+v", m.selectedPR(), m.flatPRs()[m.prSel])
	}
	if got := core.Load().Find("s").PRs[0].State; got != core.PROpen {
		t.Errorf("pending merge on disk = %q, want open", got)
	}

	merged := p1
	merged.State = core.PRMerged
	next, _ = m.Update(prMutatedMsg{repo: p1.Repo, number: p1.Number, pr: merged})
	m = next.(Model)
	if m.prPending[k] || m.selectedPR() != k || m.flatPRs()[m.prSel].State != core.PRMerged || !reflect.DeepEqual(listed(m), []int{2, 1}) {
		t.Errorf("after merge landed: pending=%v selected=%q state=%q listed=%v", m.prPending[k], m.selectedPR(), m.flatPRs()[m.prSel].State, listed(m))
	}

	// Moving off drops the merged row from active view.
	next, _ = m.updatePRs(tea.KeyMsg{Type: tea.KeyUp})
	m = next.(Model)
	if got := listed(m); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("after moving off merged #1: listed=%v, want [2]", got)
	}

	// A rejected merge clears pending, surfaces the error, and leaves the PR open.
	next, _ = m.Update(keyMerge)
	next, _ = next.(Model).Update(tea.KeyMsg{Type: tea.KeyEnter})
	k2 := prKey(p2.Repo, p2.Number)
	next, _ = next.(Model).Update(prMutatedMsg{repo: p2.Repo, number: p2.Number, err: errors.New("gh pr merge: review required")})
	m = next.(Model)
	if m.prPending[k2] || !strings.Contains(m.err, "review required") || m.flatPRs()[m.prSel].State != core.PROpen {
		t.Errorf("after failed merge: pending=%v err=%q state=%q", m.prPending[k2], m.err, m.flatPRs()[m.prSel].State)
	}
}

// Normal merge on a merge-queue branch uses the queue (no strategy cycling),
// while M-M bypasses it and offers the allowed strategies.
func TestMergeConfirmMergeQueue(t *testing.T) {
	p := prState(1, core.PROpen, 10)
	p.MergeQueue = true
	m := prsModel(t, p)

	next, _ := m.Update(keyMerge)
	got := next.(Model)
	if got.confirmMerge == nil || got.confirmMerge.method() != "" || len(got.confirmMerge.methods) != 0 {
		t.Fatalf("M-m on merge-queue PR: confirm=%+v, want no strategy list", got.confirmMerge)
	}
	if v := ansiRe.ReplaceAllString(got.View(), ""); !strings.Contains(v, "Queue #1?") || !strings.Contains(v, "merge queue") {
		t.Errorf("queue dialog missing queue label:\n%s", v)
	}

	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if row := next.(Model).flatPRs()[0]; !row.Queued || row.State != core.PROpen {
		t.Fatalf("pending queue entry: %+v", row)
	}
	next, _ = next.(Model).Update(prMutatedMsg{repo: p.Repo, number: p.Number, err: errors.New("queue rejected")})
	m = next.(Model)
	if m.flatPRs()[0].Queued {
		t.Fatal("queue badge survived rejection")
	}

	// M-M on the same PR bypasses the queue and falls back to default methods
	// when the repo's allowed list wasn't cached yet.
	next, _ = m.Update(keyForceMerge)
	got = next.(Model)
	if got.confirmMerge == nil || !got.confirmMerge.force || !reflect.DeepEqual(got.confirmMerge.methods, defaultMergeMethods) {
		t.Fatalf("M-M on merge-queue PR: confirm=%+v, want force with default methods", got.confirmMerge)
	}
	if v := ansiRe.ReplaceAllString(got.View(), ""); !strings.Contains(v, "Force merge #1?") || !strings.Contains(v, "Bypasses merge queue") {
		t.Errorf("force-merge queue dialog missing warning:\n%s", v)
	}
	next, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if row := next.(Model).flatPRs()[0]; row.Queued || row.State != core.PRMerged {
		t.Fatalf("pending force merge: %+v", row)
	}
}

func TestPRKeysSwallowedOffPRView(t *testing.T) {
	m := prsModel(t, prState(1, core.PROpen, 10))
	m.filter.Focus()
	m.intent = textarea.New()
	m.intent.Focus()
	for _, scr := range []screen{scrActive, scrTrash, scrWorktrees, scrNew} {
		for _, k := range []tea.KeyMsg{keyMerge, keyForceMerge, keyRebase} {
			m.screen = scr
			next, _ := m.Update(k)
			got := next.(Model)
			if got.filter.Value() != "" || got.intent.Value() != "" || got.confirmMerge != nil {
				t.Errorf("screen %d key %q: filter=%q intent=%q confirm=%v", scr, k.String(), got.filter.Value(), got.intent.Value(), got.confirmMerge != nil)
			}
		}
	}
}

func TestMergeAcrossSpaces(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	pr := prState(1, core.PROpen, 10)
	pr.Registered = true
	other := pr
	other.Repo, other.Registered = strings.ToUpper(pr.Repo), false
	m := prsModel(t, pr)
	if err := core.Update(func(s *core.State) {
		s.Workspaces = append(s.Workspaces, core.Workspace{Slug: "other", PRs: []core.PR{other}})
	}); err != nil {
		t.Fatal(err)
	}
	m.all = core.Load().Workspaces
	m.curWS = &m.all[0]
	next, _ := m.Update(keyMerge)
	next, _ = next.(Model).Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if got := m.all[1].PRs[0]; got.State != core.PRMerged || got.Registered || got.Repo != other.Repo {
		t.Fatalf("other space during merge: %+v", got)
	}
	pr.State = core.PRMerged
	if err := savePR(pr); err != nil {
		t.Fatal(err)
	}
	next, _ = m.Update(prMutatedMsg{repo: pr.Repo, number: pr.Number, pr: pr})
	next, _ = next.(Model).Update(cacheTickMsg{})
	for i, w := range next.(Model).all {
		if got := w.PRs[0]; got.State != core.PRMerged || got.Registered != (i == 0) {
			t.Errorf("%s after cache refresh: %+v", w.Slug, got)
		}
	}
}

func TestRebaseKeyAndBehindBadge(t *testing.T) {
	for _, state := range []core.PRState{core.PROpen, core.PRDraft, core.PRClosed, core.PRMerged} {
		p := prState(1, state, 10)
		p.Behind = 3
		m := prsModel(t, p)
		m.curWS.PRsAll = true
		active := state == core.PROpen || state == core.PRDraft
		if row := m.renderPRRow(prEntry{pr: p}, true); strings.Contains(row, "3"+iconBehind) != active {
			t.Errorf("%s: wrong behind badge in %q", state, row)
		}
		next, cmd := m.Update(keyRebase)
		m = next.(Model)
		if (cmd != nil) != active || (m.err == "") != active {
			t.Errorf("%s: rebase cmd=%v err=%q", state, cmd != nil, m.err)
		}
		if !active {
			continue
		}
		for _, key := range []tea.KeyMsg{keyRebase, keyClose, keyMerge} {
			next, cmd = m.Update(key)
			if cmd != nil || next.(Model).screen != scrPRs {
				t.Errorf("%s started another action during rebase", key.String())
			}
		}
		p.Behind = 0
		next, _ = m.Update(prMutatedMsg{repo: p.Repo, number: p.Number, pr: p})
		m = next.(Model)
		if trailer := m.prTrailer(m.flatPRs()[m.prSel]); strings.Contains(trailer, iconBehind) || strings.Contains(trailer, "…") {
			t.Errorf("%s: rebase result kept stale trailer %q", state, trailer)
		}
	}
}

func TestRebaseKeyReportsGitHubConflict(t *testing.T) {
	bin := t.TempDir()
	gh := `#!/bin/sh
if [ "$*" = "pr update-branch 7 --repo o/r --rebase" ]; then
	echo "rebase conflict" >&2
fi
exit 1
`
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	pr := core.PR{Repo: "o/r", Number: 7, State: core.PROpen, Behind: 2}
	m := prsModel(t, pr)
	next, cmd := m.Update(keyRebase)
	if cmd == nil {
		t.Fatal("missing rebase command")
	}
	next, _ = next.(Model).Update(cmd())
	m = next.(Model)
	if !strings.Contains(m.err, "rebase conflict") || m.flatPRs()[0].Behind != 2 || len(m.prPending) != 0 {
		t.Errorf("after rejected rebase: error=%q PRs=%+v pending=%v", m.err, m.flatPRs(), m.prPending)
	}
}
