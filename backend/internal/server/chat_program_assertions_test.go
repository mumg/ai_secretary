package server

import (
	"strings"
	"testing"
)

func TestChatProgramAssertionsRejectUnknownBeforeEffects(t *testing.T) {
	_, err := chatProgramCompile(`const preview=await tools.call("synthetic.preview",{});return {preview};`, []string{`result.status==="rendered"`})
	if err == nil || !strings.Contains(err.Error(), `undeclared variable "result"`) {
		t.Fatal("invalid verifier accepted", err)
	}
	for _, sample := range []struct{ code, check string }{
		{`const preview={status:"rendered",pages:[{media_type:"image/png"}]};return preview;`, `preview.status==="rendered" && preview.pages.every(page=>page.media_type==="image/png")`},
		{`const {status}= {status:"saved"}; return {status};`, `status==="saved"`},
		{`const result={status:"saved"};return result;`, `result.status==="saved"`},
	} {
		if _, err := chatProgramCompile(sample.code, []string{sample.check}); err != nil {
			t.Fatal("valid verifier rejected", err)
		}
	}
}
