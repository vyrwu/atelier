package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

func grokHome() string {
	if dir := os.Getenv("GROK_HOME"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".grok")
}

// Grok accepts project hooks, so its setup stays inside the space.
func prepareGrok(dir, slug string) error {
	path := filepath.Join(dir, ".grok", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()
	cfg := map[string]any{}
	// #nosec G304 -- Reads the owner-controlled workspace config to preserve existing settings.
	if data, err := os.ReadFile(path); err == nil {
		if err := toml.Unmarshal(data, &cfg); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	servers, ok := cfg["mcp_servers"].(map[string]any)
	if !ok {
		if _, exists := cfg["mcp_servers"]; exists {
			return fmt.Errorf("%s: mcp_servers must be a table", path)
		}
		servers = map[string]any{}
	}
	servers["atelier"] = map[string]any{"command": selfPath(), "args": []string{"mcp"}, "env": mcpEnv(slug)}
	cfg["mcp_servers"] = servers
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(cfg); err != nil {
		return err
	}
	if err := writeConfig(path, b.Bytes(), 0o600); err != nil {
		return err
	}
	table := map[string]atelierHook{}
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Notification", "Stop", "StopFailure", "StopCancelled", "SessionEnd"} {
		table[event] = atelierHook{status: "grok"}
	}
	return installHooks(filepath.Join(dir, ".grok", "hooks", "atelier.json"), Grok, table, 0o600)
}

// GrokHookStatus interprets Grok's native payloads. A subagent's events
// (subagentType) report work but never settle the parent's status or clear
// blocked, as for Claude and Codex; its notifications count, since they fire
// only while a prompt is actually on screen. Unknown events leave the previous
// status alone.
func GrokHookStatus(data []byte, prior string) string {
	var h struct {
		Event            string `json:"hook_event_name"`
		GrokEvent        string `json:"hookEventName"`
		Subagent         string `json:"subagentType"`
		Tool             string `json:"tool_name"`
		GrokTool         string `json:"toolName"`
		Notification     string `json:"notification_type"`
		GrokNotification string `json:"notificationType"`
	}
	if json.Unmarshal(data, &h) != nil {
		return ""
	}
	// Native event values are snake_case; the compatibility alias uses
	// PascalCase. Keep either envelope usable without requiring both.
	if h.GrokEvent != "" {
		h.Event = h.GrokEvent
	}
	if h.GrokTool != "" {
		h.Tool = h.GrokTool
	}
	if h.GrokNotification != "" {
		h.Notification = h.GrokNotification
	}
	event := strings.ReplaceAll(strings.ToLower(h.Event), "_", "")
	st := ""
	switch event {
	case "sessionstart", "sessionend", "stop", "stopcancelled":
		st = "idle"
	case "stopfailure":
		st = "blocked"
	case "userpromptsubmit", "posttooluse":
		st = "working"
	case "pretooluse":
		// ask_user_question natively; AskQuestion on the daemon route.
		st = "working"
		if h.Tool == "ask_user_question" || h.Tool == "AskQuestion" {
			st = "blocked"
		}
	case "notification":
		switch h.Notification {
		case "permission_prompt", "elicitation_dialog":
			return "blocked"
		case "idle_prompt":
			if h.Subagent != "" {
				return ""
			}
			// Grok sends this delayed reminder even after StopFailure. Keep
			// the failure visible until the operator returns or starts a turn.
			if prior != "blocked" {
				return "idle"
			}
		}
		return ""
	}
	if h.Subagent != "" && (st != "working" || prior == "blocked") {
		return ""
	}
	return st
}
