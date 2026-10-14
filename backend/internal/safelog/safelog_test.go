package safelog

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogKeepsDetailsAndUnstructuredPluginOutput(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(NewHandler(&output, "worker")))
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.Warn("source sync failed", "source_id", "person@example.test", "reason", "private document title", "attempt", 2)
	slog.Info("person@example.test opened a document")
	writer := NewPluginWriter("confluence_resources")
	_, _ = writer.Write([]byte("token=fictional-secret\n"))
	_, _ = writer.Write([]byte(`{"event":"plugin probe failed","level":"WARN","message":"person@example.test"}` + "\n"))
	_, _ = writer.Write([]byte(`{"event":"person@example.test","level":"ERROR"}` + "\n"))
	logged := output.String()
	if !strings.Contains(logged, "person@example.test") || !strings.Contains(logged, "private document") ||
		!strings.Contains(logged, "fictional-secret") || !strings.Contains(logged, `"component":"plugin"`) ||
		!strings.Contains(logged, `"plugin":"Confluence"`) || !strings.Contains(logged, `"attempt":2`) {
		t.Fatalf("log details missing: %s", logged)
	}
}

func TestPluginWriterHighlightsNativeMemoryFailure(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(NewHandler(&output, "worker")))
	t.Cleanup(func() { slog.SetDefault(previous) })
	writer := NewPluginWriter("mts_link_meetings")
	_, _ = writer.Write([]byte("# Fatal process out of memory: Failed to reserve virtual memory for CodeRange\n"))
	if !writer.FatalOutOfMemory() {
		t.Fatal("native memory failure was not detected")
	}
	if !strings.Contains(output.String(), `"level":"ERROR"`) ||
		!strings.Contains(output.String(), `"msg":"plugin process fatal output"`) {
		t.Fatal("native memory failure was not highlighted", output.String())
	}
}

func TestPluginLogsKeepPackageIdentity(t *testing.T) {
	if PluginKind("gitlab_resources") != "GitLab" ||
		PluginKind("sample_custom_plugin") != "sample_custom_plugin" {
		t.Fatal("plugin logs must be filterable by installed package")
	}
}

func TestReadLastThousandAndIncrementalEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(file, "server")
	for i := 0; i < 1100; i++ {
		record := slog.NewRecord(time.Now(), slog.LevelInfo, "LLM request completed", 0)
		record.AddAttrs(slog.Int("attempt", i), slog.String("reason", "person@example.test"))
		if err := handler.Handle(context.Background(), record); err != nil {
			t.Fatal(err)
		}
	}
	items, cursor, err := Read(path, -1)
	if err != nil || len(items) != 1000 || items[0].Metrics["attempt"] != 100 {
		t.Fatalf("last thousand: count=%d cursor=%d err=%v", len(items), cursor, err)
	}
	record := slog.NewRecord(time.Now(), slog.LevelWarn, "plugin sync failed", 0)
	record.AddAttrs(slog.Bool("_plugin_event", true), slog.String("_plugin_kind", "Jira"))
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	next, nextCursor, err := Read(path, cursor)
	if err != nil || len(next) != 1 || next[0].Plugin != "Jira" || nextCursor <= cursor {
		t.Fatalf("incremental read: %+v %d %v", next, nextCursor, err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "person@example.test") {
		t.Fatal("complete diagnostic details were not persisted")
	}
}
