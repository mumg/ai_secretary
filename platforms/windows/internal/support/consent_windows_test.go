//go:build windows

package support

import (
	"context"
	"encoding/hex"
	"os"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNativeWindowsConsentDialogApprovalRefusalAndTimeout(t *testing.T) {
	if os.Getenv("SUPPORT_WINDOWS_SMOKE") != "1" || os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("disposable Windows runner only")
	}
	find := windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowW")
	post := windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")
	for _, approve := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		caption := "Synthetic support consent " + hex.EncodeToString(random(8))
		title := windows.StringToUTF16Ptr(caption)
		go func() {
			for ctx.Err() == nil {
				window, _, _ := find.Call(0, uintptr(unsafe.Pointer(title)))
				if window != 0 {
					var pid uint32
					windows.GetWindowThreadProcessId(windows.HWND(window), &pid)
					if pid == uint32(os.Getpid()) {
						choice := uintptr(7)
						if approve {
							choice = 6
						}
						post.Call(window, 0x0111, choice, 0) // WM_COMMAND, synthetic Yes/No
						return
					}
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		got := localApprovalDialog(ctx, "Synthetic UI fixture. No application changes are performed.", caption)
		cancel()
		if got != approve {
			t.Fatal("native confirmation did not honor the local button")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if localApprovalDialog(ctx, "Synthetic timeout fixture.", "Synthetic timeout "+hex.EncodeToString(random(8))) {
		t.Fatal("unanswered confirmation was approved")
	}
}
