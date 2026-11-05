package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var editorRuntimeSlots = make(chan struct{}, 2)

type editorOutputBuffer struct{ bytes.Buffer }

func (b *editorOutputBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 24<<20 {
		return 0, errors.New("editor output exceeds limit")
	}
	return b.Buffer.Write(p)
}

func editorRuntimeExecutable() string {
	if p := os.Getenv("SECRETARY_EDITOR_RUNTIME"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		p, err := os.Executable()
		if err == nil {
			return filepath.Join(filepath.Dir(filepath.Dir(p)), "desktop", "AI Secretary.exe")
		}
	}
	return ""
}

// Runs the same package interface in an isolated, hidden browser. This host has
// no knowledge of document formats, rendering libraries or layout algorithms.
func executePluginEditor(ctx context.Context, raw []byte, digest string, editor pluginEditor, operation string, args M) (M, error) {
	executable := editorRuntimeExecutable()
	if executable == "" {
		return nil, errors.New("Editor runtime is unavailable; install the full desktop runtime or set SECRETARY_EDITOR_RUNTIME")
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	select {
	case editorRuntimeSlots <- struct{}{}:
		defer func() { <-editorRuntimeSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	resources, err := packageEditorResources(raw, digest, editor, "")
	if err != nil {
		return nil, err
	}
	z, err := editorArchive(resources)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "secretary-editor-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	assetsDir := filepath.Join(dir, "assets")
	if err = os.Mkdir(assetsDir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(assetsDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, f := range z.File {
		if err = root.MkdirAll(filepath.Dir(f.Name), 0700); err != nil {
			return nil, err
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		out, e := root.OpenFile(f.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			r.Close()
			return nil, e
		}
		_, e = io.Copy(out, io.LimitReader(r, (32<<20)+1))
		r.Close()
		closeErr := out.Close()
		if e != nil {
			return nil, e
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	payload, err := json.Marshal(M{"root": assetsDir, "profile_directory": filepath.Join(dir, "profile"), "entrypoint": editor.Entrypoint, "operation": operation, "arguments": args})
	if err != nil || len(payload) > 8<<20 {
		return nil, errors.New("Editor input exceeds limit")
	}
	commandArgs := []string{"--secretary-editor-worker"}
	if entry := os.Getenv("SECRETARY_EDITOR_RUNTIME_ENTRY"); entry != "" {
		commandArgs = append([]string{entry}, commandArgs...)
	}
	command := exec.CommandContext(ctx, executable, commandArgs...)
	command.WaitDelay = 3 * time.Second
	command.Cancel = func() error {
		if runtime.GOOS == "windows" {
			killCtx, killCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer killCancel()
			// Electron has child renderers; terminating only the parent leaks them.
			_ = exec.CommandContext(killCtx, "taskkill", "/PID", strconv.Itoa(command.Process.Pid), "/T", "/F").Run()
			return command.Process.Kill()
		}
		return command.Process.Signal(os.Interrupt)
	}
	command.Stdin = bytes.NewReader(payload)
	command.Env = os.Environ()
	// A child renderer never inherits a debugging port or a user profile.
	command.Env = append(command.Env, "ELECTRON_ENABLE_LOGGING=0")
	var stdout editorOutputBuffer
	command.Stdout = &stdout
	if err = command.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("Editor operation timed out or was cancelled")
		}
		return nil, errors.New("Editor runtime failed")
	}
	const prefix = "SECRETARY_EDITOR_RESULT:"
	var result M
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(line, prefix) {
			if json.Unmarshal([]byte(strings.TrimPrefix(line, prefix)), &result) != nil {
				return nil, errors.New("Invalid editor response")
			}
		}
	}
	if result == nil {
		return nil, errors.New("Editor returned no result")
	}
	if message := str(result, "error"); message != "" {
		return nil, errors.New("Editor rejected the document: " + clean(message))
	}
	return obj(result, "result"), nil
}
