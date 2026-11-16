//go:build live_llm

package server

// Experimental, opt-in transport comparison. This does not enable native calls
// in the application. Both arms start at the same accepted execution checkpoint
// and use the same observations snapshot, argument boundary, full dispatcher,
// plugin, renderer, graph assertions and final achievement reviewer.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const protocolABSource = `C4Context
Person(buyer, "Покупатель")
Person(manager, "Менеджер магазина")
System(shop, "Учебный магазин")
System_Ext(payment, "Платёжный шлюз")
System_Ext(warehouse, "Склад")
System_Ext(delivery, "Служба доставки")
System_Ext(notify, "Сервис уведомлений")
System_Ext(analytics, "Система аналитики")
Rel(buyer, shop, "Оформляет заказ", "HTTPS")
Rel(manager, shop, "Управляет каталогом", "HTTPS")
Rel(shop, payment, "Запрашивает оплату", "API")
Rel(payment, shop, "Возвращает статус оплаты", "Webhook")
Rel(shop, warehouse, "Резервирует товары", "API")
Rel(warehouse, shop, "Возвращает статус отгрузки", "Webhook")
Rel(shop, delivery, "Передаёт заказ на доставку", "API")
Rel(shop, notify, "Отправляет уведомление", "API")
Rel(shop, analytics, "Передаёт события", "API")`

const protocolABPrompt = `Выполни уже принятый шаг: переведи данную C4 Context в draw.io и покажи её в чате.
Сохрани ровно 8 элементов и 9 направленных связей, названия и смысл подписей.
Используй только предложенные инструменты и реальные результаты observations.
Для нового файла предпочитай nodes/edges; используй автораскладку.
Оформление: люди тёмно-синие, магазин синий, внешние системы серые, русский текст читаемый.
Не добавляй легенду или заголовок отдельными вершинами. Не выполняй shell и не ищи другие инструменты.
После успешного сохранения не создавай файл заново: передай result.id в file_id инструмента показа.
Не выдумывай ID. Ошибочный вызов исправляй по фактической ошибке, успех не выдумывай.
Завершение возможно только после настоящего успешного preview текущего файла.`

func TestLiveLLMProtocolDrawioAB(t *testing.T) {
	s := livePackageServer(t, "drawio")
	liveLLMWireTrace(t, s)
	var cfg M
	var tools []M
	policyJob(t, s, func(q *request) {
		cfg = workflowClone(q.llmRoute("chat_program_step"))
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "drawio:create_drawio" || tool["id"] == "drawio:preview_drawio" {
				tools = append(tools, tool)
			}
		}
	})
	if len(tools) != 2 || str(cfg, "provider") != "openai_compatible" {
		t.Fatal("experiment requires compatible transport and both drawio tools")
	}
	results := []M{}
	// Counterbalance the order: each arm occurs both before and after its peer.
	for index, mode := range []string{"json", "native", "native", "json", "json", "native"} {
		label := fmt.Sprintf("%02d-%s", index+1, mode)
		t.Run(label, func(t *testing.T) {
			started := time.Now()
			record := M{"run": label, "mode": mode, "success": false, "model": cfg["model"], "decision_calls": 0, "invalid_calls": 0, "created": 0, "review_calls": 0}
			defer func() {
				record["seconds"] = time.Since(started).Seconds()
				results = append(results, record)
				journeyArtifact(t, "ab-"+label+"-result", record)
				journeyArtifact(t, "protocol-ab-summary", M{"scope": "isolated conversion checkpoint, controlled semantic prompt, production JSON schema vs native tool calls; snapshot history held constant; not full production orchestration", "order": []string{"json", "native", "native", "json", "json", "native"}, "results": results})
				t.Logf("AB result run=%s success=%v calls=%v invalid=%v created=%v seconds=%.2f", label, record["success"], record["decision_calls"], record["invalid_calls"], record["created"], time.Since(started).Seconds())
			}()
			fail := func(problem string) { record["failure"] = problem; t.Fatal(problem) }
			turn := chatContextFixture(t, s, "", "Переведи ранее показанную C4 Context в draw.io и покажи диаграмму в чате", false)
			step := M{"id": "convert_preview", "title": "Перевести C4 в draw.io и показать", "expected_result": "В чате показан draw.io: 8 элементов, 9 связей исходной модели"}
			plan := M{"steps": []M{step}, "cursor": 0}
			input := M{"pipeline_phase": "execution", "execution_step": step, "execution_plan": plan, "user_request": turn["query"], "source": protocolABSource, "tools": tools, "observations": []M{}}
			agent := M{"execution_plan": plan, "permissions": M{}, "loaded": tools}
			env := M{"date": "2026-11-14T00:00:00Z", "source": M{"kind": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Protocol AB", "original": turn, "context": M{"tool_agent": agent}}
			var parent M
			policyJob(t, s, func(q *request) {
				q.workflowSeed()
				g := workflowLinear([]string{"core.trigger", "core.finish"})
				g.Nodes[0].Parameters = M{"object_type": "chat"}
				parent = q.workflowStart(q.workflowDefinition("builtin.chat"), g, g.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
			})
			observations := []M{}
			measurements := []M{}
			fileID, previewID := "", ""
			for batch := 0; batch < 4 && previewID == ""; batch++ {
				input["observations"] = observations
				payload := protocolABPayload(mode, cfg, input, tools)
				decision, metric, err := protocolABRequest(t.Context(), cfg, mode, payload)
				measurements = append(measurements, metric)
				record["decision_calls"] = len(measurements)
				record["measurements"] = measurements
				journeyArtifact(t, fmt.Sprintf("ab-%s-call-%d", label, batch+1), M{"request": payload, "decision": decision, "measurement": metric})
				if err != nil {
					fail(err.Error())
				}
				if mode == "json" {
					var schema M
					check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
					if problem := workflowSchemaProblem(schema, decision); problem != "" {
						fail("invalid decision: " + problem)
					}
				}
				calls := workflowRecords(decision["calls"])
				if len(calls) == 0 {
					fail("model stopped without a real preview")
				}
				for _, call := range calls {
					id, args := str(call, "tool_id"), obj(call, "arguments")
					if id != "drawio:create_drawio" && id != "drawio:preview_drawio" {
						fail("unavailable tool selected")
					}
					if id == "drawio:create_drawio" && fileID != "" {
						fail("model recreated an already saved diagram")
					}
					if id == "drawio:preview_drawio" && (fileID == "" || args["file_id"] != fileID) {
						fail("preview does not reference the actual saved source")
					}
					var frame M
					var problem string
					policyJob(t, s, func(q *request) {
						frame, problem = q.chatStartTool(call, env, M{"id": "ab"}, parent, observations, newID(), turn, true)
					})
					if problem != "" {
						record["invalid_calls"] = int(num(record, "invalid_calls")) + 1
						observations = append(observations, M{"tool_id": id, "arguments": args, "status": "invalid_call", "error": problem})
						continue
					}
					result := waitEditorTestRun(t, s, str(frame, "id"))
					observations = append(observations, M{"tool_id": id, "arguments": args, "result": result, "status": "COMPLETED", "execution_step_id": step["id"]})
					if id == "drawio:create_drawio" {
						fileID = str(result, "id")
						record["created"] = 1
						if !validUUID(fileID) || result["status"] != "saved" {
							fail("no host-saved source file")
						}
					} else {
						previewID = str(result, "preview_id")
						if !validUUID(previewID) || result["status"] != "rendered" {
							fail("no real rendered preview")
						}
					}
				}
			}
			if previewID == "" {
				fail("decision budget exhausted without preview")
			}
			graphResult := waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:inspect_drawio", M{"file_id": fileID}))
			var graph M
			check(json.Unmarshal([]byte(str(graphResult, "text")), &graph))
			if problem := protocolABGraphProblem(graph); problem != "" {
				fail(problem)
			}
			record["graph_valid"] = true
			journeyArtifact(t, "ab-"+label+"-graph", graph)
			policyJob(t, s, func(q *request) {
				pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.session_id=$1 AND v.id=$2", turn["session_id"], previewID)
				if len(pages) != 1 {
					fail("expected exactly one page attached to the current chat")
				}
				data := q.pluginFileReadBytes(pages[0])
				if !validPreviewPNG(data) {
					fail("invalid preview PNG")
				}
				protocolABImage(t, label, data)
				checks, verified := q.chatVerifyBatchAchievements(M{"execution_plan": plan, "observations": observations}, turn, M{"step_id": step["id"], "finish": M{"achievements": []string{str(step, "expected_result")}}})
				record["review_calls"] = 1
				record["review_verified"] = verified
				record["checks"] = checks
				if !verified {
					fail("common achievement reviewer rejected actual result")
				}
			})
			record["success"] = true
		})
	}
}

func protocolABPayload(mode string, cfg, input M, tools []M) M {
	prompt := protocolABPrompt
	payload := M{"model": cfg["model"], "stream": true, "temperature": 0, "stream_options": M{"include_usage": true}, "chat_template_kwargs": M{"enable_thinking": true}}
	if mode == "json" {
		prompt += "\nФормат ответа: JSON ChatStepPlan, action=batch, execution_step_id=convert_preview, calls с tool_id/arguments и finish=verify либо plan_next_batch. Схема ответа передана отдельно."
		payload["response_format"] = M{"type": "json_schema", "json_schema": M{"name": "response", "schema": grammarPropertyOrder(ollamaGrammarSchema(generationSchema("ChatStepPlan", input)))}}
	} else {
		prompt += "\nФормат действий: нативные вызовы предложенных функций. Выбирай функцию и её аргументы; не выводи JSON-конверт action/calls."
		functions := []M{}
		for _, tool := range tools {
			boundary := chatBatchArgumentSchema(tool, tools)
			functions = append(functions, M{"type": "function", "function": M{"name": strings.ReplaceAll(str(tool, "id"), ":", "__"), "description": str(tool, "description"), "parameters": grammarPropertyOrder(ollamaGrammarSchema(workflowJSON(boundary)))}})
		}
		payload["tools"] = functions
		payload["tool_choice"] = "auto"
		payload["parallel_tool_calls"] = false
	}
	payload["messages"] = []M{{"role": "system", "content": prompt}, {"role": "user", "content": must(llmUserContent(input))}}
	return payload
}

func protocolABRequest(ctx context.Context, cfg M, mode string, payload M) (M, M, error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	start := time.Now()
	metric := M{}
	req, err := http.NewRequestWithContext(ctx, "POST", openAIBaseURL(strings.TrimRight(str(cfg, "base_url"), "/"))+"/chat/completions", bytes.NewReader(workflowJSON(payload)))
	if err != nil {
		return nil, metric, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := str(cfg, "api_key"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, metric, fmt.Errorf("LLM transport failed (%T)", err)
	}
	defer response.Body.Close()
	metric["http_status"] = response.StatusCode
	if response.StatusCode != 200 {
		return nil, metric, fmt.Errorf("LLM HTTP %d", response.StatusCode)
	}
	var content, generated strings.Builder
	boundary := llmJSONStream{}
	native := map[int]M{}
	finished := false
	checked := 0
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if line == "[DONE]" {
			finished = true
			break
		}
		var event M
		if json.Unmarshal([]byte(line), &event) != nil {
			return nil, metric, fmt.Errorf("malformed SSE")
		}
		if event["error"] != nil {
			return nil, metric, fmt.Errorf("provider rejected generation")
		}
		if len(obj(event, "usage")) > 0 {
			metric["usage"] = event["usage"]
		}
		for _, choice := range workflowRecords(event["choices"]) {
			delta := obj(choice, "delta")
			text := str(delta, "content")
			reason := str(delta, "reasoning_content")
			if (text != "" || reason != "" || delta["tool_calls"] != nil) && metric["first_delta_seconds"] == nil {
				metric["first_delta_seconds"] = time.Since(start).Seconds()
			}
			content.WriteString(text)
			generated.WriteString(reason)
			generated.WriteString(text)
			if mode == "json" && !boundary.feed(text) {
				return nil, metric, fmt.Errorf("continued after JSON decision")
			}
			for _, item := range workflowRecords(delta["tool_calls"]) {
				index := int(num(item, "index"))
				if native[index] == nil {
					native[index] = M{"name": "", "arguments": ""}
				}
				f := obj(item, "function")
				native[index]["name"] = str(native[index], "name") + str(f, "name")
				native[index]["arguments"] = str(native[index], "arguments") + str(f, "arguments")
				generated.WriteString(str(f, "arguments"))
			}
		}
		if generated.Len()-checked >= 256 {
			checked = generated.Len()
			if repeatingLLMOutput(generated.String()) {
				return nil, metric, fmt.Errorf("repetition inside response")
			}
		}
	}
	metric["seconds"] = time.Since(start).Seconds()
	metric["generated_chars"] = generated.Len()
	if scanner.Err() != nil || !finished {
		return nil, metric, fmt.Errorf("LLM stream did not finish")
	}
	if mode == "json" {
		decision, err := parseLLMContent(content.String(), "ChatStepPlan")
		return decision, metric, err
	}
	calls := []M{}
	for i := 0; i < len(native); i++ {
		f := native[i]
		if f == nil {
			return nil, metric, fmt.Errorf("noncontiguous native calls")
		}
		name := str(f, "name")
		if name != "drawio__create_drawio" && name != "drawio__preview_drawio" {
			return nil, metric, fmt.Errorf("unknown native function")
		}
		var args M
		if json.Unmarshal([]byte(str(f, "arguments")), &args) != nil {
			return nil, metric, fmt.Errorf("invalid native arguments")
		}
		calls = append(calls, M{"tool_id": strings.Replace(name, "__", ":", 1), "arguments": args})
	}
	return M{"action": "batch", "execution_step_id": "convert_preview", "calls": calls}, metric, nil
}

func protocolABGraphProblem(graph M) string {
	names := []string{"Покупатель", "Менеджер магазина", "Учебный магазин", "Платёжный шлюз", "Склад", "Служба доставки", "Сервис уведомлений", "Система аналитики"}
	ids := map[int]string{}
	vertices := 0
	edges := []M{}
	tags := regexp.MustCompile(`<[^>]*>`)
	for _, cell := range workflowRecords(graph["cells"]) {
		if str(cell, "id") == "0" || str(cell, "id") == "1" {
			continue
		}
		if str(cell, "source") != "" || str(cell, "target") != "" {
			edges = append(edges, cell)
			continue
		}
		vertices++
		label := html.UnescapeString(tags.ReplaceAllString(str(cell, "label"), " "))
		for i, name := range names {
			if strings.Contains(label, name) {
				ids[i] = str(cell, "id")
			}
		}
	}
	if vertices != 8 || len(ids) != 8 || len(edges) != 9 {
		return fmt.Sprintf("wrong graph content: vertices=%d named=%d edges=%d", vertices, len(ids), len(edges))
	}
	expected := [][2]int{{0, 2}, {1, 2}, {2, 3}, {3, 2}, {2, 4}, {4, 2}, {2, 5}, {2, 6}, {2, 7}}
	for _, pair := range expected {
		found := false
		for _, edge := range edges {
			if edge["source"] == ids[pair[0]] && edge["target"] == ids[pair[1]] && strings.TrimSpace(str(edge, "label")) != "" {
				found = true
			}
		}
		if !found {
			return fmt.Sprintf("missing labelled relation %s -> %s", names[pair[0]], names[pair[1]])
		}
	}
	return ""
}

func protocolABImage(t *testing.T, label string, data []byte) {
	t.Helper()
	if directory := os.Getenv("LIVE_LLM_ARTIFACT_DIR"); directory != "" {
		check(os.WriteFile(filepath.Join(directory, "ab-"+label+"-preview.png"), data, 0600))
	}
}
