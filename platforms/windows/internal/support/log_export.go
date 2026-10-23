package support

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

const logPageSize = 4
const logMaxRecords = 256
const logMaxPages = logMaxRecords / logPageSize

// Only this projection, never raw lines or arbitrary fields, can cross the wire.
type LogEntry struct {
	File      string           `json:"file"`
	Offset    int64            `json:"offset"`
	Time      string           `json:"time,omitempty"`
	Level     string           `json:"level"`
	Component string           `json:"component"`
	Event     string           `json:"event"`
	Error     string           `json:"error,omitempty"`
	URLs      []string         `json:"urls,omitempty"`
	Metrics   map[string]int64 `json:"metrics,omitempty"`
}
type LogDiagnosticHost interface {
	ReadLogs(context.Context, int, int) ([]LogEntry, Result)
}
type logSnapshot struct {
	entries []LogEntry
	metrics map[string]int64
}

var logFiles = [][]string{
	{"application.jsonl"},
	{"api.log", "AISecretaryApi.out.log", "AISecretaryApi.err.log"},
	{"worker.log", "AISecretaryWorker.out.log", "AISecretaryWorker.err.log"},
	{"database.log", "AISecretaryDatabase.out.log", "AISecretaryDatabase.err.log"},
	{"parser.log", "AISecretaryParser.out.log", "AISecretaryParser.err.log"},
	{"embedding.log", "AISecretaryEmbedding.out.log", "AISecretaryEmbedding.err.log"},
	{"setup.log"},
	{"proxy.log", "AISecretaryProxy.out.log", "AISecretaryProxy.err.log"},
}
var logComponents = []string{"application", "api", "worker", "database", "parser", "embedding", "setup", "proxy", "plugin", "mts_link", "imap", "exchange", "jira", "gitlab", "confluence"}
var logMetricNames = []string{"http_status", "status_code", "duration_ms", "elapsed_ms", "attempt", "exit_code", "port", "items", "count", "input_bytes", "output_tokens", "input_tokens", "context_tokens", "minimum_version", "consecutive_failures", "response_bytes"}
var logErrors = []struct{ name, pattern string }{
	{"timeout", `(?i)context deadline exceeded|request timed out|timeout|ETIMEDOUT|превышено время ожидания`},
	{"connection_refused", `(?i)connection refused|actively refused|ECONNREFUSED`},
	{"connection_reset", `(?i)connection reset|broken pipe|unexpected EOF|ECONNRESET|EPIPE`},
	{"dns", `(?i)no such host|name resolution|DNS|ENOTFOUND|EAI_AGAIN`},
	{"tls", `(?i)x509:|tls handshake|certificate.*(?:expired|invalid|unknown)`},
	{"permission_denied", `(?i)permission denied|access is denied|EACCES`},
	{"disk_full", `(?i)no space left|not enough space on the disk|ENOSPC`},
	{"out_of_memory", `(?i)out of memory|heap limit`},
	{"panic", `(?i)panic:|fatal exception|access_violation`},
	{"deadlock", `(?i)deadlock detected|all goroutines are asleep`},
	{"context_limit", `(?i)context_limit|context length|лимит контекста`},
	{"invalid_response", `(?i)invalid_response|invalid JSON|не соответствует схеме|не является JSON`},
	{"authorization", `(?i)unauthorized|forbidden|invalid credentials|authentication failed`},
}
var logErrorPatterns = func() []*regexp.Regexp {
	patterns := []*regexp.Regexp{}
	for _, item := range logErrors {
		patterns = append(patterns, regexp.MustCompile(item.pattern))
	}
	return patterns
}()
var logURLPattern = regexp.MustCompile(`(?i)https?://[^\s"'<>{}\\]+`)
var logTimestampPattern = regexp.MustCompile(`^\[?([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(?:Z|[+-][0-9]{2}:[0-9]{2}))`)
var logLevelPattern = regexp.MustCompile(`(?:^|[\s\]])(DEBUG|INFO|WARN|WARNING|ERROR|FATAL|PANIC)(?:[:\s\]])`)
var opaqueURLSegment = regexp.MustCompile(`^[A-Za-z0-9_.=-]{32,}$`)
var safeURLQuery = regexp.MustCompile(`^[0-9]{1,9}$`)

func knownLogFiles() []string {
	files := []string{}
	for _, group := range logFiles {
		files = append(files, group...)
	}
	return files
}
func logContains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

// URLs are permitted diagnostic information. Authentication and payloads inside
// URLs remain secrets: remove userinfo/fragments and redact nonnumeric query
// values, signed URLs, JWTs and credential-bearing path segments locally.
func sanitizedLogURL(raw string) string {
	if len(raw) == 0 || len(raw) > 4096 || strings.ContainsAny(raw, "\r\n\t\\") {
		return ""
	}
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ""
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return ""
	}
	relative := u.Scheme == "" && u.Host == "" && (strings.HasPrefix(u.Path, "/api/") || strings.HasPrefix(u.Path, "/v1/") || strings.HasPrefix(u.Path, "/v2/") || strings.HasPrefix(u.Path, "/health/") || strings.HasPrefix(u.Path, "/EWS/"))
	if !relative && (u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "") {
		return ""
	}
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	parts := strings.Split(u.Path, "/")
	redactNext := false
	for i, part := range parts {
		secret := redactNext || opaqueURLSegment.MatchString(part) || strings.HasPrefix(part, "AS1.")
		redactNext = logContains([]string{"token", "access_token", "refresh_token", "secret", "password", "session", "api_key", "key", "code", "authorization"}, strings.ToLower(part))
		if secret {
			parts[i] = "REDACTED"
		}
	}
	u.Path, u.RawPath = strings.Join(parts, "/"), ""
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		u.RawQuery = "redacted=REDACTED"
	} else {
		clean := url.Values{}
		for key, values := range query {
			if logContains([]string{"page", "per_page", "limit", "offset", "size"}, key) && len(values) == 1 && safeURLQuery.MatchString(values[0]) {
				clean.Set(key, values[0])
			} else {
				clean.Set("redacted", "REDACTED")
			}
		}
		u.RawQuery = clean.Encode()
	}
	u.ForceQuery = false
	result := u.String()
	if len(result) > 1024 {
		return ""
	}
	return result
}

func projectLog(line []byte, file string, offset int64, component string) LogEntry {
	e := LogEntry{File: file, Offset: offset, Level: "UNKNOWN", Component: component, Event: "unclassified log record"}
	var raw map[string]any
	if json.Unmarshal(line, &raw) != nil {
		raw = nil
	}
	texts := []string{}
	addURL := func(value string) {
		if clean := sanitizedLogURL(value); clean != "" && len(e.URLs) < 2 && !logContains(e.URLs, clean) {
			e.URLs = append(e.URLs, clean)
		}
	}
	inspect := func(record map[string]any) {
		for _, key := range []string{"msg", "event", "error", "detail", "reason"} {
			if value, ok := record[key].(string); ok {
				texts = append(texts, value)
				if (key == "msg" || key == "event") && logEvents[value] {
					e.Event = value
				}
				for _, match := range logURLPattern.FindAllString(value, 8) {
					addURL(strings.TrimRight(match, ".,;)]"))
				}
			}
		}
		for _, key := range []string{"url", "uri", "endpoint", "base_url", "request_url", "response_url", "path"} {
			if value, ok := record[key].(string); ok {
				addURL(value)
			}
		}
		for _, key := range logMetricNames {
			if n, ok := record[key].(float64); ok && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 1<<53 && math.Trunc(n) == n {
				if e.Metrics == nil {
					e.Metrics = map[string]int64{}
				}
				e.Metrics[key] = int64(n)
			}
		}
	}
	if raw != nil {
		if stamp, ok := raw["time"].(string); ok {
			if t, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
				e.Time = t.UTC().Format(time.RFC3339Nano)
			}
		}
		if level, ok := raw["level"].(string); ok && logContains([]string{"DEBUG", "INFO", "WARN", "ERROR", "FATAL"}, level) {
			e.Level = level
		}
		if value, ok := raw["component"].(string); ok {
			if value == "server" {
				value = "api"
			}
			if value == "migrate" {
				value = "database"
			}
			if logContains(logComponents, value) {
				e.Component = value
			}
		}
		inspect(raw)
		// PluginWriter wraps the plugin's JSON record in output. Only parse a
		// structured envelope, never copy its output/body/prompt/response text.
		if value, ok := raw["output"].(string); ok {
			var nested map[string]any
			if json.Unmarshal([]byte(value), &nested) == nil {
				inspect(nested)
			}
		}
	} else {
		// Unstructured logs have no trustworthy content boundary. Export only
		// fixed error classifications and URLs associated with technical errors.
		texts = append(texts, string(line))
		if match := logTimestampPattern.FindSubmatch(line); match != nil {
			if stamp, err := time.Parse(time.RFC3339Nano, string(match[1])); err == nil {
				e.Time = stamp.UTC().Format(time.RFC3339Nano)
			}
		}
		if match := logLevelPattern.FindSubmatch(line); match != nil {
			e.Level = string(match[1])
			if e.Level == "WARNING" {
				e.Level = "WARN"
			}
			if e.Level == "PANIC" {
				e.Level = "FATAL"
			}
		}
	}
	for _, text := range texts {
		for i, pattern := range logErrorPatterns {
			if pattern.MatchString(text) {
				e.Error = logErrors[i].name
				if e.Event == "unclassified log record" {
					e.Event = "technical error"
				}
				if raw == nil {
					for _, match := range logURLPattern.FindAllString(text, 8) {
						addURL(strings.TrimRight(match, ".,;)]"))
					}
				}
				return e
			}
		}
	}
	return e
}

func validLogPage(entries []LogEntry) bool {
	if len(entries) > logPageSize {
		return false
	}
	for _, e := range entries {
		if !logContains(knownLogFiles(), e.File) || e.Offset < 0 || e.Offset > 1<<53 || !logContains(logComponents, e.Component) || !logEvents[e.Event] || !logContains([]string{"UNKNOWN", "DEBUG", "INFO", "WARN", "ERROR", "FATAL"}, e.Level) || len(e.URLs) > 2 {
			return false
		}
		if e.Time != "" {
			t, err := time.Parse(time.RFC3339Nano, e.Time)
			if err != nil || t.UTC().Format(time.RFC3339Nano) != e.Time {
				return false
			}
		}
		if e.Error != "" {
			found := false
			for _, item := range logErrors {
				found = found || item.name == e.Error
			}
			if !found {
				return false
			}
		}
		for _, u := range e.URLs {
			if sanitizedLogURL(u) != u || u == "" {
				return false
			}
		}
		if !validResult(Tool{Metrics: logMetricNames}, Result{Status: "ok", Metrics: e.Metrics}) {
			return false
		}
	}
	b, err := json.Marshal(entries)
	return err == nil && len(b) < MaxPacket/2-2048
}

func (h *LocalHost) ReadLogs(ctx context.Context, target, page int) ([]LogEntry, Result) {
	if target < 0 || target >= len(logFiles) || page < 0 || page >= logMaxPages {
		return nil, Result{Status: "invalid_request"}
	}
	h.logMu.Lock()
	defer h.logMu.Unlock()
	if h.logSnapshots == nil {
		h.logSnapshots = map[int]*logSnapshot{}
	}
	if page == 0 {
		snapshot := &logSnapshot{metrics: map[string]int64{}}
		for _, name := range logFiles[target] {
			if ctx.Err() != nil {
				return nil, Result{Status: "unavailable"}
			}
			path, err := safePath(h.Data, "logs/"+name)
			if err != nil {
				continue
			}
			file, err := os.Open(path)
			if err != nil {
				continue
			}
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				file.Close()
				continue
			}
			snapshot.metrics["files_scanned"]++
			start := max(int64(0), info.Size()-(1<<20))
			reader := bufio.NewReader(io.NewSectionReader(file, start, info.Size()-start))
			if start > 0 {
				partial, _ := reader.ReadBytes('\n')
				start += int64(len(partial))
				snapshot.metrics["scan_limited"] = 1
			}
			for {
				if ctx.Err() != nil {
					file.Close()
					return nil, Result{Status: "unavailable"}
				}
				line, readErr := reader.ReadBytes('\n')
				offset := start
				start += int64(len(line))
				if readErr != nil {
					if readErr != io.EOF {
						snapshot.metrics["scan_limited"] = 1
					}
					break
				}
				snapshot.metrics["lines_scanned"]++
				if len(line) > 64<<10 {
					snapshot.metrics["scan_limited"] = 1
					continue
				}
				entry := projectLog(line, name, offset, logComponents[target])
				if entry.Event == "unclassified log record" {
					snapshot.metrics["withheld"]++
				}
				snapshot.entries = append(snapshot.entries, entry)
				if len(snapshot.entries) > logMaxRecords {
					snapshot.entries = snapshot.entries[1:]
					snapshot.metrics["scan_limited"] = 1
				}
			}
			file.Close()
		}
		// Structured application logs carry timestamps. Preserve file order for
		// records lacking a timestamp rather than inventing chronology.
		if target == 0 {
			sort.SliceStable(snapshot.entries, func(i, j int) bool {
				a, _ := time.Parse(time.RFC3339Nano, snapshot.entries[i].Time)
				b, _ := time.Parse(time.RFC3339Nano, snapshot.entries[j].Time)
				return a.Before(b)
			})
		}
		h.logSnapshots[target] = snapshot
	}
	snapshot := h.logSnapshots[target]
	if snapshot == nil {
		return nil, Result{Status: "unavailable"}
	}
	m := map[string]int64{}
	for key, value := range snapshot.metrics {
		m[key] = value
	}
	start := min(page*logPageSize, len(snapshot.entries))
	end := min(start+logPageSize, len(snapshot.entries))
	m["records"], m["page"], m["has_more"] = int64(len(snapshot.entries)), int64(page), boolean(end < len(snapshot.entries))
	result := report(m)
	if m["files_scanned"] == 0 {
		result.Status = "unavailable"
	}
	return snapshot.entries[start:end], result
}
