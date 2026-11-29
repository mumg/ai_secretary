//go:build windows

package cleaner

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	windowsassets "github.com/mumg/ai_secretary/windows"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func isReparse(info os.FileInfo) bool {
	attributes, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || (ok && attributes.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0)
}
func knownFolder(id *windows.KNOWNFOLDERID) (string, error) { return windows.KnownFolderPath(id, 0) }
func registrationRoot(key registry.Key) string {
	for _, name := range []string{"InstallLocation", "Inno Setup: App Path"} {
		if value, _, err := key.GetStringValue(name); err == nil && strings.TrimSpace(value) != "" {
			return strings.TrimRight(value, `\/`)
		}
	}
	value, _, err := key.GetStringValue("UninstallString")
	if err != nil {
		return ""
	}
	// The file need not exist or be executable; it is never launched.
	if args, err := windows.DecomposeCommandLine(value); err == nil && len(args) > 0 {
		return filepath.Dir(args[0])
	}
	return ""
}
func NativeInventory() (Inventory, error) {
	inv := Inventory{}
	var err error
	inv.Self, err = os.Executable()
	if err != nil {
		return inv, err
	}
	programData, err := knownFolder(windows.FOLDERID_ProgramData)
	if err != nil {
		return inv, err
	}
	inv.Data = []string{filepath.Join(programData, "AI Secretary")}
	inv.Protected = []string{programData}
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_Profile, windows.FOLDERID_System, windows.FOLDERID_Windows} {
		path, e := knownFolder(id)
		if e != nil {
			return inv, e
		}
		inv.Protected = addUnique(inv.Protected, path)
		if id == windows.FOLDERID_Windows {
			inv.ForbiddenTrees = addUnique(inv.ForbiddenTrees, path)
		}
		if id == windows.FOLDERID_ProgramFiles || id == windows.FOLDERID_ProgramFilesX86 {
			inv.Defaults = addUnique(inv.Defaults, filepath.Join(path, "AI Secretary"))
		}
	}
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		key, e := registry.OpenKey(registry.LOCAL_MACHINE, UninstallKey, registry.QUERY_VALUE|view)
		if errors.Is(e, registry.ErrNotExist) {
			continue
		}
		if e != nil {
			return inv, e
		}
		root := registrationRoot(key)
		key.Close()
		inv.Registrations = append(inv.Registrations, Registration{Root: root, View: view})
	}
	manager, err := mgr.Connect()
	if err != nil {
		return inv, err
	}
	defer manager.Disconnect()
	for _, name := range []string{"AISecretaryDatabase", "AISecretaryParser", "AISecretaryEmbedding", "AISecretaryApi", "AISecretaryWorker", "AISecretaryProxy"} {
		service, e := manager.OpenService(name)
		if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			continue
		}
		if e != nil {
			return inv, e
		}
		config, e := service.Config()
		service.Close()
		if e != nil {
			return inv, e
		}
		args, e := windows.DecomposeCommandLine(config.BinaryPathName)
		if e != nil || len(args) == 0 {
			return inv, fmt.Errorf("invalid service image: %s", name)
		}
		inv.Services = append(inv.Services, Service{Name: name, Executable: args[0]})
	}
	return inv, nil
}

type NativeHost struct{}

func openOwnedService(expected Service) (*mgr.Service, error) {
	manager, err := mgr.Connect()
	if err != nil {
		return nil, err
	}
	defer manager.Disconnect()
	service, err := manager.OpenService(expected.Name)
	if err != nil {
		return nil, err
	}
	config, err := service.Config()
	if err != nil {
		service.Close()
		return nil, err
	}
	args, err := windows.DecomposeCommandLine(config.BinaryPathName)
	if err != nil || len(args) == 0 || !strings.EqualFold(filepath.Clean(args[0]), filepath.Clean(expected.Executable)) {
		service.Close()
		return nil, errors.New("service path changed; run the cleaner again")
	}
	return service, nil
}
func (NativeHost) Stop(expected Service) error {
	service, err := openOwnedService(expected)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer service.Close()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		status, e := service.Query()
		if e != nil {
			return e
		}
		if status.State == svc.Stopped {
			return nil
		}
		if status.State != svc.StopPending {
			_, e = service.Control(svc.Stop)
			if e != nil && !errors.Is(e, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) && !errors.Is(e, windows.ERROR_SERVICE_NOT_ACTIVE) {
				return e
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("service did not stop: %s; program files have not been removed", expected.Name)
}
func (NativeHost) DeleteService(expected Service) error {
	service, err := openOwnedService(expected)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	status, err := service.Query()
	if err != nil {
		service.Close()
		return err
	}
	if status.State != svc.Stopped {
		service.Close()
		return fmt.Errorf("service is still running: %s", expected.Name)
	}
	err = service.Delete()
	service.Close()
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return err
	}
	// A Services console can hold an open handle. Do not claim successful removal.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		s, e := openOwnedService(expected)
		if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		if s != nil {
			s.Close()
		}
		if e != nil && !errors.Is(e, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
			return e
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("service deletion is pending: %s; close Services and retry or restart Windows", expected.Name)
}

type process struct {
	PID  uint32
	Path string
}

func processes() ([]process, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	result := []process{}
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		handle, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if e == nil {
			buffer := make([]uint16, 32768)
			size := uint32(len(buffer))
			if windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size) == nil {
				result = append(result, process{entry.ProcessID, windows.UTF16ToString(buffer[:size])})
			}
			windows.CloseHandle(handle)
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return result, nil
}

var user32 = windows.NewLazySystemDLL("user32.dll")

func closeProcessWindow(pid uint32) {
	callback := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var owner uint32
		user32.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&owner)))
		if owner == pid {
			user32.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
		}
		return 1
	})
	user32.NewProc("EnumWindows").Call(callback, 0)
}
func (NativeHost) CloseInterface(root string) error {
	isDesktop := func(path string) bool {
		return strings.EqualFold(path, filepath.Join(root, "desktop", "AI Secretary.exe")) || strings.EqualFold(path, filepath.Join(root, "AI Secretary.exe"))
	}
	all, err := processes()
	if err != nil {
		return err
	}
	for _, p := range all {
		if isDesktop(p.Path) {
			closeProcessWindow(p.PID)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		all, err = processes()
		if err != nil {
			return err
		}
		active := false
		for _, p := range all {
			if isDesktop(p.Path) {
				active = true
			}
		}
		if !active {
			return nil
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	for _, p := range all {
		if !isDesktop(p.Path) {
			continue
		}
		handle, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, p.PID)
		if errors.Is(e, windows.ERROR_INVALID_PARAMETER) {
			continue
		}
		if e != nil {
			return e
		}
		buffer := make([]uint16, 32768)
		size := uint32(len(buffer))
		e = windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size)
		if e == nil && isDesktop(windows.UTF16ToString(buffer[:size])) {
			e = windows.TerminateProcess(handle, 0)
		}
		windows.CloseHandle(handle)
		if e != nil {
			return e
		}
	}
	return nil
}
func (NativeHost) EnsureStopped(root string) error {
	for attempt := 0; attempt < 20; attempt++ {
		all, err := processes()
		if err != nil {
			return err
		}
		active := false
		for _, p := range all {
			if Within(p.Path, root) {
				active = true
			}
		}
		if !active {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("a process from the program directory is still running; close it and retry (database processes are not forcibly terminated)")
}
func encodedPowerShell(script string) (string, error) {
	units := utf16.Encode([]rune(script))
	data := make([]byte, len(units)*2)
	for i, u := range units {
		data[i*2] = byte(u)
		data[i*2+1] = byte(u >> 8)
	}
	system, err := knownFolder(windows.FOLDERID_System)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(data))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("Windows integration cleanup failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
func (NativeHost) RemoveShortcuts(root string, data []string) error {
	config, _ := json.Marshal(map[string]any{"root": root, "data": data})
	payload := base64.StdEncoding.EncodeToString(config)
	_, err := encodedPowerShell(windowsassets.ShortcutReader + `
$ErrorActionPreference='Stop'
$Config=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + payload + `')) | ConvertFrom-Json
function Inside([string]$Path,[string]$Root) {
 if (-not [IO.Path]::IsPathRooted($Path)) { return $false }
 return ([IO.Path]::GetFullPath($Path)).StartsWith(([IO.Path]::GetFullPath($Root)).TrimEnd('\')+'\',[StringComparison]::OrdinalIgnoreCase)
}
$Folders=@([Environment]::GetFolderPath('CommonDesktopDirectory'),[Environment]::GetFolderPath('DesktopDirectory'))
foreach($Programs in @([Environment]::GetFolderPath('CommonPrograms'),[Environment]::GetFolderPath('Programs'))) {
 foreach($Group in @('AI Secretary','AI Секретарь','AI 秘书')) { $Folders+=Join-Path $Programs $Group }
}
foreach($Folder in $Folders | Select-Object -Unique) {
 if (-not $Folder -or -not (Test-Path -LiteralPath $Folder)) {continue}
 foreach($Link in Get-ChildItem -LiteralPath $Folder -Filter '*.lnk' -File) {
  try {$Info=Get-ShortcutInfo $Link.FullName} catch {continue}
  $Owned=Inside $Info.TargetPath $Config.root
  foreach($Data in $Config.data) {if(Inside $Info.TargetPath $Data){$Owned=$false}}
  if($Info.TargetPath -in @('https://github.com/mumg/ai_secretary/releases','https://github.com/mumg/ai_secretary_releases/releases') -and (Split-Path $Folder -Leaf) -in @('AI Secretary','AI Секретарь','AI 秘书')) {$Owned=$true}
  if($Owned){Remove-Item -LiteralPath $Link.FullName -Force}
 }
}
`)
	return err
}
func (NativeHost) RemoveFirewallRules() error {
	_, err := encodedPowerShell(`$ErrorActionPreference='Stop'
Get-NetFirewallRule -ErrorAction Stop | Where-Object { $_.DisplayName -in @('AISecretary-HTTPS-80','AISecretary-HTTPS-443') } | Remove-NetFirewallRule -ErrorAction Stop
`)
	return err
}
func (NativeHost) RemoveRegistration(reg Registration) error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, UninstallKey, registry.QUERY_VALUE|reg.View)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	root := registrationRoot(key)
	key.Close()
	if !strings.EqualFold(root, reg.Root) {
		return errors.New("installation registry changed; retry")
	}
	parentPath, leaf, _ := strings.Cut(UninstallKey, `\{`)
	parent, err := registry.OpenKey(registry.LOCAL_MACHINE, parentPath, registry.WRITE|reg.View)
	if err != nil {
		return err
	}
	defer parent.Close()
	err = registry.DeleteKey(parent, `{`+leaf)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
