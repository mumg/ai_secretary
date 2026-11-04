package server

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Browser renderers and reverse proxies cannot request host filesystem access.
// The desktop broker creates a one-use private transfer directory and sends
// only its capability and metadata over loopback, never document bytes.
func (q *request) desktopTransfer(body M) *os.Root {
	peer, _, _ := net.SplitHostPort(q.r.RemoteAddr)
	host, _, err := net.SplitHostPort(q.r.Host)
	if err != nil {
		host = q.r.Host
	}
	if net.ParseIP(peer) == nil || !net.ParseIP(peer).IsLoopback() || host != "127.0.0.1" || q.r.TLS != nil || q.r.Header.Get("Origin") != "" || q.r.Header.Get("Sec-Fetch-Site") != "" || q.r.Header.Get("X-Secretary-Desktop") != "files-v1" {
		fail(403, "Local desktop file broker required")
	}
	directory, token := str(body, "directory"), str(body, "token")
	if !validUUID(token) || !filepath.IsAbs(directory) || filepath.Base(directory) != "AI-Secretary-transfer-"+token {
		fail(422, "Invalid desktop transfer")
	}
	info := must(os.Lstat(directory))
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		fail(422, "Invalid desktop transfer directory")
	}
	root := must(os.OpenRoot(directory))
	accepted := false
	defer func() {
		if !accepted {
			root.Close()
		}
	}()
	grantFile := must(root.Open("grant.json"))
	defer grantFile.Close()
	data := must(io.ReadAll(io.LimitReader(grantFile, 4097)))
	var grant M
	if len(data) > 4096 || json.Unmarshal(data, &grant) != nil || grant["token"] != token {
		fail(403, "Invalid desktop transfer capability")
	}
	accepted = true
	return root
}

func (s *Server) desktopFileRoutes() {
	s.route("POST /api/v1/files/{id}/open-local", true, func(q *request) any {
		body := q.body()
		root := q.desktopTransfer(body)
		defer root.Close()
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", q.id("id"))
		name := str(file, "filename")
		// Use the same validated filename as the core store, never a client path.
		if filepath.Base(name) != name || strings.ContainsAny(name, "/\\") {
			fail(422, "Invalid filename")
		}
		output := must(root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600))
		input := q.pluginFileOpen(file)
		defer input.Close()
		_, err := io.Copy(output, input)
		closeErr := output.Close()
		check(err)
		check(closeErr)
		return q.pluginFileMetadata(file)
	})
}

func desktopInputBytes(root *os.Root) []byte {
	file := must(root.Open("payload"))
	defer file.Close()
	info := must(file.Stat())
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxPluginFileBytes {
		fail(413, "File must be between 1 byte and 16 MiB")
	}
	return must(io.ReadAll(io.LimitReader(file, maxPluginFileBytes+1)))
}
