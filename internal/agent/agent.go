// Package agent launches a space's coding agent, hands
// a space from one to the other, and tracks each session's runtime status.
//
// Status is per-session runtime state — "is this agent working, blocked on the
// user, idle, or gone?" — stored as a tiny file under CacheDir()/agents/<session>
// whose body is "<status>\n<unix-ts>". It is deliberately NOT in the durable
// state file and NOT in tmux: it is ephemeral and rebuilt from the live agent's
// lifecycle hooks (see hooks.go).
package agent

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vyrwu/atelier/internal/core"
	"github.com/vyrwu/atelier/internal/tmux"
)

// Window is the tmux window name of a space's agent, so it can always be found
// and respawned regardless of window index. The name predates Codex; it runs
// whichever agent the space has.
const Window = "claude"

// EnsureAgent makes sure the space's agent window is running and ready to
// select: it revives the whole session if it's gone, or respawns just the agent
// window if you exited the agent but left other windows (shells) open — so M-a
// always brings it back. It resumes the space's conversation with its agent.
func EnsureAgent(ws core.Workspace) error {
	if tmux.HasSession(ws.Session) && tmux.HasWindow(ws.Session, Window) {
		return nil
	}
	k := Of(ws.Agent)
	return RunAgent(ws, k, k.ResumeCmd(LatestSession(k, ws.Root(), ws.Created), ""))
}

// RunAgent runs cmd as the space's agent k: in a new session if the space has
// none, in a new agent window if that was closed, or in place of the agent that
// is running — which is how a swap replaces one agent with the other without
// killing the session (and detaching whoever is in it with its last window).
func RunAgent(ws core.Workspace, k Kind, cmd string) error {
	var launchErr error
	err := core.Update(func(s *core.State) {
		current := s.Find(ws.Slug)
		if current == nil || current.Retired {
			launchErr = fmt.Errorf("space %q is no longer active", ws.Slug)
			return
		}
		launchErr = runAgent(*current, k, cmd)
	})
	if err != nil {
		return err
	}
	return launchErr
}

// Launch while holding the state lock shared with purge and restoration.
func runAgent(ws core.Workspace, k Kind, cmd string) error {
	LinkGuide(ws.Root())
	if err := k.Prepare(ws.Root(), ws.Slug); err != nil {
		return fmt.Errorf("prepare %s: %w", k.Label(), err)
	}
	env := Env(ws.Slug, k)
	_ = InstallClaudeUsage(ws.Root())
	var err error
	switch {
	case !tmux.HasSession(ws.Session):
		if err = tmux.NewSession(ws.Session, ws.Root(), env, cmd); err == nil {
			err = tmux.RenameWindow(ws.Session, Window)
		}
	case !tmux.HasWindow(ws.Session, Window):
		err = tmux.NewWindowCmd(ws.Session, ws.Root(), Window, cmd, env)
	default:
		err = tmux.RespawnWindow(ws.Session, Window, ws.Root(), cmd, env)
	}
	if err != nil {
		return err
	}
	// Popups and future windows inherit the session environment, not the
	// exports wrapped around the current agent command. A swap needs both
	// providers' histories even when the server predates these overrides.
	for key, value := range runtimePaths() {
		if err := tmux.SetSessionEnv(ws.Session, key, value); err != nil {
			return err
		}
	}
	return tmux.SetAgentName(ws.Session, k.Label())
}

// Env is what agent k's process needs from atelier: the space identity its hooks
// and MCP server key on, which agent it is (see hookCommand), and the operator's
// git identity so it commits as them.
func Env(slug string, k Kind) map[string]string {
	env := runtimePaths()
	env["ATELIER_WORKSPACE"] = filepath.Join(core.AteliersRoot(), slug)
	env["ATELIER_SESSION"], env["ATELIER_SLUG"], env["ATELIER_AGENT"] = slug, slug, string(k)
	if k == Antigravity {
		env[antigravityInstance] = rand.Text()
	}
	if g := GitConfigGlobal(); g != "" {
		env["GIT_CONFIG_GLOBAL"] = g
	}
	return env
}

// Runtime paths are explicit because the tmux server may predate this instance.
func runtimePaths() map[string]string {
	env := providerPaths()
	env["ATELIER_BIN"] = selfPath()
	env["XDG_CACHE_HOME"] = filepath.Dir(core.CacheDir())
	env["XDG_STATE_HOME"] = filepath.Dir(filepath.Dir(core.StatePath()))
	env["XDG_CONFIG_HOME"] = filepath.Dir(filepath.Dir(core.ConfigPath()))
	env["ATELIER_ROOT"] = core.AteliersRoot()
	env["ATELIER_SOCKET"] = core.LoadConfig().Socket
	return env
}

// Every handoff reads the outgoing provider's history before starting the
// destination. Empty CLAUDE_CONFIG_DIR preserves its legacy split layout and
// clears any stale override inherited from the tmux server.
func providerPaths() map[string]string {
	return map[string]string{
		"CLAUDE_CONFIG_DIR": os.Getenv("CLAUDE_CONFIG_DIR"),
		"CODEX_HOME":        codexHome(),
		"GROK_HOME":         grokHome(),
	}
}

// GenerateTitle asks agent k for a short human title for intent (used to name
// the workspace and its directory), with an optional model override. It returns
// "" on any failure or an implausible answer, so the caller can fall back to a
// deterministic title. Blocking: the caller runs it off the UI's update loop.
func GenerateTitle(k Kind, intent, model string) string {
	t, err := k.Ask("Reply with ONLY a 3-6 word title for this task, no trailing punctuation:\n\n"+intent, "", model)
	if err != nil {
		return ""
	}
	// Be forgiving of minor chattiness: take the first non-empty line and drop
	// any wrapping quotes, rather than rejecting the whole answer.
	if i := strings.IndexByte(t, '\n'); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	t = strings.Trim(t, `"'`)
	if t == "" || len(t) > 80 {
		return ""
	}
	return t
}

// GitConfigGlobal locates the operator's real global git config so workspace
// agents commit as them, not the OS default. Under `make dev` the XDG redirect
// hides ~/.config/git/config and a long-lived tmux server can lack
// GIT_CONFIG_GLOBAL, so resolving it by explicit path (rather than trusting env
// inheritance) is what makes agent attribution reliable. Prefers an existing
// GIT_CONFIG_GLOBAL (Makefile/prod), then the standard locations, picking the
// first that actually configures an identity. "" if none is found.
func GitConfigGlobal() string {
	var cands []string
	if g := os.Getenv("GIT_CONFIG_GLOBAL"); g != "" {
		cands = append(cands, g)
	}
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands, filepath.Join(home, ".config", "git", "config"), filepath.Join(home, ".gitconfig"))
	}
	for _, p := range cands {
		if hasGitEmail(p) {
			return p
		}
	}
	return ""
}

// hasGitEmail reports whether the git config file at path actually configures a
// user.email — parsed with git, not a substring match: a "[sendemail]" header or
// a URL containing "email" would false-match, and since GIT_CONFIG_GLOBAL
// *replaces* the global config chain (not augments it), a wrong pick would strand
// the agent with no identity.
func hasGitEmail(path string) bool {
	// #nosec G703 -- The owner chooses their git config path through GIT_CONFIG_GLOBAL or their home directory.
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		return false
	}
	// #nosec G204 G702 -- Fixed git subcommand; the owner's config path is a separate --file argument.
	out, err := exec.Command("git", "config", "--file", path, "--get", "user.email").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

// statusFile is the path of the status file for session.
func statusFile(session string) string {
	return filepath.Join(core.CacheDir(), "agents", session)
}

// Report records the status next derives from the one session last recorded
// ("" leaves it), and pushes the status line's marker and the attention badge
// when it changes. Reports are serialised per session, from reading the prior
// status to the push: hooks run as concurrent processes — parallel tools,
// background subagents — and unserialised, a late push could leave the bar on a
// status the file no longer holds, with nothing to correct it until the next
// change. A stale working status (see workingStaleAfter) reaches next as idle,
// and is recorded as idle even when next leaves it.
func Report(session string, next func(prior core.AgentStatus) core.AgentStatus) error {
	return report(session, next, func(before, after core.AgentStatus) {
		if after != before {
			pushStatus(session, after)
		}
	})
}

// SetStatus records st as session's status (see Report).
func SetStatus(session string, st core.AgentStatus) error {
	return Report(session, func(core.AgentStatus) core.AgentStatus { return st })
}

// RecordStatus records st without showing it, for a space whose session is not
// running: there is no marker to push, and entering the space pushes one.
func RecordStatus(session string, st core.AgentStatus) error {
	return report(session, func(core.AgentStatus) core.AgentStatus { return st }, func(_, _ core.AgentStatus) {})
}

// Acknowledge is entering session: a blocked status becomes idle, so the badge
// stops counting a space you have come to see until its agent asks again. The
// marker is pushed either way, so the bar is right on landing.
func Acknowledge(session string) {
	_ = report(session, func(prior core.AgentStatus) core.AgentStatus {
		if prior == core.StatusBlocked {
			return core.StatusIdle
		}
		return ""
	}, func(_, after core.AgentStatus) { pushStatus(session, after) })
}

// Settle records session's stale working status as idle, for a turn that ended
// without its Stop event — interrupted, or killed. The overlay already reads it
// as idle; this corrects the status line, whose marker only changes on a push.
func Settle(session string) {
	if !core.ValidSpaceName(session) {
		return
	}
	if st, at := readStatus(session); stale(st, at) {
		_ = Report(session, func(core.AgentStatus) core.AgentStatus { return "" })
	}
}

// report is Report with the push left to show, which runs under the lock with
// the status recorded before and after.
func report(session string, next func(prior core.AgentStatus) core.AgentStatus, show func(before, after core.AgentStatus)) error {
	if !core.ValidSpaceName(session) {
		return fmt.Errorf("invalid session name %q", session)
	}
	// The lock is its own file: gc removes status files, and must never unlink
	// a lock another opener may hold.
	unlock, err := core.LockFile(filepath.Join(core.CacheDir(), "locks", "status-"+session+".lock"))
	if err != nil {
		return err
	}
	defer unlock()
	path := statusFile(session)
	recorded, at := readStatus(session)
	prior := recorded
	if stale(recorded, at) {
		prior = core.StatusIdle
	}
	st := next(prior)
	if st == "" && prior != recorded {
		st = prior
	}
	if st != "" {
		if err := saveStatus(path, st); err != nil {
			return err
		}
	} else {
		st = recorded
	}
	show(recorded, st)
	return nil
}

// saveStatus replaces the status file atomically: the badge's recount reads
// every space's file without its lock, and must never see one half-written.
func saveStatus(path string, st core.AgentStatus) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op once renamed
	_, err = fmt.Fprintf(tmp, "%s\n%d\n", st, time.Now().Unix())
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// pushStatus shows st as session's marker and recounts the attention badge.
func pushStatus(session string, st core.AgentStatus) {
	_ = tmux.SetStatusMarker(session, StatusMarker(st))
	RefreshAttention()
}

// LastEvent is when session's agent last reported a status — the status file's
// mtime, rewritten whenever one is recorded — or zero if it never has.
func LastEvent(session string) time.Time {
	fi, err := os.Stat(statusFile(session))
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// ClearStatus drops session's status file, for a space that no longer exists.
func ClearStatus(session string) error {
	if !core.ValidSpaceName(session) {
		return fmt.Errorf("invalid session name %q", session)
	}
	err := os.Remove(statusFile(session))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// workingStaleAfter bounds how long a "working" status survives without a fresh
// signal. Real turns keep it fresh via PreToolUse/PostToolUse; a status still
// "working" past this had its turn die without a Stop hook (crash, kill, hang),
// so it settles to idle rather than claiming to run forever. Generous on purpose
// — a single long tool must not trip it — and self-correcting, since the next
// tool event restores "working" at once.
const workingStaleAfter = 20 * time.Minute

// Status reports session's runtime status. A session whose tmux window is gone
// (live == false) is always StatusGone. For a live session it returns the
// stored status, defaulting to StatusIdle when no status file exists yet, and
// decaying a stale "working" (see workingStaleAfter) to idle.
func Status(session string, live bool) core.AgentStatus {
	if !live {
		return core.StatusGone
	}
	st, ts := readStatus(session)
	if st == "" || stale(st, ts) {
		return core.StatusIdle
	}
	return st
}

// stale reports a working status recorded longer ago than workingStaleAfter.
func stale(st core.AgentStatus, at time.Time) bool {
	return st == core.StatusWorking && !at.IsZero() && time.Since(at) > workingStaleAfter
}

// readStatus parses a session's status file ("<status>\n<unix-ts>"). It returns
// an empty status when the file is missing or blank, and a zero time when no
// parsable timestamp is present.
func readStatus(session string) (core.AgentStatus, time.Time) {
	data, err := os.ReadFile(statusFile(session))
	if err != nil {
		return "", time.Time{}
	}
	lines := strings.SplitN(string(data), "\n", 3)
	st := core.AgentStatus(strings.TrimSpace(lines[0]))
	var ts time.Time
	if len(lines) > 1 {
		if sec, err := strconv.ParseInt(strings.TrimSpace(lines[1]), 10, 64); err == nil {
			ts = time.Unix(sec, 0)
		}
	}
	return st, ts
}

// StatusMarker renders st as a pre-coloured tmux marker for the status-left
// (#{@atelier_status}, pushed by SetStatusMarker). Colours mirror the overlay
// glyphs: teal ◐ working, terracotta ● blocked (the one attention colour),
// grey ○ idle. It resets fg to the bar default (colour252) so the rest of the
// line keeps its colour. Gone has no marker (a dead session shows no bar).
func StatusMarker(st core.AgentStatus) string {
	switch st {
	case core.StatusBlocked:
		return "#[fg=colour173,bold]●#[nobold,fg=colour252] "
	case core.StatusWorking:
		return "#[fg=colour73]◐#[fg=colour252] "
	case core.StatusGone:
		return ""
	default: // idle
		return "#[fg=colour245]○#[fg=colour252] "
	}
}

// BlockedCount returns how many of liveSessions currently have status
// StatusBlocked — i.e. how many live agents are waiting on the user.
func BlockedCount(liveSessions []string) int {
	n := 0
	for _, s := range liveSessions {
		if Status(s, true) == core.StatusBlocked {
			n++
		}
	}
	return n
}

// RefreshAttention recomputes the blocked-workspace count and pushes it into the
// status line's @atelier_attention option, then forces a redraw — so the badge
// is event-driven (no polling) and updates the instant a workspace blocks or
// clears. Called from every status change and session mutation. Recounts take
// turns: without that, one counting before another space's change lands could
// set its stale count after the other's, and the badge would miss that space.
func RefreshAttention() {
	unlock := lockAttention()
	if unlock == nil {
		return
	}
	marker := ""
	if n := BlockedCount(tmux.ListSessions()); n > 0 {
		marker = fmt.Sprintf("#[fg=colour173,bold]● %d#[nobold,fg=colour252]", n)
	}
	_ = tmux.SetGlobal("@atelier_attention", marker)
	unlock()
	_ = tmux.RefreshStatus()
}

// Only one caller waits behind a slow recount. It holds the queue lock until
// it can publish, so any caller that finds the queue taken knows its change
// will be counted by a recount that hasn't started reading yet.
func lockAttention() func() {
	dir := filepath.Join(core.CacheDir(), "locks")
	leave, ok, _ := core.TryLockFile(filepath.Join(dir, "attention-queue.lock"))
	if !ok {
		return nil
	}
	defer leave()
	unlock, _ := core.LockFile(filepath.Join(dir, "attention.lock"))
	return unlock
}

// shellQuote wraps s in single quotes, escaping embedded single quotes, so it
// is safe as a single argument in a /bin/sh command line.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
