# claude-code-affinity-proxy

A tiny, dependency-free reverse proxy that gives **Claude Code subagents their own
prompt-cache bucket** when routing to an Anthropic-compatible upstream that supports the
`x-session-affinity` header (e.g. **Fireworks AI**, **Cloudflare AI Gateway**).

```
Claude Code ──(ANTHROPIC_BASE_URL)──▶ claude-code-affinity-proxy ──▶ upstream
```

It does exactly **one** thing: if a request carries `x-claude-code-agent-id` (Claude Code
sets this on subagent requests, not on the main agent), it folds that into
`x-session-affinity`. Everything else — including streaming SSE — passes straight through.

## Why

Upstreams like Fireworks route requests sharing an `x-session-affinity` value to the same
backend, keeping the prompt KV-cache warm. Claude Code can set a static affinity for a
whole session via `ANTHROPIC_CUSTOM_HEADERS` — but that env var is process-level and
subagents run in-process, so **every subagent inherits the same value** despite having
different prompt prefixes, which thrashes the cache.

Claude Code already tags subagent requests with a distinct header,
`x-claude-code-agent-id`. This proxy reads it and namespaces the affinity per subagent:

```
main agent  ->  x-session-affinity = <base>            (unchanged)
subagent    ->  x-session-affinity = <base>:<agentId>  (own bucket)
```

## Install

Standard library only — installs as a single binary:

```bash
go install github.com/genezhang/claude-code-affinity-proxy@latest
```

Or clone and `go run .` / `go build`.

## Run

```bash
claude-code-affinity-proxy                       # :8787 -> https://api.fireworks.ai/inference
# overrides:
UPSTREAM_BASE=https://api.fireworks.ai/inference \
LISTEN_ADDR=:8787 \
UPSTREAM_BEARER_TOKEN=fw_your_fireworks_key \
  claude-code-affinity-proxy
```

| Env var | Default | Purpose |
|---|---|---|
| `UPSTREAM_BASE` | `https://api.fireworks.ai/inference` | Upstream to forward to; the incoming path is appended |
| `LISTEN_ADDR` | `:8787` | Address to listen on |
| `UPSTREAM_BEARER_TOKEN` | _(unset)_ | If set, sent as `Authorization: Bearer …` and the client's `x-api-key` is dropped — keeps the upstream key server-side |

### Authentication

Auth **passes through by default** — you usually don't need `UPSTREAM_BEARER_TOKEN`. Claude
Code sends whichever header matches your env var, and the proxy forwards it unchanged:

| Your env var | Header Claude Code sends |
|---|---|
| `ANTHROPIC_API_KEY` | `x-api-key: <value>` |
| `ANTHROPIC_AUTH_TOKEN` | `Authorization: Bearer <value>` |

If pointing Claude Code straight at the upstream already authenticates, it will authenticate
through the proxy too — leave `UPSTREAM_BEARER_TOKEN` unset. Set it only to centralize the
upstream key in the proxy instead of in each client's environment (it then overrides
`Authorization` and removes the client's `x-api-key`).

## Point Claude Code at it

```bash
export ANTHROPIC_BASE_URL="http://localhost:8787"
export ANTHROPIC_CUSTOM_HEADERS="x-session-affinity:$(echo -n "$PWD" | md5sum | cut -d' ' -f1)"
export CLAUDE_CODE_ATTRIBUTION_HEADER=0
```

`ANTHROPIC_CUSTOM_HEADERS` supplies the static **base** (`md5(dir)`); the proxy appends
`:<agentId>` for subagents.

## Maximizing cache hits: two axes

Hit rate has two independent levers — affinity is only one:

| Axis | Controlled by | What it does |
|---|---|---|
| **Which backend** | `x-session-affinity` (this proxy) | routes to a server that *might* have a warm cache |
| **Whether the prefix matches** | `CLAUDE_CODE_ATTRIBUTION_HEADER=0` | stops Claude Code injecting an attribution block (issues URL, version, git SHA) into message content, stabilizing the cacheable prefix |

They're multiplicative. In practice `CLAUDE_CODE_ATTRIBUTION_HEADER=0` is the bigger lever
(it took a single-agent test to 90%+); the proxy handles the subagent-isolation half.

## Notes & caveats

- **Unofficial.** This relies on Claude Code's current header behavior
  (`x-claude-code-agent-id`, `CLAUDE_CODE_ATTRIBUTION_HEADER`), observed from the CLI. A
  future Claude Code version could change these.
- **Agent id is per agent *type/role*, not per invocation** (e.g. `name@team`). Two
  concurrent subagents of the same type share a bucket — usually desirable, since they
  share a system prompt. For finer isolation, also fold in `x-claude-code-parent-agent-id`.
- **Run it locally / on a trusted network.** It can hold your upstream key and sits in the
  request path — bind it to `localhost`, don't expose the port publicly.
- **Confirm your upstream's endpoint + auth.** Defaults target Fireworks' inference base
  with the incoming `/v1/messages` path appended; check the exact path and whether the
  upstream wants `Authorization: Bearer` (use `UPSTREAM_BEARER_TOKEN`) or `x-api-key`.

## License

MIT — see [LICENSE](LICENSE).
