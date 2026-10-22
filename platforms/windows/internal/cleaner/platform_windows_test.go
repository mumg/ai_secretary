//go:build windows

package cleaner

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCleanerRejectsWindowsJunctionBeforeChanges(t *testing.T) {
	inv, root, data := fixture(t)
	target := filepath.Join(root, "backend", "junction")
	if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", target, data).CombinedOutput(); err != nil {
		t.Fatalf("junction fixture: %v %s", err, out)
	}
	if _, err := MakePlan(inv, Options{}); err == nil {
		t.Fatal("junction accepted")
	}
}
