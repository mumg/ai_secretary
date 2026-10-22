// secretary-diagnose is a JSON-lines operator interface suitable for an AI's
// terminal tool. The first stdin line is the secret code; never pass it in argv.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/mumg/ai_secretary/windows/internal/support"
	"io"
	"os"
	"time"
)

var version = "development"

func main() {
	socket := flag.String("socket", support.DefaultOperatorSocket, "Private Unix socket; run on the gateway through SSH")
	listTools := flag.Bool("list-tools", false, "Print content-free tool catalog and argument schemas without connecting")
	showVersion := flag.Bool("version", false, "Print version")
	flag.Parse()
	if *listTools {
		for _, tool := range support.Catalog() {
			json.NewEncoder(os.Stdout).Encode(map[string]any{"tool": tool, "input_schema": support.InputSchema(tool)})
		}
		return
	}
	if *showVersion {
		fmt.Println(version)
		return
	}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), support.MaxPacket/2)
	fmt.Fprintln(os.Stderr, "Первая строка stdin: код доступа; затем JSON-команды {\"tool\":\"capabilities\",\"arguments\":{}}.")
	if !scanner.Scan() {
		return
	}
	credentials, e := support.ParseCode(scanner.Text())
	if e != nil {
		fmt.Fprintln(os.Stderr, "Неверный код сессии.")
		os.Exit(1)
	}
	transport, e := support.NewOperatorTransport(*socket, credentials)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Недопустимый локальный сокет. Запустите CLI на gateway через SSH.")
		os.Exit(1)
	}
	doctor, e := support.NewDoctor(transport, credentials)
	if e != nil {
		os.Exit(1)
	}
	for scanner.Scan() {
		var command struct {
			Tool      string            `json:"tool"`
			Arguments support.Arguments `json:"arguments"`
		}
		decoder := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&command) != nil || decoder.Decode(new(any)) != io.EOF {
			fmt.Println(`{"error":"invalid_request"}`)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
		result, e := doctor.Call(ctx, command.Tool, command.Arguments)
		cancel()
		if e != nil {
			fmt.Println(`{"error":"session_unavailable"}`)
			os.Exit(1)
		}
		json.NewEncoder(os.Stdout).Encode(result)
	}
}
