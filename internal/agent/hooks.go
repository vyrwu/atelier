package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vyrwu/atelier/internal/core"
)

// PrepareProject makes dir a first-class atelier workspace for Claude Code, in
// one merge into ~/.claude.json's projects.<dir> entry:
//   - hasTrustDialogAccepted: skip the folder-trust dialog when launching here.
//   - mcpServers.atelier: register atelier's own MCP server at *local* (this
//     project) scope, so create_worktree / create_pr / register_pr are available
//     here without a per-project approval prompt and without cluttering the
//     user's other Claude sessions. It runs the current binary (`<self> mcp`)
//     with the workspace's identity and path env baked in, so the server
//     resolves the same state this atelier instance uses (prod or `make dev`).
//
// There is no flag or settings key for either, so we merge directly, preserving
// all other content and the file's mode (it holds secrets → default 0600), and
// leaving an unparseable file untouched. Best-effort: worst case is a one-time
// prompt or an unregistered tool, never a corrupt file (atomic write).
func PrepareProject(dir, slug string) error {
	_ = InstallClaudeUsage(dir)
	path := claudeConfigJSON()
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()

	cfg := map[string]any{}
	// #nosec G304 -- Reads the owner's agent config at its configured location to preserve their settings.
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		if json.Unmarshal(data, &cfg) != nil {
			return nil // don't clobber a file we can't parse
		}
	}
	projects, _ := cfg["projects"].(map[string]any)
	if projects == nil {
		projects = map[string]any{}
	}
	proj, _ := projects[dir].(map[string]any)
	if proj == nil {
		proj = map[string]any{}
	}
	proj["hasTrustDialogAccepted"] = true

	servers, _ := proj["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers["atelier"] = atelierMCPServer(slug)
	proj["mcpServers"] = servers

	projects[dir] = proj
	cfg["projects"] = projects

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeConfig(path, out, 0o600)
}

// PruneProjects drops the ~/.claude.json projects entries PrepareProject (or
// Claude itself, for a worktree it ran in) left for directories under root that
// no longer exist, and returns the directories. With dry set it only reports.
// Nothing outside root is touched, and an unparseable file is left alone.
func PruneProjects(root string, dry bool) ([]string, error) {
	path := claudeConfigJSON()
	unlock, err := lockConfig(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	// #nosec G304 -- Reads the owner's agent config at its configured location to prune stale project entries.
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, nil
	}
	cfg := map[string]any{}
	if json.Unmarshal(data, &cfg) != nil {
		return nil, nil
	}
	projects, _ := cfg["projects"].(map[string]any)
	gone := goneProjects(projects, root)
	if dry || len(gone) == 0 {
		return gone, nil
	}
	for _, dir := range gone {
		delete(projects, dir)
	}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return gone, writeConfig(path, out, 0o600)
}

// goneProjects is the sorted keys of projects that sit under root, by its own
// path or its resolved one, and whose directory is missing. A missing root (an
// unmounted volume, say) yields nothing: every space would look deleted.
func goneProjects(projects map[string]any, root string) []string {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}
	sep := string(filepath.Separator)
	prefixes := []string{filepath.Clean(root) + sep, real + sep}
	var gone []string
	for dir := range projects {
		if !strings.HasPrefix(dir, prefixes[0]) && !strings.HasPrefix(dir, prefixes[1]) {
			continue
		}
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			gone = append(gone, dir)
		}
	}
	sort.Strings(gone)
	return gone
}

// atelierMCPServer is the local-scope MCP server entry for a workspace.
func atelierMCPServer(slug string) map[string]any {
	return map[string]any{
		"type":    "stdio",
		"command": selfPath(),
		"args":    []string{"mcp"},
		"env":     mcpEnv(slug),
	}
}

// mcpEnv is the environment atelier's MCP server is launched with, by either
// agent. It pins the workspace via ATELIER_SESSION and forwards the
// path-controlling env that is active now, so the server reads the same state,
// config, and ateliers root — critical under `make dev`, which relocates them.
func mcpEnv(slug string) map[string]string {
	env := map[string]string{"ATELIER_SESSION": slug}
	for _, k := range []string{"ATELIER_ROOT", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		if v := os.Getenv(k); v != "" {
			env[k] = v
		}
	}
	return env
}

// selfPath is this binary, for agents to launch as the MCP server.
func selfPath() string {
	if p, err := os.Executable(); err == nil {
		return p
	}
	return "atelier"
}

// EnsureWorkspaceGuide writes the default per-workspace guide to the central
// WorkspaceGuidePath if it does not exist yet, migrates unmodified legacy
// defaults (or the v1.0 Claude-specific opening line in edited guides) without
// clobbering user edits, and returns its path. Workspaces symlink to it (see
// LinkGuide).
func EnsureWorkspaceGuide() (string, error) {
	path := core.WorkspaceGuidePath()
	unlock, err := lockConfig(path)
	if err != nil {
		return "", err
	}
	defer unlock()

	// #nosec G304 -- Reads the owner's central workspace guide under XDG_CONFIG_HOME/atelier.
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return "", err
		}
		if err := writeConfig(path, []byte(workspaceGuide), 0o600); err != nil {
			return "", err
		}
		return path, nil
	}
	if err != nil {
		return "", err
	}
	updated, changed := migrateWorkspaceGuide(string(data))
	if !changed {
		return path, nil
	}
	if err := writeConfig(path, []byte(updated), 0o600); err != nil {
		return path, err
	}
	return path, nil
}

// LinkGuide links the central guide into a workspace under the name each agent
// reads — CLAUDE.md for Claude, AGENTS.md for Codex, Grok and Antigravity —
// so whichever agent the space runs, now or after a swap, has it. An
// existing file of either name is left alone.
func LinkGuide(root string) {
	guide, err := EnsureWorkspaceGuide()
	if err != nil && guide == "" {
		return
	}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		_ = os.Symlink(guide, filepath.Join(root, name))
	}
}

// hookCommand builds the guarded shell command atelier wires into agent k's
// lifecycle event. It is a no-op unless $ATELIER_SESSION is set, so a user's
// non-atelier sessions are unaffected, and unless $ATELIER_AGENT names k: a
// space's agent can start the other one on the side (codex-plugin-cc runs Codex
// from inside Claude), whose hooks must not report as the space's. Windows from
// before there was a choice have no $ATELIER_AGENT, and run Claude. It prints
// nothing: both agents add what some hooks print to the model's context.
func hookCommand(status string, k Kind) string {
	return `[ -n "$ATELIER_SESSION" ] && [ "${ATELIER_AGENT:-claude}" = ` + string(k) + ` ] && "${ATELIER_BIN:-atelier}" hook ` + status + " || true"
}

// atelierHook is one lifecycle event atelier listens to: the status it records,
// and a matcher narrowing which occurrences count ("" = all of them).
type atelierHook struct {
	status  string
	matcher string
}

// needsYou is the Notification matcher: only the notification types where Claude
// — or one of its background agents or teammates — is stopped on a decision
// from you. Left unmatched, the idle reminder Claude sends a minute after every
// finished turn would mark every idle agent blocked, and the attention badge
// would count all of them.
const needsYou = "permission_prompt|worker_permission_prompt|elicitation_dialog|elicitation_url_dialog|agent_needs_input"

// atelierHooks maps each Claude lifecycle event to the status the guarded
// `atelier hook` command records:
//   - UserPromptSubmit                 → working (a turn started)
//   - PreToolUse / PostToolUse         → working (a tool is in flight; also keeps
//     the status timestamp fresh through a long turn so it isn't decayed to idle)
//   - SessionStart                     → idle    (Claude is at its prompt — it
//     fires on startup, and also on --continue, /clear and compaction; after
//     a compaction mid-turn, the next tool flips it back to working)
//   - Notification, when Claude needs you → blocked
//   - Stop                             → idle    (the turn finished)
//   - StopFailure                      → blocked (an API error ended the turn —
//     above all a usage limit, which is when you hand the space to Codex)
func atelierHooks() map[string]atelierHook {
	return map[string]atelierHook{
		"UserPromptSubmit": {status: "working"},
		"SessionStart":     {status: "idle"},
		"PreToolUse":       {status: "working"},
		"PostToolUse":      {status: "working"},
		"Notification":     {status: "blocked", matcher: needsYou},
		"Stop":             {status: "idle"},
		"StopFailure":      {status: "blocked"},
	}
}

// claudeDir returns Claude Code's config directory. Claude honors
// $CLAUDE_CONFIG_DIR, which relocates BOTH its JSON config and its settings; the
// two live flat inside it (<dir>/.claude.json, <dir>/settings.json). When unset,
// Claude uses the legacy split: $HOME/.claude.json and $HOME/.claude/. Every
// atelier→Claude write MUST resolve through here, or it lands in a file Claude
// never reads (silent no-op for hooks, trust, and MCP registration).
func claudeDir() (dir string, legacy bool) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d, false
	}
	home, _ := os.UserHomeDir()
	return home, true
}

// claudeConfigJSON is Claude's main JSON store (projects, trust, MCP servers).
func claudeConfigJSON() string {
	dir, _ := claudeDir()
	return filepath.Join(dir, ".claude.json")
}

// settingsPath returns Claude's global settings file (hooks live here).
func settingsPath() string {
	dir, legacy := claudeDir()
	if legacy {
		return filepath.Join(dir, ".claude", "settings.json")
	}
	return filepath.Join(dir, "settings.json")
}

// InstallHooks merges atelier's lifecycle hooks into the user's global Claude
// settings (~/.claude/settings.json), preserving all existing content.
func InstallHooks() error { return installHooks(settingsPath(), Claude, atelierHooks(), 0o600) }

// installHooks merges one guarded command hook for agent k per lifecycle event
// in table into the "hooks" object of the JSON file at path — the same shape in Claude's
// settings and Codex's hooks.json — replacing any prior atelier hook for that
// event while keeping the user's own hooks and everything else in the file, and
// writes the result atomically.
func installHooks(path string, k Kind, table map[string]atelierHook, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()

	settings := map[string]any{}
	// #nosec G304 -- Reads the owner's agent config at its configured location to preserve their settings.
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		if err := json.Unmarshal(data, &settings); err != nil {
			return err
		}
		if settings == nil {
			return fmt.Errorf("%s: expected a JSON object", path)
		}
	}

	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}

	for event, h := range table {
		hooks[event] = mergeEventHook(hooks[event], hookCommand(h.status, k), h.matcher)
	}
	settings["hooks"] = hooks

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return writeConfig(path, out, mode)
}

// mergeEventHook returns the matcher-group list for one event with atelier's
// command present exactly once. It preserves any existing non-atelier groups
// (the user's own hooks) and drops stale atelier groups so re-running
// InstallHooks is idempotent. The Claude schema is a list of
// {"matcher": "...", "hooks":[{"type":"command","command":...}]} entries.
func mergeEventHook(existing any, cmd, matcher string) []any {
	var kept []any
	if list, ok := existing.([]any); ok {
		for _, g := range list {
			if !groupHasAtelierHook(g) {
				kept = append(kept, g)
			}
		}
	}
	group := map[string]any{
		"hooks": []any{
			map[string]any{"type": "command", "command": cmd},
		},
	}
	if matcher != "" {
		group["matcher"] = matcher
	}
	return append(kept, group)
}

// groupHasAtelierHook reports whether a matcher-group already contains an
// atelier-owned command hook (one that invokes `atelier hook`).
func groupHasAtelierHook(group any) bool {
	g, ok := group.(map[string]any)
	if !ok {
		return false
	}
	hooks, ok := g["hooks"].([]any)
	if !ok {
		return false
	}
	for _, h := range hooks {
		hm, ok := h.(map[string]any)
		if !ok {
			continue
		}
		if cmd, ok := hm["command"].(string); ok && (strings.Contains(cmd, "atelier hook ") || strings.Contains(cmd, `"${ATELIER_BIN:-atelier}" hook `)) {
			return true
		}
	}
	return false
}

// lockConfig serialises atelier's read-modify-write of one of Claude's config
// files, so two spaces created back to back can't each read the file, add
// themselves, and write — leaving only one of them registered. The lock lives in
// atelier's cache, not beside the file. Claude's own writes don't take it; the
// atomic replace in writeConfig is what keeps those from ever tearing the file.
func lockConfig(path string) (func(), error) {
	return core.LockFile(filepath.Join(core.CacheDir(), "locks", filepath.Base(path)+".lock"))
}

// writeConfig replaces one of the user's config files atomically — a temp file
// beside it, then a rename — so a crash never leaves it half-written:
//   - a symlink is written through, not replaced, so a dotfiles-managed file
//     stays managed (a read-only target fails loudly rather than being clobbered);
//   - the file keeps its permissions (defaultMode is only for a new file);
//   - each writer gets its own temp file, so two at once can't interleave.
func writeConfig(path string, data []byte, defaultMode os.FileMode) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := defaultMode
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".atelier-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// HookStatus is the status one of agent k's lifecycle events reports, given the
// status recorded before it, or "" to leave that alone. arg is the hook's
// argument: the status the event maps to, or "grok" for Grok's native events.
// payload is the event's JSON input, where the agent sends one.
func HookStatus(k Kind, arg string, payload []byte, prior core.AgentStatus) core.AgentStatus {
	if arg == "grok" {
		if k != Grok {
			return ""
		}
		return core.AgentStatus(GrokHookStatus(payload, string(prior)))
	}
	st := core.AgentStatus(arg)
	if st != core.StatusWorking && st != core.StatusIdle && st != core.StatusBlocked {
		return ""
	}
	switch k {
	case Claude, Codex:
		return nativeHookStatus(st, payload, prior)
	case Antigravity:
		// Its status line repaints all the time; only a change is an event.
		if st != core.StatusWorking && st == prior {
			return ""
		}
	}
	return st
}

// nativeHookStatus refines the status a Claude or Codex event maps to by its
// payload. A subagent's events (agent_id; the session is its parent's) report
// work, but never clear blocked: a background agent's tool call used to wipe
// the badge of a question or prompt still waiting on you. Its other events say
// nothing about the conversation (a Codex subagent's question is rejected), and
// one that needs you reaches the main session (Claude's Notification carries no
// agent_id). The cost: a subagent's prompt, once answered, stays blocked until
// the conversation moves on or you enter the space. A question
// (AskUserQuestion) blocks at once, not after the permission notification's
// delay.
func nativeHookStatus(st core.AgentStatus, payload []byte, prior core.AgentStatus) core.AgentStatus {
	var h struct {
		Event   string `json:"hook_event_name"`
		AgentID string `json:"agent_id"`
		Tool    string `json:"tool_name"`
	}
	// Without a payload (a hook run by hand) the event's own status stands. One
	// that does not parse (cut at hookInput's limit) could be a subagent's, so
	// it cannot report work over a prompt.
	if len(payload) > 0 && json.Unmarshal(payload, &h) != nil && st == core.StatusWorking {
		return ""
	}
	switch {
	case h.AgentID != "":
		if st == core.StatusWorking && prior != core.StatusBlocked {
			return st
		}
		return ""
	case h.Event == "PreToolUse" && h.Tool == "AskUserQuestion":
		return core.StatusBlocked
	}
	return st
}
