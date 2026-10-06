//go:build !windows

package main

import (
	"bufio"
	"strings"
)

// The macOS entry point is the Python wrapper, which hides the password.
func readPassword(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	return strings.TrimSpace(line), err
}
