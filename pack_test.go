package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEstimateTokens(t *testing.T) {
	if EstimateTokens("") != 0 {
		t.Fatal("empty")
	}
	n := EstimateTokens("abcd") // 4 runes → 1 token
	if n != 1 {
		t.Fatalf("got %d", n)
	}
	n = EstimateTokens(strings.Repeat("x", 40))
	if n != 10 {
		t.Fatalf("got %d want 10", n)
	}
}

func TestDictRoundtrip(t *testing.T) {
	d := map[string]string{"PO": "poem", "C": "compress"}
	s := ApplyDict("write a poem about compress", d)
	if !strings.Contains(s, "$PO") || !strings.Contains(s, "$C") {
		t.Fatalf("apply failed: %q", s)
	}
	back := ExpandDict(s, d)
	if back != "write a poem about compress" {
		t.Fatalf("expand failed: %q", back)
	}
	// must NOT eat substring inside "compression"
	s2 := ApplyDict("haiku about compression", d)
	if strings.Contains(s2, "$Cion") || !strings.Contains(s2, "compression") {
		t.Fatalf("substring trap: %q", s2)
	}
}

func TestParseTasksLines(t *testing.T) {
	ts, err := ParseTasksJSON("poem|hello\nsummarize|theme\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 2 || ts[0].Op != "poem" || ts[1].Op != "summarize" {
		t.Fatalf("%+v", ts)
	}
}

func TestParseTasksJSON(t *testing.T) {
	ts, err := ParseTasksJSON(`[{"id":1,"op":"poem","prompt":"x"}]`)
	if err != nil || len(ts) != 1 || ts[0].Prompt != "x" {
		t.Fatalf("%v %+v", err, ts)
	}
}

func TestBuildPackDemo(t *testing.T) {
	pk := BuildPack(DemoPoemBatch(), DefaultDict, nil, OutContract{Fmt: "json", PerTask: true}, Budget{})
	if pk.Meta.Tasks != 4 {
		t.Fatalf("tasks %d", pk.Meta.Tasks)
	}
	if pk.Meta.EstTokensIn < 1 {
		t.Fatal("tokens")
	}
	if pk.StateHash == "" {
		t.Fatal("hash")
	}
	raw := PackJSON(pk, false)
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		t.Fatal("json")
	}
	if pk.Meta.Compression <= 0 {
		t.Fatal("compression")
	}
}

func TestScore(t *testing.T) {
	s := Score(4, 400, 200)
	if s["tokens_saved"].(int) <= 0 {
		t.Fatalf("%v", s)
	}
	if s["compression"].(float64) < 2 {
		t.Fatalf("ratio %v", s["compression"])
	}
}

func TestCallToolDemo(t *testing.T) {
	out := callTool("ctxpack_demo", json.RawMessage(`{"arguments":{"indent":true}}`))
	if !strings.Contains(out, `"batch"`) {
		t.Fatal(out)
	}
	ex := callTool("ctxpack_ntask_explain", json.RawMessage(`{"arguments":{"example":"sende mir ein Gedicht"}}`))
	if !strings.Contains(ex, "N-Task") {
		t.Fatal(ex)
	}
}

func TestMCPToolsListNonEmpty(t *testing.T) {
	if len(toolsList()) < 5 {
		t.Fatal("tools")
	}
}
