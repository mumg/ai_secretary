// Operator traffic is served only on a private Unix socket on the gateway.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mumg/ai_secretary/windows/internal/support"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8097", "Loopback HTTP listener behind HTTPS reverse proxy")
	socket := flag.String("socket", support.DefaultOperatorSocket, "Private operator Unix socket; parent must have mode 0700")
	flag.Parse()
	host, _, e := net.SplitHostPort(*listen)
	if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("loopback listener required")
	}
	parent, err := os.Lstat(filepath.Dir(*socket))
	if !filepath.IsAbs(*socket) || err != nil || !parent.IsDir() || parent.Mode().Perm() != 0700 {
		log.Fatal("private operator socket directory required")
	}
	private, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatal("cannot open private operator socket")
	}
	defer private.Close()
	if err := os.Chmod(*socket, 0600); err != nil {
		log.Fatal("cannot protect operator socket")
	}
	public, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal("cannot open device listener")
	}
	defer public.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	relay := support.NewRelay()
	go relay.Run(ctx)
	server := func(handler http.Handler) *http.Server {
		return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
			WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
	}
	deviceServer, operatorServer := server(relay), server(relay.OperatorHandler())
	done := make(chan error, 2)
	go func() { done <- deviceServer.Serve(public) }()
	go func() { done <- operatorServer.Serve(private) }()
	select {
	case <-ctx.Done():
	case <-done:
		stop()
	}
	relay.Close()
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = deviceServer.Shutdown(shutdown)
	_ = operatorServer.Shutdown(shutdown)
	_ = deviceServer.Close()
	_ = operatorServer.Close()
}
