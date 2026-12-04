package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/vyrwu/atelier/internal/core"
	"github.com/vyrwu/atelier/internal/forge"
)

// prMutatedMsg carries the result of an M-o/M-c/M-m/M-M action back into the
// model so the row re-renders in place.
type prMutatedMsg struct {
	slug   string
	repo   string
	number int
	pr     core.PR
	err    error
}

// prKey identifies a PR across the model (repo#number).
func prKey(repo string, number int) string {
	return strings.ToLower(repo) + "#" + strconv.Itoa(number)
}

// cacheTickInterval is how often the open overlay re-reads the PR cache. The
// overlay never queries GitHub itself: tmux's status job (atelier poll) keeps
// the cache fresh, and reading it is a local file.
const cacheTickInterval = time.Second

// cacheTickMsg is one tick of that re-read.
type cacheTickMsg struct{}

func cacheTickCmd() tea.Cmd {
	return tea.Tick(cacheTickInterval, func(time.Time) tea.Msg { return cacheTickMsg{} })
}

// applyCache takes every space's PRs from st — except a PR with a state change
// in flight, which keeps its optimistic state until that change lands.
func (m Model) applyCache(st *core.State) {
	for i := range m.all {
		w := st.Find(m.all[i].Slug)
		if w == nil {
			continue
		}
		cur := map[string]core.PR{}
		for _, pr := range m.all[i].PRs {
			cur[prKey(pr.Repo, pr.Number)] = pr
		}
		prs := append([]core.PR(nil), w.PRs...)
		for j, pr := range prs {
			k := prKey(pr.Repo, pr.Number)
			if old, ok := cur[k]; ok && m.prPending[k] {
				prs[j] = old
			}
		}
		m.all[i].PRs = prs
	}
}

// setPRStateCmd applies a state change on GitHub, re-queries the PR, and saves
// it to the cache.
func setPRStateCmd(slug string, pr core.PR, target core.PRState) tea.Cmd {
	return func() tea.Msg {
		fresh, err := forge.SetPRState(pr, target)
		if err == nil {
			err = savePR(slug, fresh)
		}
		return prMutatedMsg{slug: slug, repo: pr.Repo, number: pr.Number, pr: fresh, err: err}
	}
}

// mergePRCmd merges (or enqueues) a PR on GitHub, re-queries it, and saves it
// to the cache.
func mergePRCmd(slug string, pr core.PR, method core.MergeMethod, force bool) tea.Cmd {
	return func() tea.Msg {
		fresh, err := forge.MergePR(pr, method, force)
		if err == nil {
			err = savePR(slug, fresh)
		}
		return prMutatedMsg{slug: slug, repo: pr.Repo, number: pr.Number, pr: fresh, err: err}
	}
}

// savePR writes one re-queried PR into a space's cache, under the sweep lock so
// a sweep that read the PR before the change can't land after it.
func savePR(slug string, pr core.PR) error {
	unlock, err := core.LockPRs()
	if err != nil {
		return err
	}
	defer unlock()
	return core.Update(func(s *core.State) {
		if w := s.Find(slug); w != nil {
			for j := range w.PRs {
				if strings.EqualFold(w.PRs[j].Repo, pr.Repo) && w.PRs[j].Number == pr.Number {
					w.PRs[j] = pr
				}
			}
		}
	})
}

// prGroup is a repo section in the PR view. prs is every PR of the repo that
// matches the filter — what the header counts, shown or not — and entries the
// rows actually listed.
type prGroup struct {
	repo    string
	prs     []core.PR
	entries []prEntry
}

// groupRank is a repo section's most active PR state.
func groupRank(g prGroup) int {
	best := prStateRank(core.PRClosed)
	for _, e := range g.entries {
		if r := prStateRank(e.pr.State); r < best {
			best = r
		}
	}
	return best
}

// prEntry is one row: the PR plus its place in a stack. gutter is the glyph
// drawn in the stack column — empty for a PR that stands alone.
type prEntry struct {
	pr     core.PR
	gutter string
}

// Stack gutter glyphs: a line opening at the base of the stack, closing at its
// tip, with each PR in between marked by a dot. Every member sits at the same
// indent — the line carries the relationship, so nothing is staircased.
const (
	stackTop = "╭"
	stackMid = "●"
	stackEnd = "╰"
)

// stackOrder arranges one repo's PRs so that a stack reads as a unit: base
// first, each PR above the one it targets, and the whole run contiguous. A PR
// sits on another when its base is that one's head branch — derived here, never
// stored, so it follows GitHub without bookkeeping (a merged base retargets its
// children and the stack flattens on its own).
//
// Units — stacks and standalone PRs alike — are ordered by state first (open,
// draft, merged, closed) and newest-first within a state. A stack takes the
// state of its most active member, so it stays contiguous instead of being torn
// apart by a merged base sitting under an open tip.
func stackOrder(prs []core.PR) []prEntry {
	byHead := map[string]core.PR{}
	for _, pr := range prs {
		if pr.Head != "" {
			byHead[pr.Head] = pr
		}
	}
	children := map[string][]core.PR{}
	var roots []core.PR
	for _, pr := range prs {
		if _, stacked := byHead[pr.Base]; stacked && pr.Base != pr.Head {
			children[pr.Base] = append(children[pr.Base], pr)
			continue
		}
		roots = append(roots, pr)
	}
	for base := range children {
		sort.SliceStable(children[base], func(i, j int) bool {
			return children[base][i].CreatedAt.After(children[base][j].CreatedAt)
		})
	}

	// Depth-first from each root. Emitted PRs are tracked by identity, not by
	// head ref: a PR cached before head and base were recorded has neither, and
	// keying on the ref let every one of those through twice.
	emitted := map[string]bool{}
	var walk func(pr core.PR) []core.PR
	walk = func(pr core.PR) []core.PR {
		k := prKey(pr.Repo, pr.Number)
		if emitted[k] {
			return nil // already placed, or a base cycle led back here
		}
		emitted[k] = true
		out := []core.PR{pr}
		for _, c := range children[pr.Head] {
			out = append(out, walk(c)...)
		}
		return out
	}

	units := make([][]core.PR, 0, len(roots))
	for _, root := range roots {
		if u := walk(root); len(u) > 0 {
			units = append(units, u)
		}
	}
	// Anything the roots didn't reach is in a base cycle, which leaves no root to
	// start from. Walk those too rather than dropping the PRs from the view.
	for _, pr := range prs {
		if emitted[prKey(pr.Repo, pr.Number)] {
			continue
		}
		if u := walk(pr); len(u) > 0 {
			units = append(units, u)
		}
	}
	sort.SliceStable(units, func(i, j int) bool {
		if ri, rj := bestRank(units[i]), bestRank(units[j]); ri != rj {
			return ri < rj
		}
		return newestIn(units[i]).After(newestIn(units[j]))
	})

	var out []prEntry
	for _, u := range units {
		for i, pr := range u {
			out = append(out, prEntry{pr: pr, gutter: gutterFor(i, len(u))})
		}
	}
	return out
}

// gutterFor is the stack glyph for position i of a run of n.
func gutterFor(i, n int) string {
	switch {
	case n == 1:
		return "" // stands alone
	case i == 0:
		return stackTop
	case i == n-1:
		return stackEnd
	default:
		return stackMid
	}
}

// prStateRank is the order the PR view reads in: what you can still act on
// first, what is finished last.
func prStateRank(st core.PRState) int {
	switch st {
	case core.PROpen:
		return 0
	case core.PRDraft:
		return 1
	case core.PRMerged:
		return 2
	default: // closed
		return 3
	}
}

// bestRank is a unit's most active state — the one its whole run sorts by.
func bestRank(prs []core.PR) int {
	best := prStateRank(core.PRClosed)
	for _, pr := range prs {
		if r := prStateRank(pr.State); r < best {
			best = r
		}
	}
	return best
}

// newestIn is a unit's most recent PR — what orders it against the others.
func newestIn(prs []core.PR) time.Time {
	var t time.Time
	for _, pr := range prs {
		if pr.CreatedAt.After(t) {
			t = pr.CreatedAt
		}
	}
	return t
}

// visiblePRs applies the filter and groups the current space's PRs by repo, repo
// sections and entries newest-first by PR creation time. Unless the space has
// chosen all (M-A), only open and draft PRs are listed — and the one kept
// under the cursor (prKept) — and a repo with none of those is left out.
func (m Model) visiblePRs() []prGroup {
	if m.curWS == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	var order []string
	byRepo := map[string][]core.PR{}
	for _, pr := range m.curWS.PRs {
		if q != "" && !strings.Contains(strings.ToLower(fmt.Sprintf("%s #%d %s", pr.Repo, pr.Number, pr.Title)), q) {
			continue
		}
		if _, ok := byRepo[pr.Repo]; !ok {
			order = append(order, pr.Repo)
		}
		byRepo[pr.Repo] = append(byRepo[pr.Repo], pr)
	}
	groups := make([]prGroup, 0, len(order))
	for _, r := range order {
		shown := byRepo[r]
		if !m.curWS.PRsAll {
			shown = m.activePRs(shown)
		}
		if len(shown) == 0 {
			continue
		}
		groups = append(groups, prGroup{repo: r, prs: byRepo[r], entries: stackOrder(shown)})
	}
	// Repo sections follow the same rule as the rows inside them: the repo with
	// something still open comes before one that is all merged.
	sort.SliceStable(groups, func(i, j int) bool {
		ri, rj := groupRank(groups[i]), groupRank(groups[j])
		if ri != rj {
			return ri < rj
		}
		return groups[i].entries[0].pr.CreatedAt.After(groups[j].entries[0].pr.CreatedAt)
	})
	return groups
}

// prsActive reports whether the current space lists only its active PRs.
func (m Model) prsActive() bool { return m.curWS == nil || !m.curWS.PRsAll }

// withFinished is m listing merged and closed PRs too.
func (m Model) withFinished() Model {
	if m.curWS != nil {
		w := *m.curWS
		w.PRsAll = true
		m.curWS = &w
	}
	return m
}

// activePRs is the PRs still open or in draft, and the one kept under the
// cursor (prKept).
func (m Model) activePRs(prs []core.PR) []core.PR {
	var out []core.PR
	for _, pr := range prs {
		if pr.State == core.PROpen || pr.State == core.PRDraft || prKey(pr.Repo, pr.Number) == m.prKept {
			out = append(out, pr)
		}
	}
	return out
}

// flatPRs is the visible PRs in display order — the index space prSel navigates.
func (m Model) flatPRs() []core.PR {
	var flat []core.PR
	for _, g := range m.visiblePRs() {
		for _, e := range g.entries {
			flat = append(flat, e.pr)
		}
	}
	return flat
}

func (m Model) updatePRs(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	flat := m.flatPRs()
	sel := func() (core.PR, bool) {
		if m.prSel >= 0 && m.prSel < len(flat) {
			return flat[m.prSel], true
		}
		return core.PR{}, false
	}
	if msg.String() != "alt+y" {
		m.note = "" // clear stale copy feedback on the next action
	}
	switch msg.String() {
	case "alt+y":
		if pr, ok := sel(); ok {
			if err := copyToClipboard(prLink(pr)); err != nil {
				m.err = "copy failed: " + err.Error()
			} else {
				m.err = ""
				m.note = "copied link · " + truncate(pr.Title, 48)
			}
		}
		return m, nil
	case "up", "ctrl+k":
		if m.prSel > 0 {
			m.prSel--
			m.releasePR()
		}
		return m, nil
	case "down", "ctrl+j":
		if m.prSel < len(flat)-1 {
			m.prSel++
			m.releasePR()
		}
		return m, nil
	case "enter":
		// Reading the change is the common move; GitHub is the exception.
		if pr, ok := sel(); ok {
			return m.openDiff(pr)
		}
		return m, nil
	case "alt+b":
		if pr, ok := sel(); ok {
			_ = forge.Open(pr.URL)
		}
		return m, nil
	case "alt+e":
		if pr, ok := sel(); ok {
			return m.openChecks(pr)
		}
		return m, nil
	case "alt+o":
		if pr, ok := sel(); ok {
			return m.mutatePR(pr, core.PROpen)
		}
		return m, nil
	case "alt+c":
		if pr, ok := sel(); ok {
			return m.mutatePR(pr, core.PRClosed)
		}
		return m, nil
	case "alt+m":
		if pr, ok := sel(); ok {
			return m.askMerge(pr, false)
		}
		return m, nil
	case "alt+M":
		if pr, ok := sel(); ok {
			return m.askMerge(pr, true)
		}
		return m, nil
	case "alt+A":
		// Saved on the space, so it lists the same way the next time it opens.
		if m.curWS == nil {
			return m, nil
		}
		all := !m.curWS.PRsAll
		if err := updateSpace(m.curWS.Slug, func(w *core.Workspace) { w.PRsAll = all }); err != nil {
			m.err = err.Error()
			return m, nil
		}
		m.err = ""
		m.keepPRCursor(func() { m.curWS.PRsAll, m.prKept = all, "" })
		return m, nil
	case "esc":
		if m.filter.Value() != "" {
			m.filter.SetValue("")
			m.prSel, m.prKept = 0, ""
			return m, nil
		}
		return m, tea.Quit
	default:
		before := m.filter.Value()
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(msg)
		if m.filter.Value() != before {
			m.prKept = "" // a new list; a key that only moves the caret keeps it
		}
		if m.prSel >= len(m.flatPRs()) {
			m.prSel = 0
		}
		return m, cmd
	}
}

// mutatePR fires a state change. Merged PRs are terminal (toast, no-op).
// Otherwise it flips the icon optimistically and marks the row in-flight; the
// re-query reconciles it (or reverts) when prMutatedMsg lands.
func (m Model) mutatePR(pr core.PR, target core.PRState) (tea.Model, tea.Cmd) {
	if pr.State == core.PRMerged {
		m.err = fmt.Sprintf("#%d is merged — its state can't be changed", pr.Number)
		return m, nil
	}
	if pr.State == target {
		return m, nil // already there
	}
	m.err = ""
	// Optimistic: flip now, with the cursor kept on the PR as it re-sorts —
	// listed even if the active view would hide it now (closed), so the change
	// shows in flight until the cursor moves on.
	m.keepPRCursor(func() {
		m.prKept = prKey(pr.Repo, pr.Number)
		m.setPRStateLocal(pr.Repo, pr.Number, target)
	})
	m.prPending[prKey(pr.Repo, pr.Number)] = true
	return m, setPRStateCmd(m.curWS.Slug, pr, target)
}

// defaultMergeMethods is offered when a PR's repository capabilities haven't
// been polled yet (e.g. a legacy cache entry or newly registered PR).
var defaultMergeMethods = []core.MergeMethod{core.MergeSquash, core.MergeCommit, core.MergeRebase}

// askMerge validates whether pr can be merged (or force-merged) and opens the
// confirmation dialog.
func (m Model) askMerge(pr core.PR, force bool) (tea.Model, tea.Cmd) {
	if m.prPending[prKey(pr.Repo, pr.Number)] {
		return m, nil
	}
	switch pr.State {
	case core.PRMerged:
		m.err = fmt.Sprintf("#%d is already merged", pr.Number)
		return m, nil
	case core.PRClosed:
		m.err = fmt.Sprintf("#%d is closed — press M-o to reopen first", pr.Number)
		return m, nil
	case core.PRDraft:
		m.err = fmt.Sprintf("#%d is a draft — press M-o to mark ready first", pr.Number)
		return m, nil
	}
	if !force && pr.Queued {
		m.err = fmt.Sprintf("#%d is already in the merge queue — press M-M to force merge", pr.Number)
		return m, nil
	}
	var methods []core.MergeMethod
	if force || !pr.MergeQueue {
		if len(pr.MergeMethods) > 0 {
			methods = pr.MergeMethods
		} else {
			methods = defaultMergeMethods
		}
	}
	m.err = ""
	m.confirmMerge = &mergeConfirm{pr: pr, force: force, methods: methods}
	m.returnScreen = scrPRs
	m.screen = scrConfirm
	return m, nil
}

// startMergePR marks pr in flight and fires the GitHub merge. Unlike M-o/M-c,
// it waits for GitHub's answer before changing the row's state, since a merge
// can be rejected (missing checks/review) or enter a merge queue.
func (m Model) startMergePR(pr core.PR, method core.MergeMethod, force bool) (tea.Model, tea.Cmd) {
	if m.curWS == nil {
		return m, nil
	}
	k := prKey(pr.Repo, pr.Number)
	m.err = ""
	m.keepPRCursor(func() {
		m.prKept = k
	})
	m.prPending[k] = true
	return m, mergePRCmd(m.curWS.Slug, pr, method, force)
}

// keepPRCursor runs change and keeps the cursor on the PR it was on. If that PR
// is no longer listed, the cursor stays where it was, moved up onto the last
// row if the list got shorter than that.
func (m *Model) keepPRCursor(change func()) {
	held := m.selectedPR()
	change()
	for i, pr := range m.flatPRs() {
		if prKey(pr.Repo, pr.Number) == held {
			m.prSel = i
			return
		}
	}
	m.clampPRSel()
}

// refreshPRs re-reads the cache, keeping the cursor on its PR — even one that
// merged or closed out of the active view, which stays listed (prKept) until
// the cursor leaves it, so a merge landing never slides a neighbour under M-c.
func (m *Model) refreshPRs(st *core.State) {
	held := m.selectedPR()
	m.keepPRCursor(func() {
		m.applyCache(st)
		// Only the cursor's PR is kept, and only while the cache still has it:
		// a stale key would bring its PR back away from the cursor.
		m.prKept = held
		if !m.lists(held) {
			m.prKept = ""
		}
	})
}

// selectedPR is the key (repo#num) of the PR under the cursor, or "".
func (m Model) selectedPR() string {
	if flat := m.flatPRs(); m.prSel >= 0 && m.prSel < len(flat) {
		return prKey(flat[m.prSel].Repo, flat[m.prSel].Number)
	}
	return ""
}

// lists reports whether the PR view shows the PR with this key.
func (m Model) lists(key string) bool {
	for _, pr := range m.flatPRs() {
		if prKey(pr.Repo, pr.Number) == key {
			return true
		}
	}
	return false
}

// releasePR lets the active view drop the PR it kept, now that the cursor
// has moved off it, holding the cursor on the PR it moved to.
func (m *Model) releasePR() {
	if m.prKept != "" {
		m.keepPRCursor(func() { m.prKept = "" })
	}
}

// clampPRSel moves the cursor up onto the last row when the list got shorter
// than where it was.
func (m *Model) clampPRSel() {
	if n := len(m.flatPRs()); m.prSel >= n {
		m.prSel = max(n-1, 0)
	}
}

// setPRStateLocal flips a PR's state in the in-memory model (optimistic update),
// leaving persistence to the ground-truth reconcile in prMutatedMsg.
func (m Model) setPRStateLocal(repo string, number int, state core.PRState) {
	for i := range m.all {
		for j := range m.all[i].PRs {
			if m.all[i].PRs[j].Repo == repo && m.all[i].PRs[j].Number == number {
				m.all[i].PRs[j].State = state
			}
		}
	}
}

func (m Model) viewPRs() string {
	var b strings.Builder
	// The title line: the view, the space, and the all │ active switch at the
	// rows' right edge. The space's title is cut to fit, since a line that
	// wraps is one listHeight doesn't count and pushes the frame's top border
	// off the popup. It is measured as lipgloss wraps it, which counts an
	// emoji's variation selector where runewidth doesn't.
	head, scope, w := titleStyle.Render("Pull requests"), m.prScope(), m.rowWidth()
	if n := w - lipgloss.Width(head) - lipgloss.Width(scope) - 4; m.curWS != nil && n > 0 {
		head += "  " + dimStyle.Render(ansi.Truncate(m.curWS.Title, n, "…"))
	}
	pad := max(w-lipgloss.Width(head)-lipgloss.Width(scope), 2)
	b.WriteString(head + strings.Repeat(" ", pad) + scope + "\n")
	b.WriteString(m.filter.View())
	b.WriteString("\n\n")

	groups := m.visiblePRs()
	switch {
	case len(groups) > 0:
	case m.prsActive() && len(m.withFinished().visiblePRs()) > 0:
		b.WriteString(dimStyle.Render("  nothing open — M-A shows merged and closed too\n"))
	default:
		b.WriteString(dimStyle.Render("  no pull requests yet — they appear when the agent opens them\n"))
	}
	var lines []string
	selLine, i := 0, 0
	for _, g := range groups {
		lines = append(lines, m.renderRepoHeader(g))
		for _, e := range g.entries {
			if i == m.prSel {
				selLine = len(lines)
			}
			lines = append(lines, m.renderPRRow(e, i == m.prSel))
			i++
		}
	}
	writeList(&b, lines, selLine, m.listHeight())
	if m.note != "" {
		b.WriteString("\n" + noteStyle.Render("✓ "+m.note))
	}
	if m.err != "" {
		b.WriteString("\n" + lipglossWarn(m.err))
	}
	return b.String()
}

// renderRepoHeader: the repo's name, and its PR counts by state right-aligned
// with the rows' trailers — the same badges as a space's row in M-s.
func (m Model) renderRepoHeader(g prGroup) string {
	counts := strings.Join(prBadges(g.prs), " ")
	w := m.rowWidth()
	name := repoStyle.Render(truncate(g.repo, max(w-visibleWidth(counts)-2, minEntryWidth)))
	if counts == "" {
		return name
	}
	pad := w - visibleWidth(name) - visibleWidth(counts)
	if pad < 2 {
		pad = 2
	}
	return name + strings.Repeat(" ", pad) + counts
}

// prScope is the PR view's all │ active switch: the space's choice lit, the
// other faint, so which PRs are listed is never left to be inferred.
func (m Model) prScope() string {
	all, active := faintStyle.Render("all"), faintStyle.Render("active")
	if m.prsActive() {
		active = titleStyle.Render("active")
	} else {
		all = titleStyle.Render("all")
	}
	return all + faintStyle.Render(" │ ") + active
}

// prLink formats a PR as a Markdown hyperlink — the title as the link text — so
// pasting it yields a titled link, not a bare URL.
func prLink(pr core.PR) string {
	return fmt.Sprintf("[%s](%s)", pr.Title, pr.URL)
}

// prTrailer is the compact CI · review · comments cluster (absent glyphs
// collapse, no holes), plus an ellipsis while a state change is in flight.
func (m Model) prTrailer(pr core.PR) string {
	var parts []string
	if m.prPending[prKey(pr.Repo, pr.Number)] {
		parts = append(parts, faintStyle.Render("…")) // state change in flight
	}
	if g := ciGlyph(pr.CI); g != "" {
		parts = append(parts, g)
	}
	if g := reviewGlyph(pr.Review); g != "" {
		parts = append(parts, g)
	}
	if pr.Comments > 0 {
		parts = append(parts, dimStyle.Render(fmt.Sprintf("%d%s", pr.Comments, iconComment)))
	}
	return strings.Join(parts, " ")
}

// renderPRRow: stack gutter · state Octicon · #number · title → base  …  CI ·
// review · comments. The base rides with the title rather than in a column of
// its own, so the row reads as one phrase. It is always shown — a PR that
// targets another branch merges into that branch, and the row should never
// leave that to be guessed.
func (m Model) renderPRRow(e prEntry, selected bool) string {
	pr := e.pr
	bar := "  "
	if selected {
		bar = selBar.Render("▌") + " "
	}
	gutter := "  "
	if e.gutter != "" {
		gutter = dimStyle.Render(e.gutter) + " "
	}
	state := prGlyph(pr)
	num := dimStyle.Render(fmt.Sprintf("#%d", pr.Number))

	right := m.prTrailer(pr)
	base := ""
	if pr.Base != "" {
		base = " " + dimStyle.Render("→ "+pr.Base)
	}

	w := m.rowWidth()
	// Budget the title so the row fits on one line and the right block stays put.
	maxTitle := entryWidth(w - visibleWidth(bar) - visibleWidth(gutter) - visibleWidth(state) - visibleWidth(num) - visibleWidth(base) - visibleWidth(right) - 5)
	title := truncate(pr.Title, maxTitle)
	if selected {
		title = selStyle.Render(title)
	} else {
		title = textStyle.Render(title)
	}

	left := fmt.Sprintf("%s%s%s %s %s%s", bar, gutter, state, num, title, base)
	line := left
	if right != "" {
		pad := w - visibleWidth(left) - visibleWidth(right)
		if pad < 2 {
			pad = 2
		}
		line = left + strings.Repeat(" ", pad) + right
	}
	if selected {
		return highlightRow(line, w)
	}
	return line
}
