package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"

	"github.com/vyrwu/atelier/internal/agent"
	"github.com/vyrwu/atelier/internal/core"
)

// The whole frame fits the popup, whatever the list length, the terminal size,
// or a note or error under the list. Taller than the popup, Bubble Tea drops
// the top lines — the border and the title go first.
func TestFrameFitsThePopup(t *testing.T) {
	var ws []core.Workspace
	var prs []core.PR
	for i := 0; i < 60; i++ {
		ws = append(ws, core.Workspace{Slug: fmt.Sprintf("s%02d", i), Title: "a space", Created: time.Now(),
			Retired: i%2 == 1, RetiredAt: time.Now()})
		prs = append(prs, core.PR{Repo: fmt.Sprintf("o/r%d", i%3), Number: i + 1, Title: "a pull request", State: core.PROpen, Base: "main"})
	}
	sizes := [][2]int{{80, 24}, {120, 40}, {60, 16}, {200, 50}}
	for _, sz := range sizes {
		for _, scr := range []screen{scrActive, scrTrash, scrPRs, scrWorktrees} {
			for _, extra := range []string{"", "note", "err"} {
				m := Model{w: sz[0], h: sz[1], screen: scr, filter: textinput.New(), all: ws,
					wt: map[string][]core.Worktree{}, prPending: map[string]bool{}}
				m.curWS = &core.Workspace{Slug: "cur", Session: "cur", PRs: prs}
				for i := 0; i < 40; i++ {
					m.wtEntries = append(m.wtEntries, wtEntry{wt: core.Worktree{Repo: fmt.Sprintf("r%d", i%4), Branch: fmt.Sprintf("b%02d", i)}})
				}
				switch extra {
				case "note":
					m.note = "copied link · a pull request"
				case "err":
					m.err = "gh pr merge: X Pull request owner/repo#1 is not mergeable: the base branch policy prohibits the merge because required status checks have not passed"
				}
				m.rebuild()
				if got := lipgloss.Height(m.View()); got > m.h {
					t.Errorf("screen %d at %dx%d with %q: frame is %d lines, popup is %d", scr, sz[0], sz[1], extra, got, m.h)
				}
			}
		}
	}
}

func TestSwapFrameFitsPopup(t *testing.T) {
	for _, size := range [][2]int{{swapDialogW, swapDialogH}, {80, 24}, {120, 40}, {60, 16}} {
		for _, from := range agent.Kinds() {
			for _, to := range agent.Kinds() {
				for _, status := range []core.AgentStatus{core.StatusIdle, core.StatusWorking} {
					m := Model{w: size[0], h: size[1], status: map[string]core.AgentStatus{"s": status}}
					if size[0] == swapDialogW {
						m.returnScreen = scrConfirm
					}
					m.askSwap(&core.Workspace{Agent: string(from), Session: "s"})
					m.swapTo = to
					view := m.View()
					if lipgloss.Height(view) > m.h || visibleWidth(strings.Split(view, "\n")[0]) > m.w {
						t.Errorf("%s → %s (%s) at %dx%d: frame doesn't fit", from, to, status, m.w, m.h)
					}
				}
			}
		}
	}
}

func TestMergeFrameFitsPopup(t *testing.T) {
	longTitle := "a pull request title long enough to exceed the confirmation dialog width by quite a margin"
	variants := []struct {
		name  string
		pr    core.PR
		force bool
	}{
		{"single method", core.PR{Repo: "o/r", Number: 12, Title: longTitle, Base: "main", State: core.PROpen, MergeMethods: []core.MergeMethod{core.MergeSquash}}, false},
		{"multi method", core.PR{Repo: "o/r", Number: 12, Title: longTitle, Base: "release/very-long-branch-name", State: core.PROpen, MergeMethods: defaultMergeMethods}, false},
		{"merge queue", core.PR{Repo: "o/r", Number: 12, Title: longTitle, Base: "main", State: core.PROpen, MergeQueue: true}, false},
		{"force merge", core.PR{Repo: "o/r", Number: 12, Title: longTitle, Base: "main", State: core.PROpen, MergeMethods: defaultMergeMethods}, true},
		{"force merge queue", core.PR{Repo: "o/r", Number: 12, Title: longTitle, Base: "main", State: core.PROpen, MergeQueue: true, MergeMethods: defaultMergeMethods}, true},
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}, {60, 16}, {200, 50}} {
		for _, v := range variants {
			m := Model{w: size[0], h: size[1], screen: scrPRs, prPending: map[string]bool{}}
			next, _ := m.askMerge(v.pr, v.force)
			view := next.(Model).View()
			if lipgloss.Height(view) > m.h || visibleWidth(strings.Split(view, "\n")[0]) > m.w {
				t.Errorf("%s at %dx%d: frame doesn't fit (h=%d w=%d)", v.name, m.w, m.h, lipgloss.Height(view), visibleWidth(strings.Split(view, "\n")[0]))
			}
		}
	}
}
