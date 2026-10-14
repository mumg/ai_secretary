// Package safelog records application and plugin diagnostics in a shared file.
package safelog

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var numericFields = map[string]bool{
	"attempt": true, "output_tokens": true, "input_bytes": true,
	"elapsed_seconds": true, "history_bytes_before": true,
	"history_bytes_after": true, "minimum_version": true,
	"http_status": true,
	"items":       true, "duration_ms": true,
}

type Handler struct {
	inner     slog.Handler
	component string
}

// NewHandler writes complete structured records to the destination.
func NewHandler(w io.Writer, component string) *Handler {
	if component != "worker" && component != "server" && component != "migrate" {
		component = "application"
	}
	return &Handler{inner: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}), component: component}
}

func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	complete := slog.NewRecord(record.Time, record.Level, record.Message, 0)
	component := h.component
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Key == "_plugin_event" && attr.Value.Kind() == slog.KindBool && attr.Value.Bool() {
			component = "plugin"
		}
		if attr.Key == "_log_component" && attr.Value.Kind() == slog.KindString {
			component = attr.Value.String()
		}
		return true
	})
	complete.AddAttrs(slog.String("component", component))
	record.Attrs(func(attr slog.Attr) bool {
		if component == "plugin" && attr.Key == "_plugin_kind" && attr.Value.Kind() == slog.KindString {
			complete.AddAttrs(slog.String("plugin", attr.Value.String()))
		}
		if attr.Key != "_log_component" {
			complete.AddAttrs(attr)
		}
		return true
	})
	return h.inner.Handle(ctx, complete)
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{inner: h.inner.WithAttrs(attrs), component: h.component}
}
func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{inner: h.inner.WithGroup(name), component: h.component}
}

func Path(dataDir string) string { return filepath.Join(dataDir, "logs", "application.jsonl") }

// Configure shares one append-only file between the API and worker processes.
func Configure(dataDir, component string) error {
	path := Path(dataDir)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	slog.SetDefault(slog.New(NewHandler(io.MultiWriter(os.Stderr, file), component)))
	return nil
}

type Entry struct {
	Time      string             `json:"time"`
	Level     string             `json:"level"`
	Message   string             `json:"msg"`
	Component string             `json:"component"`
	Plugin    string             `json:"plugin,omitempty"`
	Status    string             `json:"status,omitempty"`
	Metrics   map[string]float64 `json:"metrics,omitempty"`
	Fields    map[string]any     `json:"fields,omitempty"`
}

func decode(line []byte) (Entry, bool) {
	var raw map[string]any
	if json.Unmarshal(line, &raw) != nil {
		return Entry{}, false
	}
	message, _ := raw["msg"].(string)
	stamp, _ := raw["time"].(string)
	if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
		return Entry{}, false
	}
	level, _ := raw["level"].(string)
	component, _ := raw["component"].(string)
	entry := Entry{Time: stamp, Level: level, Message: message, Component: component}
	entry.Plugin, _ = raw["plugin"].(string)
	entry.Status, _ = raw["status"].(string)
	for key := range numericFields {
		if value, ok := raw[key].(float64); ok {
			if entry.Metrics == nil {
				entry.Metrics = map[string]float64{}
			}
			entry.Metrics[key] = value
		}
	}
	entry.Fields = map[string]any{}
	for key, value := range raw {
		if key == "time" || key == "level" || key == "msg" || key == "component" || key == "_log_component" || key == "_plugin_event" || key == "_plugin_kind" || key == "plugin" && entry.Plugin != "" || key == "status" && entry.Status != "" {
			continue
		}
		if _, numeric := entry.Metrics[key]; !numeric {
			entry.Fields[key] = value
		}
	}
	if len(entry.Fields) == 0 {
		entry.Fields = nil
	}
	return entry, true
}

// Read returns up to the latest 1000 complete JSON records and a byte cursor
// for the next poll.
func Read(path string, after int64) ([]Entry, int64, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return []Entry{}, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := info.Size()
	start := after
	if after < 0 || after > size || size-after > 64<<20 {
		start = size - 64<<20
		if start < 0 {
			start = 0
		}
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil, 0, err
	}
	reader := bufio.NewReader(file)
	if start > 0 && start != after {
		partial, err := reader.ReadBytes('\n')
		start += int64(len(partial))
		if err != nil {
			return []Entry{}, start, nil
		}
	}
	items := make([]Entry, 0)
	cursor := start
	for cursor < size {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			break
		}
		cursor += int64(len(line))
		if entry, ok := decode(line); ok {
			items = append(items, entry)
			if len(items) > 1000 {
				items = items[1:]
			}
		}
	}
	return items, cursor, nil
}

func Cursor(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return -1, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, strconv.ErrSyntax
	}
	return value, nil
}

type PluginWriter struct {
	mu               sync.Mutex
	buf              []byte
	kind             string
	fatalOutOfMemory bool
}

// NewPluginWriter records plugin stdout and stderr, including unstructured lines.
func PluginKind(packageID string) string {
	kind := packageID
	if kind == "" {
		kind = "External"
	}
	if packageID == "jira_resources" {
		kind = "Jira"
	} else if packageID == "confluence_resources" {
		kind = "Confluence"
	} else if packageID == "mts_link_meetings" {
		kind = "МТС Линк"
	} else if packageID == "gitlab_resources" {
		kind = "GitLab"
	}
	return kind
}

func NewPluginWriter(packageID string) *PluginWriter {
	return &PluginWriter{kind: PluginKind(packageID)}
}

func (w *PluginWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, b := range data {
		if b == '\n' {
			w.logLine()
			w.buf = w.buf[:0]
		} else {
			w.buf = append(w.buf, b)
			if len(w.buf) >= 1<<20 {
				w.logLine()
				w.buf = w.buf[:0]
			}
		}
	}
	return len(data), nil
}

func (w *PluginWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.logLine()
	w.buf = w.buf[:0]
}

func (w *PluginWriter) FatalOutOfMemory() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fatalOutOfMemory
}

func (w *PluginWriter) logLine() {
	line := string(w.buf)
	if line == "" {
		return
	}
	var raw map[string]any
	_ = json.Unmarshal(w.buf, &raw)
	event, _ := raw["event"].(string)
	if event == "" {
		event = "plugin output"
	}
	level := slog.LevelInfo
	if raw["level"] == "WARN" {
		level = slog.LevelWarn
	} else if raw["level"] == "ERROR" {
		level = slog.LevelError
	} else if raw["level"] == "DEBUG" {
		level = slog.LevelDebug
	} else if strings.Contains(line, "Fatal process out of memory") || strings.Contains(line, "FATAL ERROR:") {
		level = slog.LevelError
		event = "plugin process fatal output"
	}
	if strings.Contains(line, "Fatal process out of memory") || strings.Contains(line, "JavaScript heap out of memory") {
		w.fatalOutOfMemory = true
	}
	slog.Log(context.Background(), level, event, "_plugin_event", true, "_plugin_kind", w.kind, "output", line)
}
