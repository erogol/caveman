package trim2

import (
	"strings"
	"testing"
)

func TestExp2RicherGapMarkers(t *testing.T) {
	// 1. Line range + JSON keys in structured payload
	jsonLines := []string{
		"     1\t{",
		"     2\t  \"service\": \"billing\",",
		"     3\t  \"legacy_fallback_url\": \"https://old.internal\",",
		"     4\t  \"feature_flags\": {",
		"     5\t    \"canary\": true",
		"     6\t  }",
		"     7\t}",
	}
	mJSON := formatOmittedMarker(jsonLines, 1, 6, ShapeStructured, true)
	if !strings.Contains(mJSON, "L2-L6") || !strings.Contains(mJSON, "legacy_fallback_url") {
		t.Fatalf("JSON gap marker missing line range or key: %q", mJSON)
	}

	// 2. Code calls in folded function body
	codeLines := []string{
		"    10\tdef handle_billing(evt):",
		"    11\t    payload = build_payload(evt)",
		"    12\t    dispatch_webhook(payload)",
		"    13\t    return True",
	}
	mCode := formatOmittedMarker(codeLines, 0, 4, ShapeCode, true)
	if !strings.Contains(mCode, "L10-L13") || !strings.Contains(mCode, "handle_billing") || !strings.Contains(mCode, "dispatch_webhook") {
		t.Fatalf("Code gap marker missing line range/decl/call: %q", mCode)
	}

	// 3. Log distinct error types
	logLines := []string{
		"2026-11-30T10:00:00Z INFO ok",
		"2026-11-30T10:00:01Z ERROR SchemaValidationError field=amount",
		"2026-11-30T10:00:02Z WARN event=tls_cert_expiring days=3",
	}
	mLog := formatOmittedMarker(logLines, 0, 3, ShapeLog, true)
	if !strings.Contains(mLog, "L1-L3") || !strings.Contains(mLog, "SchemaValidationError") || !strings.Contains(mLog, "tls_cert_expiring") {
		t.Fatalf("Log gap marker missing line range/error types: %q", mLog)
	}
}