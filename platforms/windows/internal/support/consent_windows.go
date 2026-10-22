//go:build windows

package support

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"time"
	"unsafe"

	"github.com/mumg/ai_secretary/windows/internal/setup"
	"golang.org/x/sys/windows"
)

// Windows verifies the token again in the elevated process. No command-line
// marker can bypass UAC, and the session/code is created only after elevation.
func EnsureAdministrator() (bool, error) {
	return administratorStartup(elevated(), func() error {
		self, err := os.Executable()
		if err != nil {
			return ErrUnavailable
		}
		if err := windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(self), windows.StringToUTF16Ptr(setup.CommandLine(os.Args[1:]...)), nil, 1); err != nil {
			return ErrUnavailable
		}
		return nil
	})
}

func ConfirmLocalRepair(ctx context.Context, command Command) bool {
	text, ok := repairDescription(command)
	if !ok || !elevated() || ctx.Err() != nil {
		return false
	}
	caption := fmt.Sprintf("AI Secretary: разрешение #%d [%s]", command.ID, hex.EncodeToString(random(8)))
	text += "\n\nРазрешение действует только для этого действия.\nОтказ не останавливает диагностику.\nОтветьте в течение 30 секунд.\n\nРазрешить изменение?"
	return localApprovalDialog(ctx, text, caption)
}

func localApprovalDialog(ctx context.Context, text, caption string) bool {
	if ctx.Err() != nil {
		return false
	}
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	title, err := windows.UTF16PtrFromString(caption)
	if err != nil {
		return false
	}
	result := make(chan bool, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		choice, err := windows.MessageBox(0, body, title, windows.MB_YESNOCANCEL|windows.MB_DEFBUTTON2|windows.MB_ICONQUESTION|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
		result <- err == nil && choice == 6
	}()
	select {
	case approved := <-result:
		return approved && ctx.Err() == nil
	case <-ctx.Done():
		// Close only this process's uniquely named dialog. A delayed click can
		// never authorize an expired request; the engine checks context again.
		go func() {
			ticker := time.NewTicker(20 * time.Millisecond)
			defer ticker.Stop()
			find := windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowW")
			post := windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")
			for {
				window, _, _ := find.Call(0, uintptr(unsafe.Pointer(title)))
				if window != 0 {
					var pid uint32
					windows.GetWindowThreadProcessId(windows.HWND(window), &pid)
					if pid == uint32(os.Getpid()) {
						post.Call(window, 0x0010, 0, 0)
					} // WM_CLOSE -> Cancel
				}
				select {
				case <-finished:
					return
				case <-ticker.C:
				}
			}
		}()
		return false
	}
}
