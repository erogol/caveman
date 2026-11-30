package gateway

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JuliusBrussee/caveman/proxy/providers"
	"github.com/JuliusBrussee/caveman/proxy/providers/anthropic"
)

func TestStreamingGateFailLoudMissingMCPTool(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"claude-sonnet-5\",\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer upstream.Close()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	comp := &stubCompressor{out: []byte("SHORT"), before: 100, after: 10, handle: "ccr_skip_test"}
	srv := New(Config{
		Adapters:   []providers.Adapter{anthropic.New(upstream.URL)},
		Auth:       stubAuth{rc: RequestContext{Label: "local", RuntimeMode: "compress"}},
		Creds:      stubCreds{key: "sk-ant-test"},
		Sink:       &captureSink{},
		Compressor: comp,
		HTTPClient: &http.Client{},
		Logger:     logger,
	})

	longText := strings.Repeat("log line info status=200 ok\n", 80)

	// Case 1: Streaming request WITHOUT mcp__caveman__caveman_retrieve -> skipped with header, warning log, counter++
	bodyNoMCP := `{"model":"claude-sonnet-5","max_tokens":64,"stream":true,"messages":[{"role":"user","content":"check log"},{"role":"assistant","content":[{"type":"tool_use","id":"tu1","name":"read_file","input":{"path":"a.log"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":` + quoteJSONString(longText) + `}]}],"tools":[{"name":"read_file","input_schema":{"type":"object"}}]}`
	req1 := httptest.NewRequest(http.MethodPost, "/anthropic/v1/messages", strings.NewReader(bodyNoMCP))
	req1.Header.Set("Content-Type", "application/json")
	rec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("case 1 status=%d, want 200", rec1.Code)
	}
	if got := rec1.Header().Get("X-Caveman-Skipped"); got != "missing-mcp-retrieve-tool" {
		t.Fatalf("case 1 X-Caveman-Skipped=%q, want %q", got, "missing-mcp-retrieve-tool")
	}
	if got := srv.StreamSkippedMissingMCP(); got != 1 {
		t.Fatalf("case 1 skip counter=%d, want 1", got)
	}
	if !strings.Contains(logBuf.String(), "streaming compression skipped") {
		t.Fatalf("case 1 warning log missing expected text, got: %q", logBuf.String())
	}

	// Case 2: Streaming request WITH bare caveman_retrieve (not namespaced) -> still skipped, counter++
	bodyBare := `{"model":"claude-sonnet-5","max_tokens":64,"stream":true,"messages":[{"role":"user","content":"check log"}],"tools":[{"name":"caveman_retrieve","input_schema":{"type":"object"}}]}`
	req2 := httptest.NewRequest(http.MethodPost, "/anthropic/v1/messages", strings.NewReader(bodyBare))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)

	if got := rec2.Header().Get("X-Caveman-Skipped"); got != "missing-mcp-retrieve-tool" {
		t.Fatalf("case 2 X-Caveman-Skipped=%q, want %q", got, "missing-mcp-retrieve-tool")
	}
	if got := srv.StreamSkippedMissingMCP(); got != 2 {
		t.Fatalf("case 2 skip counter=%d, want 2", got)
	}

	// Case 3: Streaming request WITH namespaced mcp__caveman__caveman_retrieve -> NOT skipped, no header, counter stays 2
	bodyWithMCP := `{"model":"claude-sonnet-5","max_tokens":64,"stream":true,"messages":[{"role":"user","content":"check log"},{"role":"assistant","content":[{"type":"tool_use","id":"tu1","name":"read_file","input":{"path":"a.log"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":` + quoteJSONString(longText) + `}]}],"tools":[{"name":"mcp__caveman__caveman_retrieve","input_schema":{"type":"object"}}]}`
	req3 := httptest.NewRequest(http.MethodPost, "/anthropic/v1/messages", strings.NewReader(bodyWithMCP))
	req3.Header.Set("Content-Type", "application/json")
	rec3 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusOK {
		t.Fatalf("case 3 status=%d, want 200", rec3.Code)
	}
	if got := rec3.Header().Get("X-Caveman-Skipped"); got != "" {
		t.Fatalf("case 3 X-Caveman-Skipped=%q, want empty", got)
	}
	if got := srv.StreamSkippedMissingMCP(); got != 2 {
		t.Fatalf("case 3 skip counter=%d, want 2", got)
	}

	// Verify /metrics exposes the counter
	reqM := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	recM := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recM, reqM)
	if !strings.Contains(recM.Body.String(), "cave_proxy_stream_skipped_missing_mcp_total 2") {
		t.Fatalf("/metrics missing counter=2, got:\n%s", recM.Body.String())
	}
}

func quoteJSONString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return `"` + s + `"`
}
