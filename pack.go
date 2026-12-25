package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Task is one atomic unit of work inside a single API call (N-task batching).
type Task struct {
	ID      int               `json:"id"`
	Op      string            `json:"op"`                // e.g. poem, review, gen, fix, summarize
	Prompt  string            `json:"prompt"`            // free text intent
	Target  string            `json:"target,omitempty"`  // file/symbol/topic
	Params  map[string]string `json:"params,omitempty"`  // structured knobs
	OutHint string            `json:"out,omitempty"`     // desired output shape
}

// Pack is the dense API payload: dict + delta + batch + output contract.
type Pack struct {
	Dict      map[string]string `json:"dict,omitempty"`
	StateHash string            `json:"state_hash,omitempty"`
	Delta     []string          `json:"delta,omitempty"`
	Batch     []Task            `json:"batch"`
	Out       OutContract       `json:"out"`
	Budget    Budget            `json:"budget,omitempty"`
	Meta      Meta              `json:"meta"`
}

type OutContract struct {
	Fmt       string   `json:"fmt"` // json|diff|text
	Fields    []string `json:"fields,omitempty"`
	NoProse   bool     `json:"no_prose,omitempty"`
	PerTask   bool     `json:"per_task,omitempty"`
	MaxOutTok int      `json:"max_out_tok,omitempty"`
}

type Budget struct {
	MaxInTok  int `json:"max_in_tok,omitempty"`
	MaxOutTok int `json:"max_out_tok,omitempty"`
}

type Meta struct {
	Version       string  `json:"v"`
	Tasks         int     `json:"tasks"`
	EstTokensIn   int     `json:"est_tokens_in"`
	EstChars      int     `json:"est_chars"`
	NaiveChars    int     `json:"naive_chars"`
	Compression   float64 `json:"compression_ratio"` // naive/packed, higher = better pack
	SurrealScore  float64 `json:"surreal_score"`
	DictEntries   int     `json:"dict_entries"`
	DeltaEntries  int     `json:"delta_entries"`
}

// DefaultDict: short IDs for recurring concepts (stable prefix → prompt cache friendly).
var DefaultDict = map[string]string{
	"P":  "project",
	"S":  "constraint",
	"D":  "decision",
	"F":  "file",
	"T":  "test",
	"R":  "review",
	"G":  "generate",
	"X":  "fix",
	"C":  "compress",
	"NP": "no_prose",
	"JS": "json_only",
	"DF": "unified_diff",
	"PO": "poem",
	"SM": "summarize",
	"EX": "explain",
}

// EstimateTokens: rough GPT-style heuristic (~4 chars/token for mixed DE/EN code).
func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	n := utf8.RuneCountInString(s)
	t := (n + 3) / 4
	if t < 1 {
		t = 1
	}
	return t
}

func hashState(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// ApplyDict replaces whole-word phrases with $ID markers (longest-first).
// Substring traps avoided: "compress" must not eat "compression".
func ApplyDict(text string, dict map[string]string) string {
	if text == "" || len(dict) == 0 {
		return text
	}
	type kv struct{ k, v string }
	var pairs []kv
	for k, v := range dict {
		if v != "" {
			pairs = append(pairs, kv{k, v})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if len(pairs[i].v) != len(pairs[j].v) {
			return len(pairs[i].v) > len(pairs[j].v)
		}
		return pairs[i].k < pairs[j].k
	})
	out := text
	for _, p := range pairs {
		// (?i) case-insensitive whole word (ASCII word boundary)
		// IMPORTANT: ReplaceAllString treats $ as expansion → use $$ for literal $.
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(p.v) + `\b`)
		out = re.ReplaceAllString(out, "$$"+p.k)
	}
	return out
}

// ExpandDict turns $ID back into phrases.
func ExpandDict(text string, dict map[string]string) string {
	if text == "" || len(dict) == 0 {
		return text
	}
	type kv struct{ k, v string }
	var pairs []kv
	for k, v := range dict {
		pairs = append(pairs, kv{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool { return len(pairs[i].k) > len(pairs[j].k) })
	out := text
	for _, p := range pairs {
		out = strings.ReplaceAll(out, "$"+p.k, p.v)
	}
	return out
}

// BuildPack constructs a dense multi-task payload.
func BuildPack(tasks []Task, dict map[string]string, delta []string, out OutContract, budget Budget) Pack {
	if dict == nil {
		dict = map[string]string{}
		for k, v := range DefaultDict {
			dict[k] = v
		}
	}
	// normalize task IDs + apply dict to prompts
	// naive = estimated multi-turn chat cost (system tax per turn + verbose prompt)
	const systemTaxPerTurn = 200
	naive := strings.Builder{}
	for i := range tasks {
		if tasks[i].ID == 0 {
			tasks[i].ID = i + 1
		}
		if tasks[i].Op == "" {
			tasks[i].Op = "do"
		}
		// verbose single-turn style (what users actually type N times)
		naive.WriteString(fmt.Sprintf(
			"[turn %d system≈%d tok] Please %s the following carefully and explain: target=%s request=%s. Return full prose.\n",
			i+1, systemTaxPerTurn, tasks[i].Op, tasks[i].Target, tasks[i].Prompt,
		))
		tasks[i].Prompt = ApplyDict(tasks[i].Prompt, dict)
		tasks[i].Target = ApplyDict(tasks[i].Target, dict)
		if tasks[i].OutHint == "" && out.Fmt != "" {
			tasks[i].OutHint = out.Fmt
		}
	}
	if out.Fmt == "" {
		out.Fmt = "json"
	}
	if !out.PerTask && len(tasks) > 1 {
		out.PerTask = true
	}
	if len(out.Fields) == 0 {
		out.Fields = []string{"id", "op", "result", "notes"}
	}

	stateParts := append([]string{}, delta...)
	for _, t := range tasks {
		stateParts = append(stateParts, fmt.Sprintf("%d:%s:%s", t.ID, t.Op, t.Prompt))
	}
	pk := Pack{
		Dict:      dict,
		StateHash: hashState(stateParts...),
		Delta:     delta,
		Batch:     tasks,
		Out:       out,
		Budget:    budget,
	}
	// meta on wire form without meta (avoid circular size)
	raw, _ := json.Marshal(pk)
	packN := len(raw)
	estTok := EstimateTokens(string(raw))
	// naive multi-turn: verbose body tokens + system/history tax once PER turn
	naiveBodyTok := EstimateTokens(naive.String())
	naiveTok := naiveBodyTok + len(tasks)*systemTaxPerTurn
	naiveN := naive.Len() + len(tasks)*systemTaxPerTurn*4 // rough char equiv of tax
	ratio := 1.0
	if estTok > 0 {
		ratio = float64(naiveTok) / float64(estTok)
	}
	// surreal: tasks × compression density per packed token
	surreal := 0.0
	if estTok > 0 {
		surreal = float64(len(tasks)) * ratio * 1000.0 / float64(estTok)
	}
	pk.Meta = Meta{
		Version:      "1.0.0",
		Tasks:        len(tasks),
		EstTokensIn:  estTok,
		EstChars:     packN,
		NaiveChars:   naiveN,
		Compression:  ratio,
		SurrealScore: surreal,
		DictEntries:  len(dict),
		DeltaEntries: len(delta),
	}
	return pk
}

func PackJSON(pk Pack, indent bool) string {
	var b []byte
	var err error
	if indent {
		b, err = json.MarshalIndent(pk, "", "  ")
	} else {
		b, err = json.Marshal(pk)
	}
	if err != nil {
		return `{"error":"` + err.Error() + `"}`
	}
	return string(b)
}

// ParseTasksJSON accepts either a JSON array of Task or newline prompts.
func ParseTasksJSON(raw string) ([]Task, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty tasks")
	}
	if strings.HasPrefix(raw, "[") {
		var ts []Task
		if err := json.Unmarshal([]byte(raw), &ts); err != nil {
			return nil, err
		}
		return ts, nil
	}
	// also accept {"batch":[...]}
	var wrap struct {
		Batch []Task `json:"batch"`
	}
	if strings.HasPrefix(raw, "{") {
		if err := json.Unmarshal([]byte(raw), &wrap); err == nil && len(wrap.Batch) > 0 {
			return wrap.Batch, nil
		}
	}
	// line mode: each non-empty line = one task prompt; optional "op|prompt"
	var ts []Task
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		t := Task{ID: len(ts) + 1, Op: "do", Prompt: line}
		if i := strings.Index(line, "|"); i > 0 {
			t.Op = strings.TrimSpace(line[:i])
			t.Prompt = strings.TrimSpace(line[i+1:])
		}
		ts = append(ts, t)
	}
	if len(ts) == 0 {
		return nil, fmt.Errorf("no tasks parsed")
	}
	return ts, nil
}

func MergeDict(base map[string]string, extraJSON string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	if strings.TrimSpace(extraJSON) == "" {
		return out
	}
	var extra map[string]string
	if json.Unmarshal([]byte(extraJSON), &extra) == nil {
		for k, v := range extra {
			out[k] = v
		}
	}
	return out
}

func ParseDelta(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "[") {
		var d []string
		if json.Unmarshal([]byte(raw), &d) == nil {
			return d
		}
	}
	var d []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			d = append(d, line)
		}
	}
	return d
}

// Score compares naive multi-turn estimate vs packed single call.
func Score(tasks int, naiveTokPerTurn int, packedTok int) map[string]any {
	if naiveTokPerTurn <= 0 {
		naiveTokPerTurn = 400 // typical chat turn overhead+content
	}
	naiveTotal := tasks * naiveTokPerTurn
	// each extra turn pays full system/history tax ~200 tok
	naiveTotal += tasks * 200
	saved := naiveTotal - packedTok
	ratio := 0.0
	if packedTok > 0 {
		ratio = float64(naiveTotal) / float64(packedTok)
	}
	surreal := 0.0
	if packedTok > 0 {
		surreal = float64(tasks) * ratio * 1000.0 / float64(packedTok)
	}
	return map[string]any{
		"tasks":            tasks,
		"naive_tokens":     naiveTotal,
		"packed_tokens":    packedTok,
		"tokens_saved":     saved,
		"compression":      ratio,
		"surreal_score":    surreal,
		"recommendation":   rec(ratio),
	}
}

func rec(ratio float64) string {
	switch {
	case ratio >= 5:
		return "SURREAL — batch hard, keep packing"
	case ratio >= 2.5:
		return "STRONG — N-task + dict working"
	case ratio >= 1.3:
		return "OK — add delta-only + stricter out schema"
	default:
		return "WEAK — tasks too few or prompts already dense"
	}
}

// DemoPoemBatch: canonical N-task example the user asked about.
func DemoPoemBatch() []Task {
	return []Task{
		{ID: 1, Op: "poem", Prompt: "4 Zeilen, Rave/Chaos, DE", Params: map[string]string{"style": "scooter-rave"}, OutHint: "text"},
		{ID: 2, Op: "poem", Prompt: "haiku about compression", Params: map[string]string{"lang": "en"}, OutHint: "text"},
		{ID: 3, Op: "poem", Prompt: "sonnet volta on API token cost", Params: map[string]string{"form": "sonnet"}, OutHint: "text"},
		{ID: 4, Op: "summarize", Prompt: "one line: what all 3 poems share", OutHint: "text"},
	}
}
