package support

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"regexp"
	"testing"
	"time"
)

// Opt-in installation check: all client observations come from the synthetic
// host. No installed application, real documents, credentials or logs are read.
// Session secrets go only to the SSH process's stdin, never argv or test output.
func TestDeployedGatewaySSHProtocol(t *testing.T) {
	target := os.Getenv("SUPPORT_DEPLOYMENT_SSH")
	if target == "" {
		t.Skip("set SUPPORT_DEPLOYMENT_SSH to verify an installed gateway")
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@:-]*$`).MatchString(target) {
		t.Fatal("invalid SSH destination")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	credentials := NewCredentials()
	owner, err := NewTransport(DefaultRelay, credentials, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Register(ctx, credentials); err != nil {
		t.Fatal("deployed public gateway did not register the synthetic client")
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		owner.Close(closeCtx)
	}()
	public, _ := NewTransport(DefaultRelay, credentials, false, nil)
	for _, action := range []struct{ method, path string }{
		{"POST", "/send"}, {"GET", "/receive"}, {"DELETE", ""},
	} {
		_, status, err := public.request(ctx, action.method, "/sessions/"+credentials.ID+action.path, nil, 0)
		if err != nil || status != 403 {
			t.Fatal("public HTTPS accepted or failed to reject the operator token")
		}
	}
	audit := &memoryAudit{}
	deviceDone := make(chan error, 1)
	go func() {
		deviceDone <- RunDevice(ctx, owner, credentials, &Engine{Host: &injectedLogHost{entries: []LogEntry{{File: "api.log", Component: "api", Level: "ERROR", Event: "technical error", URLs: []string{"https://synthetic.example.invalid/api"}}}}, Audit: audit})
	}()
	command := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", target,
		"sudo", "-n", "-u", "aigateway", "/opt/ai-secretary-gateway/secretary-diagnose", "--socket", DefaultOperatorSocket)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = io.Discard
	if err := command.Start(); err != nil {
		t.Fatal("cannot start SSH operator")
	}
	defer command.Process.Kill()
	requests := credentials.Code() + "\n" +
		"{\"tool\":\"capabilities\",\"arguments\":{}}\n" +
		"{\"tool\":\"snapshot\",\"arguments\":{}}\n" +
		"{\"tool\":\"service_restart\",\"arguments\":{\"target\":4,\"apply\":true}}\n" +
		"{\"tool\":\"log_read\",\"arguments\":{\"target\":1,\"page\":0}}\n"
	if _, err := io.WriteString(stdin, requests); err != nil {
		t.Fatal("cannot provide session code through SSH stdin")
	}
	stdin.Close()
	decoder := json.NewDecoder(io.LimitReader(stdout, 4*MaxPacket))
	for i, status := range []string{"ok", "ok", "denied", "ok"} {
		var response Response
		if err := decoder.Decode(&response); err != nil || response.ID != uint64(i+1) || response.Result.Status != status {
			t.Fatal("encrypted SSH diagnostic response or local repair permission check failed")
		}
		if i == 3 && (len(response.Logs) != 1 || len(response.Logs[0].URLs) != 1 || response.Logs[0].URLs[0] != "https://synthetic.example.invalid/api") {
			t.Fatal("installed CLI omitted the permitted diagnostic URL")
		}
	}
	if err := command.Wait(); err != nil {
		t.Fatal("SSH operator did not complete successfully")
	}
	owner.Close(ctx)
	select {
	case <-deviceDone:
	case <-ctx.Done():
		t.Fatal("revocation did not stop the synthetic device")
	}
	audit.mu.Lock()
	defer audit.mu.Unlock()
	if len(audit.records) < 9 {
		t.Fatal("synthetic device audit is incomplete")
	}
}
