package support

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"testing"
)

func TestConsoleAndFileContainIdenticalCompleteExchange(t *testing.T) {
	var console bytes.Buffer
	audit, err := NewAudit(fixtureDir(t), &console)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	credentials := NewCredentials()
	cipher, _ := NewCipher(credentials, "commands")
	raw := command(1, "services", Arguments{Target: 5})
	packet, err := cipher.Seal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Append("incoming_encrypted", packet); err != nil {
		t.Fatal(err)
	}
	engine := &Engine{Host: &fakeHost{}, Audit: audit}
	response, err := engine.Execute(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Append("outgoing_result", response); err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(audit.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file, console.Bytes()) || VerifyAudit(bytes.NewReader(file)) != nil {
		t.Fatal("console differs from the complete durable audit")
	}
	var received []byte
	var request Command
	var result Response
	var incoming Packet
	for _, line := range bytes.Split(bytes.TrimSpace(file), []byte("\n")) {
		var row struct {
			Record struct {
				Kind string          `json:"kind"`
				Data json.RawMessage `json:"data"`
			} `json:"record"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		switch row.Record.Kind {
		case "incoming_encrypted":
			json.Unmarshal(row.Record.Data, &incoming)
		case "received":
			json.Unmarshal(row.Record.Data, &received)
		case "request":
			json.Unmarshal(row.Record.Data, &request)
		case "result":
			json.Unmarshal(row.Record.Data, &result)
		}
	}
	if !bytes.Equal(received, raw) || request.Tool != "services" || request.Arguments.Target != 5 || result.ID != 1 || result.Result.Status != "ok" || !bytes.Equal(packet.Ciphertext, incoming.Ciphertext) {
		t.Fatal("exchange content omitted from local outputs")
	}
	for _, secret := range []string{credentials.Code(), credentials.Key, credentials.Owner, credentials.Doctor} {
		if bytes.Contains(file, []byte(secret)) {
			t.Fatal("session secret logged")
		}
	}
}

type brokenAuditOutput struct{ short bool }

func (w brokenAuditOutput) Write(p []byte) (int, error) {
	if w.short {
		return len(p) - 1, nil
	}
	return 0, io.ErrClosedPipe
}

func TestConsoleFailureStopsExecutionBeforeRepair(t *testing.T) {
	for _, short := range []bool{false, true} {
		audit, err := NewAudit(fixtureDir(t), brokenAuditOutput{short})
		if err != nil {
			t.Fatal(err)
		}
		host := &fakeHost{}
		engine := &Engine{Host: host, Audit: audit, ConfirmRepair: func(context.Context, Command) bool { return true }}
		if _, err := engine.Execute(context.Background(), command(1, "service_restart", Arguments{Target: 5, Apply: true})); err == nil || host.repairs != 0 {
			t.Fatal("execution continued after console failure")
		}
		if err := audit.Append("retry", Result{Status: "ok"}); err == nil {
			t.Fatal("failed console audit recovered silently")
		}
		file, err := os.ReadFile(audit.Path)
		if err != nil || VerifyAudit(bytes.NewReader(file)) != nil {
			t.Fatal("durable failure record missing")
		}
		audit.Close()
	}
}

func TestFileFailureDoesNotPrintUnrecordedConsoleEntries(t *testing.T) {
	var console bytes.Buffer
	audit, err := NewAudit(fixtureDir(t), &console)
	if err != nil {
		t.Fatal(err)
	}
	audit.Close()
	if err := audit.Append("request", Command{ID: 1, Tool: "api"}); err == nil || console.Len() != 0 {
		t.Fatal("console printed an entry that was not persisted")
	}
}
