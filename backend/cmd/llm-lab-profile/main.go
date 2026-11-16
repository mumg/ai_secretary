// Explicit one-time import of the selected model; no application data is copied.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/mumg/ai_secretary/backend/internal/llmlabprofile"
	"os"
	"time"
)

func main() {
	source := flag.String("source-data-dir", "", "installed app data directory (read only)")
	output := flag.String("output", "", "new private profile file outside the repository")
	flag.Parse()
	if *source == "" || *output == "" {
		fmt.Fprintln(os.Stderr, "source-data-dir and output are required")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := llmlabprofile.FromInstalled(ctx, *source)
	if err == nil {
		err = llmlabprofile.Write(*output, p)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Private model profile created; installed data was read only")
}
