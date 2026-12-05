// Package core is atelier's domain: the four entities from the design doc
// (Workspace, Worktree, agent status, PR), the paths they live under, and the
// slug derivation. It has no dependencies on tmux, git, or the UI — everything
// else builds on it.
package core

import (
	"crypto/rand"
	"encoding/base32"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PRState / CIState / Review are the closed enums the PR view renders.
type PRState string

const (
	PROpen   PRState = "open"
	PRDraft  PRState = "draft"
	PRMerged PRState = "merged"
	PRClosed PRState = "closed"
)

type CIState string

const (
	CIPass    CIState = "pass"
	CIFail    CIState = "fail"
	CIPending CIState = "pending"
	CINone    CIState = "none"
)

type Review string

const (
	ReviewApproved Review = "approved"
	ReviewChanges  Review = "changes_requested"
	ReviewRequired Review = "review_required"
	ReviewNone     Review = "none"
)

// MergeMethod is a GitHub pull-request merge strategy.
type MergeMethod string

const (
	MergeSquash MergeMethod = "squash"
	MergeCommit MergeMethod = "merge"
	MergeRebase MergeMethod = "rebase"
)

// PR is a GitHub pull request associated with a workspace by head branch.
// It is a cache: ground truth is GitHub (NFR-R2).
type PR struct {
	Repo   string  `json:"repo"`
	Number int     `json:"number"`
	Title  string  `json:"title"`
	URL    string  `json:"url"`
	State  PRState `json:"state"`
	// Head and Base are the PR's branches. A stack is derived from them and
	// never stored: B sits on A when B.Base == A.Head in the same repo.
	Head string `json:"head,omitempty"`
	Base string `json:"base,omitempty"`
	// HeadOID is the commit the PR's head branch points at on GitHub — compared
	// against a local worktree's HEAD to tell whether a local diff is current.
	HeadOID string  `json:"head_oid,omitempty"`
	Behind  int     `json:"behind,omitempty"` // commits the PR lacks from its base
	CI      CIState `json:"ci"`
	Review  Review  `json:"review"`
	// Queued marks a PR waiting in its base branch's merge queue.
	Queued bool `json:"queued,omitempty"`
	// MergeQueue marks a PR whose base branch has a merge queue enabled.
	MergeQueue bool `json:"merge_queue,omitempty"`
	// MergeMethods lists the merge strategies allowed by the PR's repository
	// (ordered squash, merge, rebase). Empty when unknown.
	MergeMethods []MergeMethod `json:"merge_methods,omitempty"`
	Comments     int           `json:"comments,omitempty"`
	CreatedAt    time.Time     `json:"created_at,omitempty"`
	Registered   bool          `json:"registered,omitempty"`
}

// Workspace is one task: a directory, a title, a tmux session, and an agent.
// Worktrees are NOT stored here — they are derived from the directory on read.
type Workspace struct {
	Slug         string    `json:"slug"`  // immutable; the directory name
	Title        string    `json:"title"` // generated, mutable, display only
	Intent       string    `json:"intent"`
	Created      time.Time `json:"created"`
	Session      string    `json:"session"` // tmux session name
	PRs          []PR      `json:"prs,omitempty"`
	PRsRefreshed time.Time `json:"prs_refreshed,omitempty"`
	// Retired marks a workspace deactivated: its processes are killed but the
	// directory, worktrees, and record are kept so it can be restored. Zero value
	// (false = active), so existing state loads as active with no migration.
	Retired bool `json:"retired,omitempty"`
	// RetiredAt is when it was moved to trash — drives the Trash view's ordering
	// and its "time since close" column. Zero unless retired.
	RetiredAt time.Time `json:"retired_at,omitempty"`
	// Agent is which coding agent the space runs now: "claude", "codex", "grok", or "antigravity". Empty
	// means claude, so state written before there was a choice loads unchanged.
	Agent string `json:"agent,omitempty"`
	// SwappedAt is when the agent last changed. A handoff carries over only what
	// the outgoing agent did since then; zero means since the space began.
	SwappedAt time.Time `json:"swapped_at,omitempty"`
	// Pinned keeps a space in its own section at the top of Spaces (M-P, "focus"), for a
	// stretch of work on a few of them. A new space is pinned when an active one
	// already is, so it joins that section instead of others. Zero value = unpinned,
	// no migration.
	Pinned bool `json:"pinned,omitempty"`
	// PRsAll lists the space's merged and closed PRs in M-p too (M-A), so a
	// space keeps the choice across opens. Zero value = only open and draft
	// PRs, the default, with no migration.
	PRsAll bool `json:"prs_all,omitempty"`
}

// Root is the workspace directory path (~/ateliers/<slug>).
func (w Workspace) Root() string { return filepath.Join(AteliersRoot(), w.Slug) }

// ValidSpaceName checks names used as workspace or session path components.
func ValidSpaceName(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.ContainsAny(s, `/\`)
}

// Worktree is a git worktree belonging to a workspace, derived from the
// filesystem (a `.git` *file* pointing at its git directory marks it). Never
// stored.
type Worktree struct {
	Repo    string    // "owner/repo" — the directory under the workspace root
	Branch  string    // the checked-out branch
	Path    string    // absolute path to the worktree
	Created time.Time // mtime of the worktree's `.git` file — a stable creation proxy
}

// AgentStatus is per-session runtime state (NOT persisted in State): the agent
// is working, blocked on you, idle (finished, not waiting), or gone (no live
// process). Only Blocked draws attention.
type AgentStatus string

const (
	StatusWorking AgentStatus = "working"
	StatusBlocked AgentStatus = "blocked"
	StatusIdle    AgentStatus = "idle"
	StatusGone    AgentStatus = "gone"
)

// --- paths -----------------------------------------------------------------

func home() string { h, _ := os.UserHomeDir(); return h }

func xdg(env, def string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	return filepath.Join(home(), def)
}

// AteliersRoot is where workspace directories live. $ATELIER_ROOT overrides the
// config/default (~/ateliers). Read from env only here; config wiring sets the
// env before use so this stays dependency-free.
func AteliersRoot() string {
	if v := os.Getenv("ATELIER_ROOT"); v != "" {
		return expand(v)
	}
	return filepath.Join(home(), "ateliers")
}

// StatePath is the single durable state file (XDG_STATE_HOME/atelier/state.json).
func StatePath() string {
	return filepath.Join(xdg("XDG_STATE_HOME", ".local/state"), "atelier", "state.json")
}

// ConfigPath is the single config file (XDG_CONFIG_HOME/atelier/config.toml).
func ConfigPath() string {
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "atelier", "config.toml")
}

// WorkspaceGuidePath is the central, user-editable per-workspace instruction
// file. Each new workspace's CLAUDE.md and AGENTS.md are symlinks to it, so
// edits here reach every workspace, and either agent, at once. The name
// predates Codex.
func WorkspaceGuidePath() string {
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "atelier", "WORKSPACE_CLAUDE.md")
}

// CacheDir holds ephemeral runtime state (agent status), never durable.
func CacheDir() string { return filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "atelier") }

// expand resolves a leading ~ to the home dir.
func expand(p string) string {
	if p == "~" {
		return home()
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home(), p[2:])
	}
	return p
}

// --- ids -------------------------------------------------------------------

// shortID returns 4 lowercase base32 chars from crypto/rand.
func shortID() string {
	var buf [3]byte
	_, _ = rand.Read(buf[:])
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf[:]))[:4]
}
