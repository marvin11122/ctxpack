# ctxpack — N-Task API Packer (MCP)

Maximiere **nützliche Daten pro API-Call**: mehrere atomare Tasks in **einem** Payload.

```
surreal_score ≈ tasks × compression × 1000 / tokens
```

## Was ist N-Task?

| | Klassisch | N-Task |
|---|---|---|
| Input | „sende mir ein Gedicht“ | 4 Tasks: 3 Gedichte + 1 Summary |
| Calls | 4 separate Chats | **1** Call |
| Overhead | system+history × 4 | × **1** |
| Output | 4× Prosa | 1 JSON `[{id,result},…]` |

**Task** = 1 atomare Bitte (`op` + `prompt`).  
**N** = Länge von `batch[]`.  
**Pack** = `dict` + `delta` + `batch` + `out`-Contract.

### Beispiel (Gedicht)

```text
# 4 separate Turns (teuer)
sende mir ein Gedicht
sende mir ein Haiku
sende mir ein Sonett
fass die drei zusammen

# 1 Pack (surreal)
poem|4 Zeilen Rave DE
poem|haiku compression EN
poem|sonnet API token cost
summarize|one line shared theme
```

## Build

```bash
cd /tmp/opencode/ctxpack
go test ./...
go build -o ctxpack .
```

## CLI

```bash
./ctxpack demo
./ctxpack explain "sende mir ein Gedicht"
./ctxpack pack 'poem|rave DE' 'poem|haiku' 'summarize|theme'
./ctxpack dict
```

## MCP (stdio JSON-RPC)

Binary **ohne Args** = MCP-Server (stdin/stdout newline JSON-RPC).

### Tools

| Tool | Zweck |
|------|--------|
| `ctxpack_pack` | N Tasks → denser Pack JSON |
| `ctxpack_expand` | `$PO` → `poem` |
| `ctxpack_score` | naive vs packed Tokens |
| `ctxpack_estimate` | Token-Schätzung |
| `ctxpack_dict` | Default-Dictionary |
| `ctxpack_demo` | Poem-Batch live |
| `ctxpack_ntask_explain` | Didaktik N-Task |

### OpenCode

```jsonc
"ctxpack": {
  "type": "local",
  "command": ["/tmp/opencode/ctxpack/ctxpack"],
  "protocol": "2024-11-05"
}
```

## Pack-Shape

```json
{
  "dict": {"PO": "poem", "C": "compress"},
  "state_hash": "a1b2c3d4e5f6",
  "delta": ["only what changed"],
  "batch": [
    {"id": 1, "op": "poem", "prompt": "…", "out": "text"}
  ],
  "out": {"fmt": "json", "per_task": true, "no_prose": true, "fields": ["id","op","result"]},
  "meta": {"tasks": 4, "est_tokens_in": 120, "surreal_score": 41.2, "compression_ratio": 1.8}
}
```

## License

MIT
