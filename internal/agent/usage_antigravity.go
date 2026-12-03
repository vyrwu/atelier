package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

// agy answers read-only slash commands in print mode without a model turn or a
// conversation, so the reading outlives a session's last status line. Every
// run otherwise leaves a new log file.
func readAntigravityUsage() (Usage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "agy", "-p", "/usage", "--output-format", "json", "--log-file", "/dev/null")
	cmd.Dir = filepath.Dir(usagePath(Antigravity))
	cmd.Env = withoutSpace(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		return Usage{}, err
	}
	return decodeAntigravityUsage(out, time.Now())
}

// decodeAntigravityUsage fails closed unless the envelope is the native
// command's, and keeps the windows the status-line capture would keep.
func decodeAntigravityUsage(data []byte, now time.Time) (Usage, error) {
	var result struct {
		Status       string `json:"status"`
		Conversation string `json:"conversation_id"`
		Turns        int    `json:"num_turns"`
		Tokens       struct {
			Total int `json:"total_tokens"`
		} `json:"usage"`
		Command struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Buckets []struct {
						ID        string    `json:"id"`
						Remaining *float64  `json:"remaining_fraction"`
						Reset     time.Time `json:"reset_time"`
						Disabled  bool      `json:"disabled"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return Usage{}, err
	}
	if result.Command.Name != "usage" || result.Status != "SUCCESS" || result.Turns != 0 || result.Tokens.Total != 0 || result.Conversation != "" {
		return Usage{}, fmt.Errorf("antigravity: native non-interactive /usage unavailable")
	}
	if len(result.Command.Data.Groups) == 0 {
		return Usage{}, fmt.Errorf("antigravity: no quota groups in /usage response")
	}
	u := Usage{Observed: now, Source: "native", Antigravity: &antigravityQuotaCache{}}
	for _, g := range result.Command.Data.Groups {
		for _, b := range g.Buckets {
			reset, q := b.Reset.Unix(), b.Remaining
			switch {
			case b.ID == "" || reset <= now.Unix():
			case b.Disabled:
				// As the capture records it, so a TUI replaying its last
				// enabled sample cannot bring the window back.
				if u.Antigravity.Disabled == nil {
					u.Antigravity.Disabled = map[string]int64{}
				}
				u.Antigravity.Disabled[b.ID] = reset
			case q != nil && *q >= 0 && *q <= 1:
				used := antigravitySpent(*q)
				u.Buckets = append(u.Buckets, UsageBucket{ID: b.ID, Name: b.ID, Primary: &UsageWindow{Used: &used, Reset: reset}})
			}
		}
	}
	slices.SortFunc(u.Buckets, func(a, b UsageBucket) int { return cmp.Compare(a.ID, b.ID) })
	return u, nil
}

// withAntigravityAccount files a native reading under the account the TUIs
// last captured: /usage names none, and runs under the same login. Before any
// capture there is no account to claim, and the first TUI report takes over.
func withAntigravityAccount(native, cached Usage) Usage {
	if cached.Antigravity == nil {
		native.Antigravity = nil
		return native
	}
	state := *native.Antigravity
	state.Account = cached.Antigravity.Account
	native.Antigravity = &state
	return native
}
