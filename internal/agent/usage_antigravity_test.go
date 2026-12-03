package agent

import (
	"testing"
	"time"
)

// agy 1.5.18 `-p /usage --output-format json`, descriptions trimmed.
const agyUsage = `{"conversation_id":"","status":"SUCCESS","response":"…","duration_seconds":0,"num_turns":0,
"usage":{"input_tokens":0,"output_tokens":0,"thinking_tokens":0,"cache_read_tokens":0,"total_tokens":0},
"command":{"name":"usage","data":{"groups":[
{"name":"Gemini Models","buckets":[
{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.9120079278945923,"reset_time":"2026-12-08T08:29:40Z"},
{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1,"reset_time":"2026-12-03T12:45:32Z"}]},
{"name":"Claude and GPT models","buckets":[
{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"},
{"id":"3p-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"},
{"id":"3p-daily","window":"daily","disabled":true,"reset_time":"2026-12-04T00:00:00Z"}]}]}}}`

func TestDecodeAntigravityUsage(t *testing.T) {
	now := time.Date(2026, 12, 3, 7, 45, 0, 0, time.UTC)
	u, err := decodeAntigravityUsage([]byte(agyUsage), now)
	if err != nil {
		t.Fatal(err)
	}
	// Unstarted windows (a zero reset) and disabled ones are unknown, as in
	// the status line, so the other family does not add a column of dashes.
	if len(u.Buckets) != 2 || u.Buckets[0].ID != "gemini-5h" || u.Buckets[1].ID != "gemini-weekly" || !u.Observed.Equal(now) {
		t.Fatalf("Antigravity usage = %+v", u)
	}
	five, week := u.Buckets[0].Primary, u.Buckets[1].Primary
	if *five.Used != 0 || five.Reset != time.Date(2026, 12, 3, 12, 45, 32, 0, time.UTC).Unix() || *week.Used != 8.7992 {
		t.Errorf("windows = %+v, %+v", five, week)
	}
	if got := plain(Antigravity, u, now); got != " 8%" {
		t.Errorf("fetched Antigravity usage = %q", got)
	}
}

func TestDecodeAntigravityUsageFailsClosed(t *testing.T) {
	for _, input := range []string{
		`{"status":"SUCCESS","num_turns":1,"command":{"name":"usage"}}`,
		`{"status":"SUCCESS","usage":{"total_tokens":12},"command":{"name":"usage"}}`,
		`{"status":"SUCCESS","conversation_id":"abc","command":{"name":"usage"}}`,
		`{"status":"ERROR","command":{"name":"usage"}}`,
		`{"status":"SUCCESS","response":"a model reply"}`,
		`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[]}}}`,
	} {
		if _, err := decodeAntigravityUsage([]byte(input), time.Now()); err == nil {
			t.Errorf("accepted unsupported usage output: %s", input)
		}
	}
}
