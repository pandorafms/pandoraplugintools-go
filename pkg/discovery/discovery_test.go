package discovery_test

import (
	"encoding/json"
	"testing"

	pptdiscovery "github.com/pandorafms/pandoraplugintools-go/pkg/discovery"
)

func TestSetSummaryReplacesData(t *testing.T) {
	d := pptdiscovery.New()
	d.SetSummaryValue("stale", 1)

	d.SetSummary(map[string]any{"total agents": 3})

	if len(d.Summary) != 1 {
		t.Fatalf("expected summary to be replaced, got %v", d.Summary)
	}
	if d.Summary["total agents"] != 3 {
		t.Fatalf("expected total agents to be 3, got %v", d.Summary["total agents"])
	}
}

func TestSetSummaryValueSetsKey(t *testing.T) {
	d := pptdiscovery.New()

	d.SetSummaryValue("total agents", 1)

	if d.Summary["total agents"] != 1 {
		t.Fatalf("expected total agents to be 1, got %v", d.Summary["total agents"])
	}
}

func TestAddSummaryValueSetsWhenMissing(t *testing.T) {
	d := pptdiscovery.New()

	if err := d.AddSummaryValue("total agents", 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if d.Summary["total agents"] != 1 {
		t.Fatalf("expected total agents to be 1, got %v", d.Summary["total agents"])
	}
}

func TestAddSummaryValueAccumulatesByType(t *testing.T) {
	cases := []struct {
		name     string
		first    any
		second   any
		expected any
	}{
		{"int", 1, 2, 3},
		{"float64", 1.5, 2.5, 4.0},
		{"string", "a", "b", "ab"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := pptdiscovery.New()

			if err := d.AddSummaryValue("key", tc.first); err != nil {
				t.Fatalf("unexpected error on first add: %v", err)
			}
			if err := d.AddSummaryValue("key", tc.second); err != nil {
				t.Fatalf("unexpected error on second add: %v", err)
			}

			if d.Summary["key"] != tc.expected {
				t.Fatalf("expected %v, got %v", tc.expected, d.Summary["key"])
			}
		})
	}
}

func TestAddSummaryValueRejectsTypeMismatch(t *testing.T) {
	d := pptdiscovery.New()

	if err := d.AddSummaryValue("key", 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := d.AddSummaryValue("key", "not an int"); err == nil {
		t.Fatalf("expected error on type mismatch, got nil")
	}
}

func TestSetErrorLevel(t *testing.T) {
	d := pptdiscovery.New()

	d.SetErrorLevel(2)

	if d.ErrorLevel != 2 {
		t.Fatalf("expected error level 2, got %d", d.ErrorLevel)
	}
}

func TestAddInfoAppends(t *testing.T) {
	d := pptdiscovery.New()

	d.SetInfo("line1\n")
	d.AddInfo("line2\n")

	if d.Info != "line1\nline2\n" {
		t.Fatalf("unexpected info: %q", d.Info)
	}
}

func TestSetMonitoringDataReplaces(t *testing.T) {
	d := pptdiscovery.New()
	d.AddMonitoringData(map[string]any{"module": "stale"})

	d.SetMonitoringData([]map[string]any{{"module": "cpu"}})

	if len(d.MonitoringData) != 1 {
		t.Fatalf("expected monitoring data to be replaced, got %v", d.MonitoringData)
	}
}

func TestAddMonitoringDataAppends(t *testing.T) {
	d := pptdiscovery.New()

	d.AddMonitoringData(map[string]any{"module": "cpu"})
	d.AddMonitoringData(map[string]any{"module": "mem"})

	if len(d.MonitoringData) != 2 {
		t.Fatalf("expected 2 monitoring entries, got %d", len(d.MonitoringData))
	}
}

func TestOutputJSONOmitsEmptyFields(t *testing.T) {
	d := pptdiscovery.New()

	out, err := d.OutputJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}

	if len(parsed) != 0 {
		t.Fatalf("expected empty JSON object, got %v", parsed)
	}
}

func TestOutputJSONIncludesPopulatedFields(t *testing.T) {
	d := pptdiscovery.New()
	d.SetSummaryValue("total agents", 2)
	d.SetInfo("done")
	d.AddMonitoringData(map[string]any{"module": "cpu"})

	out, err := d.OutputJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}

	if _, ok := parsed["summary"]; !ok {
		t.Fatalf("expected summary key in output: %v", parsed)
	}
	if _, ok := parsed["info"]; !ok {
		t.Fatalf("expected info key in output: %v", parsed)
	}
	if _, ok := parsed["monitoring_data"]; !ok {
		t.Fatalf("expected monitoring_data key in output: %v", parsed)
	}
}

// The discovery server decodes plugin output with Perl's decode_json after
// reading it through a UTF-8 layer, which fails with "Wide character" on raw
// non-ASCII bytes. Python's json.dumps escapes them, so the payload must too.
func assertASCII(t *testing.T, out string) {
	t.Helper()

	for i := 0; i < len(out); i++ {
		if out[i] >= 0x7f {
			t.Fatalf("payload must be ASCII only, found byte 0x%02x at %d in %q", out[i], i, out)
		}
	}
}

func TestOutputJSONEscapesNonASCIILikePython(t *testing.T) {
	d := pptdiscovery.New()
	d.AddInfo("2 of 47 — ñandú é\n")

	out, err := d.OutputJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertASCII(t, out)

	const want = `{"info":"2 of 47 \u2014 \u00f1and\u00fa \u00e9\n"}`
	if out != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}

	var decoded map[string]string
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("output is not valid json: %v", err)
	}
	if decoded["info"] != "2 of 47 — ñandú é\n" {
		t.Fatalf("round trip changed the text: %q", decoded["info"])
	}
}

func TestOutputJSONEscapesCharactersOutsideBMPAsSurrogatePairs(t *testing.T) {
	d := pptdiscovery.New()
	d.SetInfo("ok 😀")

	out, err := d.OutputJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if out != `{"info":"ok \ud83d\ude00"}` {
		t.Fatalf("got %s", out)
	}
}

func TestOutputJSONEscapesNestedStringsAndDEL(t *testing.T) {
	d := pptdiscovery.New()
	d.AddMonitoringData(map[string]any{"agent_alias": "Servidor ñ\x7f"})

	out, err := d.OutputJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	assertASCII(t, out)

	var decoded struct {
		Data []map[string]string `json:"monitoring_data"`
	}
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("output is not valid json: %v", err)
	}
	if decoded.Data[0]["agent_alias"] != "Servidor ñ\x7f" {
		t.Fatalf("round trip changed the text: %q", decoded.Data[0]["agent_alias"])
	}
}

func TestOutputJSONKeepsASCIIPayloadUnchanged(t *testing.T) {
	d := pptdiscovery.New()
	d.SetSummaryValue("Total Agents", 1)
	d.SetInfo("plain text")

	out, err := d.OutputJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if out != `{"info":"plain text","summary":{"Total Agents":1}}` {
		t.Fatalf("ASCII payloads must not change, got %s", out)
	}
}
