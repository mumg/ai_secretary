package server

import (
	"strings"
	"testing"
)

// Regression: the planner wrapped the whole program in a function it never
// called, and its assertions named variables declared inside that function.
func TestChatProgramRejectsUncalledWrapperFunction(t *testing.T) {
	wrapped := `async function main() {
  const inspect_result = await tools.call("synthetic_office:inspect", {context_id: "11111111-2222-4333-8444-555555555555", context_revision: 1}, {step_id: "inspect"});
  const create_result = await tools.call("synthetic_office:create", {context_id: "11111111-2222-4333-8444-555555555555", context_revision: 1}, {step_id: "create"});
  return {model_output: {download_url: create_result.download_url}};
}`
	_, err := chatProgramCompile(wrapped, []string{"inspect_result.ok === true"})
	if err == nil || !strings.Contains(err.Error(), "main()") || !strings.Contains(err.Error(), "never calls") {
		t.Fatal("uncalled wrapper was not explained", err)
	}
	called := wrapped + "\nreturn await main();"
	_, err = chatProgramCompile(called, []string{"inspect_result.ok === true"})
	if err == nil || !strings.Contains(err.Error(), "declared inside function main()") {
		t.Fatal("assertion on a wrapper-local variable was not explained", err)
	}
	flat := `const inspect_result = await tools.call("synthetic_office:inspect", {}, {step_id: "inspect"});
return {model_output: {ok: inspect_result.ok}};`
	if _, err = chatProgramCompile(flat, []string{"inspect_result.ok === true"}); err != nil {
		t.Fatal("top-level program was rejected", err)
	}
	helper := `function label(x) { return String(x); }
const result = await tools.call("synthetic_office:inspect", {}, {step_id: "inspect"});
return {model_output: {label: label(result.ok)}};`
	if _, err = chatProgramCompile(helper, []string{"result.ok === true"}); err != nil {
		t.Fatal("helper function with top-level statements was rejected", err)
	}
}
