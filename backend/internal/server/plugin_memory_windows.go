//go:build windows

package server

import (
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	Length            uint32
	MemoryLoad        uint32
	TotalPhysical     uint64
	AvailablePhysical uint64
	TotalPageFile     uint64
	AvailablePageFile uint64
	TotalVirtual      uint64
	AvailableVirtual  uint64
	AvailableExtended uint64
}

var globalMemoryStatusEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func pluginHostMemory() map[string]any {
	status := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	result, _, err := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if result == 0 {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{
		"physical_total_mb":     status.TotalPhysical / (1024 * 1024),
		"physical_available_mb": status.AvailablePhysical / (1024 * 1024),
		"commit_limit_mb":       status.TotalPageFile / (1024 * 1024),
		"commit_available_mb":   status.AvailablePageFile / (1024 * 1024),
		"virtual_available_mb":  status.AvailableVirtual / (1024 * 1024),
		"memory_load_percent":   status.MemoryLoad,
	}
}
