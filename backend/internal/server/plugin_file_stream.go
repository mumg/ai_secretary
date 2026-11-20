package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
)

func (q *request) pluginFileOpen(file M) *os.File {
	root := q.pluginFileRoot()
	defer root.Close()
	input := must(root.Open(str(file, "storage_key")))
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(input, maxPluginFileBytes+1))
	if err != nil || size != int64(num(file, "size_bytes")) || size > maxPluginFileBytes || hex.EncodeToString(hash.Sum(nil)) != str(file, "sha256") {
		input.Close()
		check(err)
		fail(409, "Stored file failed integrity verification")
	}
	_, err = input.Seek(0, io.SeekStart)
	if err != nil {
		input.Close()
		check(err)
	}
	return input
}

type streamedPluginFile struct {
	file     *os.File
	metadata M
	offset   int64
}

func (f streamedPluginFile) write(w http.ResponseWriter) {
	defer f.file.Close()
	w.Header().Set("Content-Type", str(f.metadata, "media_type"))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": str(f.metadata, "filename")}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	size := int64(num(f.metadata, "size_bytes")) - f.offset
	w.Header().Set("Content-Length", fmt.Sprint(size))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.NewSectionReader(f.file, f.offset, size))
}
