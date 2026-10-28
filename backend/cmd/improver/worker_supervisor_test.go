package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/server"
)

func TestWorkerSupervisorSyntheticChild(t *testing.T) {
	if os.Getenv("SECRETARY_WATCHDOG_HELPER") != "1" {
		return
	}
	mode := os.Getenv("SECRETARY_WATCHDOG_MODE")
	directory := os.Getenv("AI_SECRETARY_WORKER_CONTROL")
	nonce := os.Getenv("AI_SECRETARY_WORKER_NONCE")
	pulse := func(state string) {
		_ = atomicWorkerFile(filepath.Join(directory, "heartbeat.json"), server.WorkerHeartbeat{Instance: nonce, Time: time.Now().UTC(), State: state})
	}
	switch mode {
	case "crash":
		os.Exit(7)
	case "no-heartbeat":
		for {
			time.Sleep(time.Hour)
		}
	case "restart-request":
		pulse("restart_required")
		for {
			time.Sleep(time.Hour)
		}
	case "stale-heartbeat":
		pulse("running")
		for {
			time.Sleep(time.Hour)
		}
	default:
		for {
			pulse("running")
			if _, err := os.Stat(filepath.Join(directory, "stop")); err == nil {
				os.Exit(0)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
func TestWorkerSupervisorRestartsDeadSilentAndUnresponsiveChildren(t *testing.T) {
	for _, mode := range []string{"crash", "no-heartbeat", "stale-heartbeat", "restart-request"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			starts := 0
			second := make(chan struct{})
			done := make(chan error, 1)
			policy := workerSupervisorPolicy{20 * time.Millisecond, 500 * time.Millisecond, 2 * time.Second, 100 * time.Millisecond, 20 * time.Millisecond}
			go func() {
				done <- superviseWorker(ctx, policy, func(f workerSupervisorFiles) *exec.Cmd {
					starts++
					next := mode
					if starts > 1 {
						next = "healthy"
						if starts == 2 {
							close(second)
						}
					}
					cmd := exec.Command(os.Args[0], "-test.run=^TestWorkerSupervisorSyntheticChild$")
					cmd.Env = append(os.Environ(), "SECRETARY_WATCHDOG_HELPER=1", "SECRETARY_WATCHDOG_MODE="+next, "AI_SECRETARY_WORKER_CONTROL="+f.directory, "AI_SECRETARY_WORKER_NONCE="+f.nonce, "WATCHDOG_RESTART="+strconv.FormatBool(f.restarted))
					return cmd
				})
			}()
			select {
			case <-second:
			case <-ctx.Done():
				t.Fatal("worker was not restarted", mode)
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("supervisor did not stop child")
			}
		})
	}
}
func TestWorkerSupervisorKeepsHealthyChildAndCleansPrivateFiles(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan string, 1)
	done := make(chan error, 1)
	policy := workerSupervisorPolicy{20 * time.Millisecond, 500 * time.Millisecond, 2 * time.Second, 200 * time.Millisecond, 20 * time.Millisecond}
	go func() {
		done <- superviseWorker(ctx, policy, func(f workerSupervisorFiles) *exec.Cmd {
			started <- f.directory
			cmd := exec.Command(os.Args[0], "-test.run=^TestWorkerSupervisorSyntheticChild$")
			cmd.Env = append(os.Environ(), "SECRETARY_WATCHDOG_HELPER=1", "SECRETARY_WATCHDOG_MODE=healthy", "AI_SECRETARY_WORKER_CONTROL="+f.directory, "AI_SECRETARY_WORKER_NONCE="+f.nonce)
			return cmd
		})
	}()
	directory := <-started
	time.Sleep(500 * time.Millisecond)
	select {
	case <-started:
		t.Fatal("healthy worker restarted")
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatal("private supervisor files retained", err)
	}
}
