package support

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestConsoleAndFileContainIdenticalCompleteExchange(t *testing.T) {
	var console bytes.Buffer
	audit, err := NewAudit(fixtureDir(t), &console)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	relay := NewRelay()
	defer relay.Close()
	server := httptest.NewTLSServer(relay)
	defer server.Close()
	credentials := NewCredentials()
	device, _ := NewTransport(server.URL+"/support/v1", credentials, true, server.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := device.Register(ctx, credentials); err != nil {
		t.Fatal(err)
	}
	operator, _ := testOperatorTransport(relay, credentials)
	doctor, _ := NewDoctor(operator, credentials)
	done := make(chan error, 1)
	go func() { done <- RunDevice(ctx, device, credentials, &Engine{Host: &fakeHost{}, Audit: audit}) }()
	response, err := doctor.Call(ctx, "capabilities", Arguments{})
	if err != nil {
		t.Fatal(err)
	}
	relay.mu.Lock()
	ciphertext := base64.StdEncoding.EncodeToString(relay.sessions[credentials.ID].doctor.last.Ciphertext)
	relay.mu.Unlock()
	device.Close(ctx)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("device did not stop")
	}
	file, err := os.ReadFile(audit.Path)
	if err != nil {
		t.Fatal(err)
	}
	if VerifyAudit(bytes.NewReader(file)) != nil {
		t.Fatal("invalid durable audit")
	}
	fileLines := bytes.Split(bytes.TrimSpace(file), []byte("\n"))
	consoleLines := bytes.Split(bytes.TrimSpace(console.Bytes()), []byte("\n"))
	if len(fileLines) != len(consoleLines) || bytes.Contains(console.Bytes(), []byte(`"sha256"`)) || bytes.Contains(console.Bytes(), []byte(`"previous"`)) {
		t.Fatal("console is incomplete or contains integrity hashes")
	}
	for i, line := range fileLines {
		var disk, shown map[string]any
		json.Unmarshal(line, &disk)
		json.Unmarshal(consoleLines[i], &shown)
		delete(disk, "sha256")
		delete(disk["record"].(map[string]any), "previous")
		if !reflect.DeepEqual(disk, shown) {
			t.Fatal("console payload differs from the complete durable audit")
		}
	}
	var received Command
	var request Command
	var result Response
	var outgoing struct {
		Packet struct {
			Sequence       uint64 `json:"sequence"`
			EncryptedBytes int    `json:"encrypted_bytes"`
		} `json:"packet"`
		Payload Response `json:"payload"`
	}
	var sent int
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
		case "received":
			json.Unmarshal(row.Record.Data, &received)
		case "request":
			json.Unmarshal(row.Record.Data, &request)
		case "result":
			json.Unmarshal(row.Record.Data, &result)
		case "outgoing":
			json.Unmarshal(row.Record.Data, &outgoing)
		case "sent":
			sent++
		}
	}
	if received != request || request.Tool != "capabilities" || !reflect.DeepEqual(result, response) || !reflect.DeepEqual(outgoing.Payload, response) || outgoing.Packet.Sequence != 1 || outgoing.Packet.EncryptedBytes == 0 || sent != 1 {
		t.Fatal("exchange content omitted from local outputs")
	}
	for _, secret := range []string{credentials.Code(), credentials.Key, credentials.Owner, credentials.Doctor, ciphertext, `"ciphertext"`, "incoming_encrypted", "outgoing_encrypted"} {
		if bytes.Contains(file, []byte(secret)) {
			t.Fatal("session secret logged")
		}
	}
}

func TestMalformedRequestsRemainVisibleWithoutBase64(t *testing.T) {
	for _, raw := range [][]byte{[]byte("{malformed\x1b[31m"), {0xff, 0x00, 0xfe}} {
		encoded, err := json.Marshal(plaintextAuditValue(raw))
		if err != nil || bytes.Contains(encoded, []byte(base64.StdEncoding.EncodeToString(raw))) || bytes.Contains(encoded, []byte{0x1b}) {
			t.Fatal("opaque or unsafe malformed payload audit", err)
		}
		if raw[0] == 0xff {
			var value struct {
				Bytes []uint16 `json:"invalid_utf8_bytes"`
			}
			json.Unmarshal(encoded, &value)
			if !reflect.DeepEqual(value.Bytes, []uint16{255, 0, 254}) {
				t.Fatal("malformed bytes lost")
			}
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
