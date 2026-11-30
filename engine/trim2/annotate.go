package trim2

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	annZeroErrRe  = regexp.MustCompile(`(?i)\b0\s+(?:errors?|warnings?|failures?|failed)\b`)
	annErrWordRe  = regexp.MustCompile(`(?i)(?:\blevel=(?:error|fatal|panic)\b|"level"\s*:\s*"(?:error|fatal|panic)"|\[(?:error|fatal|crit)\]|\b(?:error|fatal|panic|exception|traceback|failed|failure)\b|status[=:]\s*5\d\d\b)`)
	annWarnWordRe = regexp.MustCompile(`(?i)(?:\blevel=warn(?:ing)?\b|"level"\s*:\s*"warn(?:ing)?"|\[warn(?:ing)?\]|\bwarn(?:ing)?\b)`)
	annLogfmtKVRe   = regexp.MustCompile(`\b(level|status|svc)=([^\s,"}]+)`)
	annJSONKVRe     = regexp.MustCompile(`"(level|status|svc)"\s*:\s*"?([^",\s}]+)"?`)
	annYAMLKeyRe    = regexp.MustCompile(`^([A-Za-z0-9_.-]+):\s*(.*)$`)
	annYAMLNameRe   = regexp.MustCompile(`^-\s+name:\s*([A-Za-z0-9_./-]+)`)
	annJSONKeyRe    = regexp.MustCompile(`^"([A-Za-z0-9_.-]+)"\s*:`)
	annTOMLSecRe    = regexp.MustCompile(`^\[([A-Za-z0-9_.-]+)\]\s*$`)
	annTOMLKeyRe    = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*=`)
	annErrTypeRe    = regexp.MustCompile(`\b([A-Z][A-Za-z0-9]{2,}(?:Error|Exception|Fault|Timeout|Exceeded|Denied|Failure))\b`)
	annEventKVRe    = regexp.MustCompile(`\bevent=([A-Za-z0-9_.-]+)`)
	annCallRe       = regexp.MustCompile(`\b([a-zA-Z_][a-zA-Z0-9_]{2,})\s*\(`)
	annGutterNumRe  = regexp.MustCompile(`^\s*(\d+)[\t|→]`)
)

func omittedLineRange(lines []string, start, end int) string {
	first := start + 1
	last := end
	if start < len(lines) {
		if m := annGutterNumRe.FindStringSubmatch(lines[start]); len(m) == 2 {
			if end-1 >= start && end-1 < len(lines) {
				if m2 := annGutterNumRe.FindStringSubmatch(lines[end-1]); len(m2) == 2 {
					return fmt.Sprintf("L%s-L%s", m[1], m2[1])
				}
			}
		}
	}
	return fmt.Sprintf("L%d-L%d", first, last)
}

// formatOmittedMarker returns either the canonical bare marker (`… N lines …`)
// or, when annotate is true and the omitted run yields a verified structural
// summary, a compact verified digest (`… N lines (Lstart-Lend; ...) …`) so agents
// can trust elided runs or target recovery precisely.
func formatOmittedMarker(lines []string, start, end int, shape string, annotate bool) string {
	n := end - start
	if !annotate || n < 3 {
		return marker(n)
	}
	lr := omittedLineRange(lines, start, end)
	summary := summarizeOmittedRun(lines[start:end], shape)
	if summary == "" {
		summary = lr
	} else {
		summary = lr + "; " + summary
	}
	if len(summary) > 180 {
		summary = summary[:177] + "..."
	}
	if n == 1 {
		return fmt.Sprintf("… 1 line (%s) …", summary)
	}
	return fmt.Sprintf("… %d lines (%s) …", n, summary)
}

func summarizeOmittedRun(run []string, shape string) string {
	switch shape {
	case ShapeLog:
		return summarizeOmittedLog(run)
	case ShapeCode:
		return summarizeOmittedCode(run)
	case ShapeDiff:
		return summarizeOmittedDiff(run)
	case ShapeProse:
		return summarizeOmittedProse(run)
	case ShapeStructured:
		return summarizeOmittedStructured(run)
	case ShapeGrep:
		return summarizeOmittedGrep(run)
	default:
		return ""
	}
}

func summarizeOmittedLog(run []string) string {
	nonBlank := 0
	errCnt := 0
	warnCnt := 0
	var errTypes []string
	seenErrType := map[string]bool{}
	infoCnt := 0
	passCnt := 0
	status200Cnt := 0
	kvConst := map[string]string{}
	kvVary := map[string]bool{}
	kvSeen := map[string]int{}
	kvOrder := []string{"level", "status", "svc"}

	for _, raw := range run {
		body, _ := stripLineNumberInfo(strings.TrimSuffix(raw, "\r"))
		ln := strings.TrimSpace(body)
		if ln == "" {
			continue
		}
		nonBlank++
		cleaned := annZeroErrRe.ReplaceAllString(ln, "")
		isErr := criticalErrPinRe.MatchString(cleaned) || annErrWordRe.MatchString(cleaned)
		isWarn := !isErr && annWarnWordRe.MatchString(cleaned)
		if isErr {
			errCnt++
			for _, m := range annErrTypeRe.FindAllStringSubmatch(ln, -1) {
				if !seenErrType[m[1]] && len(errTypes) < 4 {
					seenErrType[m[1]] = true
					errTypes = append(errTypes, m[1])
				}
			}
			for _, m := range annEventKVRe.FindAllStringSubmatch(ln, -1) {
				if !seenErrType[m[1]] && len(errTypes) < 4 {
					seenErrType[m[1]] = true
					errTypes = append(errTypes, m[1])
				}
			}
		} else if isWarn {
			warnCnt++
			for _, m := range annErrTypeRe.FindAllStringSubmatch(ln, -1) {
				if !seenErrType[m[1]] && len(errTypes) < 4 {
					seenErrType[m[1]] = true
					errTypes = append(errTypes, m[1])
				}
			}
			for _, m := range annEventKVRe.FindAllStringSubmatch(ln, -1) {
				if !seenErrType[m[1]] && len(errTypes) < 4 {
					seenErrType[m[1]] = true
					errTypes = append(errTypes, m[1])
				}
			}
		}
		low := strings.ToLower(ln)
		if strings.Contains(low, " info ") || strings.Contains(low, "[info]") ||
			strings.Contains(low, "level=info") || strings.Contains(low, `"level":"info"`) ||
			strings.Contains(low, " normal ") {
			infoCnt++
		}
		if strings.HasPrefix(ln, "PASS ") || strings.Contains(ln, " PASSED ") ||
			strings.Contains(low, "0 errors") || strings.Contains(low, "cached") ||
			strings.Contains(low, "... ok") {
			passCnt++
		}
		if strings.Contains(low, "status=200") || strings.Contains(low, `"status":200`) {
			status200Cnt++
		}
		// Extract deterministic constant logfmt/JSON fields.
		found := map[string]string{}
		for _, m := range annLogfmtKVRe.FindAllStringSubmatch(ln, -1) {
			found[m[1]] = strings.ToLower(m[2])
		}
		if len(found) == 0 && strings.HasPrefix(ln, "{") {
			for _, m := range annJSONKVRe.FindAllStringSubmatch(ln, -1) {
				found[m[1]] = strings.ToLower(m[2])
			}
		}
		for _, k := range kvOrder {
			v, ok := found[k]
			if !ok {
				continue
			}
			kvSeen[k]++
			if prev, exists := kvConst[k]; !exists {
				kvConst[k] = v
			} else if prev != v {
				kvVary[k] = true
			}
		}
	}
	if nonBlank == 0 {
		return ""
	}
	if errCnt > 0 || warnCnt > 0 {
		parts := make([]string, 0, 2)
		if errCnt > 0 {
			parts = append(parts, fmt.Sprintf("%d error/fail", errCnt))
		}
		if warnCnt > 0 {
			parts = append(parts, fmt.Sprintf("%d warn", warnCnt))
		}
		out := strings.Join(parts, ", ")
		if len(errTypes) > 0 {
			out += " [" + strings.Join(errTypes, ", ") + "]"
		}
		return out
	}
	// Strictly verified: 0 errors, 0 failures, 0 warnings across every line in run.
	var constFacts []string
	for _, k := range kvOrder {
		if !kvVary[k] && kvSeen[k] == nonBlank && kvConst[k] != "" {
			constFacts = append(constFacts, k+"="+kvConst[k])
		}
	}
	if len(constFacts) > 0 {
		return "verified: 0 errors/warnings; all " + strings.Join(constFacts, " ")
	}
	if infoCnt == nonBlank && status200Cnt == nonBlank {
		return "verified: 0 errors/warnings; all INFO status=200"
	}
	if infoCnt == nonBlank {
		return "verified: 0 errors/warnings; all INFO/Normal"
	}
	if passCnt == nonBlank {
		return "verified: 0 errors/warnings; all PASS/ok/cached"
	}
	if infoCnt+passCnt == nonBlank {
		return "verified: 0 errors/warnings; all INFO/PASS/ok"
	}
	return "verified: 0 errors/warnings"
}

var annCallStopwords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "return": true,
	"len": true, "str": true, "int": true, "float": true, "bool": true,
	"dict": true, "list": true, "set": true, "tuple": true, "range": true,
	"print": true, "format": true, "append": true, "make": true, "new": true,
	"error": true, "nil": true, "true": true, "false": true, "def": true,
	"func": true, "class": true, "catch": true, "typeof": true, "sizeof": true,
}

func summarizeOmittedCode(run []string) string {
	var names []string
	seen := map[string]bool{}
	var calls []string
	seenCall := map[string]bool{}
	for _, raw := range run {
		noCR := strings.TrimSuffix(raw, "\r")
		body, _ := stripLineNumberInfo(noCR)
		tb := strings.TrimSpace(body)
		if tb == "" {
			continue
		}
		if indentOf(noCR) <= 8 {
			if name, ok := extractDeclName(tb); ok && name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
				continue
			}
		}
		// Track non-boilerplate function calls so absence queries ("any other callers of X?")
		// get a signal when a folded block calls a symbol.
		if !strings.HasPrefix(tb, "#") && !strings.HasPrefix(tb, "//") {
			for _, m := range annCallRe.FindAllStringSubmatch(tb, -1) {
				cn := m[1]
				if !annCallStopwords[cn] && !seen[cn] && !seenCall[cn] && len(calls) < 8 {
					seenCall[cn] = true
					calls = append(calls, cn)
				}
			}
		}
	}
	var parts []string
	if len(names) > 0 {
		parts = append(parts, compactNameList("decls", names))
	}
	if len(calls) > 0 {
		parts = append(parts, compactNameList("calls", calls))
	}
	return strings.Join(parts, "; ")
}

func summarizeOmittedDiff(run []string) string {
	var files []string
	seen := map[string]bool{}
	for _, raw := range run {
		body, _ := stripLineNumberInfo(strings.TrimSuffix(raw, "\r"))
		tb := strings.TrimSpace(body)
		if strings.HasPrefix(tb, "diff --git a/") {
			rest := strings.TrimPrefix(tb, "diff --git a/")
			if sp := strings.IndexByte(rest, ' '); sp > 0 {
				f := rest[:sp]
				if !seen[f] {
					seen[f] = true
					files = append(files, f)
				}
			}
		}
	}
	if len(files) == 0 {
		return ""
	}
	return compactNameList("files", files)
}

func summarizeOmittedProse(run []string) string {
	var headings []string
	seen := map[string]bool{}
	for _, raw := range run {
		body, _ := stripLineNumberInfo(strings.TrimSuffix(raw, "\r"))
		tb := strings.TrimSpace(body)
		if strings.HasPrefix(tb, "#") && strings.HasPrefix(strings.TrimLeft(tb, "#"), " ") {
			h := strings.TrimSpace(strings.TrimLeft(tb, "#"))
			if len(h) > 36 {
				h = h[:33] + "..."
			}
			if h != "" && !seen[h] {
				seen[h] = true
				headings = append(headings, h)
			}
		}
	}
	if len(headings) == 0 {
		return ""
	}
	return compactNameList("sections", headings)
}

func summarizeOmittedStructured(run []string) string {
	var items []string
	seen := map[string]bool{}
	for _, raw := range run {
		noCR := strings.TrimSuffix(raw, "\r")
		body, _ := stripLineNumberInfo(noCR)
		ind := indentOf(noCR)
		tb := strings.TrimSpace(body)
		if tb == "" {
			continue
		}
		if m := annYAMLNameRe.FindStringSubmatch(tb); len(m) == 2 {
			if !seen[m[1]] {
				seen[m[1]] = true
				items = append(items, m[1])
			}
			continue
		}
		if m := annJSONKeyRe.FindStringSubmatch(tb); len(m) == 2 {
			if ind <= 6 && !seen[m[1]] {
				seen[m[1]] = true
				items = append(items, m[1])
			}
			continue
		}
		if m := annTOMLSecRe.FindStringSubmatch(tb); len(m) == 2 {
			if !seen[m[1]] {
				seen[m[1]] = true
				items = append(items, m[1])
			}
			continue
		}
		if ind <= 2 {
			if m := annTOMLKeyRe.FindStringSubmatch(tb); len(m) == 2 && !seen[m[1]] {
				seen[m[1]] = true
				items = append(items, m[1])
				continue
			}
			if m := annYAMLKeyRe.FindStringSubmatch(tb); len(m) == 3 && !seen[m[1]] {
				seen[m[1]] = true
				items = append(items, m[1])
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	return compactNameList("keys", items)
}

func summarizeOmittedGrep(run []string) string {
	matches := 0
	var files []string
	seen := map[string]bool{}
	for _, raw := range run {
		body, _ := stripLineNumberInfo(strings.TrimSuffix(raw, "\r"))
		tb := strings.TrimSpace(body)
		if tb == "" {
			continue
		}
		matches++
		if c := strings.IndexByte(tb, ':'); c > 0 && c < 120 {
			f := tb[:c]
			if strings.Contains(f, "/") || strings.Contains(f, ".") {
				if !seen[f] {
					seen[f] = true
					files = append(files, f)
				}
			}
		}
	}
	if matches == 0 || len(files) == 0 {
		return ""
	}
	return fmt.Sprintf("%d matches in %s", matches, compactNameList("files", files))
}

func digitStrippedStem(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteByte('#')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// compactNameList renders a bounded deterministic summary of omitted symbols,
// collapsing numbered boilerplate families (e.g. handleRoutineTask00..59) into
// `first..last` ranges so the marker stays tiny and crystal-clear.
func compactNameList(kind string, names []string) string {
	if len(names) == 0 {
		return ""
	}
	// Group consecutive names sharing the same digit-stripped stem when >= 3.
	var parts []string
	for i := 0; i < len(names); {
		stem := digitStrippedStem(names[i])
		j := i + 1
		if strings.Contains(stem, "#") {
			for j < len(names) && digitStrippedStem(names[j]) == stem {
				j++
			}
		}
		if j-i >= 3 {
			parts = append(parts, fmt.Sprintf("%s..%s (%d)", names[i], names[j-1], j-i))
		} else {
			for k := i; k < j; k++ {
				parts = append(parts, names[k])
			}
		}
		i = j
	}
	maxShow := 4
	if len(parts) > maxShow {
		extra := len(parts) - maxShow
		return fmt.Sprintf("%d %s: %s, +%d more", len(names), kind, strings.Join(parts[:maxShow], ", "), extra)
	}
	return fmt.Sprintf("%d %s: %s", len(names), kind, strings.Join(parts, ", "))
}
