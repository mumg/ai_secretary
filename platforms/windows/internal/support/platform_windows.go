//go:build windows

package support

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/mumg/ai_secretary/windows/internal/cleaner"
	"github.com/mumg/ai_secretary/windows/internal/setup"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }
func unsafeLink(info os.FileInfo) bool {
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || (ok && a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0)
}
func secureDirectory(dir string) error {
	if _, e := safePath(dir, "."); e != nil {
		return e
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return e
	}
	descriptor, e := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if e != nil {
		return e
	}
	dacl, _, e := descriptor.DACL()
	if e != nil {
		return e
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}
func NativePaths() (string, string, string, error) {
	program, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return "", "", "", e
	}
	data, e := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if e != nil {
		return "", "", "", e
	}
	local, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if e != nil {
		return "", "", "", e
	}
	root := filepath.Join(program, "AI Secretary")
	if key, e := registry.OpenKey(registry.LOCAL_MACHINE, cleaner.UninstallKey, registry.QUERY_VALUE|registry.WOW64_64KEY); e == nil {
		defer key.Close()
		if value, _, e := key.GetStringValue("InstallLocation"); e == nil && filepath.IsAbs(value) {
			root = value
		}
	}
	return root, filepath.Join(data, "AI Secretary"), filepath.Join(local, "AI Secretary Support", "logs"), nil
}
func diskFree(dir string) int64 {
	var free, total, all uint64
	for {
		if _, e := os.Stat(dir); e == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return 0
		}
		dir = parent
	}
	p, e := windows.UTF16PtrFromString(dir)
	if e != nil || windows.GetDiskFreeSpaceEx(p, &free, &total, &all) != nil {
		return 0
	}
	return int64(free >> 20)
}
func systemMetrics(dir string) map[string]int64 {
	m := map[string]int64{"windows_build": int64(windows.RtlGetVersion().BuildNumber), "disk_free_mb": diskFree(dir)}
	memory := struct {
		Length, Load                                                                                         uint32
		TotalPhys, AvailPhys, TotalPageFile, AvailPageFile, TotalVirtual, AvailVirtual, AvailExtendedVirtual uint64
	}{}
	memory.Length = uint32(unsafe.Sizeof(memory))
	ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&memory)))
	if ok != 0 {
		m["memory_total_mb"] = int64(memory.TotalPhys >> 20)
		m["memory_available_mb"] = int64(memory.AvailPhys >> 20)
	}
	return m
}
func serviceSafe(s *mgr.Service, root, name string) bool {
	cfg, e := s.Config()
	if e != nil {
		return false
	}
	args, e := windows.DecomposeCommandLine(cfg.BinaryPathName)
	if e != nil || len(args) != 1 {
		return false
	}
	expected, e := safePath(root, filepath.Join("services", name+".exe"))
	return e == nil && strings.EqualFold(filepath.Clean(args[0]), expected)
}
func serviceProbe(ctx context.Context, root string, target int) Result {
	manager, e := mgr.Connect()
	if e != nil {
		return Result{Status: "permission_denied"}
	}
	defer manager.Disconnect()
	m := map[string]int64{}
	for i, name := range setup.Services {
		if target != 0 && i+1 != target {
			continue
		}
		if ctx.Err() != nil {
			return Result{Status: "unavailable", Metrics: m}
		}
		s, e := manager.OpenService(name)
		if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			continue
		}
		if e != nil {
			m["failed"]++
			continue
		}
		m["installed"]++
		if !serviceSafe(s, root, name) {
			m["unsafe_configuration"]++
		}
		if cfg, e := s.Config(); e == nil && cfg.StartType == mgr.StartAutomatic {
			m["automatic"]++
		}
		status, e := s.Query()
		s.Close()
		if e != nil {
			m["failed"]++
			continue
		}
		switch status.State {
		case svc.Running:
			m["running"]++
		case svc.Stopped:
			m["stopped"]++
		default:
			m["pending"]++
		}
	}
	r := report(m)
	if m["failed"] > 0 || m["unsafe_configuration"] > 0 || m["installed"] == 0 {
		r.Status = "warning"
	}
	return r
}
func repairService(ctx context.Context, root, operation string, target int) Result {
	if target < 1 || target > len(setup.Services) {
		return Result{Status: "invalid_request"}
	}
	manager, e := mgr.Connect()
	if e != nil {
		return Result{Status: "permission_denied"}
	}
	defer manager.Disconnect()
	name := setup.Services[target-1]
	s, e := manager.OpenService(name)
	if e != nil {
		return Result{Status: "unavailable"}
	}
	defer s.Close()
	if !serviceSafe(s, root, name) {
		return Result{Status: "denied"}
	}
	// A wrapper's XML determines the actual executable. Require the installer-owned
	// canonical configuration; never restart a locally modified command or script.
	paths := map[string]string{"AISecretaryDatabase": "postgres/bin/postgres.exe", "AISecretaryParser": "parser/document-parser.exe", "AISecretaryEmbedding": "bin/node.exe", "AISecretaryApi": "backend/improver.exe", "AISecretaryWorker": "backend/improver.exe", "AISecretaryProxy": "caddy/caddy.exe"}
	actual, e := readLocal(root, filepath.Join("services", name+".xml"), 64<<10)
	if e != nil {
		return Result{Status: "denied"}
	}
	h := NewLocalHost(root, localDataPath())
	expected, e := setup.ServiceXML(root, h.Data, h.Options, name)
	if e != nil || strings.TrimSpace(string(actual)) != strings.TrimSpace(expected) || present(root, filepath.FromSlash(paths[name])) == 0 {
		return Result{Status: "denied"}
	}
	status, e := s.Query()
	if e != nil {
		return Result{Status: "failed"}
	}
	wait := func(state svc.State) bool {
		for {
			v, e := s.Query()
			if e != nil {
				return false
			}
			if v.State == state {
				return true
			}
			select {
			case <-ctx.Done():
				return false
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	if operation == "service_restart" && status.State != svc.Stopped {
		if _, e = s.Control(svc.Stop); e != nil || !wait(svc.Stopped) {
			return Result{Status: "failed"}
		}
	}
	status, e = s.Query()
	if e != nil {
		return Result{Status: "failed"}
	}
	if status.State != svc.Running {
		if e = s.Start(); e != nil || !wait(svc.Running) {
			return Result{Status: "failed"}
		}
	}
	return report(map[string]int64{"plan_ready": 1, "permission_granted": 1, "applied": 1, "verified": 1})
}
func localDataPath() string {
	data, e := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if e != nil {
		return ""
	}
	return filepath.Join(data, "AI Secretary")
}

func processProbe(ctx context.Context, root string) Result {
	manager, e := mgr.Connect()
	if e != nil {
		return Result{Status: "permission_denied"}
	}
	defer manager.Disconnect()
	m := map[string]int64{}
	seen := map[uint32]bool{}
	for _, name := range setup.Services {
		if ctx.Err() != nil {
			return Result{Status: "unavailable", Metrics: m}
		}
		s, e := manager.OpenService(name)
		if e != nil {
			continue
		}
		if !serviceSafe(s, root, name) {
			s.Close()
			continue
		}
		status, e := s.Query()
		s.Close()
		if e != nil || status.ProcessId == 0 || seen[status.ProcessId] {
			continue
		}
		seen[status.ProcessId] = true
		handle, e := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, status.ProcessId)
		if e != nil {
			m["unavailable"]++
			continue
		}
		m["processes"]++
		counters := struct {
			Size, PageFaults                                                                                                          uint32
			PeakWorkingSet, WorkingSet, QuotaPeakPaged, QuotaPaged, QuotaPeakNonPaged, QuotaNonPaged, Pagefile, PeakPagefile, Private uintptr
		}{}
		counters.Size = uint32(unsafe.Sizeof(counters))
		ok, _, _ := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo").Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
		if ok != 0 {
			m["working_set_mb"] += int64(counters.WorkingSet >> 20)
			m["private_mb"] += int64(counters.Private >> 20)
		}
		var handles uint32
		ok, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount").Call(uintptr(handle), uintptr(unsafe.Pointer(&handles)))
		if ok != 0 {
			m["handles"] += int64(handles)
		}
		windows.CloseHandle(handle)
	}
	r := report(m)
	if m["processes"] == 0 {
		r.Status = "unavailable"
	}
	return r
}

func localPath(path string) bool {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	p, e := windows.UTF16PtrFromString(volume + `\`)
	if e != nil {
		return false
	}
	kind := windows.GetDriveType(p)
	return kind == windows.DRIVE_FIXED || kind == windows.DRIVE_REMOVABLE
}

func installationRegistered(root string) bool {
	key, e := registry.OpenKey(registry.LOCAL_MACHINE, cleaner.UninstallKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if e != nil {
		return false
	}
	defer key.Close()
	for _, name := range []string{"InstallLocation", "Inno Setup: App Path"} {
		if value, _, e := key.GetStringValue(name); e == nil && strings.EqualFold(filepath.Clean(root), filepath.Clean(value)) {
			return true
		}
	}
	return false
}
