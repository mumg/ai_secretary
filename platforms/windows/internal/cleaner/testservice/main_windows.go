//go:build windows

// A disposable service fixture used only by smoke-cleaner.ps1, never shipped.
package main

import (
	"flag"
	"fmt"
	"golang.org/x/sys/windows/svc"
	"os"
)

type handler struct{ name, log string }

func (h handler) record(event string) {
	file, err := os.OpenFile(h.log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		fmt.Fprintln(file, h.name+":"+event)
		file.Close()
	}
}
func (h handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	h.record("started")
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for request := range requests {
		switch request.Cmd {
		case svc.Interrogate:
			status <- request.CurrentStatus
		case svc.Stop, svc.Shutdown:
			status <- svc.Status{State: svc.StopPending}
			h.record("stopped")
			return false, 0
		}
	}
	return false, 0
}
func main() {
	name := flag.String("name", "", "fixture service name")
	log := flag.String("log", "", "fixture log path")
	flag.Parse()
	if err := svc.Run(*name, handler{*name, *log}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
