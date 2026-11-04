//go:build !windows

package selfdiag

import (
	"golang.org/x/sys/unix"
	"os"
)

func lockFile(file *os.File) error {
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if err == unix.EWOULDBLOCK || err == unix.EAGAIN {
			return ErrLeaseBusy
		}
		return ErrLeaseUnavailable
	}
	return nil
}
func unlockFile(file *os.File) { _ = unix.Flock(int(file.Fd()), unix.LOCK_UN) }
