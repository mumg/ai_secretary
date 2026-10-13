//go:build !windows

package server

func pluginHostMemory() map[string]any {
	return map[string]any{"available": false}
}
