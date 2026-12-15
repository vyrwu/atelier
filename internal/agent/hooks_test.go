package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vyrwu/atelier/internal/core"
)

// The status the overlay shows is only ever as right as this map. #91 in v0 was
// exactly this table being wrong — a finished turn reported as still running.
func TestAtelierHooksMapping(t *testing.T) {
	want := map[string]string{
		"UserPromptSubmit": "working",
		"SessionStart":     "idle", // also fires on --continue, /clear, compaction: at the prompt, not working
		"PreToolUse":       "working",
		"PostToolUse":      "working",
		"Notification":     "blocked", // Claude needs the user
		"Stop":             "idle",    // the turn finished — idle, not working
		"StopFailure":      "blocked", // an API error (a usage limit) ended the turn: swap it
	}
	got := atelierHooks()
	if len(got) != len(want) {
		t.Fatalf("hook events = %v, want %v", got, want)
	}
	for event, status := range want {
		if got[event].status != status {
			t.Errorf("%s → %q, want %q", event, got[event].status, status)
		}
	}
}

// Only the notifications where Claude is stopped on you may mark an agent
// blocked. Claude also sends an idle reminder a minute after every finished
// turn; unmatched, that turned every idle agent blocked and lit the badge.
func TestNotificationMatchesOnlyWhatNeedsYou(t *testing.T) {
	m := atelierHooks()["Notification"].matcher
	for _, want := range []string{"permission_prompt", "worker_permission_prompt", "elicitation_dialog", "agent_needs_input"} {
		if !strings.Contains(m, want) {
			t.Errorf("matcher %q misses %q", m, want)
		}
	}
	if strings.Contains(m, "idle_prompt") {
		t.Errorf("matcher %q includes the idle reminder", m)
	}
	for event, h := range atelierHooks() {
		if event != "Notification" && h.matcher != "" {
			t.Errorf("%s has a matcher %q; only Notification should", event, h.matcher)
		}
	}
}

// What a Claude or Codex event reports depends on who sent it. A subagent's
// events — in the background, often after the turn has ended — report work but
// never clear blocked: they used to wipe the badge of a question or prompt that
// was still waiting on you.
func TestNativeHookStatus(t *testing.T) {
	const (
		w, i, b = core.StatusWorking, core.StatusIdle, core.StatusBlocked
	)
	sub := `{"hook_event_name":"PostToolUse","agent_id":"a1","tool_name":"Bash"}`
	cases := []struct {
		name    string
		arg     string
		payload string
		prior   core.AgentStatus
		want    core.AgentStatus
	}{
		{"main tool", "working", `{"hook_event_name":"PostToolUse","tool_name":"Bash"}`, b, w},
		{"main stop", "idle", `{"hook_event_name":"Stop"}`, w, i},
		{"no payload", "working", ``, i, w},
		{"subagent keeps working fresh", "working", sub, w, w},
		{"background work after the turn", "working", sub, i, w},
		{"subagent beside a prompt", "working", sub, b, ""},
		{"subagent before any report", "working", sub, "", w},
		{"notification", "blocked", `{"hook_event_name":"Notification","notification_type":"worker_permission_prompt"}`, w, b},
		{"question", "working", `{"hook_event_name":"PreToolUse","tool_name":"AskUserQuestion"}`, w, b},
		{"answered", "working", `{"hook_event_name":"PostToolUse","tool_name":"AskUserQuestion"}`, b, w},
		{"resume", "idle", `{"hook_event_name":"SessionStart","source":"resume"}`, w, i},
		{"unknown status", "busy", ``, i, ""},
		// Cut at the read limit, it could be a subagent's: no work over a prompt.
		{"truncated tool", "working", `{"hook_event_name":"PostToolUse","agent_id":"a1","tool_respo`, b, ""},
		{"truncated stop", "idle", `{"hook_event_name":"Stop","last_assistant_mess`, w, i},
	}
	for _, k := range []Kind{Claude, Codex} {
		for _, c := range cases {
			if got := HookStatus(k, c.arg, []byte(c.payload), c.prior); got != c.want {
				t.Errorf("%s %s: %q after %q = %q, want %q", k, c.name, c.arg, c.prior, got, c.want)
			}
		}
	}
	// A Codex subagent's question is rejected (no PostToolUse follows): it must
	// not leave the space blocked.
	q := []byte(`{"hook_event_name":"PreToolUse","tool_name":"request_user_input","agent_id":"t2"}`)
	if got := HookStatus(Codex, "blocked", q, core.StatusWorking); got != "" {
		t.Errorf("codex subagent question = %q, want none", got)
	}
	// Nor may a subagent settle the conversation.
	stop := []byte(`{"hook_event_name":"SessionStart","agent_id":"t2"}`)
	if got := HookStatus(Codex, "idle", stop, core.StatusWorking); got != "" {
		t.Errorf("codex subagent idle = %q, want none", got)
	}
}

func TestHookStatusPerAgent(t *testing.T) {
	// Antigravity's status line repaints constantly: an unchanged idle or
	// blocked is no event, while working always refreshes its timestamp.
	if got := HookStatus(Antigravity, "idle", nil, core.StatusIdle); got != "" {
		t.Errorf("antigravity idle repaint = %q, want none", got)
	}
	if got := HookStatus(Antigravity, "working", nil, core.StatusWorking); got != core.StatusWorking {
		t.Errorf("antigravity working repaint = %q, want working", got)
	}
	if got := HookStatus(Codex, "blocked", nil, core.StatusWorking); got != core.StatusBlocked {
		t.Errorf("codex blocked = %q", got)
	}
	// Grok's native events are read only from Grok.
	stop := []byte(`{"hook_event_name":"stop"}`)
	if got := HookStatus(Claude, "grok", stop, core.StatusWorking); got != "" {
		t.Errorf("grok event under claude = %q, want none", got)
	}
	if got := HookStatus(Grok, "grok", stop, core.StatusWorking); got != core.StatusIdle {
		t.Errorf("grok stop = %q, want idle", got)
	}
}

// The matcher is written into the hook group, where Claude reads it.
func TestMergeEventHookWritesTheMatcher(t *testing.T) {
	groups := mergeEventHook(nil, hookCommand("blocked", Claude), needsYou)
	g, ok := groups[0].(map[string]any)
	if !ok || g["matcher"] != needsYou {
		t.Errorf("group = %+v, want matcher %q", groups[0], needsYou)
	}
	if _, has := mergeEventHook(nil, hookCommand("idle", Claude), "")[0].(map[string]any)["matcher"]; has {
		t.Error("an unmatched hook was written with a matcher key")
	}
}

// The hook lands in the user's global settings and fires for their own Claude
// sessions too, so it must be a no-op without $ATELIER_SESSION and must never
// fail a turn.
func TestHookCommandIsGuarded(t *testing.T) {
	cmd := hookCommand("working", Claude)
	if !strings.Contains(cmd, `[ -n "$ATELIER_SESSION" ]`) {
		t.Errorf("hookCommand = %q, want it guarded on $ATELIER_SESSION", cmd)
	}
	// Each agent's hooks answer only for a window running that agent; a window
	// from before there was a choice runs Claude.
	if !strings.Contains(cmd, `[ "${ATELIER_AGENT:-claude}" = claude ]`) {
		t.Errorf("hookCommand = %q, want it guarded on $ATELIER_AGENT", cmd)
	}
	if c := hookCommand("idle", Codex); !strings.Contains(c, `[ "${ATELIER_AGENT:-claude}" = codex ]`) {
		t.Errorf("codex hookCommand = %q, want it guarded on $ATELIER_AGENT = codex", c)
	}
	if !strings.HasSuffix(cmd, "|| true") {
		t.Errorf("hookCommand = %q, want it to always succeed", cmd)
	}
	if !strings.Contains(cmd, `"${ATELIER_BIN:-atelier}" hook working`) {
		t.Errorf("hookCommand = %q, want it to record the status", cmd)
	}
}

// Claude honours $CLAUDE_CONFIG_DIR and relocates BOTH files into it, flat.
// Writing to the legacy path when it is set is a silent no-op — hooks that never
// fire, so every space looks idle forever.
func TestClaudeConfigPaths(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/custom/claude")
	if got, want := settingsPath(), "/custom/claude/settings.json"; got != want {
		t.Errorf("settingsPath() = %q, want %q", got, want)
	}
	if got, want := claudeConfigJSON(), "/custom/claude/.claude.json"; got != want {
		t.Errorf("claudeConfigJSON() = %q, want %q", got, want)
	}

	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	if got, want := settingsPath(), filepath.Join(home, ".claude", "settings.json"); got != want {
		t.Errorf("legacy settingsPath() = %q, want %q", got, want)
	}
	if got, want := claudeConfigJSON(), filepath.Join(home, ".claude.json"); got != want {
		t.Errorf("legacy claudeConfigJSON() = %q, want %q", got, want)
	}
}

// mergeEventHook edits a file the user owns. It must add atelier's hook exactly
// once, keep every hook that isn't atelier's, and drop a stale atelier hook
// rather than stacking a second copy on every install.
func TestMergeEventHook(t *testing.T) {
	cmd := hookCommand("working", Claude)
	userGroup := map[string]any{
		"matcher": "Bash",
		"hooks":   []any{map[string]any{"type": "command", "command": "my-own-linter"}},
	}
	staleGroup := map[string]any{
		"hooks": []any{map[string]any{"type": "command", "command": `[ -n "$ATELIER_SESSION" ] && atelier hook old-status || true`}},
	}

	got := mergeEventHook([]any{userGroup, staleGroup}, cmd, "")
	if len(got) != 2 {
		t.Fatalf("groups = %d, want the user's one plus atelier's one", len(got))
	}
	if !reflectDeepEqualish(got[0], userGroup) {
		t.Errorf("user's hook group was not preserved: %+v", got[0])
	}
	if countAtelierCommands(got) != 1 {
		t.Errorf("atelier commands = %d, want exactly one", countAtelierCommands(got))
	}
	if !strings.Contains(flatten(got), jsonBody(cmd)) {
		t.Errorf("current atelier command missing from %+v", got)
	}

	// Re-running install is idempotent — the second pass must not grow the list.
	again := mergeEventHook(got, cmd, "")
	if len(again) != len(got) || countAtelierCommands(again) != 1 {
		t.Errorf("not idempotent: %d groups, %d atelier commands", len(again), countAtelierCommands(again))
	}

	// No prior hooks for the event at all (nil, or a value of the wrong shape).
	for name, existing := range map[string]any{"nil": nil, "wrong-shape": "garbage"} {
		if g := mergeEventHook(existing, cmd, ""); len(g) != 1 || countAtelierCommands(g) != 1 {
			t.Errorf("%s existing: got %+v", name, g)
		}
	}
}

func TestGroupHasAtelierHook(t *testing.T) {
	cases := map[string]struct {
		group any
		want  bool
	}{
		"atelier":     {map[string]any{"hooks": []any{map[string]any{"command": "atelier hook idle"}}}, true},
		"user":        {map[string]any{"hooks": []any{map[string]any{"command": "atelier-other-tool"}}}, false},
		"empty-hooks": {map[string]any{"hooks": []any{}}, false},
		"no-hooks":    {map[string]any{"matcher": "Bash"}, false},
		"not-a-map":   {"garbage", false},
		"nil":         {nil, false},
	}
	for name, c := range cases {
		if got := groupHasAtelierHook(c.group); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

// InstallHooks rewrites the user's settings.json. Anything already in that file
// — their hooks, their unrelated settings — must survive untouched.
func TestInstallHooksPreservesSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	path := filepath.Join(dir, "settings.json")

	existing := `{
	  "model": "opus",
	  "permissions": {"allow": ["Bash(ls:*)"]},
	  "hooks": {
	    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "my-own-linter"}]}]
	  }
	}`
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := InstallHooks(); err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("settings.json is no longer valid JSON: %v", err)
	}
	if got["model"] != "opus" {
		t.Errorf("unrelated setting lost: %+v", got["model"])
	}
	if got["permissions"] == nil {
		t.Error("permissions block lost")
	}

	hooks, ok := got["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("hooks = %+v", got["hooks"])
	}
	for event := range atelierHooks() {
		groups, ok := hooks[event].([]any)
		if !ok || countAtelierCommands(groups) != 1 {
			t.Errorf("%s: got %+v, want exactly one atelier hook", event, hooks[event])
		}
	}
	if !strings.Contains(flatten(hooks["PreToolUse"].([]any)), "my-own-linter") {
		t.Error("the user's own PreToolUse hook was dropped")
	}

	// Installing twice is how an upgrade lands — it must not accumulate hooks.
	if err := InstallHooks(); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var twice map[string]any
	if err := json.Unmarshal(data, &twice); err != nil {
		t.Fatal(err)
	}
	hooks2 := twice["hooks"].(map[string]any)
	for event := range atelierHooks() {
		if n := countAtelierCommands(hooks2[event].([]any)); n != 1 {
			t.Errorf("%s after a second install: %d atelier hooks, want 1", event, n)
		}
	}
}

// A fresh machine has no settings file (and no .claude dir) — install must
// create both rather than fail.
func TestInstallHooksFromNothing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "nested"))

	if err := InstallHooks(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "nested", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got["hooks"].(map[string]any)) != len(atelierHooks()) {
		t.Errorf("hooks = %+v", got["hooks"])
	}
}

func countAtelierCommands(groups []any) int {
	n := 0
	for _, g := range groups {
		if groupHasAtelierHook(g) {
			n++
		}
	}
	return n
}

// jsonBody is s as it appears inside a marshalled JSON document (quotes escaped).
func jsonBody(s string) string {
	return strings.Trim(flatten(s), `"`)
}

func flatten(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func reflectDeepEqualish(a, b any) bool { return flatten(a) == flatten(b) }

// A dotfiles-managed settings file is a symlink. It is written through, not
// replaced by a plain file — which silently detached it from the dotfiles repo.
func TestWriteConfigWritesThroughASymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles-settings.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "settings.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeConfig(link, []byte(`{"x":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced by a regular file")
	}
	if got, _ := os.ReadFile(target); string(got) != `{"x":1}` {
		t.Errorf("target = %q, want the new content", got)
	}
	if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want the file's own 0600 kept", fi.Mode().Perm())
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".*atelier-*")); len(matches) != 0 {
		t.Errorf("temp files left behind: %v", matches)
	}
}

// Spaces created back to back each register themselves in Claude's config. The
// read-modify-write is locked and each writer has its own temp file, so none is
// lost — before, the last writer won and the others had no MCP tools.
func TestPrepareProjectConcurrently(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const n = 12
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			errs <- PrepareProject(filepath.Join("/spaces", strconv.Itoa(i)), "s")
		}(i)
	}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("config corrupted: %v", err)
	}
	if got := len(cfg["projects"].(map[string]any)); got != n {
		t.Errorf("%d of %d spaces registered — updates were lost", got, n)
	}
}

// PruneProjects edits a file Claude owns: it may drop only entries for
// directories under the root that are gone, keep everything else byte-for-byte
// in meaning, and leave the file alone when the root itself is missing.
func TestPruneProjects(t *testing.T) {
	cfgDir, root := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfgDir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	live := filepath.Join(root, "live")
	if err := os.Mkdir(live, 0o755); err != nil {
		t.Fatal(err)
	}
	gone, goneWT := filepath.Join(root, "gone"), filepath.Join(root, "gone", "repo", "branch")
	outside := filepath.Join(t.TempDir(), "missing-elsewhere")
	sibling := root + "-other/x" // shares the root's prefix, isn't under it
	cfg := map[string]any{
		"theme": "dark",
		"projects": map[string]any{
			live: map[string]any{"hasTrustDialogAccepted": true}, gone: map[string]any{}, goneWT: map[string]any{},
			outside: map[string]any{}, sibling: map[string]any{},
		},
	}
	data, _ := json.Marshal(cfg)
	path := filepath.Join(cfgDir, ".claude.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := PruneProjects(root, true)
	if err != nil || strings.Join(got, ",") != gone+","+goneWT {
		t.Fatalf("dry run = %v, %v; want [%s %s]", got, err, gone, goneWT)
	}
	if after, _ := os.ReadFile(path); string(after) != string(data) {
		t.Fatal("a dry run rewrote the file")
	}

	if _, err := PruneProjects(root, false); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	var out map[string]any
	if err := json.Unmarshal(after, &out); err != nil {
		t.Fatal(err)
	}
	projects := out["projects"].(map[string]any)
	for _, k := range []string{live, outside, sibling} {
		if _, ok := projects[k]; !ok {
			t.Errorf("%s was dropped", k)
		}
	}
	for _, k := range []string{gone, goneWT} {
		if _, ok := projects[k]; ok {
			t.Errorf("%s was kept", k)
		}
	}
	if out["theme"] != "dark" {
		t.Error("other settings were lost")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600 kept", fi.Mode().Perm())
	}

	// An unmounted root makes every space look deleted: touch nothing.
	if got, _ := PruneProjects(filepath.Join(root, "not-mounted"), false); len(got) != 0 {
		t.Errorf("missing root pruned %v", got)
	}
}

// EnsureWorkspaceGuide creates the guide on a fresh machine, upgrades
// unmodified earlier defaults whole, rewrites only the legacy Claude-specific
// opening line in edited guides (which causes Antigravity to fail with HTTP
// 429), and leaves current or unrelated custom guides untouched.
func TestEnsureWorkspaceGuideMigratesLegacyDefaults(t *testing.T) {
	setup := func(t *testing.T) string {
		t.Helper()
		cfg, cache := t.TempDir(), t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		t.Setenv("XDG_CACHE_HOME", cache)
		return filepath.Join(cfg, "atelier", "WORKSPACE_CLAUDE.md")
	}

	t.Run("fresh install writes current guide", func(t *testing.T) {
		wantPath := setup(t)
		gotPath, err := EnsureWorkspaceGuide()
		if err != nil {
			t.Fatal(err)
		}
		if gotPath != wantPath {
			t.Fatalf("path = %q, want %q", gotPath, wantPath)
		}
		got, err := os.ReadFile(gotPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != workspaceGuide {
			t.Errorf("guide did not match current default")
		}
		if fi, _ := os.Stat(gotPath); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
		}
	})

	for i, legacy := range legacyWorkspaceGuides() {
		t.Run("unmodified legacy default "+strconv.Itoa(i), func(t *testing.T) {
			path := setup(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := EnsureWorkspaceGuide(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != workspaceGuide {
				t.Errorf("legacy default was not upgraded to current guide:\n%s", got)
			}
		})
	}

	t.Run("edited guide replaces only legacy identity phrase through symlink", func(t *testing.T) {
		path := setup(t)
		target := filepath.Join(t.TempDir(), "dotfiles-guide.md")
		edited := "# Working inside an atelier workspace\n\n" +
			legacyGuideIdentity + ": custom intro.\n\n- Keep my custom rule.\n"
		if err := os.WriteFile(target, []byte(edited), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		if _, err := EnsureWorkspaceGuide(); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatal("symlink was replaced by a regular file")
		}
		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.ReplaceAll(edited, legacyGuideIdentity, currentGuideIdentity)
		if string(got) != want {
			t.Errorf("target =\n%s\nwant:\n%s", got, want)
		}
		if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o640 {
			t.Errorf("mode = %v, want 0640 preserved", fi.Mode().Perm())
		}
	})

	t.Run("current or custom guide without legacy phrase is untouched", func(t *testing.T) {
		for name, body := range map[string]string{
			"current": workspaceGuide,
			"custom":  "# My custom guide\n\nDo great work.\n",
		} {
			t.Run(name, func(t *testing.T) {
				path := setup(t)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				old := time.Now().Add(-time.Hour).Truncate(time.Second)
				if err := os.Chtimes(path, old, old); err != nil {
					t.Fatal(err)
				}
				if _, err := EnsureWorkspaceGuide(); err != nil {
					t.Fatal(err)
				}
				fi, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if !fi.ModTime().Equal(old) {
					t.Errorf("guide was rewritten unnecessarily (mtime %v != %v)", fi.ModTime(), old)
				}
			})
		}
	})
}

// LinkGuide ensures both CLAUDE.md and AGENTS.md point to the central guide
// without replacing an existing file of either name.
func TestLinkGuideBackfillsMissingSymlink(t *testing.T) {
	cfg, cache, space := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", cache)

	// Simulate a pre-Codex space that only had CLAUDE.md (or a custom file).
	if err := os.WriteFile(filepath.Join(space, "CLAUDE.md"), []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	LinkGuide(space)

	if got, _ := os.ReadFile(filepath.Join(space, "CLAUDE.md")); string(got) != "keep me" {
		t.Errorf("existing CLAUDE.md was overwritten: %q", got)
	}
	wantTarget := filepath.Join(cfg, "atelier", "WORKSPACE_CLAUDE.md")
	gotTarget, err := os.Readlink(filepath.Join(space, "AGENTS.md"))
	if err != nil || gotTarget != wantTarget {
		t.Errorf("AGENTS.md -> %q (%v), want %q", gotTarget, err, wantTarget)
	}
}
