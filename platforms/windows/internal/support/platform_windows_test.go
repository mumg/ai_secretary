//go:build windows

package support

import (
	"context"
	"github.com/mumg/ai_secretary/windows/internal/setup"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeWindowsServiceRepairsWithCanonicalConfiguration(t *testing.T) {
	if os.Getenv("SUPPORT_WINDOWS_SMOKE") != "1" || os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("disposable GitHub Windows runner only")
	}
	if !elevated() {
		t.Fatal("elevated disposable runner required")
	}
	if _, e := os.Stat(localDataPath()); !os.IsNotExist(e) {
		t.Skip("refusing an existing application data directory")
	}
	manager, e := mgr.Connect()
	if e != nil {
		t.Fatal(e)
	}
	defer manager.Disconnect()
	if existing, e := manager.OpenService("AISecretaryApi"); e == nil {
		existing.Close()
		t.Skip("refusing an existing application service")
	}
	root := fixtureDir(t)
	os.MkdirAll(filepath.Join(root, "services"), 0700)
	os.MkdirAll(filepath.Join(root, "backend"), 0700)
	wrapper := filepath.Join(root, "services", "AISecretaryApi.exe")
	build := exec.Command("go", "build", "-o", wrapper, "./testservice")
	if b, e := build.CombinedOutput(); e != nil {
		t.Fatalf("fixture build: %v %s", e, b)
	}
	os.WriteFile(filepath.Join(root, "backend", "improver.exe"), []byte("synthetic-presence-marker"), 0600)
	expected, e := setup.ServiceXML(root, localDataPath(), setup.DefaultOptions(), "AISecretaryApi")
	if e != nil {
		t.Fatal(e)
	}
	xml := filepath.Join(root, "services", "AISecretaryApi.xml")
	os.WriteFile(xml, []byte(expected), 0600)
	service, e := manager.CreateService("AISecretaryApi", wrapper, mgr.Config{DisplayName: "Synthetic AI Secretary support fixture", StartType: mgr.StartManual})
	if e != nil {
		t.Fatal(e)
	}
	defer service.Close()
	defer func() {
		service.Control(svc.Stop)
		for n := 0; n < 40; n++ {
			s, _ := service.Query()
			if s.State == svc.Stopped {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		service.Delete()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, operation := range []string{"service_start", "service_restart"} {
		r := repairService(ctx, root, operation, 4)
		if r.Status != "ok" || r.Metrics["verified"] != 1 {
			t.Fatal("real SCM repair failed", operation, r)
		}
	}
	r := serviceProbe(ctx, root, 4)
	if r.Metrics["running"] != 1 || r.Metrics["unsafe_configuration"] != 0 {
		t.Fatal("service probe failed", r)
	}
	os.WriteFile(xml, []byte(expected+"<!-- unexpected local modification -->"), 0600)
	if r = repairService(ctx, root, "service_restart", 4); r.Status != "denied" {
		t.Fatal("modified command was not rejected", r)
	}
}
