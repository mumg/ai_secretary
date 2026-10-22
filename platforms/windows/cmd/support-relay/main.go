// The relay sees routing metadata and ciphertext only. Deploy behind the
// ai-secretary.co TLS virtual host; it never opens a public plaintext listener.
package main

import (
	"flag"
	"github.com/mumg/ai_secretary/windows/internal/support"
	"log"
	"net"
	"net/http"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8097", "Loopback HTTP listener behind HTTPS reverse proxy")
	flag.Parse()
	host, _, e := net.SplitHostPort(*listen)
	if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("loopback listener required")
	}
	server := &http.Server{Addr: *listen, Handler: support.NewRelay(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
	log.Fatal(server.ListenAndServe())
}
