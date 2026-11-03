package selfdiag

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestDiagnosticLeaseAcrossProcesses(t *testing.T) {
	if dir := os.Getenv("SYNTHETIC_DIAGNOSTIC_LEASE_HELPER"); dir != "" {
		release, err := FileLease(dir)()
		if err != nil {
			os.Exit(23)
		}
		release()
		return
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	release, err := FileLease(dir)()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	child := func() error {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDiagnosticLeaseAcrossProcesses$")
		cmd.Env = append(os.Environ(), "SYNTHETIC_DIAGNOSTIC_LEASE_HELPER="+dir)
		return cmd.Run()
	}
	if err := child(); err == nil {
		t.Fatal("second process acquired active session")
	}
	release()
	if err := child(); err != nil {
		t.Fatal("released lease stayed busy", err)
	}
}
func TestDiagnosticLeaseReleasesWithoutPolling(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeHost{catalog: Catalog{Revision: 1, Checks: []Definition{fakeDefinition("database", "passive")}}}
	e := New(Options{Host: func(string) Host { return h }, Allowed: func(string) bool { return true }, Audit: &fakeAudit{}, Lease: FileLease(dir), Limits: Limits{SessionSeconds: 1}})
	defer e.Close()
	await(t, e, "owner", e.Execute(context.Background(), "owner", "", Request{Action: "snapshot", CheckIDs: []string{"database"}}))
	if release, err := FileLease(dir)(); err == nil {
		release()
		t.Fatal("session released before deadline")
	}
	deadline := time.After(2 * time.Second)
	for {
		if release, err := FileLease(dir)(); err == nil {
			release()
			break
		}
		select {
		case <-deadline:
			t.Fatal("expired session still holds OS lease")
		case <-time.After(20 * time.Millisecond):
		}
	}
}
