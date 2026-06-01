// claude-code-affinity-proxy is a minimal reverse proxy that sits between Claude
// Code and an Anthropic-compatible upstream (e.g. Fireworks AI) and rewrites the
// x-session-affinity header per subagent, so each Claude Code subagent gets its own
// prompt-cache affinity bucket instead of sharing one static value.
//
//	Claude Code ──(ANTHROPIC_BASE_URL)──▶ this proxy ──▶ upstream (Fireworks, ...)
//
// The only transformation: if a request carries x-claude-code-agent-id (present on
// subagent requests, absent on the main agent), fold it into x-session-affinity.
// Everything else — including streaming SSE — passes through untouched.
//
// Zero dependencies; standard library only.
package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
)

const (
	headerAffinity = "X-Session-Affinity"     // consumed by the upstream (Fireworks/Cloudflare)
	headerAgentID  = "X-Claude-Code-Agent-Id" // set by Claude Code on subagent requests only
)

// composeAffinity derives the outbound x-session-affinity value.
//
//   - base:    the inbound x-session-affinity (e.g. md5(project dir) from
//     ANTHROPIC_CUSTOM_HEADERS); "" if the client sent none.
//   - agentID: the inbound x-claude-code-agent-id; "" for the main agent.
//
// Returns (value, changed). changed is false for the main agent, leaving the static
// affinity untouched.
func composeAffinity(base, agentID string) (string, bool) {
	if agentID == "" {
		return "", false
	}
	if base != "" {
		return base + ":" + agentID, true
	}
	return agentID, true
}

func main() {
	// Upstream to forward to. The incoming path (e.g. /v1/messages) is appended.
	upstream := getenv("UPSTREAM_BASE", "https://api.fireworks.ai/inference")
	target, err := url.Parse(upstream)
	if err != nil {
		log.Fatalf("bad UPSTREAM_BASE %q: %v", upstream, err)
	}

	addr := getenv("LISTEN_ADDR", ":8787")
	// Optional: present this bearer token to the upstream and drop the client's
	// Anthropic key, so the upstream credential stays server-side. For Fireworks this
	// is your Fireworks API key.
	bearer := os.Getenv("UPSTREAM_BEARER_TOKEN")

	proxy := &httputil.ReverseProxy{
		// -1 flushes every write immediately, so SSE streams in real time.
		FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)         // scheme + host + base path; joins the incoming path
			r.Out.Host = target.Host // route/SNI to the upstream, not the client's Host
			r.SetXForwarded()

			if affinity, changed := composeAffinity(
				r.In.Header.Get(headerAffinity),
				r.In.Header.Get(headerAgentID),
			); changed {
				r.Out.Header.Set(headerAffinity, affinity)
			}

			if bearer != "" {
				r.Out.Header.Set("Authorization", "Bearer "+bearer)
				r.Out.Header.Del("X-Api-Key")
			}
		},
		ErrorLog: log.Default(),
	}

	log.Printf("claude-code-affinity-proxy listening on %s -> %s", addr, upstream)
	log.Fatal(http.ListenAndServe(addr, proxy))
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
