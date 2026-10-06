package main

import (
	"bufio"
	"strings"
	"syscall"
	"unsafe"
)

func readPassword(reader *bufio.Reader) (string, error) {
	handle := syscall.Handle(syscall.Stdin)
	kernel := syscall.NewLazyDLL("kernel32.dll")
	getMode := kernel.NewProc("GetConsoleMode")
	setMode := kernel.NewProc("SetConsoleMode")
	var mode uint32
	if ok, _, err := getMode.Call(uintptr(handle), uintptr(unsafe.Pointer(&mode))); ok == 0 {
		return "", err
	}
	const enableEchoInput = 0x0004
	if ok, _, err := setMode.Call(uintptr(handle), uintptr(mode&^enableEchoInput)); ok == 0 {
		return "", err
	}
	defer setMode.Call(uintptr(handle), uintptr(mode))
	line, err := reader.ReadString('\n')
	return strings.TrimSpace(line), err
}
