//go:build !windows

package cleaner

import "errors"

func NativeInventory() (Inventory, error) {
	return Inventory{}, errors.New("cleaner runs only on Windows")
}
