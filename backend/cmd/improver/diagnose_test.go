package main

import (
	"bytes"
	"context"
	"github.com/mumg/ai_secretary/backend/internal/selfdiag"
	"strings"
	"testing"
)

func TestLocalDiagnosticProtocolHasNoModelOrHTTPDependency(t *testing.T) {
	var output bytes.Buffer
	calls := 0
	err := localDiagnosticProtocol(context.Background(), strings.NewReader("{\"action\":\"capabilities\"}\n{\"action\":\"snapshot\",\"command\":\"rm -rf /\"}\n"), &output, true, func(_ string, args selfdiag.Request) selfdiag.Reply {
		calls++
		return selfdiag.Reply{Version: 1, Status: "ok", Reason: "capabilities"}
	})
	if err != nil || calls != 1 || !strings.Contains(output.String(), "invalid_arguments") || strings.Contains(output.String(), "rm -rf") {
		t.Fatal(err, calls, output.String())
	}
}
