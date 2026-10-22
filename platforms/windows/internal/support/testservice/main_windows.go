//go:build windows

// Disposable SCM fixture. Never distributed with the support utility.
package main

import (
	"golang.org/x/sys/windows/svc"
	"os"
)

type handler struct{}

func (handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop}
	for request := range requests {
		switch request.Cmd {
		case svc.Stop:
			status <- svc.Status{State: svc.StopPending}
			return false, 0
		case svc.Interrogate:
			status <- request.CurrentStatus
		}
	}
	return false, 0
}
func main() {
	if svc.Run("AISecretaryApi", handler{}) != nil {
		os.Exit(1)
	}
}
