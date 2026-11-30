package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JuliusBrussee/caveman/proxy/providers"
	"github.com/JuliusBrussee/caveman/proxy/providers/anthropic"
)

type captureIntentCompressor struct {
	stubCompressor
	lastUserQuery string
	lastRichQuery string
}

func (c *captureIntentCompressor) CompressSegmentRichQuery(seg []byte, userQuery, richQuery string) ([]byte, int, int) {
	c.lastUserQuery = userQuery
	c.lastRichQuery = richQuery
	return c.CompressSegment(seg)
}

func TestExplicitIntentHeaderOverridesStaleUserQueryAndStripsUpstream(t *testing.T) {
	var upstreamIntentHeader string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamIntentHeader = r.Header.Get("X-Caveman-Intent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":10,"output_tokens":2}}`)
	}))
	defer upstream.Close()

	comp := &captureIntentCompressor{
		stubCompressor: stubCompressor{out: []byte("TRIMMED"), before: 200, after: 10, handle: "ccr_intent"},
	}
	srv := New(Config{
		Adapters:       []providers.Adapter{anthropic.New(upstream.URL)},
		Auth:           stubAuth{rc: RequestContext{Label: "local", RuntimeMode: "compress"}},
		Creds:          stubCreds{key: "sk-ant-test"},
		Sink:           &captureSink{},
		Compressor:     comp,
		RecoveryViaMCP: true,
		HTTPClient:     &http.Client{},
	})

	longText := strings.Repeat("info status=200 ok\n", 80)
	body := `{"model":"claude-sonnet-5","max_tokens":64,"stream":false,"messages":[{"role":"user","content":"Check database connection pool timeout"},{"role":"assistant","content":[{"type":"tool_use","id":"tu1","name":"read_file","input":{"path":"service.py"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":` + quoteJSONString(longText) + `}]}]}`

	req := httptest.NewRequest(http.MethodPost, "/anthropic/v1/messages", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Caveman-Intent", "Inspect JWT signature verification and key rotation")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if upstreamIntentHeader != "" {
		t.Fatalf("X-Caveman-Intent leaked upstream: %q", upstreamIntentHeader)
	}
	want := "Inspect JWT signature verification and key rotation"
	if comp.lastUserQuery != want || comp.lastRichQuery != want {
		t.Fatalf("got userQuery=%q richQuery=%q, want %q", comp.lastUserQuery, comp.lastRichQuery, want)
	}
}

func quoteJSONString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return `"` + s + `"`
}