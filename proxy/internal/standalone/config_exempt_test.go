package standalone

import (
	"fmt"
	"strings"
	"testing"
)

func TestIsSmallEditableConfig(t *testing.T) {
	// 1. Line-numbered JSON (like Keche read_file on src/manifest.json)
	var j strings.Builder
	j.WriteString("     1\t{\n")
	for i := 2; i < 60; i++ {
		comma := ","
		if i == 59 {
			comma = ""
		}
		j.WriteString(fmt.Sprintf("%6d\t  \"dep_%02d\": \"1.%d.0\"%s\n", i, i, i, comma))
	}
	j.WriteString("    60\t}\n")
	if !isSmallEditableConfig([]byte(j.String())) {
		t.Fatalf("expected line-numbered small JSON to be exempt")
	}

	// 2. Line-numbered YAML
	var y strings.Builder
	y.WriteString("     1\tservice: billing-api\n     2\tport: 8080\n     3\treplicas: 3\n     4\tfeature_flags:\n     5\t  canary: true\n     6\t  timeout_ms: 500\n")
	if !isSmallEditableConfig([]byte(y.String())) {
		t.Fatalf("expected line-numbered small YAML to be exempt")
	}

	// 3. Line-numbered TOML
	var tm strings.Builder
	tm.WriteString("     1\t[project]\n     2\tname = \"app\"\n     3\tversion = \"1.2.0\"\n     4\t[tool.pytest.ini_options]\n     5\tminversion = \"8.0\"\n     6\taddopts = \"-q\"\n")
	if !isSmallEditableConfig([]byte(tm.String())) {
		t.Fatalf("expected line-numbered small TOML to be exempt")
	}

	// 4. Large JSON (> 32 KiB) must NOT be exempt
	big := "{\n" + strings.Repeat("  \"key_0123456789\": \"value_0123456789_padding_text\",\n", 800) + "  \"last\": true\n}"
	if isSmallEditableConfig([]byte(big)) {
		t.Fatalf("expected >32 KiB JSON NOT to be exempt (len=%d)", len(big))
	}

	// 5. Log output must NOT be exempt
	logData := strings.Repeat("2026-11-30T10:00:00Z INFO svc=worker status=200 ok\n", 40)
	if isSmallEditableConfig([]byte(logData)) {
		t.Fatalf("expected log output NOT to be exempt")
	}

	// 6. Python source code must NOT be exempt
	pyData := "     1\timport os\n     2\tdef foo(x):\n     3\t    return x + 1\n     4\tdef bar(y):\n     5\t    return y * 2\n"
	if isSmallEditableConfig([]byte(pyData)) {
		t.Fatalf("expected Python code NOT to be exempt")
	}

	// 7. Minified single-line JSON API response must NOT be exempt
	apiJSON := `{"items":[{"id":0,"status":"ok"},{"id":1,"status":"ok"},{"id":2,"status":"ok"}]}`
	if isSmallEditableConfig([]byte(apiJSON)) {
		t.Fatalf("expected minified single-line JSON API response NOT to be exempt")
	}
}