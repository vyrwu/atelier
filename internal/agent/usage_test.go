package agent

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCaptureClaudeUsage(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Now()
	data := []byte(`{"rate_limits":{"five_hour":{"used_percentage":0,"resets_at":2000000000},"seven_day":{"used_percentage":92.5,"resets_at":2000000001}}}`)
	if err := CaptureClaudeUsage(data, now); err != nil {
		t.Fatal(err)
	}
	u := LoadUsage(Claude)
	if len(u.Buckets) != 1 || *u.Buckets[0].Primary.Used != 0 || *u.Buckets[0].Secondary.Used != 92.5 {
		t.Fatalf("captured usage = %+v", u)
	}
	// A new session before its first response must not erase account usage
	// already reported by another session.
	if err := CaptureClaudeUsage([]byte(`{}`), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := LoadUsage(Claude); !got.Observed.Equal(now) {
		t.Errorf("empty session overwrote the observation: %+v", got)
	}
	fi, _ := os.Stat(usagePath(Claude))
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("usage cache mode = %o", fi.Mode().Perm())
	}
}

func TestClaudePartialCaptureKeepsBothWindows(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Now()
	first := []byte(`{"rate_limits":{"five_hour":{"used_percentage":25,"resets_at":2000000000},"seven_day":{"used_percentage":85,"resets_at":2000000001}}}`)
	partial := []byte(`{"rate_limits":{"seven_day":{"used_percentage":90,"resets_at":2000000001}}}`)
	if err := CaptureClaudeUsage(first, now); err != nil {
		t.Fatal(err)
	}
	if err := CaptureClaudeUsage(partial, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	u := LoadUsage(Claude)
	if u.Buckets[0].Primary == nil || *u.Buckets[0].Primary.Used != 25 || *u.Buckets[0].Secondary.Used != 90 {
		t.Fatalf("partial response erased another window: %+v", u)
	}
	// A stale session must not overwrite the account command's newer reading,
	// even if native refresh is temporarily failing.
	u.Source = "native"
	full := 100.0
	u.Buckets[0].Secondary.Used = &full
	if err := saveUsage(Claude, u); err != nil {
		t.Fatal(err)
	}
	if err := CaptureClaudeUsage(partial, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := LoadUsage(Claude); *got.Buckets[0].Secondary.Used != 100 || got.Source != "native" {
		t.Error("stale session headers replaced the native account reading")
	}
	// After the native 5h window expires, a capture can restore that window
	// while the still-applicable native weekly counter remains authoritative.
	afterReset := time.Unix(2000000000, 0)
	for _, tc := range []struct{ spent, want int }{{10, 10}, {20, 20}, {5, 20}, {30, 30}} {
		capture := fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":%d,"resets_at":2000018000},"seven_day":{"used_percentage":85,"resets_at":2000000001}}}`, tc.spent)
		if err := CaptureClaudeUsage([]byte(capture), afterReset); err != nil {
			t.Fatal(err)
		}
		got := LoadUsage(Claude)
		if *got.Buckets[0].Primary.Used != float64(tc.want) || *got.Buckets[0].Secondary.Used != 100 || got.Source != "statusline" {
			t.Fatalf("fallback did not preserve independent windows: %+v", got)
		}
	}
}

func render(k Kind, u Usage, now time.Time) string {
	text, _ := renderUsage(k, u, now)
	return text
}

// plain is k's rendered usage without its glyph or tmux styles.
func plain(k Kind, u Usage, now time.Time) string {
	got := render(k, u, now)
	for strings.Contains(got, "#[") {
		start := strings.Index(got, "#[")
		got = got[:start] + got[start+strings.Index(got[start:], "]")+1:]
	}
	return strings.TrimPrefix(got, k.Glyph())
}

func TestClaudeMissingWindowIsVisible(t *testing.T) {
	used := 85.0
	u := Usage{Observed: time.Now(), Source: "native", Buckets: []UsageBucket{{Secondary: &UsageWindow{Used: &used, Minutes: 10080, Reset: 2000000000}}}}
	if got := plain(Claude, u, time.Now()); got != " 85% 5h —" {
		t.Errorf("missing window disappeared: %q", got)
	}
	if got := plain(Claude, Usage{}, time.Now()); got != " — 5h —" {
		t.Errorf("unknown Claude usage = %q", got)
	}
}

func TestShortWindowShowsOnlyNearItsLimit(t *testing.T) {
	now := time.Now()
	reset := now.Add(time.Hour).Unix()
	pct := func(v float64) *float64 { return &v }
	bucket := func(five *float64) UsageBucket {
		return UsageBucket{Primary: &UsageWindow{Used: five, Minutes: 300, Reset: reset}, Secondary: &UsageWindow{Used: pct(10), Minutes: 10080, Reset: reset}}
	}
	for i, tc := range []struct {
		k      Kind
		bucket UsageBucket
		want   string
	}{
		{Claude, bucket(pct(50)), " 10%"},
		{Claude, bucket(pct(80.9)), " 10%"},      // shown as 80%, not above it
		{Claude, bucket(nil), " 10% 5h —"},       // unknown is not low
		{Claude, bucket(pct(81)), " 10% 5h 81%"}, // the 5h follows the weekly
		{Claude, UsageBucket{Primary: &UsageWindow{Used: pct(20), Minutes: 300, Reset: reset}}, " — 5h 20%"},
		{Codex, bucket(pct(20)), " 10%"},
		{Codex, bucket(pct(85)), " 10% 5h 85%"},
		{Codex, bucket(pct(150)), " 10% 5h —"},
		{Codex, UsageBucket{Primary: &UsageWindow{Used: pct(30), Minutes: 300, Reset: now.Unix()}, Secondary: &UsageWindow{Used: pct(10), Minutes: 10080, Reset: reset}}, " 10% 5h —"},
		{Codex, UsageBucket{Primary: &UsageWindow{Used: pct(20), Minutes: 300, Reset: reset}, Secondary: &UsageWindow{Used: pct(10), Minutes: 10080, Reset: now.Unix()}}, " — 5h 20%"},
		{Codex, UsageBucket{Primary: &UsageWindow{Used: pct(20), Minutes: 300, Reset: reset}}, " 5h 20%"},
		{Codex, UsageBucket{Primary: &UsageWindow{Used: pct(20), Minutes: 300, Reset: reset}, Secondary: &UsageWindow{Used: pct(5), Reset: reset}}, " 5h 20% plan 5%"},
	} {
		if got := plain(tc.k, Usage{Observed: now, Source: "native", Buckets: []UsageBucket{tc.bucket}}, now); got != tc.want {
			t.Errorf("%s bucket %d: %q, want %q", tc.k, i, got, tc.want)
		}
	}
	// Each Codex bucket is judged on its own.
	two := Usage{Observed: now, Buckets: []UsageBucket{bucket(pct(20)), bucket(pct(85))}}
	two.Buckets[0].ID, two.Buckets[1].ID = "codex", "spark"
	if got := plain(Codex, two, now); got != " codex: 10% spark: 10% 5h 85%" {
		t.Errorf("two Codex buckets = %q", got)
	}
}

func TestUsageStatusNamesTheWeekOnce(t *testing.T) {
	now := time.Now()
	spent := 10.0
	week := Usage{Observed: now, Source: "native", Buckets: []UsageBucket{{Secondary: &UsageWindow{Used: &spent, Minutes: 10080, Reset: now.Add(time.Hour).Unix()}}}}
	got := UsageStatus(map[Kind]Usage{Claude: week, Codex: week}, now)
	if strings.Count(got, "7d") != 1 || !strings.HasSuffix(got, " 7d spent") {
		t.Errorf("weekly status = %q", got)
	}
	plan := Usage{Observed: now, Buckets: []UsageBucket{{Primary: &UsageWindow{Used: &spent, Reset: now.Add(time.Hour).Unix()}}}}
	if got := UsageStatus(map[Kind]Usage{Grok: plan}, now); strings.Contains(got, "7d") || !strings.HasSuffix(got, " spent") {
		t.Errorf("status without a weekly window = %q", got)
	}
	gemini := Usage{Observed: now, Buckets: []UsageBucket{{ID: "gemini-weekly", Primary: &UsageWindow{Used: &spent, Reset: now.Add(time.Hour).Unix()}}}}
	if got := UsageStatus(map[Kind]Usage{Antigravity: gemini}, now); strings.Count(got, "7d") != 1 || !strings.HasSuffix(got, " 7d spent") {
		t.Errorf("Antigravity weekly status = %q", got)
	}
}

func TestDecodeCodexUsage(t *testing.T) {
	now := time.Now()
	for _, data := range []string{
		`{"rateLimits":{"limitId":"codex","primary":{"usedPercent":15,"windowDurationMins":300,"resetsAt":2000000000}}}`,
		`{"rateLimitsByLimitId":{"codex":{"primary":{"usedPercent":15,"windowDurationMins":300,"resetsAt":2000000000}}}}`,
	} {
		u, err := decodeCodexUsage([]byte(data), now)
		if err != nil || len(u.Buckets) != 1 || u.Buckets[0].ID != "codex" || *u.Buckets[0].Primary.Used != 15 {
			t.Errorf("decoded %s: %+v, %v", data, u, err)
		}
	}
	u, err := decodeCodexUsage([]byte(`{"rateLimitsByLimitId":{"z":{"limitName":"extra"},"codex":{"primary":{"usedPercent":0}}}}`), now)
	if err != nil || len(u.Buckets) != 2 || u.Buckets[0].ID != "codex" || u.Buckets[1].ID != "z" {
		t.Errorf("multiple buckets = %+v, %v", u, err)
	}
}

func TestUsageStatusColorsAndExpiry(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		spent float64
		want  string
	}{
		{0, "#[fg=colour71]0%"},
		{74, "#[fg=colour71]74%"},
		{75, "#[fg=colour179]75%"},
		{89, "#[fg=colour179]89%"},
		{90, "#[fg=colour167]90%"},
		{99.7, "#[fg=colour167]99%"},
		{100, "#[fg=colour167]100%"},
	} {
		w := &UsageWindow{Used: &tc.spent, Minutes: 300, Reset: now.Add(time.Hour).Unix()}
		u := Usage{Observed: now, Buckets: []UsageBucket{{Primary: w}}}
		got := UsageStatus(map[Kind]Usage{Claude: u, Codex: u}, now)
		if !strings.Contains(got, tc.want) || !strings.Contains(got, "#[fg=colour209]\uec82") || !strings.Contains(got, "#[fg=colour39]\uec81") {
			t.Errorf("spent %v: %q", tc.spent, got)
		}
		// Expiry is unknown, not an invented replenished allowance.
		w.Reset = now.Unix()
		if expired := render(Codex, u, now); strings.Contains(expired, "%") || !strings.Contains(expired, "5h —") {
			t.Errorf("expired quota = %q", expired)
		}
	}
	unknown := UsageStatus(map[Kind]Usage{Claude: {}, Codex: {}}, now)
	if strings.Contains(unknown, "%") || !strings.Contains(unknown, " —") {
		t.Errorf("unknown usage = %q", unknown)
	}
}

func TestUsageStatusFreshnessAndLabels(t *testing.T) {
	now := time.Now()
	u := Usage{Observed: now, Buckets: []UsageBucket{{ID: "codex"}}}
	if strings.Contains(render(Codex, u, now), "~") {
		t.Error("fresh Codex data marked stale")
	}
	if !strings.Contains(render(Codex, u, now.Add(UsageStale(Codex)+2*time.Minute)), "~") || !strings.Contains(render(Claude, u, now), "~") {
		t.Error("last observed usage must be marked cached")
	}
	u.Buckets = append(u.Buckets, UsageBucket{Name: "#[fg=red]\n#{shell}"})
	got := render(Codex, u, now)
	if strings.Contains(got, "#{shell}") || strings.Contains(got, "#[fg=red]") || strings.Contains(got, "\n") {
		t.Errorf("provider label escaped into tmux format: %q", got)
	}
}

func TestAntigravityWindowLabels(t *testing.T) {
	now := time.Now()
	window := func(id string, spent float64) UsageBucket {
		return UsageBucket{ID: id, Name: id, Primary: &UsageWindow{Used: &spent, Reset: now.Add(time.Hour).Unix()}}
	}
	show := func(buckets ...UsageBucket) string {
		got := plain(Antigravity, Usage{Observed: now, Buckets: buckets}, now)
		if strings.Contains(got, "~") {
			t.Fatalf("antigravity estimate marked stale: %s", got)
		}
		return got
	}
	five, weekly := window("gemini-5h", 9.8), window("gemini-weekly", 2.5)
	expired, stale := window("gemini-weekly", 2.5), window("gemini-5h", 9.8)
	expired.Primary.Reset, stale.Primary.Reset = now.Unix(), now.Unix()
	for _, tc := range []struct {
		buckets []UsageBucket
		want    string
	}{
		{[]UsageBucket{weekly, five}, " 2%"},
		{[]UsageBucket{expired, five}, " — 5h 9%"},
		{[]UsageBucket{weekly, stale}, " 2% 5h —"},
		{[]UsageBucket{window("gemini-5h", 85), weekly}, " 2% 5h 85%"},
		{[]UsageBucket{window("weekly", 40)}, " 40%"},
		{[]UsageBucket{window("gemini-12h", 1), five, window("gemini-7d", 3)}, " 3% 12h 1%"},
		{[]UsageBucket{window("gemini-daily", 1), window("gemini-30m", 2)}, " 30m 2% 1d 1%"},
		{[]UsageBucket{five, window("gemini-30m", 2)}, " 30m 2% 5h 9%"},
		{[]UsageBucket{weekly, five, window("claude-5h", 50)}, " claude: 5h 50% gemini: 2%"},
		{[]UsageBucket{five, window("gemini-pro-5h", 1), weekly}, " gemini: 2% gemini-pro: 5h 1%"},
		{[]UsageBucket{five, window("weekly", 40)}, " weekly: 40% gemini: 5h 9%"},
		{[]UsageBucket{window("tokens", 20)}, " tokens: 20%"},
		{[]UsageBucket{five, window("gemini-tokens", 20), weekly}, " gemini: 2% gemini-tokens: 20%"},
		{[]UsageBucket{window("gemini-36h", 1), window("gemini-05h", 2), window("gemini-90m", 3)}, " gemini-05h: 2% gemini-36h: 1% gemini-90m: 3%"},
		// The cache is hand-editable JSON; a missing window must not crash the bar.
		{[]UsageBucket{{ID: "gemini-5h"}}, " gemini-5h: —"},
	} {
		if got := show(tc.buckets...); got != tc.want {
			t.Errorf("rendered %q, want %q", got, tc.want)
		}
	}
	cached := []UsageBucket{weekly, five}
	show(cached...)
	if cached[0].ID != "gemini-weekly" || cached[1].Name != "gemini-5h" || cached[1].Primary.Minutes != 0 {
		t.Errorf("rendering changed the cached reading: %+v", cached)
	}
}

func TestUsageCacheSeparatesAgentHomes(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	one := usagePath(Codex)
	t.Setenv("CODEX_HOME", t.TempDir())
	if usagePath(Codex) == one {
		t.Error("two agent homes share account usage")
	}
}

func TestInstallClaudeUsagePreservesSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	data := []byte(`{"statusLine":{"type":"command","command":"my-status --format 'hello'","padding":2},"model":"opus"}`)
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallClaudeUsage(root); err != nil {
		t.Fatal(err)
	}
	localPath := filepath.Join(root, ".claude", "settings.local.json")
	local, _ := os.ReadFile(localPath)
	var cfg struct {
		Status struct {
			Command string `json:"command"`
			Padding int    `json:"padding"`
		} `json:"statusLine"`
	}
	if err := json.Unmarshal(local, &cfg); err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(cfg.Status.Command)
	original, err := base64.StdEncoding.DecodeString(strings.Trim(fields[len(fields)-1], "'"))
	if err != nil || string(original) != "my-status --format 'hello'" || cfg.Status.Padding != 2 {
		t.Errorf("lost custom status command/settings: %s (%v)", local, err)
	}
	if err := InstallClaudeUsage(root); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(localPath)
	if string(again) != string(local) {
		t.Error("a second install nested the wrapper or changed settings")
	}
	// The capture lives in the project, not in the user's global config.
	got, _ := os.ReadFile(path)
	if string(got) != string(data) || !json.Valid(got) {
		t.Error("InstallClaudeUsage changed global settings")
	}
	// A local layout override must survive refreshing an inherited command.
	var edited map[string]any
	if err := json.Unmarshal(local, &edited); err != nil {
		t.Fatal(err)
	}
	edited["statusLine"].(map[string]any)["padding"] = 5
	local, err = json.Marshal(edited)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, local, 0o600); err != nil {
		t.Fatal(err)
	}
	// Generated local wrappers must keep following inherited settings, while
	// commands explicitly authored in settings.local.json remain local.
	for _, tc := range []struct{ path, command, want string }{
		{path, "updated-global", "updated-global"},
		{filepath.Join(root, ".claude", "settings.json"), "project-status", "project-status"},
		{localPath, "local-status", "local-status"},
		{filepath.Join(root, ".claude", "settings.json"), "new-project-status", "local-status"},
	} {
		padding := 2
		if tc.path == localPath {
			padding = 5
		}
		data := fmt.Sprintf(`{"statusLine":{"type":"command","command":%q,"padding":%d}}`, tc.command, padding)
		if err := os.WriteFile(tc.path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := InstallClaudeUsage(root); err != nil {
			t.Fatal(err)
		}
		local, _ := os.ReadFile(localPath)
		cfg.Status.Padding = 0
		if err := json.Unmarshal(local, &cfg); err != nil {
			t.Fatal(err)
		}
		fields := strings.Fields(cfg.Status.Command)
		original, err := base64.StdEncoding.DecodeString(strings.Trim(fields[len(fields)-1], "'"))
		if err != nil || string(original) != tc.want {
			t.Fatalf("wrapped status = %q, %v, want %q", original, err, tc.want)
		}
		if cfg.Status.Padding != 5 {
			t.Fatalf("local padding reverted to %d, want 5", cfg.Status.Padding)
		}
	}
}

func TestInstallClaudeUsageWithoutCustomStatus(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	for range 2 {
		if err := InstallClaudeUsage(root); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(settingsPath(), []byte(`{"statusLine":{"type":"command","command":"configured-later"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallClaudeUsage(root); err != nil {
		t.Fatal(err)
	}
	local, _ := os.ReadFile(filepath.Join(root, ".claude", "settings.local.json"))
	if !strings.Contains(string(local), base64.StdEncoding.EncodeToString([]byte("configured-later"))) {
		t.Error("a status command configured after capture installation was ignored")
	}
}
