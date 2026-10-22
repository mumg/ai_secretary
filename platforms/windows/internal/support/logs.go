package support

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"
)

func (h *LocalHost) logProbe(ctx context.Context) Result {
	m := map[string]int64{}
	signatures := map[string][]string{"timeouts": {"context deadline exceeded", "request timed out", "Превышено время ожидания"}, "connection_errors": {"connection refused", "connection reset"}, "permissions": {"permission denied", "Access is denied"}, "disk_full": {"no space left on device", "not enough space on the disk"}, "context_errors": {"context_limit", "context length", "Лимит контекста"}, "format_errors": {"invalid_response", "не соответствует схеме", "не является JSON"}, "crashes": {"panic:", "fatal exception", "ACCESS_VIOLATION"}}
	for _, name := range []string{"AISecretaryApi.out.log", "AISecretaryApi.err.log", "AISecretaryWorker.out.log", "AISecretaryWorker.err.log", "AISecretaryDatabase.out.log", "AISecretaryParser.out.log", "AISecretaryEmbedding.out.log", "api.log", "worker.log", "database.log", "parser.log", "embedding.log", "setup.log"} {
		if ctx.Err() != nil {
			return Result{Status: "unavailable", Metrics: m}
		}
		p, e := safePath(h.Data, "logs/"+name)
		if e != nil {
			continue
		}
		f, e := os.Open(p)
		if e != nil {
			continue
		}
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			f.Close()
			continue
		}
		if info.Size() > 1<<20 {
			f.Seek(-(1 << 20), io.SeekEnd)
			m["scan_limited"] = 1
		}
		m["files_scanned"]++
		scanner := bufio.NewScanner(io.LimitReader(f, 1<<20))
		scanner.Buffer(make([]byte, 4096), 64<<10)
		for scanner.Scan() {
			m["lines_scanned"]++
			for key, patterns := range signatures {
				for _, pattern := range patterns {
					if strings.Contains(scanner.Text(), pattern) {
						m[key]++
						break
					}
				}
			}
		}
		if scanner.Err() != nil {
			m["scan_limited"] = 1
		}
		f.Close()
	}
	r := report(m)
	if m["files_scanned"] == 0 {
		r.Status = "unavailable"
	}
	return r
}
