package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
)

// The file name of three office tools is contracted as a search: "ends with
// .docx". Hosts compile the pattern as a whole-string match, so the model
// could only offer the extension; the file server refused it four times and
// the request paused. Seen live with a model that reasoned about the right
// name and emitted ".docx".
func TestGrammarSearchPatternKeepsToolFileNames(t *testing.T) {
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	wholeString := func(pattern string) *regexp.Regexp { return regexp.MustCompile("^(?:" + pattern + ")$") }
	fileName := func(wire M) M {
		return obj(obj(obj(obj(wire, "properties"), "arguments"), "properties"), "filename")
	}
	for id, extension := range map[string]string{"create_document": "docx", "create_sheet": "xlsx", "save_presentation": "pptx"} {
		t.Run(id, func(t *testing.T) {
			tool := chatCatalogTool(tools, id)
			contract := obj(tool, "input_schema")
			schema, _ := chatAgentUnboundSchema(tool, nil)
			authored := str(obj(obj(schema, "properties"), "filename"), "pattern")
			if !wholeString(authored).MatchString("."+extension) || wholeString(authored).MatchString("sravnitelny-otchet."+extension) {
				t.Fatalf("the authored contract no longer reads as the extension alone under a whole-string match: %q", authored)
			}
			source := generationSchema("ChatAgentArguments", M{"arguments_schema": schema})

			var compatible M
			check(json.Unmarshal(ollamaGrammarSchema(source), &compatible))
			if name := fileName(compatible); name["pattern"] != nil || name["type"] != "string" || num(name, "maxLength") != 200 {
				t.Fatalf("a compatible host received the pattern it reads as the extension alone, or lost the length bound: %v", name)
			}
			var vllm M
			check(json.Unmarshal(vllmGrammarSchema(source), &vllm))
			if fileName(vllm)["pattern"] != nil {
				t.Fatalf("vLLM received the search pattern: %v", fileName(vllm))
			}

			var strict M
			check(json.Unmarshal(searchGrammarSchema(source), &strict))
			name := fileName(strict)
			searched := str(name, "pattern")
			if searched != `[\s\S]*(?:`+authored+`)` || num(name, "maxLength") != 200 {
				t.Fatalf("the strict host did not receive the explicit search: %v", name)
			}
			for _, accepted := range []string{"sravnitelny-otchet." + extension, "Отчёт по стекам." + extension, "." + extension} {
				if !wholeString(searched).MatchString(accepted) {
					t.Fatalf("the wire pattern rejects a name the contract accepts: %q", accepted)
				}
			}
			for _, refused := range []string{"sravnitelny-otchet.txt", "sravnitelny-otchet", "sravnitelny-otchet.docx.tmp"} {
				if wholeString(searched).MatchString(refused) {
					t.Fatalf("the wire pattern accepts a name the contract refuses: %q", refused)
				}
			}
			// The contract is unchanged: it still accepts any name with the
			// extension, the extension alone included, and refuses the rest.
			fileContract := M{"type": "object", "properties": M{"filename": obj(obj(contract, "properties"), "filename")}, "required": []string{"filename"}, "additionalProperties": false}
			if problem := workflowSchemaProblem(fileContract, M{"filename": "sravnitelny-otchet.txt"}); problem == "" {
				t.Fatal("the contract stopped checking the extension")
			}
			for _, accepted := range []string{"sravnitelny-otchet." + extension, "." + extension} {
				if problem := workflowSchemaProblem(fileContract, M{"filename": accepted}); problem != "" {
					t.Fatalf("a name with the extension was refused: %q", problem)
				}
			}
		})
	}
}

// Anchored patterns and a negated pattern keep their authored form.
func TestGrammarSearchPatternLeavesAnchoredAndNegatedPatterns(t *testing.T) {
	const anchored = `^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$`
	const negated = "^[oO][nN]|^[xX][mM][lL][nN][sS]"
	source := json.RawMessage(`{"type":"object","properties":{"id":{"type":"string","maxLength":80,"pattern":"` + anchored + `"},"names":{"type":"object","propertyNames":{"not":{"pattern":"` + negated + `"}}},"part":{"type":"string","pattern":"x$"},"choice":{"oneOf":[{"type":"string"},{"type":"number","multipleOf":0.5}]}},"additionalProperties":false}`)
	for name, adapt := range map[string]func(json.RawMessage) json.RawMessage{"compatible": ollamaGrammarSchema, "vllm": vllmGrammarSchema, "strict": searchGrammarSchema} {
		var wire M
		check(json.Unmarshal(adapt(source), &wire))
		properties := obj(wire, "properties")
		id := obj(properties, "id")
		if name != "vllm" && id["pattern"] != anchored {
			t.Fatalf("%s: an anchored pattern was rewritten: %v", name, id)
		}
		if name != "vllm" && obj(obj(obj(properties, "names"), "propertyNames"), "not")["pattern"] != negated {
			t.Fatalf("%s: a negated pattern was rewritten: %v", name, obj(properties, "names"))
		}
		part := str(obj(properties, "part"), "pattern")
		if name == "strict" && part != `[\s\S]*(?:x$)` || name != "strict" && part != "" {
			t.Fatalf("%s: unexpected search pattern on the wire: %q", name, part)
		}
		if name != "strict" && (num(id, "maxLength") != 0 || len(workflowRecords(obj(properties, "choice")["oneOf"])) != 2) {
			t.Fatalf("%s: the length bound beside a kept pattern was not relaxed or the union was lost: %v", name, wire)
		}
	}
	untouched := json.RawMessage(`{ "type": "string", "maxLength": 1999, "pattern": "` + anchored + `" }`)
	if string(searchGrammarSchema(untouched)) != string(untouched) {
		t.Fatal("a schema without search patterns was rewritten")
	}
}

// The model chooses the file name itself and the contract still checks it;
// a name that is only an extension is refused with its reason.
func TestCompatibleConnectionSendsToolFileNameWithoutTheNarrowingPattern(t *testing.T) {
	s := testServer(t)
	bodies := make(chan M, 4)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-search"}}})
			return
		}
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		bodies <- body
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": `{"arguments":{"filename":"sravnitelny-otchet.docx","blocks":[{"type":"paragraph","text":"Учебный отчёт."}]}}`}}}}))
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-search"}}}, 200)
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	tool := chatCatalogTool(tools, "create_document")
	schema, _ := chatAgentUnboundSchema(tool, nil)
	policyJob(t, s, func(q *request) {
		result, err := q.analysisValue(AnalysisRequest{scopedAgent: true, Purpose: "chat_agent_fix", Schema: "ChatAgentArguments", schemaInput: M{"arguments_schema": schema},
			Prompt: "Подготовь в поле arguments только поля из tool.input_schema.", Input: M{"instruction": "Создай отчёт.", "tool": tool}})
		if err != nil || str(obj(result, "arguments"), "filename") != "sravnitelny-otchet.docx" {
			t.Fatalf("the prepared arguments did not pass: %v %s", err, workflowJSON(result))
		}
	})
	var body M
	select {
	case body = <-bodies:
	default:
		t.Fatal("the decision sent no request")
	}
	sent := obj(obj(obj(obj(obj(obj(body, "response_format"), "json_schema"), "schema"), "properties"), "arguments"), "properties")
	if name := obj(sent, "filename"); name["pattern"] != nil || name["type"] != "string" {
		t.Fatalf("a compatible server received the pattern that leaves only the extension: %v", name)
	}
	if pluginFileNameProblem(".docx") == "" || pluginFileNameProblem("sravnitelny-otchet.docx") != "" || pluginFileNameProblem(" sravnitelny-otchet.docx") == "" {
		t.Fatal("the file server does not tell a name without a stem from a simple name")
	}
}
