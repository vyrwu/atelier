package agent

import (
	"encoding/json"
	"testing"
	"time"
)

// agy 1.5.18 `-p /usage --output-format json`, descriptions trimmed, plus a
// made-up disabled window: real output had none.
const agyUsage = `{"conversation_id":"","status":"SUCCESS","response":"…","duration_seconds":0,"num_turns":0,
"usage":{"input_tokens":0,"output_tokens":0,"thinking_tokens":0,"cache_read_tokens":0,"total_tokens":0},
"command":{"name":"usage","data":{"groups":[
{"name":"Gemini Models","buckets":[
{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.9120079278945923,"reset_time":"2026-12-08T08:29:40Z"},
{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1,"reset_time":"2026-12-03T12:45:32Z"}]},
{"name":"Claude and GPT models","buckets":[
{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"},
{"id":"3p-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"},
{"id":"3p-daily","window":"daily","disabled":true,"remaining_fraction":0.5,"reset_time":"2026-12-04T00:00:00Z"}]}]}}}`

var agyNow = time.Date(2026, 12, 3, 7, 45, 0, 0, time.UTC)

func TestDecodeAntigravityUsage(t *testing.T) {
	u, err := decodeAntigravityUsage([]byte(agyUsage), agyNow)
	if err != nil {
		t.Fatal(err)
	}
	// Unstarted windows (a zero reset) and disabled ones are unknown, as in
	// the status line, so the other family does not add a column of dashes.
	if len(u.Buckets) != 2 || u.Buckets[0].ID != "gemini-5h" || u.Buckets[1].ID != "gemini-weekly" || !u.Observed.Equal(agyNow) {
		t.Fatalf("Antigravity usage = %+v", u)
	}
	five, week := u.Buckets[0].Primary, u.Buckets[1].Primary
	if *five.Used != 0 || five.Reset != time.Date(2026, 12, 3, 12, 45, 32, 0, time.UTC).Unix() || *week.Used != 8.7992 {
		t.Errorf("windows = %+v, %+v", five, week)
	}
	if d := u.Antigravity.Disabled; len(d) != 1 || d["3p-daily"] != time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("disabled windows = %v", d)
	}
	if got := plain(Antigravity, u, agyNow); got != " 8%" {
		t.Errorf("fetched Antigravity usage = %q", got)
	}
}

func TestDecodeAntigravityUsageSkipsUnreadableWindows(t *testing.T) {
	data, _ := json.Marshal(map[string]any{"status": "SUCCESS", "command": map[string]any{"name": "usage", "data": map[string]any{
		"groups": []any{map[string]any{"buckets": []any{
			map[string]any{"remaining_fraction": 0.5, "reset_time": "2026-12-04T00:00:00Z"},
			map[string]any{"id": "null", "reset_time": "2026-12-04T00:00:00Z"},
			map[string]any{"id": "over", "remaining_fraction": 1.5, "reset_time": "2026-12-04T00:00:00Z"},
			map[string]any{"id": "under", "remaining_fraction": -0.1, "reset_time": "2026-12-04T00:00:00Z"},
			map[string]any{"id": "now", "remaining_fraction": 0.5, "reset_time": agyNow},
			map[string]any{"id": "ok", "remaining_fraction": 0.5, "reset_time": "2026-12-04T00:00:00Z"},
		}}},
	}}})
	u, err := decodeAntigravityUsage(data, agyNow)
	if err != nil || len(u.Buckets) != 1 || u.Buckets[0].ID != "ok" || u.Antigravity.Disabled != nil {
		t.Errorf("unreadable windows = %+v, %v", u, err)
	}
}

func TestDecodeAntigravityUsageFailsClosed(t *testing.T) {
	for i, change := range []func(m, command map[string]any){
		func(m, _ map[string]any) { m["num_turns"] = 1 },
		func(m, _ map[string]any) { m["usage"].(map[string]any)["total_tokens"] = 12 },
		func(m, _ map[string]any) { m["conversation_id"] = "abc" },
		func(m, _ map[string]any) { m["status"] = "ERROR" },
		func(_, command map[string]any) { command["name"] = "model" },
		func(_, command map[string]any) { command["data"] = map[string]any{"groups": []any{}} },
	} {
		var m map[string]any
		if err := json.Unmarshal([]byte(agyUsage), &m); err != nil {
			t.Fatal(err)
		}
		change(m, m["command"].(map[string]any))
		data, _ := json.Marshal(m)
		if _, err := decodeAntigravityUsage(data, agyNow); err == nil {
			t.Errorf("case %d: accepted unsupported usage output", i)
		}
	}
}

// A native reading joins the TUIs' captures: it keeps their account and
// replaces their disabled windows with its own.
func TestAntigravityNativeReadingJoinsCaptures(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	native, err := decodeAntigravityUsage([]byte(agyUsage), agyNow)
	if err != nil {
		t.Fatal(err)
	}
	if withAntigravityAccount(native, Usage{}).Antigravity != nil {
		t.Fatal("a native reading claimed an account no TUI reported")
	}
	enabled := native
	enabled.Antigravity = &antigravityQuotaCache{}
	now := agyNow
	capture := func(instance string, quota map[string]any) Usage {
		t.Helper()
		t.Setenv(antigravityInstance, instance)
		now = now.Add(time.Second)
		data, _ := json.Marshal(map[string]any{"product": "antigravity", "workspace": map[string]string{"current_dir": root},
			"agent_state": "idle", "email": "a@example.invalid", "conversation_id": "c", "quota": quota})
		if _, err := CaptureAntigravity(data, root, now); err != nil {
			t.Fatal(err)
		}
		return LoadUsage(Antigravity)
	}
	five := "2026-12-03T12:45:32Z"
	captured := capture("tui", map[string]any{"gemini-5h": map[string]any{"disabled": true, "reset_time": five}})
	u := withAntigravityAccount(native, captured)
	if u.Antigravity.Account != captured.Antigravity.Account || len(u.Antigravity.Disabled) != 1 || u.Antigravity.Disabled["gemini-5h"] != 0 {
		t.Fatalf("native state = %+v, captured %+v", u.Antigravity, captured.Antigravity)
	}
	if d := withAntigravityAccount(enabled, captured).Antigravity.Disabled; d != nil {
		t.Fatalf("a native reading with every window enabled kept %v disabled", d)
	}
	if err := saveUsage(Antigravity, u); err != nil {
		t.Fatal(err)
	}
	// A peer that saw neither change: the re-enabled window takes its reading,
	// and the newly disabled one stays hidden.
	got := capture("peer", map[string]any{
		"gemini-5h": map[string]any{"remaining_fraction": 0.5, "reset_time": five},
		"3p-daily":  map[string]any{"remaining_fraction": 0.5, "reset_time": "2026-12-04T00:00:00Z"},
	})
	if len(got.Buckets) != 2 || got.Buckets[0].ID != "gemini-5h" || *got.Buckets[0].Primary.Used != 50 || *got.Buckets[1].Primary.Used != 8.7992 {
		t.Errorf("after a native reading, capture = %+v", got.Buckets)
	}
}

// A signed-out agy waits on a sign-in URL, so only an account a session has
// reported is asked for; with agy off PATH, an attempt is an error.
func TestAntigravityRefreshWaitsForASignedInSession(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("PATH", "")
	for _, state := range []*antigravityQuotaCache{nil, {}} {
		if err := saveUsage(Antigravity, Usage{Antigravity: state}); err != nil {
			t.Fatal(err)
		}
		if err := RefreshUsage(Antigravity); err != nil {
			t.Fatalf("fetched without a signed-in session (%+v): %v", state, err)
		}
	}
	if err := saveUsage(Antigravity, Usage{Antigravity: &antigravityQuotaCache{Account: "a"}}); err != nil {
		t.Fatal(err)
	}
	if err := RefreshUsage(Antigravity); err == nil {
		t.Fatal("a signed-in account was not fetched")
	}
	if err := RefreshUsage(Codex); err == nil {
		t.Fatal("the Antigravity guard held back another agent")
	}
}
