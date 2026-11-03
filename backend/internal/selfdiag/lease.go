package selfdiag

import (
	"errors"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
	"os"
	"sync"
)

var ErrLeaseBusy = errors.New("diagnostic session busy")
var ErrLeaseUnavailable = errors.New("diagnostic lease unavailable")

// FileLease coordinates the API, worker and autonomous executor on one machine.
// OS locks release on process exit; stale lock files cannot keep the app busy.
func FileLease(directory string) func() (func(), error) {
	return func() (func(), error) {
		if support.SecureDirectory(directory) != nil {
			return nil, ErrLeaseUnavailable
		}
		path, err := support.SafePath(directory, "session.lock")
		if err != nil {
			return nil, ErrLeaseUnavailable
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, ErrLeaseUnavailable
		}
		if err := lockFile(file); err != nil {
			file.Close()
			return nil, err
		}
		var once sync.Once
		return func() { once.Do(func() { unlockFile(file); file.Close() }) }, nil
	}
}
