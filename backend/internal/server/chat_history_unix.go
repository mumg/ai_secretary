//go:build !windows

package server

import (
	"golang.org/x/sys/unix"
	"os"
)

func lockChatHistory(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX)
}
