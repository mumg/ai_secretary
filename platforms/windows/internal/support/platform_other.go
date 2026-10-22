//go:build !windows

package support

import (
	"context"
	"os"
)

func elevated() bool                   { return false }
func unsafeLink(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
func secureDirectory(dir string) error {
	if _, e := safePath(dir, "."); e != nil {
		return e
	}
	return os.MkdirAll(dir, 0700)
}
func diskFree(string) int64                                     { return 0 }
func systemMetrics(string) map[string]int64                     { return map[string]int64{} }
func serviceProbe(context.Context, string, int) Result          { return Result{Status: "unsupported"} }
func repairService(context.Context, string, string, int) Result { return Result{Status: "unsupported"} }
func NativePaths() (string, string, string, error)              { return "", "", "", ErrUnavailable }
func EnsureAdministrator() (bool, error)                        { return false, ErrUnavailable }
func ConfirmLocalRepair(context.Context, Command) bool          { return false }

func processProbe(context.Context, string) Result { return Result{Status: "unsupported"} }

func localPath(string) bool { return true }

func installationRegistered(string) bool { return false }
