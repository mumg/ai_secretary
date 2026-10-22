package cleaner

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) (Inventory, string, string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "AI Secretary")
	data := filepath.Join(base, "Persistent data")
	for _, file := range []string{"backend/improver.exe", "desktop/AI Secretary.exe", "services/AISecretaryDatabase.exe", "services/AISecretaryWorker.exe", "unins000.exe", "unins000.dat", "version"} {
		put(t, filepath.Join(root, filepath.FromSlash(file)), "synthetic program payload")
	}
	// The invalid executable deliberately cannot be used as an uninstaller.
	put(t, filepath.Join(root, "unins000.exe"), "corrupt uninstaller")
	for _, file := range []string{"postgres/PG_VERSION", "postgres/base/synthetic", "connection.json", "secrets/master-key", "certificates/client.p12", "models/synthetic.gguf"} {
		put(t, filepath.Join(data, filepath.FromSlash(file)), "synthetic data: "+file)
	}
	inv := Inventory{Registrations: []Registration{{Root: root}}, Data: []string{data}, Protected: []string{base}, Self: filepath.Join(base, "Cleaner.exe"), Services: []Service{{"AISecretaryDatabase", filepath.Join(root, "services", "AISecretaryDatabase.exe")}, {"AISecretaryWorker", filepath.Join(root, "services", "AISecretaryWorker.exe")}}}
	return inv, root, data
}

type fakeHost struct {
	calls []string
	fail  string
}

func (h *fakeHost) do(s string) error {
	h.calls = append(h.calls, s)
	if s == h.fail {
		return errors.New("synthetic failure")
	}
	return nil
}
func (h *fakeHost) Stop(s Service) error                   { return h.do("stop:" + s.Name) }
func (h *fakeHost) CloseInterface(string) error            { return h.do("close") }
func (h *fakeHost) EnsureStopped(string) error             { return h.do("check-processes") }
func (h *fakeHost) DeleteService(s Service) error          { return h.do("delete:" + s.Name) }
func (h *fakeHost) RemoveShortcuts(string, []string) error { return h.do("shortcuts") }
func (h *fakeHost) RemoveFirewallRules() error             { return h.do("firewall") }
func (h *fakeHost) RemoveRegistration(Registration) error  { return h.do("registry") }
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			result[path] = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func TestCleanerRemovesBrokenUninstallerAndPreservesData(t *testing.T) {
	inv, root, data := fixture(t)
	before := snapshot(t, data)
	put(t, filepath.Join(root, "secretary-config.json"), "synthetic configuration")
	put(t, filepath.Join(root, "operator-note.txt"), "synthetic operator note")
	put(t, filepath.Join(root, "backend", ".env"), "synthetic environment")
	put(t, filepath.Join(root, "postgres", "legacy-cluster", "PG_VERSION"), "17")
	put(t, filepath.Join(root, "postgres", "legacy-cluster", "base", "synthetic"), "synthetic cluster")
	plan, err := MakePlan(inv, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Services) != 2 || plan.Services[0].Name != "AISecretaryWorker" {
		t.Fatal("writers must stop before database")
	}
	host := &fakeHost{}
	if err = Apply(plan, host); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, snapshot(t, data)) {
		t.Fatal("persistent data changed")
	}
	for _, file := range []string{"secretary-config.json", "operator-note.txt", "backend/.env", "postgres/legacy-cluster/PG_VERSION", "postgres/legacy-cluster/base/synthetic"} {
		if _, err = os.Stat(filepath.Join(root, filepath.FromSlash(file))); err != nil {
			t.Fatal("retained file lost", file)
		}
	}
	for _, file := range []string{"unins000.exe", "unins000.dat", "backend/improver.exe", "desktop/AI Secretary.exe"} {
		if _, err = os.Stat(filepath.Join(root, filepath.FromSlash(file))); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("program file remains", file, err)
		}
	}
	expected := []string{"close", "stop:AISecretaryWorker", "stop:AISecretaryDatabase", "check-processes", "delete:AISecretaryWorker", "delete:AISecretaryDatabase", "shortcuts", "firewall", "registry"}
	if !reflect.DeepEqual(host.calls, expected) {
		t.Fatal("unsafe removal order", host.calls)
	}
	// Retrying after a partial cleanup with the same registration is harmless.
	plan, err = MakePlan(inv, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = Apply(plan, &fakeHost{}); err != nil {
		t.Fatal(err)
	}
}
func TestCleanerStopFailureDoesNotRemoveFilesOrRegistration(t *testing.T) {
	inv, root, data := fixture(t)
	programBefore := snapshot(t, root)
	dataBefore := snapshot(t, data)
	plan, err := MakePlan(inv, Options{})
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{fail: "stop:AISecretaryDatabase"}
	if Apply(plan, host) == nil {
		t.Fatal("stop failure ignored")
	}
	if !reflect.DeepEqual(programBefore, snapshot(t, root)) || !reflect.DeepEqual(dataBefore, snapshot(t, data)) {
		t.Fatal("files deleted after stop failure")
	}
	for _, call := range host.calls {
		if strings.HasPrefix(call, "delete:") || call == "registry" {
			t.Fatal("service/registration deleted prematurely")
		}
	}
}
func TestCleanerRejectsUnsafeAndAmbiguousRoots(t *testing.T) {
	inv, root, data := fixture(t)
	for _, option := range []Options{{Root: filepath.Dir(root)}, {Root: data}, {Root: "relative"}} {
		if _, err := MakePlan(inv, option); err == nil {
			t.Fatal("unsafe root accepted", option)
		}
	}
	inv.Registrations = append(inv.Registrations, Registration{Root: filepath.Join(filepath.Dir(root), "Other installation")})
	if _, err := MakePlan(inv, Options{}); err == nil {
		t.Fatal("ambiguous installation accepted")
	}
	inv.Registrations = inv.Registrations[:1]
	inv.Self = filepath.Join(root, "setup", "cleaner.exe")
	if _, err := MakePlan(inv, Options{}); err == nil {
		t.Fatal("cleaner would delete itself")
	}
	inv.Self = ""
	inv.Data = []string{filepath.Dir(root)}
	if _, err := MakePlan(inv, Options{}); err == nil {
		t.Fatal("program under data accepted")
	}
}
func TestCleanerRejectsLinksBeforeAnySideEffects(t *testing.T) {
	inv, root, data := fixture(t)
	if err := os.Symlink(data, filepath.Join(root, "backend", "linked")); err != nil {
		t.Skip("symlink creation unavailable", err)
	}
	if _, err := MakePlan(inv, Options{}); err == nil {
		t.Fatal("link followed by plan")
	}
	if err := os.Remove(filepath.Join(root, "backend", "linked")); err != nil {
		t.Fatal(err)
	}
	plan, err := MakePlan(inv, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(filepath.Join(root, "backend"), filepath.Join(root, "old-backend")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(data, filepath.Join(root, "backend")); err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{}
	if Apply(plan, host) == nil || len(host.calls) != 0 {
		t.Fatal("changed directory caused side effects")
	}
}
func TestCleanerSupportsMissingPayloadAndRetainsDataInsideProgramRoot(t *testing.T) {
	inv, root, _ := fixture(t)
	embedded := filepath.Join(root, "data")
	put(t, filepath.Join(embedded, "synthetic.db"), "synthetic database")
	inv.Data = append(inv.Data, embedded)
	plan, err := MakePlan(inv, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = Apply(plan, &fakeHost{}); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(embedded, "synthetic.db")); err != nil || string(content) != "synthetic database" {
		t.Fatal("embedded data lost")
	}
	inv.Services = nil
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	inv.Registrations[0].Root = filepath.Join(base, "Missing installation")
	plan, err = MakePlan(inv, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = Apply(plan, &fakeHost{}); err != nil {
		t.Fatal(err)
	}
	empty, err := MakePlan(Inventory{}, Options{})
	if err != nil || empty != nil {
		t.Fatal("empty inventory changed anything")
	}
}
func TestCleanerDoesNotActOnUnrelatedServiceOrPrefixSibling(t *testing.T) {
	inv, root, _ := fixture(t)
	inv.Services[0].Executable = filepath.Join(filepath.Dir(root), "unrelated.exe")
	if _, err := MakePlan(inv, Options{}); err == nil {
		t.Fatal("unrelated service accepted")
	}
	if Within(root+"-old", root) {
		t.Fatal("textual path prefix accepted")
	}
}
