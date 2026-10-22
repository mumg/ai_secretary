// Package cleaner removes an installation without running its uninstaller.
package cleaner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mumg/ai_secretary/windows/internal/setup"
)

const UninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{D7C76C6A-1829-4BE8-B54E-026615D011EE}_is1`

type Registration struct {
	Root string
	View uint32
}
type Service struct{ Name, Executable string }
type Inventory struct {
	Registrations             []Registration
	Services                  []Service
	Data, Defaults, Protected []string
	ForbiddenTrees            []string
	Self                      string
}
type Options struct{ Root, Data string }
type Plan struct {
	Root          string         `json:"program_directory"`
	Data          []string       `json:"preserved_data"`
	Services      []Service      `json:"services"`
	Registrations []Registration `json:"-"`
	Files         []string       `json:"remove_files"`
	Directories   []string       `json:"remove_empty_directories"`
	Preserved     []string       `json:"preserved_program_files"`
}

type Host interface {
	Stop(Service) error
	CloseInterface(string) error
	EnsureStopped(string) error
	DeleteService(Service) error
	RemoveShortcuts(string, []string) error
	RemoveFirewallRules() error
	RemoveRegistration(Registration) error
}

// Within uses path components, not a textual prefix (App is not App-old).
func Within(path, root string) bool {
	rel, err := filepath.Rel(strings.ToLower(filepath.Clean(root)), strings.ToLower(filepath.Clean(path)))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
func absolute(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", errors.New("expected an absolute local path")
	}
	path = filepath.Clean(path)
	if filepath.VolumeName(path) != "" && strings.HasPrefix(filepath.VolumeName(path), `\\`) {
		return "", errors.New("network installation paths are not supported")
	}
	return path, nil
}
func addUnique(values []string, value string) []string {
	for _, existing := range values {
		if strings.EqualFold(existing, value) {
			return values
		}
	}
	return append(values, value)
}
func marker(root string) bool {
	// Two independent payload files distinguish the product from an arbitrary directory.
	a, e := os.Lstat(filepath.Join(root, "backend", "improver.exe"))
	b, f := os.Lstat(filepath.Join(root, "desktop", "AI Secretary.exe"))
	return e == nil && f == nil && a.Mode().IsRegular() && b.Mode().IsRegular()
}
func serviceRoot(s Service) (string, error) {
	valid := false
	for _, name := range setup.Services {
		valid = valid || name == s.Name
	}
	if !valid || !strings.EqualFold(filepath.Base(s.Executable), s.Name+".exe") || !strings.EqualFold(filepath.Base(filepath.Dir(s.Executable)), "services") {
		return "", fmt.Errorf("unrecognized service executable: %s", s.Name)
	}
	return absolute(filepath.Dir(filepath.Dir(s.Executable)))
}

func MakePlan(inv Inventory, options Options) (*Plan, error) {
	candidates := []string{}
	for _, reg := range inv.Registrations {
		if reg.Root != "" {
			r, err := absolute(reg.Root)
			if err != nil {
				return nil, err
			}
			candidates = addUnique(candidates, r)
		}
	}
	for _, s := range inv.Services {
		r, err := serviceRoot(s)
		if err != nil {
			return nil, err
		}
		candidates = addUnique(candidates, r)
	}
	if options.Root != "" {
		root, err := absolute(options.Root)
		if err != nil {
			return nil, err
		}
		trusted := marker(root)
		for _, candidate := range candidates {
			trusted = trusted || strings.EqualFold(candidate, root)
		}
		if !trusted {
			return nil, errors.New("the selected directory is not a recognized AI Secretary installation")
		}
		candidates = []string{root}
	} else if len(candidates) == 0 {
		for _, root := range inv.Defaults {
			if marker(root) {
				candidates = addUnique(candidates, root)
			}
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	if len(candidates) != 1 {
		return nil, errors.New("multiple installation directories found; specify --root")
	}
	root := candidates[0]
	if filepath.Dir(root) == root {
		return nil, errors.New("refusing a drive root")
	}
	for _, tree := range inv.ForbiddenTrees {
		if Within(root, tree) {
			return nil, errors.New("refusing a system directory")
		}
	}
	for _, protected := range inv.Protected {
		if strings.EqualFold(root, protected) {
			return nil, errors.New("refusing a system directory")
		}
	}
	data := append([]string{}, inv.Data...)
	if options.Data != "" {
		path, err := absolute(options.Data)
		if err != nil {
			return nil, err
		}
		data = addUnique(data, path)
	}
	for _, path := range data {
		if Within(root, path) {
			return nil, errors.New("program directory is inside the persistent data directory")
		}
	}
	if inv.Self != "" && Within(inv.Self, root) {
		return nil, errors.New("move the cleaner outside the program directory before running it")
	}
	if err := safeAncestors(root); err != nil {
		return nil, err
	}
	plan := &Plan{Root: root, Data: data, Services: []Service{}, Files: []string{}, Directories: []string{}, Preserved: []string{}}
	for _, reg := range inv.Registrations {
		if reg.Root == "" || strings.EqualFold(filepath.Clean(reg.Root), root) {
			plan.Registrations = append(plan.Registrations, reg)
		}
	}
	// Stop writers before their dependencies, PostgreSQL last.
	for i := len(setup.Services) - 1; i >= 0; i-- {
		for _, s := range inv.Services {
			r, err := serviceRoot(s)
			if err != nil {
				return nil, err
			}
			if s.Name == setup.Services[i] && strings.EqualFold(r, root) {
				plan.Services = append(plan.Services, s)
			}
		}
	}
	if err := plan.scan(); err != nil {
		return nil, err
	}
	return plan, nil
}

var programDirectories = map[string]bool{"backend": true, "parser": true, "postgres": true, "caddy": true, "bin": true, "embedding": true, "desktop": true, "vendor": true, "setup": true, "services": true, "third_party": true, "plugins": true, "python": true}
var programFiles = map[string]bool{"version": true, "secretary.ico": true, "readme.md": true, "third_party.md": true, "vendor.json": true, "go-modules.txt": true, "python-packages.txt": true, "open.url": true, "settings.url": true}
var dataDirectories = map[string]bool{"data": true, "secrets": true, "certificates": true, "models": true, "backups": true, "logs": true}

func uninstallerFile(name string) bool {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	if ext != ".exe" && ext != ".dat" && ext != ".msg" {
		return false
	}
	stem := strings.TrimSuffix(lower, ext)
	if stem == "uninst" || stem == "uninstall" {
		return true
	}
	if !strings.HasPrefix(stem, "unins") {
		return false
	}
	for _, c := range strings.TrimPrefix(stem, "unins") {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func preserveFile(name string) bool {
	lower := strings.ToLower(name)
	return lower == "connection.json" || lower == "secretary-config.json" || lower == "master-key" || lower == "database-password" || lower == "postgres-admin-password" || lower == "embedding-key" || lower == ".env" || strings.HasSuffix(lower, ".gguf") || strings.HasSuffix(lower, ".p12") || strings.HasSuffix(lower, ".key")
}
func safeAncestors(path string) error {
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && isReparse(info) {
			return fmt.Errorf("refusing a symbolic link or junction: %s", current)
		}
		if filepath.Dir(current) == current {
			return nil
		}
	}
}
func (p *Plan) scan() error {
	entries, err := os.ReadDir(p.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(p.Root, entry.Name())
		name := strings.ToLower(entry.Name())
		if (entry.IsDir() && !programDirectories[name]) || (!entry.IsDir() && !programFiles[name] && !uninstallerFile(name) && !programDirectories[name]) {
			p.Preserved = append(p.Preserved, path)
			continue
		}
		err = filepath.WalkDir(path, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			for _, data := range p.Data {
				if Within(path, data) {
					p.Preserved = addUnique(p.Preserved, path)
					if entry.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
			}
			info, e := entry.Info()
			if e != nil {
				return e
			}
			if isReparse(info) {
				return fmt.Errorf("refusing a symbolic link or junction: %s", path)
			}
			if entry.IsDir() {
				if dataDirectories[strings.ToLower(entry.Name())] {
					p.Preserved = addUnique(p.Preserved, path)
					return fs.SkipDir
				}
				if _, e = os.Lstat(filepath.Join(path, "PG_VERSION")); e == nil {
					p.Preserved = addUnique(p.Preserved, path)
					return fs.SkipDir
				} else if !errors.Is(e, fs.ErrNotExist) {
					return e
				}
				p.Directories = append(p.Directories, path)
			} else if preserveFile(entry.Name()) {
				p.Preserved = addUnique(p.Preserved, path)
			} else {
				p.Files = append(p.Files, path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	sort.Strings(p.Files)
	sort.Slice(p.Directories, func(i, j int) bool { return len(p.Directories[i]) > len(p.Directories[j]) })
	return nil
}

func Apply(plan *Plan, host Host) error {
	if plan == nil {
		return nil
	}
	// Recheck before stopping anything; never run an installed EXE or uninstaller.
	if err := safeAncestors(plan.Root); err != nil {
		return err
	}
	for _, file := range plan.Files {
		if !Within(file, plan.Root) {
			return errors.New("invalid deletion plan")
		}
		if err := safeAncestors(file); err != nil {
			return err
		}
	}
	if err := host.CloseInterface(plan.Root); err != nil {
		return err
	}
	for _, service := range plan.Services {
		if err := host.Stop(service); err != nil {
			return err
		}
	}
	if err := host.EnsureStopped(plan.Root); err != nil {
		return err
	}
	for _, service := range plan.Services {
		if err := host.DeleteService(service); err != nil {
			return err
		}
	}
	if err := host.RemoveShortcuts(plan.Root, plan.Data); err != nil {
		return err
	}
	if err := host.RemoveFirewallRules(); err != nil {
		return err
	}
	for _, file := range plan.Files {
		if err := safeAncestors(file); err != nil {
			return err
		}
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, directory := range append(plan.Directories, plan.Root) {
		if err := safeAncestors(directory); err != nil {
			return err
		}
		if err := os.Remove(directory); err != nil && !errors.Is(err, fs.ErrNotExist) {
			// Deliberately retained data/configuration may keep a directory nonempty.
			entries, readErr := os.ReadDir(directory)
			if readErr != nil {
				return readErr
			}
			if len(entries) == 0 {
				return err
			}
		}
	}
	for _, reg := range plan.Registrations {
		if err := host.RemoveRegistration(reg); err != nil {
			return err
		}
	}
	return nil
}
