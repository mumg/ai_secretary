//go:build !windows

package main

import "errors"

func execute(options, []string) error { return errors.New("cleaner runs only on Windows") }
func showMessage(string, bool) bool   { return false }
