package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/vyrwu/atelier/internal/agent"
	"github.com/vyrwu/atelier/internal/core"
)

// mergeConfirm holds the pending merge confirmation for a PR.
type mergeConfirm struct {
	pr      core.PR
	force   bool
	methods []core.MergeMethod // allowed strategies; nil when entering a merge queue
	idx     int
}

func (c *mergeConfirm) method() core.MergeMethod {
	if len(c.methods) == 0 {
		return ""
	}
	return c.methods[c.idx%len(c.methods)]
}

func (c *mergeConfirm) nextMethod() {
	if len(c.methods) > 1 {
		c.idx = (c.idx + 1) % len(c.methods)
	}
}

func (m *Model) clearConfirmation() {
	m.focusWS = nil
	m.confirmSwap = false
	m.confirmMerge = nil
	m.confirm = ""
	m.swapTo = ""
	m.returnScreen = scrActive
}

func (m Model) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "enter":
		if m.confirmSwap {
			// The handoff runs in the space's agent window, where you can watch it;
			// the popup has nothing left to show.
			spawnDetached("swap", m.focusWS.Slug, "--to", string(m.swapTo))
			return m, tea.Quit
		}
		if m.confirmMerge != nil {
			c := *m.confirmMerge
			m.clearConfirmation()
			m.screen = scrPRs
			return m.startMergePR(c.pr, c.method(), c.force)
		}
		m.screen = m.returnScreen
		if m.focusWS != nil {
			m.deleteWorkspace(*m.focusWS)
		}
		m.focusWS = nil
	case "tab":
		// Cycle through agents (swap) or allowed merge methods (merge).
		if m.confirmSwap {
			m.swapTo = m.swapTo.Next()
		}
		if m.confirmMerge != nil {
			m.confirmMerge.nextMethod()
		}
	case "n", "esc":
		if m.returnScreen == scrConfirm { // opened on the confirm (M-x): close
			return m, tea.Quit
		}
		m.screen = m.returnScreen
		m.clearConfirmation()
	}
	return m, nil
}

// The swap dialog's size, which M-x opens its popup at.
const (
	swapDialogW = 46
	swapDialogH = 11
)

// swapDialog is the small confirm for handing focusWS to another agent, w by
// h cells, border included.
func (m Model) swapDialog(w, h int) string {
	from := agent.Of(m.focusWS.Agent)
	to := m.swapTo
	inner := w - 4 // border and padding
	name, where := to.Label(), "another agent"
	if to == from {
		name = "new " + to.Label()
		where = "a new conversation"
	}
	title := titleStyle.Render("Swap to ") + agentGlyph(to) + " " +
		dimStyle.Bold(true).Render(name) + titleStyle.Render("?")
	center := lipgloss.NewStyle().Width(inner).Align(lipgloss.Center)
	lines := []string{title, "", center.Render(dimStyle.Render("Current conversation is saved,\nand shipped to " + where + "."))}
	if m.status[m.focusWS.Session] == core.StatusWorking {
		lines = append(lines, center.Render(lipglossWarn(from.Label()+" is mid-turn; it stops now.")))
	}
	half := lipgloss.NewStyle().Width(inner / 2).Align(lipgloss.Center)
	lines = append(lines, "", half.Render(textStyle.Render("[y]es"))+half.Render(textStyle.Render("[n]o")),
		dimStyle.Render(strings.Repeat("─", inner)), hintStyle.Render("tab switch agent"))
	return frameStyle.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

// The merge dialog's size inside the overlay frame.
const (
	mergeDialogW = 50
	mergeDialogH = 11
)

func mergeMethodLabel(m core.MergeMethod) string {
	switch m {
	case core.MergeCommit:
		return "merge commit"
	case core.MergeRebase:
		return "rebase"
	default:
		return "squash"
	}
}

// mergeDialog is the confirm for merging (M-m) or force-merging (M-M) a PR,
// w by h cells, border included.
func (m Model) mergeDialog(w, h int) string {
	c := m.confirmMerge
	inner := max(w-4, 1)
	center := lipgloss.NewStyle().Width(inner).Align(lipgloss.Center)

	var icon, verb string
	switch {
	case c.force:
		icon = lipglossWarn(iconPRMerged)
		verb = lipglossWarn(fmt.Sprintf("Force merge #%d?", c.pr.Number))
	case c.pr.MergeQueue:
		icon = lipgloss.NewStyle().Foreground(cPending).Render(iconPRQueued)
		verb = titleStyle.Render(fmt.Sprintf("Queue #%d?", c.pr.Number))
	default:
		icon = lipgloss.NewStyle().Foreground(cMerged).Render(iconPRMerged)
		verb = titleStyle.Render(fmt.Sprintf("Merge #%d?", c.pr.Number))
	}
	title := icon + " " + verb

	var metaParts []string
	if c.pr.Base != "" {
		metaParts = append(metaParts, dimStyle.Render("→ "+c.pr.Base))
	}
	if !c.force && c.pr.MergeQueue {
		metaParts = append(metaParts, dimStyle.Bold(true).Render("merge queue"))
	} else {
		metaParts = append(metaParts, dimStyle.Bold(true).Render(mergeMethodLabel(c.method())))
	}
	meta := ansi.Truncate(strings.Join(metaParts, dimStyle.Render("  ·  ")), inner, "…")

	lines := []string{
		ansi.Truncate(title, inner, "…"),
		"",
		center.Render(textStyle.Render(truncate(c.pr.Title, inner))),
		center.Render(meta),
	}
	if c.force {
		warn := "Bypasses branch rules and checks."
		if c.pr.MergeQueue {
			warn = "Bypasses merge queue and rules."
		}
		lines = append(lines, center.Render(lipglossWarn(truncate(warn, inner))))
	}
	half := lipgloss.NewStyle().Width(inner / 2).Align(lipgloss.Center)
	lines = append(lines, "", half.Render(textStyle.Render("[y]es"))+half.Render(textStyle.Render("[n]o")))
	if len(c.methods) > 1 {
		lines = append(lines, dimStyle.Render(strings.Repeat("─", inner)), hintStyle.Render("tab switch method"))
	}
	return frameStyle.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) viewConfirm() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Confirm"))
	b.WriteString("\n\n")
	b.WriteString(textStyle.Render(m.confirm))
	return b.String()
}
