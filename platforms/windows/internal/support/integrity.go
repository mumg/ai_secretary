package support

import (
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

var componentBinaries = []string{"backend/improver.exe", "parser/document-parser.exe", "postgres/bin/postgres.exe", "bin/node.exe", "caddy/caddy.exe"}

func (h *LocalHost) integrityProbe(ctx context.Context) Result {
	m := map[string]int64{}
	manifest := map[string]string{}
	if b, e := readLocal(h.Root, "payload-manifest.json", 1<<20); e == nil && json.Unmarshal(b, &manifest) == nil {
		m["manifest_present"] = 1
	}
	m["manifest_authenticated"] = 0
	for _, name := range componentBinaries {
		if ctx.Err() != nil {
			return Result{Status: "unavailable", Metrics: m}
		}
		path, e := safePath(h.Root, filepath.FromSlash(name))
		if e != nil {
			continue
		}
		f, e := os.Open(path)
		if e != nil {
			continue
		}
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() || info.Size() > 256<<20 {
			f.Close()
			continue
		}
		m["files_checked"]++
		image, e := pe.NewFile(f)
		if e != nil {
			m["invalid_binaries"]++
		} else {
			if image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 && image.Machine != pe.IMAGE_FILE_MACHINE_ARM64 {
				m["invalid_binaries"]++
			}
			image.Close()
		}
		if expected, ok := manifest[name]; ok && hexSize(expected, 32) {
			f.Seek(0, io.SeekStart)
			hash := sha256.New()
			if _, e = io.Copy(hash, io.LimitReader(f, 256<<20)); e == nil {
				if hex.EncodeToString(hash.Sum(nil)) == expected {
					m["manifest_matches"]++
				} else {
					m["manifest_mismatches"]++
				}
			}
		}
		f.Close()
	}
	r := report(m)
	r.Status = "warning"
	if m["files_checked"] == 0 {
		r.Status = "unavailable"
	}
	if m["invalid_binaries"] > 0 || m["manifest_mismatches"] > 0 {
		r.Status = "failed"
	}
	return r
}
