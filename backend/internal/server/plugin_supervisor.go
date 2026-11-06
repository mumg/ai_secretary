package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/safelog"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

type pluginProcess struct {
	cancel      context.CancelFunc
	done        chan error
	directory   string
	fingerprint string
	digest      string
	kind        string
	restarting  bool
	stopping    bool
	syncPending bool
	idleSince   time.Time
	startedAt   time.Time
	outOfMemory bool
}

func pluginNodeBinary() string {
	if custom := os.Getenv("SECRETARY_PLUGIN_NODE"); custom != "" {
		return custom
	}
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(filepath.Dir(filepath.Dir(executable)), "bin", "node.exe")
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(filepath.Dir(executable), "node")
	}
	return "/usr/bin/node"
}

func pluginAPIOrigin(listen string) (string, error) {
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	return "http://" + net.JoinHostPort("127.0.0.1", port), nil
}

func pluginNodeArgs(node, directory, entrypoint, configFile string, runtimeFiles []string, workspaces ...string) []string {
	args := []string{"--permission"}
	if configFile == "" {
		args = append(args, "--allow-fs-read="+filepath.Join(directory, filepath.FromSlash(entrypoint)))
		for _, name := range runtimeFiles {
			args = append(args, "--allow-fs-read="+filepath.Join(directory, filepath.FromSlash(name)))
		}
	} else {
		args = append(args, "--allow-fs-read="+directory, "--allow-fs-read="+configFile)
	}
	for _, workspace := range workspaces {
		args = append(args, "--allow-fs-read="+workspace, "--allow-fs-write="+workspace)
	}
	if len(workspaces) > 0 {
		guard := filepath.Join(directory, ".secretary-workspace-guard.cjs")
		args = append(args, "--allow-fs-read="+guard, "--require="+guard)
	}
	// Node 25+ also restricts network access under --permission. Source plugins
	// need outbound HTTP; the signed API still enforces their granted actions.
	if output, err := exec.Command(node, "--version").Output(); err == nil {
		major, _ := strconv.Atoi(strings.SplitN(strings.TrimPrefix(strings.TrimSpace(string(output)), "v"), ".", 2)[0])
		if major >= 25 {
			args = append(args, "--allow-net")
		}
	}
	return append(args, filepath.Join(directory, filepath.FromSlash(entrypoint)))
}

// Extraction always starts from verified package bytes. Never reuse a previous
// directory: a local file might have been changed after the last launch.
func extractPluginPackage(root, id, packageID, expected string, raw []byte) (string, pluginManifest, error) {
	var empty pluginManifest
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != expected {
		return "", empty, errors.New("package digest mismatch")
	}
	manifest, _, err := inspectPluginPackage(raw)
	if err != nil || manifest.ID != packageID {
		return "", empty, errors.New("invalid stored plugin package")
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return "", empty, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", empty, err
	}
	directory, err := os.MkdirTemp(root, id+"-")
	if err != nil {
		return "", empty, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(directory)
		}
	}()
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", empty, err
	}
	for _, member := range archive.File {
		path := filepath.Join(directory, filepath.FromSlash(member.Name))
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return "", empty, err
		}
		reader, openErr := member.Open()
		if openErr != nil {
			return "", empty, openErr
		}
		file, createErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if createErr != nil {
			_ = reader.Close()
			return "", empty, createErr
		}
		_, copyErr := io.Copy(file, reader)
		closeErr := file.Close()
		_ = reader.Close()
		if copyErr != nil {
			return "", empty, copyErr
		}
		if closeErr != nil {
			return "", empty, closeErr
		}
	}
	cleanup = false
	return directory, manifest, nil
}

func (s *Server) pluginRuntimeState(ctx context.Context, id, state, detail string) {
	_, err := s.Pool.Exec(ctx, `UPDATE plugin_installations SET runtime_state=$2,runtime_error=$3,
		runtime_updated_at=now() WHERE id=$1 AND enabled=true AND (runtime_state IS DISTINCT FROM $2 OR runtime_error IS DISTINCT FROM $3)`, id, state, detail)
	if err != nil && ctx.Err() == nil {
		slog.Warn("plugin status update failed", "plugin_id", id, "error_type", fmt.Sprintf("%T", err))
	}
}

func (s *Server) startPlugin(ctx context.Context, id, digest, encrypted string) (*pluginProcess, error) {
	node := pluginNodeBinary()
	if info, err := os.Stat(node); err != nil || info.IsDir() {
		return nil, errors.New("Node.js runtime unavailable")
	}
	var raw []byte
	var packageID, capabilityID string
	if err := s.Pool.QueryRow(ctx, `SELECT package_bytes,package_id,coalesce(capability_id,'') FROM plugin_installations
		WHERE id=$1 AND enabled=true AND package_sha256=$2`, id, digest).Scan(&raw, &packageID, &capabilityID); err != nil {
		return nil, err
	}
	directory, manifest, err := extractPluginPackage(filepath.Join(s.Config.DataDir, "plugins"), id, packageID, digest, raw)
	if err != nil {
		return nil, err
	}
	secret, err := s.Config.Decrypt(encrypted)
	if err != nil {
		_ = os.RemoveAll(directory)
		return nil, err
	}
	origin, err := pluginAPIOrigin(s.Config.Listen)
	if err != nil {
		_ = os.RemoveAll(directory)
		return nil, err
	}
	settings := []byte("{}")
	configFile := ""
	if manifest.FileTransport != "binary" {
		settings, err = s.runtimePluginConfig(ctx, s.Pool, id)
		if err != nil {
			_ = os.RemoveAll(directory)
			return nil, err
		}
		configFile = filepath.Join(directory, "runtime-config.json")
		if err = os.WriteFile(configFile, settings, 0600); err != nil {
			_ = os.RemoveAll(directory)
			return nil, err
		}
	}
	childCtx, cancel := context.WithCancel(ctx)
	workspace, err := pluginWorkspaceDirectory(s.Config.DataDir, id)
	if err == nil {
		err = preparePluginWorkspaceRuntime(directory, workspace)
	}
	if err != nil {
		cancel()
		_ = os.RemoveAll(directory)
		return nil, err
	}
	command := exec.CommandContext(childCtx, node, pluginNodeArgs(node, directory, manifest.Entrypoint, configFile, manifest.RuntimeFiles, workspace)...)
	command.Dir = directory
	command.Env = []string{"SECRETARY_PLUGIN_ID=" + id, "SECRETARY_PLUGIN_SECRET=" + secret,
		"SECRETARY_PLUGIN_BASE_URL=" + origin,
		"SECRETARY_PLUGIN_WORKSPACE=" + workspace,
		"SECRETARY_PLUGIN_PACKAGE_ID=" + packageID, "SECRETARY_PLUGIN_CAPABILITY_ID=" + capabilityID,
		"HOME=" + workspace, "TMPDIR=" + filepath.Join(workspace, "tmp")}
	if configFile != "" {
		command.Env = append(command.Env, "SECRETARY_PLUGIN_CONFIG_FILE="+configFile)
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"SystemRoot", "WINDIR"} {
			if value := os.Getenv(name); value != "" {
				command.Env = append(command.Env, name+"="+value)
			}
		}
	}
	stdout, stderr := safelog.NewPluginWriter(packageID), safelog.NewPluginWriter(packageID)
	command.Stdout, command.Stderr = stdout, stderr
	startedAt := time.Now()
	if err = command.Start(); err != nil {
		cancel()
		_ = os.RemoveAll(directory)
		return nil, err
	}
	nodeVersion := "unavailable"
	if output, versionErr := exec.Command(node, "--version").Output(); versionErr == nil {
		nodeVersion = strings.TrimSpace(string(output))
	}
	slog.Info("plugin started", "_plugin_event", true, "_plugin_kind", safelog.PluginKind(packageID),
		"node_version", nodeVersion, "host_os", runtime.GOOS, "host_arch", runtime.GOARCH,
		"host_memory", pluginHostMemory())
	process := &pluginProcess{cancel: cancel, done: make(chan error, 1), directory: directory,
		fingerprint: digest + ":" + encrypted + ":" + hash(settings), digest: digest, kind: safelog.PluginKind(packageID), startedAt: startedAt}
	go func() {
		waitErr := command.Wait()
		stdout.Flush()
		stderr.Flush()
		process.outOfMemory = stdout.FatalOutOfMemory() || stderr.FatalOutOfMemory()
		process.done <- waitErr
	}()
	return process, nil
}

func (s *Server) supervisePlugins(ctx context.Context) {
	running := map[string]*pluginProcess{}
	cooldown := map[string]time.Time{}
	defer func() {
		for _, process := range running {
			process.cancel()
			<-process.done
			_ = os.RemoveAll(process.directory)
		}
	}()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		tx, migrationErr := s.Pool.Begin(ctx)
		if migrationErr == nil {
			migrationErr = s.migrateLegacySourceSettings(ctx, tx)
			if migrationErr == nil {
				migrationErr = tx.Commit(ctx)
			} else {
				_ = tx.Rollback(ctx)
			}
		}
		if err := migrationErr; err != nil {
			slog.Warn("adapter migration failed", "error_type", fmt.Sprintf("%T", err))
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			continue
		}
		rows, err := store.Rows(ctx, s.Pool, `SELECT p.id,p.id AS plugin_id,p.package_id,p.package_sha256,p.secret_encrypted,p.package_manifest,p.permissions,
            p.runtime_state,s.settings,s.last_sync_at,c.observed_at AS sync_observed_at,c.status AS sync_status FROM plugin_installations p
			LEFT JOIN communication_sources s ON s.id=p.source_id LEFT JOIN component_statuses c ON c.id='plugin-'||p.id WHERE p.enabled AND ((p.source_id IS NULL AND p.package_manifest->>'kind'='tools') OR (s.enabled AND NOT s.configuration_deleted))
			AND NOT p.is_template AND NOT p.is_adapter AND (p.adapter_id IS NULL OR EXISTS (SELECT 1 FROM plugin_installations a WHERE a.id=p.adapter_id AND a.enabled AND a.configuration_completed_at IS NOT NULL)) AND p.package_bytes IS NOT NULL ORDER BY p.id`)
		if err != nil {
			slog.Warn("plugin supervisor query failed", "error_type", fmt.Sprintf("%T", err))
		} else {
			wanted := map[string]string{}
			for _, row := range rows {
				id, digest, encrypted := str(row, "id"), str(row, "package_sha256"), str(row, "secret_encrypted")
				settings, settingsErr := []byte("{}"), error(nil)
				if str(obj(row, "package_manifest"), "file_transport") != "binary" {
					settings, settingsErr = s.runtimePluginConfig(ctx, s.Pool, id)
				}
				if settingsErr != nil {
					continue
				}
				wanted[id] = digest + ":" + encrypted + ":" + hash(settings)
				work, workErr := s.pluginWorkPending(ctx, s.Pool, id, digest, running[id] != nil)
				if workErr != nil {
					// An unavailable queue is not evidence that a worker is idle.
					slog.Warn("plugin work check failed", "error_type", fmt.Sprintf("%T", workErr))
					continue
				}
				var config M
				if json.Unmarshal(settings, &config) != nil {
					continue
				}
				due := pluginSyncDue(row, map[string]string{"poll_interval_seconds": fmt.Sprint(config["poll_interval_seconds"])}, time.Now())
				if process := running[id]; process != nil {
					select {
					case waitErr := <-process.done:
						process.cancel()
						_ = os.RemoveAll(process.directory)
						delete(running, id)
						if !process.restarting {
							_, _ = s.job(ctx, func(q *request) bool { q.failStoppedPluginFileCalls(id, process.digest); return false })
						}
						if process.stopping {
							delete(cooldown, id)
							s.pluginRuntimeState(ctx, id, "STOPPED", "")
							break
						}
						if process.restarting {
							delete(cooldown, id)
							slog.Info("plugin restarting after configuration change", "_plugin_event", true, "_plugin_kind", process.kind)
							break
						}
						if waitErr != nil || work || due {
							cooldown[id] = time.Now().Add(30 * time.Second)
						} else {
							delete(cooldown, id)
						}
						if waitErr == nil {
							slog.Info("plugin exited normally", "_plugin_event", true, "_plugin_kind", process.kind)
							s.pluginRuntimeState(ctx, id, "STOPPED", "Плагин завершил работу")
						} else {
							code := -1
							var exitErr *exec.ExitError
							if errors.As(waitErr, &exitErr) {
								code = exitErr.ExitCode()
							}
							slog.Error("plugin exited unexpectedly", "_plugin_event", true, "_plugin_kind", process.kind,
								"exit_error", waitErr.Error(), "exit_code", code, "uptime_ms", time.Since(process.startedAt).Milliseconds(),
								"host_os", runtime.GOOS, "host_arch", runtime.GOARCH, "out_of_memory", process.outOfMemory,
								"host_memory", pluginHostMemory())
							detail := "Плагин завершился с ошибкой; повторный запуск через 30 секунд"
							if process.outOfMemory {
								detail = "Плагину не хватило памяти; повторный запуск через 30 секунд"
							}
							s.pluginRuntimeState(ctx, id, "ERROR", detail)
						}
					default:
						if process.fingerprint != wanted[id] {
							process.restarting = true
							process.cancel()
						} else if !process.stopping {
							if process.syncPending && pluginSyncFinished(row, process.startedAt) {
								process.syncPending = false
							}
							if work || process.syncPending || due {
								process.idleSince = time.Time{}
							} else if process.idleSince.IsZero() {
								process.idleSince = time.Now()
							} else if time.Since(process.idleSince) >= 3*time.Second {
								// New jobs stay durable and are picked up by the next launch.
								if err := s.stopIdlePlugin(ctx, id, digest, process); err != nil {
									slog.Warn("plugin idle stop postponed", "error_type", fmt.Sprintf("%T", err))
								}
							}
						}
					}
					continue
				}
				if !work && !due {
					if str(row, "runtime_state") != "ERROR" {
						s.pluginRuntimeState(ctx, id, "STOPPED", "")
					}
					continue
				}
				if time.Now().Before(cooldown[id]) {
					continue
				}
				process, launchErr := s.startPlugin(ctx, id, digest, encrypted)
				if launchErr != nil {
					cooldown[id] = time.Now().Add(30 * time.Second)
					s.pluginRuntimeState(ctx, id, "ERROR", "Не удалось запустить плагин")
					slog.Error("plugin launch failed", "_plugin_event", true, "plugin_id", id,
						"error", launchErr.Error(), "error_type", fmt.Sprintf("%T", launchErr), "host_memory", pluginHostMemory())
					continue
				}
				process.syncPending = due
				running[id] = process
				s.pluginRuntimeState(ctx, id, "RUNNING", "")
			}
			for id, process := range running {
				if _, exists := wanted[id]; !exists {
					process.cancel()
					<-process.done
					_ = os.RemoveAll(process.directory)
					delete(running, id)
					slog.Info("plugin stopped", "_plugin_event", true, "_plugin_kind", process.kind)
					delete(cooldown, id)
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
