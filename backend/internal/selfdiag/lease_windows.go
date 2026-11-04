//go:build windows

package selfdiag

import (
	"golang.org/x/sys/windows"
	"os"
)

func lockFile(file *os.File) error {
	if err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{}); err != nil {
		if err == windows.ERROR_LOCK_VIOLATION {
			return ErrLeaseBusy
		}
		return ErrLeaseUnavailable
	}
	return nil
}
func unlockFile(file *os.File) {
	_ = windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &windows.Overlapped{})
}
