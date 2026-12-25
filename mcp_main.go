// ctxpack MCP — stdio JSON-RPC Model Context Protocol
// Pack N tasks into one dense API payload; score surreal density; dict compress.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const version = "1.0.0"

type Req struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Resp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var out = bufio.NewWriter(os.Stdout)

func send(r Resp) {
	b, _ := json.Marshal(r)
	out.Write(b)
	out.WriteByte('\n')
	out.Flush()
}

func textResult(id json.RawMessage, txt string) {
	send(Resp{"2.0", id, map[string]any{
		"content": []map[string]any{{"type": "text", "text": txt}},
	}, nil})
}

func parseArgs(params json.RawMessage) map[string]any {
	var outer struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	_ = json.Unmarshal(params, &outer)
	if outer.Arguments != nil {
		return outer.Arguments
	}
	var m map[string]any
	_ = json.Unmarshal(params, &m)
	return m
}

func argStr(a map[string]any, k, def string) string {
	if a == nil {
		return def
	}
	if v, ok := a[k]; ok {
		switch t := v.(type) {
		case string:
			if t != "" {
				return t
			}
		case float64:
			return strconv.FormatFloat(t, 'f', -1, 64)
		case bool:
			return strconv.FormatBool(t)
		case json.Number:
			return t.String()
		default:
			b, _ := json.Marshal(t)
			return string(b)
		}
	}
	return def
}

func argBool(a map[string]any, k string, def bool) bool {
	if a == nil {
		return def
	}
	v, ok := a[k]
	if !ok {
		return def
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "1" || strings.EqualFold(t, "true") || t == "yes"
	case float64:
		return t != 0
	default:
		return def
	}
}

func argInt(a map[string]any, k string, def int) int {
	if a == nil {
		return def
	}
	v, ok := a[k]
	if !ok {
		return def
	}
	switch t := v.(type) {
	case float64:
		return int(t)
	case string:
		n, err := strconv.Atoi(t)
		if err == nil {
			return n
		}
	case json.Number:
		n, err := t.Int64()
		if err == nil {
			return int(n)
		}
	}
	return def
}

func s(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}
func b(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func n(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func schema(props map[string]any, req []string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(req) > 0 {
		m["required"] = req
	}
	return m
}

func toolsList() []any {
	return []any{
		map[string]any{
			"name":        "ctxpack_pack",
			"description": "Pack N tasks into one dense API payload (dict + delta + batch + out-contract). Input: tasks as JSON array or lines 'op|prompt'. Returns compact JSON pack + meta.surreal_score.",
			"inputSchema": schema(map[string]any{
				"tasks":      s("JSON array of {id,op,prompt,target,params,out} OR newline list 'op|prompt'"),
				"dict":       s("Optional JSON object extra dict entries merged onto defaults"),
				"delta":      s("State delta: JSON string array or newline list (only what changed)"),
				"fmt":        s("Output format: json|diff|text (default json)"),
				"no_prose":   b("Force no prose in model output (default true)"),
				"max_out":    n("Max output tokens hint"),
				"indent":     b("Pretty-print pack JSON (default false = denser)"),
			}, []string{"tasks"}),
		},
		map[string]any{
			"name":        "ctxpack_expand",
			"description": "Expand $DICT markers in text back to full phrases using default+extra dict.",
			"inputSchema": schema(map[string]any{
				"text": s("Text containing $P $S $PO etc."),
				"dict": s("Optional extra dict JSON object"),
			}, []string{"text"}),
		},
		map[string]any{
			"name":        "ctxpack_score",
			"description": "Compute surreal_score / compression vs naive multi-turn chat for N tasks.",
			"inputSchema": schema(map[string]any{
				"tasks":            n("Number of tasks"),
				"packed_tokens":    n("Estimated tokens of packed payload"),
				"naive_tok_per_turn": n("Optional naive tokens per separate chat turn (default 400)"),
			}, []string{"tasks", "packed_tokens"}),
		},
		map[string]any{
			"name":        "ctxpack_estimate",
			"description": "Estimate token count for arbitrary text (~4 chars/rune heuristic).",
			"inputSchema": schema(map[string]any{
				"text": s("Text to estimate"),
			}, []string{"text"}),
		},
		map[string]any{
			"name":        "ctxpack_dict",
			"description": "Return the default compression dictionary (ID→phrase).",
			"inputSchema": schema(map[string]any{}, nil),
		},
		map[string]any{
			"name":        "ctxpack_demo",
			"description": "Demo: N-task poem batch — 3 poems + 1 summarize in ONE pack. Shows what 'sende mir ein Gedicht' becomes when surreal-batched.",
			"inputSchema": schema(map[string]any{
				"indent": b("Pretty JSON (default true for readability)"),
			}, nil),
		},
		map[string]any{
			"name":        "ctxpack_ntask_explain",
			"description": "Explain N-task batching with concrete before/after (poem example). Dense DE/EN.",
			"inputSchema": schema(map[string]any{
				"example": s("Optional custom single task text to expand into a teaching batch"),
			}, nil),
		},
	}
}

func callTool(name string, params json.RawMessage) string {
	a := parseArgs(params)
	switch name {
	case "ctxpack_pack":
		tasksRaw := argStr(a, "tasks", "")
		ts, err := ParseTasksJSON(tasksRaw)
		if err != nil {
			return "ERROR: " + err.Error()
		}
		dict := MergeDict(DefaultDict, argStr(a, "dict", ""))
		delta := ParseDelta(argStr(a, "delta", ""))
		outC := OutContract{
			Fmt:     argStr(a, "fmt", "json"),
			NoProse: argBool(a, "no_prose", true),
			PerTask: true,
			Fields:  []string{"id", "op", "result", "notes"},
		}
		if m := argInt(a, "max_out", 0); m > 0 {
			outC.MaxOutTok = m
		}
		bud := Budget{MaxOutTok: outC.MaxOutTok}
		pk := BuildPack(ts, dict, delta, outC, bud)
		return PackJSON(pk, argBool(a, "indent", false))

	case "ctxpack_expand":
		dict := MergeDict(DefaultDict, argStr(a, "dict", ""))
		return ExpandDict(argStr(a, "text", ""), dict)

	case "ctxpack_score":
		tasks := argInt(a, "tasks", 0)
		packed := argInt(a, "packed_tokens", 0)
		naive := argInt(a, "naive_tok_per_turn", 400)
		if tasks <= 0 || packed <= 0 {
			return `ERROR: need tasks>0 and packed_tokens>0`
		}
		b, _ := json.MarshalIndent(Score(tasks, naive, packed), "", "  ")
		return string(b)

	case "ctxpack_estimate":
		t := argStr(a, "text", "")
		n := EstimateTokens(t)
		return fmt.Sprintf(`{"chars":%d,"runes":%d,"est_tokens":%d}`, len(t), len([]rune(t)), n)

	case "ctxpack_dict":
		b, _ := json.MarshalIndent(DefaultDict, "", "  ")
		return string(b)

	case "ctxpack_demo":
		pk := BuildPack(DemoPoemBatch(), DefaultDict, []string{"session:surreal", "mode:batch"}, OutContract{
			Fmt: "json", NoProse: false, PerTask: true,
			Fields: []string{"id", "op", "result"},
			MaxOutTok: 1200,
		}, Budget{MaxOutTok: 1200})
		return PackJSON(pk, argBool(a, "indent", true))

	case "ctxpack_ntask_explain":
		ex := argStr(a, "example", "sende mir ein Gedicht")
		return explainNTask(ex)

	default:
		return "ERROR: unknown tool " + name
	}
}

func explainNTask(example string) string {
	var sb strings.Builder
	sb.WriteString("# N-Task = N Aufträge in EINEM API-Call\n\n")
	sb.WriteString("## Einzel-Task (klassisch, teuer)\n")
	sb.WriteString("User: \"" + example + "\"\n")
	sb.WriteString("→ 1 Call → 1 Result. Fixed overhead (system+history) × 1.\n\n")
	sb.WriteString("## N-Task (surreal)\n")
	sb.WriteString("User sendet absichtlich mehrere atomare Tasks auf einmal:\n")
	sb.WriteString("  1. poem|4 Zeilen Rave DE\n")
	sb.WriteString("  2. poem|haiku compression EN\n")
	sb.WriteString("  3. poem|sonnet API token cost\n")
	sb.WriteString("  4. summarize|one line shared theme\n\n")
	sb.WriteString("→ 1 Call → 4 Results. Fixed overhead × 1, nicht × 4.\n\n")
	sb.WriteString("## Mapping\n")
	sb.WriteString("| Begriff | Bedeutung |\n|---|---|\n")
	sb.WriteString("| Task | 1 atomare Bitte (Gedicht, Fix, Review, …) |\n")
	sb.WriteString("| N | Anzahl Tasks im batch[] |\n")
	sb.WriteString("| Pack | dict+delta+batch+out → ein Payload |\n")
	sb.WriteString("| surreal_score | tasks×compression×1000/tokens |\n\n")
	sb.WriteString("## Anti-Pattern\n")
	sb.WriteString("\"" + example + "\" × 10 separate Chats = 10× Systemprompt-Steuer.\n")
	sb.WriteString("Lieber: 10 Varianten als batch[1..10] in einem Pack.\n\n")
	sb.WriteString("Tool: ctxpack_demo → live Poem-Batch-Pack.\n")
	sb.WriteString("Tool: ctxpack_pack with tasks= JSON or lines.\n")
	return sb.String()
}

func main() {
	// CLI mode for tests / manual use
	if len(os.Args) > 1 {
		runCLI(os.Args[1:])
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1024*1024), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req Req
		if json.Unmarshal([]byte(line), &req) != nil {
			continue
		}
		switch {
		case strings.HasPrefix(req.Method, "notifications/"):
			continue
		case req.Method == "initialize":
			send(Resp{"2.0", req.ID, map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "ctxpack", "version": version},
			}, nil})
		case req.Method == "ping":
			send(Resp{"2.0", req.ID, map[string]any{}, nil})
		case req.Method == "tools/list":
			send(Resp{"2.0", req.ID, map[string]any{"tools": toolsList()}, nil})
		case req.Method == "tools/call":
			var p struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(req.Params, &p)
			textResult(req.ID, callTool(p.Name, req.Params))
		default:
			send(Resp{"2.0", req.ID, nil, &RPCError{-32601, "method not found: " + req.Method}})
		}
	}
}

func runCLI(args []string) {
	cmd := args[0]
	switch cmd {
	case "version", "-v", "--version":
		fmt.Println("ctxpack", version)
	case "demo":
		fmt.Println(callTool("ctxpack_demo", json.RawMessage(`{"arguments":{"indent":true}}`)))
	case "explain":
		ex := "sende mir ein Gedicht"
		if len(args) > 1 {
			ex = strings.Join(args[1:], " ")
		}
		b, _ := json.Marshal(map[string]any{"arguments": map[string]any{"example": ex}})
		fmt.Println(callTool("ctxpack_ntask_explain", b))
	case "dict":
		fmt.Println(callTool("ctxpack_dict", json.RawMessage(`{}`)))
	case "pack":
		tasks := ""
		if len(args) > 1 {
			tasks = strings.Join(args[1:], "\n")
		} else {
			fmt.Fprintln(os.Stderr, "usage: ctxpack pack 'op|prompt' ...")
			os.Exit(2)
		}
		b, _ := json.Marshal(map[string]any{"arguments": map[string]any{"tasks": tasks, "indent": true}})
		fmt.Println(callTool("ctxpack_pack", b))
	case "mcp", "serve":
		// fall through: re-exec stdin loop without args — actually just document
		fmt.Fprintln(os.Stderr, "stdio MCP: run without subcommand (opencode spawns binary)")
		os.Exit(0)
	default:
		fmt.Fprintf(os.Stderr, `ctxpack %s — N-task API packer (MCP + CLI)

CLI:
  ctxpack demo              poem batch pack demo
  ctxpack explain [text]    what is N-task
  ctxpack pack 'op|prompt'  pack lines
  ctxpack dict              default dictionary
  ctxpack version

MCP (stdio): run binary with no args — JSON-RPC lines on stdin.

Tools: ctxpack_pack, ctxpack_expand, ctxpack_score, ctxpack_estimate,
       ctxpack_dict, ctxpack_demo, ctxpack_ntask_explain
`, version)
		os.Exit(2)
	}
}
