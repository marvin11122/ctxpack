# ctxpack — N-Task API Packer (MCP Server)

[![Go](https://img.shields.io/badge/Go-1.22+-blue.svg)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![MCP](https://img.shields.io/badge/MCP-stdio%20JSON--RPC-green.svg)](https://modelcontextprotocol.io/)

Pack multiple atomic tasks into a **single API call** with maximum useful data per token. Built in pure Go, zero runtime dependencies beyond the standard library for the core packer.

## The problem

Every LLM API call carries fixed overhead: system prompt, conversation history, and protocol framing. When you need four small results, four separate calls multiply that overhead four times. ctxpack collapses them.

| | Classic | N-Task (ctxpack) |
|---|---|---|
| Input | 4 separate prompts | 1 packed payload |
| Calls | 4 | **1** |
| Overhead | system+history × 4 | × 1 |
| Output | 4× prose | 1 compact JSON array |

**Task** = one atomic request (`op` + `prompt`). **N** = batch length. **Pack** = dictionary + delta + batch + output contract.

## How it works

```text
# 4 separate turns (expensive)
send me a poem
send me a haiku
send me a sonnet
summarize all three

# 1 packed call
poem|4 lines rave DE
poem|haiku compression EN
poem|sonnet API token cost
summarize|one line shared theme
```

The packer emits a single JSON document:

```json
{
  "dict": {"PO": "poem", "C": "compress"},
  "state_hash": "a1b2c3d4e5f6",
  "delta": ["only what changed since last pack"],
  "batch": [
    {"id": 1, "op": "poem", "prompt": "…", "out": "text"}
  ],
  "out": {"fmt": "json", "per_task": true, "no_prose": true, "fields": ["id","op","result"]},
  "meta": {"tasks": 4, "est_tokens_in": 120, "surreal_score": 41.2, "compression_ratio": 1.8}
}
```

- **dict** — abbreviation table, reused across calls (delta-encoded)
- **delta** — only what changed since the previous pack
- **batch** — the N tasks with per-task output contracts
- **meta.surreal_score** — `tasks × compression × 1000 / tokens`, a density metric for comparing packing strategies

## Build & Test

```bash
go test ./...
go build -o ctxpack .
```

## CLI

```bash
./ctxpack demo                              # live poem-batch demo
./ctxpack explain "send me a poem"        # show how a prompt packs
./ctxpack pack 'poem|rave DE' 'poem|haiku' 'summarize|theme'
./ctxpack dict                              # print default dictionary
./ctxpack score                             # naive vs packed token comparison
```

## MCP Server (stdio, JSON-RPC)

Running the binary with no arguments starts an MCP server on stdin/stdout:

| Tool | Purpose |
|------|---------|
| `ctxpack_pack` | N tasks → dense pack JSON |
| `ctxpack_expand` | `$PO` → `poem` abbreviation expansion |
| `ctxpack_score` | Token comparison: naive vs packed |
| `ctxpack_estimate` | Token estimation before sending |
| `ctxpack_dict` | Default abbreviation dictionary |
| `ctxpack_demo` | Live poem-batch demonstration |
| `ctxpack_ntask_explain` | Didactic walkthrough of N-Task packing |

### OpenCode integration

```jsonc
"ctxpack": {
  "type": "local",
  "command": ["/path/to/ctxpack"],
  "protocol": "2024-11-05"
}
```

## Design notes

- **No LLM dependency in the packer itself.** Packing, scoring, and dictionary management are pure functions. The LLM is only the consumer of the packed output.
- **Delta encoding** means repeated vocabulary across a session costs tokens only on first use.
- **Per-task output contracts** (`out` field) force structured JSON responses, eliminating prose overhead on the return path.
- The `surreal_score` metric is intentionally aggressive — it exists to make packing quality comparable across strategies, not as a claim about model intelligence.

## Repository Layout

| File | Role |
|------|------|
| `mcp_main.go` | MCP stdio server, tool dispatch |
| `pack.go` | Core packer: dict, delta, batch, contracts |
| `pack_test.go` | Unit tests for packing + scoring |
| `go.mod` | Module definition |

## License

MIT — see `LICENSE`.
