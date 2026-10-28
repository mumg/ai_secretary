package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/server"
)

type workerSupervisorPolicy struct{ poll, stale, startup, grace, backoffMax time.Duration }

var defaultWorkerSupervisorPolicy = workerSupervisorPolicy{2 * time.Second, 20 * time.Second, 60 * time.Second, 15 * time.Second, 60 * time.Second}

type workerSupervisorFiles struct {
	directory, nonce string
	restarted        bool
}

func (f workerSupervisorFiles) path(name string) string { return filepath.Join(f.directory, name) }
func atomicWorkerFile(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".pulse-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(b)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, file)
}
func (f workerSupervisorFiles) report(v server.WorkerHeartbeat) {
	v.Instance = f.nonce
	_ = atomicWorkerFile(f.path("heartbeat.json"), v)
}
func workerWait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// The parent has no queue/LLM goroutines. Even a stopped child or a blocked Go
// watchdog cannot keep this supervisor from fencing and replacing that child.
func superviseWorker(ctx context.Context, policy workerSupervisorPolicy, command func(workerSupervisorFiles) *exec.Cmd) error {
	backoff := min(time.Second, policy.backoffMax)
	for generation := 0; ctx.Err() == nil; generation++ {
		directory, err := os.MkdirTemp("", "ai-secretary-worker-")
		if err != nil {
			return errors.New("cannot create worker supervisor state")
		}
		f := workerSupervisorFiles{directory: directory, nonce: strconv.FormatInt(time.Now().UnixNano(), 36), restarted: generation > 0}
		if err = atomicWorkerFile(f.path("parent.json"), time.Now().UTC()); err != nil {
			os.RemoveAll(directory)
			return errors.New("cannot write worker supervisor state")
		}
		cmd := command(f)
		configureWorkerProcess(cmd)
		started := time.Now()
		reason := "child_exited"
		if err = cmd.Start(); err != nil {
			os.RemoveAll(directory)
			slog.Error("worker supervisor could not start child")
		} else {
			fence, fenceErr := fenceWorkerProcess(cmd)
			if fenceErr != nil {
				killWorkerProcessTree(cmd.Process.Pid)
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				os.RemoveAll(directory)
				return errors.New("cannot isolate worker process tree")
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			timer := time.NewTicker(policy.poll)
			lastPoll := time.Now()
			lastPulse, pulseObserved := time.Time{}, time.Now()
			var wakeGrace time.Time
			running := true
			for running {
				select {
				case <-ctx.Done():
					reason = "shutdown"
					running = false
				case <-done:
					running = false
					cmd = nil
				case now := <-timer.C:
					now = time.Now() // timer timestamps may precede resume from system sleep.
					if now.Round(0).Sub(lastPoll.Round(0)) > max(3*policy.poll, 5*time.Second) {
						wakeGrace = now.Add(10 * time.Second)
					}
					lastPoll = now
					_ = atomicWorkerFile(f.path("parent.json"), now.UTC())
					var heartbeat server.WorkerHeartbeat
					b, readErr := os.ReadFile(f.path("heartbeat.json"))
					valid := readErr == nil && json.Unmarshal(b, &heartbeat) == nil && heartbeat.Instance == f.nonce
					if valid && !heartbeat.Time.Equal(lastPulse) {
						lastPulse, pulseObserved = heartbeat.Time, now
					}
					if valid && heartbeat.State == "restart_required" {
						reason = "watchdog_requested_restart"
						running = false
						break
					}
					if now.Before(wakeGrace) {
						continue
					}
					if valid && max(now.Round(0).Sub(heartbeat.Time.Round(0)), now.Sub(pulseObserved)) > policy.stale {
						reason = "heartbeat_lost"
						running = false
					} else if !valid && now.Sub(started) > policy.startup {
						reason = "startup_heartbeat_missing"
						running = false
					}
				}
			}
			timer.Stop()
			if cmd != nil {
				_ = os.WriteFile(f.path("stop"), []byte("stop"), 0600)
				grace := time.NewTimer(policy.grace)
				select {
				case <-done:
				case <-grace.C:
					killWorkerProcessTree(cmd.Process.Pid)
					select {
					case <-done:
					case <-time.After(5 * time.Second):
						fence()
						os.RemoveAll(directory)
						return errors.New("worker supervisor could not stop child")
					}
				}
				grace.Stop()
			}
			fence()
		}
		os.RemoveAll(directory)
		if ctx.Err() != nil {
			return nil
		}
		slog.Warn("worker supervisor restarting child", "reason", reason, "restart", generation+1)
		if time.Since(started) > 5*time.Minute {
			backoff = time.Second
		}
		if !workerWait(ctx, backoff) {
			return nil
		}
		backoff = min(policy.backoffMax, backoff*2)
	}
	return nil
}
func runWorkerSupervisor(ctx context.Context) error {
	binary, err := os.Executable()
	if err != nil {
		return errors.New("cannot locate worker executable")
	}
	return superviseWorker(ctx, defaultWorkerSupervisorPolicy, func(f workerSupervisorFiles) *exec.Cmd {
		args := append([]string{"worker", "--worker-child"}, os.Args[2:]...)
		cmd := exec.Command(binary, args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(), "AI_SECRETARY_WORKER_CONTROL="+f.directory, "AI_SECRETARY_WORKER_NONCE="+f.nonce, "AI_SECRETARY_WORKER_RESTARTED="+strconv.FormatBool(f.restarted))
		return cmd
	})
}

func startWorkerChildControl(ctx context.Context, cancel context.CancelFunc) (workerSupervisorFiles, func(), error) {
	f := workerSupervisorFiles{directory: os.Getenv("AI_SECRETARY_WORKER_CONTROL"), nonce: os.Getenv("AI_SECRETARY_WORKER_NONCE"), restarted: os.Getenv("AI_SECRETARY_WORKER_RESTARTED") == "true"}
	if f.directory == "" || f.nonce == "" {
		return f, nil, errors.New("worker child requires supervisor control")
	}
	// Bootstrap reports remain active while DB migration/setup is awaited, then
	// ownership passes to the application's actual watchdog, never a dummy pulse.
	boot, cancelBoot := context.WithCancel(ctx)
	bootDone := make(chan struct{})
	var bootOnce sync.Once
	stopBoot := func() { bootOnce.Do(func() { cancelBoot(); <-bootDone }) }
	go func() {
		defer close(bootDone)
		for {
			if boot.Err() != nil {
				return
			}
			f.report(server.WorkerHeartbeat{Time: time.Now().UTC(), State: "starting"})
			if !workerWait(boot, 5*time.Second) {
				return
			}
		}
	}()
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		last := time.Now()
		var wakeGrace, lostAt time.Time
		contextDone := ctx.Done()
		for {
			select {
			case <-contextDone:
				if lostAt.IsZero() {
					return
				}
				contextDone = nil
			case <-tick.C:
				now := time.Now()
				if now.Round(0).Sub(last.Round(0)) > 5*time.Second {
					wakeGrace = now.Add(10 * time.Second)
				}
				last = now
				if _, err := os.Stat(f.path("stop")); err == nil {
					cancel()
					return
				}
				if now.Before(wakeGrace) {
					continue
				}
				b, err := os.ReadFile(f.path("parent.json"))
				var parent time.Time
				lost := err != nil || json.Unmarshal(b, &parent) != nil || now.Round(0).Sub(parent.Round(0)) > 30*time.Second
				if !lost && lostAt.IsZero() {
					continue
				}
				if lostAt.IsZero() {
					lostAt = now
					cancel()
				}
				if now.Sub(lostAt) > 15*time.Second {
					killWorkerProcessTree(os.Getpid())
					os.Exit(1)
				}
			}
		}
	}()
	return f, stopBoot, nil
}
