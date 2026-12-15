package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vyrwu/atelier/internal/core"
)

// tmux quantises every colour a program emits down to the 256-palette unless it
// is told the terminal can take 24-bit — which is why a theme can look flatter
// inside atelier than the same tool run outside it. The capability is read from
// the terminal atelier was launched from, never assumed.
func TestRGBSettingFollowsTheTerminal(t *testing.T) {
	cases := map[string]bool{
		"truecolor": true,
		"24bit":     true,
		"TrueColor": true, // case is not the terminal's contract to keep
		"":          false,
		"yes":       false,
	}
	for colorterm, want := range cases {
		t.Setenv("COLORTERM", colorterm)
		got := strings.Contains(rgbSetting(), "RGB")
		if got != want {
			t.Errorf("COLORTERM=%q: advertises RGB = %v, want %v", colorterm, got, want)
		}
	}
	t.Setenv("COLORTERM", "truecolor")
	if s := rgbSetting(); !strings.HasSuffix(s, "\n") {
		t.Errorf("setting must end the line it is spliced into: %q", s)
	}
}

// The fallback title is cut on characters, never inside one.
func TestDeterministicTitleCutsOnRunes(t *testing.T) {
	long := strings.Repeat("zażółć gęślą jaźń ", 6)
	got := deterministicTitle(long)
	if !utf8.ValidString(got) {
		t.Fatalf("title is not valid UTF-8: %q", got)
	}
	if n := utf8.RuneCountInString(got); n > 61 {
		t.Errorf("title is %d characters, want at most 60 plus the ellipsis", n)
	}
	if got := deterministicTitle("  short   task  "); got != "short task" {
		t.Errorf("short title = %q", got)
	}
}

// Bindings drift when the binary is rebuilt or upgraded under a running server:
// the old ones call actions the new binary no longer has, and a key silently
// does nothing. refreshBindings, run from the popup and the window keys, puts
// the current ones back — judged by what the server last sourced, not by the
// file, which can be current while the server never loaded it.
func TestRefreshBindingsFollowsTheServer(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("ATELIER_SOCKET", "atelier-test-no-server") // sourcing fails harmlessly
	path := filepath.Join(cfg, "atelier", "atelier.tmux")
	frag, version := bindingsFragment()

	live := "an-older-version"
	orig := liveBindings
	liveBindings = func() string { return live }
	t.Cleanup(func() { liveBindings = orig })

	// The file is already current, but the server has older bindings: write and
	// source anyway.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(frag), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	refreshBindings()
	if fi, _ := os.Stat(path); fi.ModTime().Equal(old) {
		t.Error("server had stale bindings but they were not re-sourced")
	}

	// The server has the current bindings: nothing to do.
	live = version
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	refreshBindings()
	if fi, _ := os.Stat(path); !fi.ModTime().Equal(old) {
		t.Error("bindings rewritten although the server was current")
	}
}

// M-x opens the overlay straight onto the swap confirm for the space it was
// pressed in, capturing the client first like every other popup key.
func TestFragmentBindsSwap(t *testing.T) {
	frag, _ := bindingsFragment()
	for _, line := range strings.Split(frag, "\n") {
		if strings.HasPrefix(line, "bind -n M-x ") {
			if !strings.Contains(line, "@atelier_outer") || !strings.HasSuffix(line, ` open --swap"`) {
				t.Errorf("M-x binding = %q", line)
			}
			return
		}
	}
	t.Error("no M-x binding")
}

// The status line names the window — the agent, or "Command Line" — after the
// title; a long title is cut short so that name is never what gets cut.
func TestStatusLeftKeepsTheWindowName(t *testing.T) {
	frag, _ := bindingsFragment()
	for _, line := range strings.Split(frag, "\n") {
		if !strings.HasPrefix(line, "set -g status-left ") {
			continue
		}
		if !strings.Contains(line, "#{=/50/…:@atelier_title}") {
			t.Errorf("status-left = %q, want the title truncated", line)
		}
		if !strings.Contains(line, "#{@atelier_agent}") || !strings.Contains(line, "Command Line") {
			t.Errorf("status-left = %q, want the agent's name and the shell's", line)
		}
		return
	}
	t.Error("no status-left")
}

// Sourcing the fragment is what records its version in the server.
func TestFragmentRecordsItsVersion(t *testing.T) {
	frag, version := bindingsFragment()
	if !strings.HasSuffix(frag, "set -g @atelier_bindings \""+version+"\"\n") {
		t.Errorf("fragment does not end by recording %q", version)
	}
	if len(version) != 16 {
		t.Errorf("version = %q, want a 16-hex-digit hash", version)
	}
}

// Upgrading under a live server refreshes bindings and migrates stale
// workspace guides once, while steady-state popup opens stay off disk.
func TestRefreshBindingsMigratesGuidesOnUpgrade(t *testing.T) {
	cfg, cache, state, root := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("ATELIER_ROOT", root)
	t.Setenv("ATELIER_SOCKET", "atelier-test-no-server")

	guidePath := core.WorkspaceGuidePath()
	if err := os.MkdirAll(filepath.Dir(guidePath), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := "# Working inside an atelier workspace\n\nYou are Claude Code running in an **atelier workspace**: test.\n"
	if err := os.WriteFile(guidePath, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	activeDir := filepath.Join(root, "active-space")
	retiredDir := filepath.Join(root, "retired-space")
	for _, dir := range []string{activeDir, retiredDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(guidePath, filepath.Join(dir, "CLAUDE.md")); err != nil {
			t.Fatal(err)
		}
	}
	if err := core.Update(func(s *core.State) {
		s.Workspaces = []core.Workspace{
			{Slug: "active-space", Session: "active-space"},
			{Slug: "retired-space", Session: "retired-space", Retired: true},
		}
	}); err != nil {
		t.Fatal(err)
	}

	_, version := bindingsFragment()
	live := version
	orig := liveBindings
	liveBindings = func() string { return live }
	t.Cleanup(func() { liveBindings = orig })

	// Current bindings: hot path does not rewrite the guide or walk spaces.
	refreshBindings()
	if got, _ := os.ReadFile(guidePath); string(got) != legacy {
		t.Errorf("guide migrated although bindings were already current")
	}
	if _, err := os.Lstat(filepath.Join(activeDir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("AGENTS.md created although bindings were already current")
	}

	// Stale bindings (upgraded binary): guide migrates and active space gets AGENTS.md.
	live = "an-older-version"
	refreshBindings()
	got, err := os.ReadFile(guidePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "You are Claude Code") || !strings.Contains(string(got), "You are a coding agent") {
		t.Errorf("guide not migrated on upgrade:\n%s", got)
	}
	if target, err := os.Readlink(filepath.Join(activeDir, "AGENTS.md")); err != nil || target != guidePath {
		t.Errorf("active AGENTS.md -> %q (%v), want %q", target, err, guidePath)
	}
	if _, err := os.Lstat(filepath.Join(retiredDir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("retired space should not be touched by launch sync")
	}
}

// The hook command is wired into the user's GLOBAL Claude settings, so it runs
// for their own non-atelier sessions too. Without $ATELIER_SESSION it must do
// nothing at all — not read stdin, and not write a status file.
func TestHookIsGuarded(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("ATELIER_SESSION", "")
	if err := hook("working"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "atelier", "agents")); !os.IsNotExist(err) {
		t.Error("an unguarded hook wrote status for a non-atelier session")
	}
}
