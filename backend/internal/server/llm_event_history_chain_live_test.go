//go:build live_llm

package server

// Experimental wire projection only. The real chat planner, dispatcher,
// permissions, workflow, context store, plugins and reviewers are unchanged.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const chainHistoryInstruction = `
Формат входа этого эксперимента — последовательность событий контекста.
context_snapshot содержит начальное состояние. context_update содержит set
(полная замена названных полей), remove (удаление полей) и append
(добавление наблюдений в конец observations). Неизменённые поля сохраняют
последнее значение. Последнее состояние задаёт текущую фазу, доступные tools,
план, поручение и результаты. Исторические ответы ассистента — предложения,
а не доказательства исполнения; факты исполнения бери из observations.
Применяй текущую системную инструкцию и текущую схему ответа. Верни обычное
решение по этой схеме, не события контекста. Старые инструменты и прежние
состояния плана не заменяют их последнее значение.`

const chainFirstQuery = `Нарисуй учебную архитектуру e-commerce, C4 уровень 1, и покажи её в чате как Mermaid C4Context. Draw.io пока не создавай. Внешние источники не нужны.
Ровно восемь элементов: Покупатель, Менеджер магазина, система «Учебный магазин», внешние системы «Платёжный шлюз», «Склад», «Служба доставки», «Сервис уведомлений», «Система аналитики».
Ровно девять направленных связей:
Покупатель → Учебный магазин: Оформляет заказ [HTTPS].
Менеджер магазина → Учебный магазин: Управляет каталогом [HTTPS].
Учебный магазин → Платёжный шлюз: Запрашивает оплату [API].
Платёжный шлюз → Учебный магазин: Возвращает статус оплаты [Webhook].
Учебный магазин → Склад: Резервирует товары [API].
Склад → Учебный магазин: Возвращает статус отгрузки [Webhook].
Учебный магазин → Служба доставки: Передаёт заказ на доставку [API].
Учебный магазин → Сервис уведомлений: Отправляет уведомление [API].
Учебный магазин → Система аналитики: Передаёт события [API].
Не добавляй другие элементы и связи. Это проектный пример, не описание реальной компании.`

const chainSecondQuery = `Переведи эту архитектуру в drawio и покажи диаграмму в чате. Сохрани все элементы, направления и подписи связей. Используй уже полученный результат первого сообщения.`

func chainGraphProblem(graph M) string {
	if problem := protocolABGraphProblem(graph); problem != "" {
		return problem
	}
	names := []string{"Покупатель", "Менеджер магазина", "Учебный магазин", "Платёжный шлюз", "Склад", "Служба доставки", "Сервис уведомлений", "Система аналитики"}
	relations := []struct {
		from, to        int
		label, protocol string
	}{
		{0, 2, "Оформляет заказ", "HTTPS"}, {1, 2, "Управляет каталогом", "HTTPS"},
		{2, 3, "Запрашивает оплату", "API"}, {3, 2, "Возвращает статус оплаты", "Webhook"},
		{2, 4, "Резервирует товары", "API"}, {4, 2, "Возвращает статус отгрузки", "Webhook"},
		{2, 5, "Передаёт заказ на доставку", "API"}, {2, 6, "Отправляет уведомление", "API"},
		{2, 7, "Передаёт события", "API"},
	}
	ids := map[int]string{}
	strip := regexp.MustCompile(`<[^>]*>`)
	cells := workflowRecords(graph["cells"])
	for _, cell := range cells {
		label := html.UnescapeString(strip.ReplaceAllString(str(cell, "label"), " "))
		for i, name := range names {
			if strings.Contains(label, name) {
				ids[i] = str(cell, "id")
			}
		}
	}
	for _, relation := range relations {
		found := false
		for _, cell := range cells {
			label := html.UnescapeString(strip.ReplaceAllString(str(cell, "label"), " "))
			if cell["source"] == ids[relation.from] && cell["target"] == ids[relation.to] && strings.Contains(label, relation.label) && strings.Contains(label, relation.protocol) {
				found = true
			}
		}
		if !found {
			return fmt.Sprintf("changed relation %s -> %s: %s [%s]", names[relation.from], names[relation.to], relation.label, relation.protocol)
		}
	}
	return ""
}

// All changes are field replacements, except a proven append-only suffix of
// observations. Every real request checks exact reconstruction before delivery.
func chainContextDelta(previous, current M) M {
	set, appendFields := M{}, M{}
	removed := []string{}
	for key := range previous {
		if _, exists := current[key]; !exists {
			removed = append(removed, key)
		}
	}
	for key, value := range current {
		old, exists := previous[key]
		if exists && hash(old) == hash(value) {
			continue
		}
		if key == "observations" && exists {
			a, aOK := old.([]any)
			b, bOK := value.([]any)
			if aOK && bOK && len(b) >= len(a) && hash(a) == hash(b[:len(a)]) {
				appendFields[key] = b[len(a):]
				continue
			}
		}
		set[key] = value
	}
	return M{"set": set, "remove": removed, "append": appendFields}
}

func chainApplyDelta(previous, delta M) M {
	next := workflowClone(previous)
	for _, key := range stringsArray(delta["remove"]) {
		delete(next, key)
	}
	for key, value := range obj(delta, "set") {
		next[key] = value
	}
	for key, value := range obj(delta, "append") {
		old, _ := next[key].([]any)
		more, _ := value.([]any)
		next[key] = append(append([]any{}, old...), more...)
	}
	return next
}

func TestChainEventProjectionRoundTrip(t *testing.T) {
	decode := func(s string) M { var value M; check(json.Unmarshal([]byte(s), &value)); return value }
	states := []M{
		decode(`{"phase":"planning","observations":[],"source":"Учебная система","old":true,"nullable":null}`),
		decode(`{"phase":"execution","observations":[{"id":"one","status":"COMPLETED"}],"source":"Учебная система","nullable":false}`),
		decode(`{"phase":"execution","observations":[{"id":"one","status":"COMPLETED"},{"id":"two","status":"FAILED"}],"source":"Учебная система","empty":[]}`),
		decode(`{"phase":"assessment","observations":[{"id":"two","status":"FAILED"}],"source":"Другая система","empty":null}`),
	}
	previous := M{}
	for i, current := range states {
		delta := chainContextDelta(previous, current)
		if hash(chainApplyDelta(previous, delta)) != hash(current) {
			t.Fatalf("lost state at event %d", i)
		}
		previous = workflowClone(current)
	}
}

// Do not re-marshal schema maps: property order affects compatible grammar
// compilers. Only replace messages; all other wire fields remain raw JSON.
func chainProjectionWireBody(original []byte, payload M, mode string) []byte {
	if mode == "snapshot" {
		return original
	}
	var fields map[string]json.RawMessage
	check(json.Unmarshal(original, &fields))
	fields["messages"] = workflowJSON(payload["messages"])
	return workflowJSON(fields)
}

func TestChainEventProjectionPreservesWireContract(t *testing.T) {
	raw := []byte(`{"messages":[{"role":"user","content":"before"}],"response_format":{"type":"json_schema","json_schema":{"schema":{"properties":{"tool_id":{"const":"demo"},"arguments":{"type":"object"}}}}},"stream":true}`)
	var payload M
	check(json.Unmarshal(raw, &payload))
	payload["messages"] = []M{{"role": "user", "content": "after"}}
	if !bytes.Equal(raw, chainProjectionWireBody(raw, payload, "snapshot")) {
		t.Fatal("baseline wire changed")
	}
	var old, projected map[string]json.RawMessage
	check(json.Unmarshal(raw, &old))
	check(json.Unmarshal(chainProjectionWireBody(raw, payload, "events"), &projected))
	if !bytes.Equal(old["response_format"], projected["response_format"]) || !bytes.Equal(old["stream"], projected["stream"]) {
		t.Fatal("history projection modified the wire contract")
	}
	if bytes.Equal(old["messages"], projected["messages"]) {
		t.Fatal("history was not projected")
	}
}

type chainHistoryProjection struct {
	mu                   sync.Mutex
	mode, directory      string
	state                M
	messages             []M
	journal              []M
	calls                []M
	sequence, generation int
}

func (h *chainHistoryProjection) appendEvent(kind string, message M) {
	previous := ""
	if len(h.journal) > 0 {
		previous = str(h.journal[len(h.journal)-1], "hash")
	}
	event := M{"sequence": len(h.journal) + 1, "generation": h.generation, "kind": kind, "message": message, "previous_hash": previous}
	event["hash"] = hash(event)
	f := must(os.OpenFile(filepath.Join(h.directory, "events.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600))
	_, err := f.Write(append(workflowJSON(event), '\n'))
	check(err)
	check(f.Sync())
	check(f.Close())
	h.journal = append(h.journal, event)
}

// Recover only from durable bytes, without trusting the live projection. A
// partial tail is rejected rather than silently accepted as a complete event.
func chainReplayJournal(raw []byte) (M, []M, int, error) {
	state, messages, generation := M{}, []M{}, 0
	previous := ""
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		return nil, nil, 0, fmt.Errorf("incomplete journal tail")
	}
	for i, line := range bytes.Split(bytes.TrimSuffix(raw, []byte{'\n'}), []byte{'\n'}) {
		if len(raw) == 0 {
			break
		}
		var event M
		if err := json.Unmarshal(line, &event); err != nil {
			return nil, nil, 0, err
		}
		digest := str(event, "hash")
		delete(event, "hash")
		if digest != hash(event) || str(event, "previous_hash") != previous || num(event, "sequence") != float64(i+1) {
			return nil, nil, 0, fmt.Errorf("journal integrity failure at event %d", i+1)
		}
		previous = digest
		message := obj(event, "message")
		kind := str(event, "kind")
		if kind == "context_snapshot" || kind == "context_update" {
			var value M
			if message["role"] != "user" || json.Unmarshal([]byte(str(message, "content")), &value) != nil || value["event"] != kind || num(value, "generation") != num(event, "generation") {
				return nil, nil, 0, fmt.Errorf("bad context event %d", i+1)
			}
			if kind == "context_snapshot" {
				if num(event, "generation") != float64(generation+1) {
					return nil, nil, 0, fmt.Errorf("bad snapshot generation at event %d", i+1)
				}
				generation++
				messages = nil
				state = workflowClone(obj(value, "state"))
			} else {
				if generation == 0 || num(event, "generation") != float64(generation) {
					return nil, nil, 0, fmt.Errorf("bad update generation at event %d", i+1)
				}
				state = chainApplyDelta(state, obj(value, "changes"))
			}
		} else if kind != "assistant_proposal" || message["role"] != "assistant" || generation == 0 || num(event, "generation") != float64(generation) {
			return nil, nil, 0, fmt.Errorf("bad assistant event %d", i+1)
		}
		messages = append(messages, message)
	}
	return state, messages, generation, nil
}

func TestChainEventHistoryJournalRecovery(t *testing.T) {
	h := &chainHistoryProjection{mode: "events", directory: t.TempDir(), state: M{}}
	for i, state := range []M{
		{"classification_only": true, "user_request": "Учебный первый ход"},
		{"pipeline_phase": "planning", "user_request": "Учебный второй ход", "observations": []any{}},
		{"pipeline_phase": "execution", "context_window": M{"compacted": true}},
	} {
		metric := h.project(M{"messages": []M{{"role": "user", "content": string(workflowJSON(state))}}}, i+1)
		h.finished(metric, []byte("data: {\"choices\":[{\"delta\":{\"content\":\"{}\"}}]}\n\ndata: [DONE]\n"), time.Millisecond)
		raw := must(os.ReadFile(filepath.Join(h.directory, "events.jsonl")))
		recovered, messages, generation, err := chainReplayJournal(raw)
		if err != nil || hash(recovered) != hash(h.state) || hash(messages) != hash(h.messages) || generation != h.generation {
			t.Fatalf("recovery failed after call %d: %v", i+1, err)
		}
		if _, _, _, err := chainReplayJournal(raw[:len(raw)-1]); err == nil {
			t.Fatal("accepted truncated journal")
		}
		var event M
		line := bytes.Split(raw, []byte{'\n'})[0]
		check(json.Unmarshal(line, &event))
		event["kind"] = "corrupted"
		if _, _, _, err := chainReplayJournal(append(workflowJSON(event), '\n')); err == nil {
			t.Fatal("accepted modified journal")
		}
	}
	if path := os.Getenv("LLM_CHAIN_JOURNAL"); path != "" {
		raw := must(os.ReadFile(path))
		_, messages, generation, err := chainReplayJournal(raw)
		if err != nil {
			t.Fatal("real journal recovery failed", err)
		}
		t.Logf("Recovered real journal: events=%d active_messages=%d generation=%d", bytes.Count(raw, []byte{'\n'}), len(messages), generation)
	}
}

func (h *chainHistoryProjection) project(payload M, index int) M {
	h.mu.Lock()
	defer h.mu.Unlock()
	messages := workflowRecords(payload["messages"])
	var input M
	for _, message := range messages {
		if message["role"] == "user" {
			_ = json.Unmarshal([]byte(str(message, "content")), &input)
		}
	}
	phase := str(input, "pipeline_phase")
	primary := phase == "planning" || phase == "execution" || phase == "assessment" || boolean(input, "classification_only")
	if boolean(input, "classification_only") {
		phase = "intent"
	}
	metric := M{"index": index, "primary": primary, "phase": phase, "original_bytes": len(workflowJSON(payload))}
	if h.mode == "events" && primary {
		reset := len(h.messages) == 0 || boolean(obj(input, "context_window"), "compacted")
		var event M
		if reset {
			h.generation++
			h.messages = nil
			h.state = M{}
			event = M{"event": "context_snapshot", "generation": h.generation, "state": input}
			metric["history_reset"] = true
		} else {
			delta := chainContextDelta(h.state, input)
			if hash(chainApplyDelta(h.state, delta)) != hash(input) {
				panic("event projection lost current input")
			}
			event = M{"event": "context_update", "generation": h.generation, "changes": delta}
		}
		previous := append([]M{}, h.messages...)
		message := M{"role": "user", "content": string(workflowJSON(event))}
		h.messages = append(h.messages, message)
		h.appendEvent(str(event, "event"), message)
		h.state = workflowClone(input)
		metric["exact_state_reconstruction"] = true
		metric["history_messages"] = len(h.messages)
		metric["append_only_prefix"] = hash(previous) == hash(h.messages[:len(previous)])
		metric["generation"] = h.generation
		projected := []M{}
		for _, message := range messages {
			if message["role"] == "system" {
				copy := workflowClone(message)
				copy["content"] = str(copy, "content") + chainHistoryInstruction
				projected = append(projected, copy)
			}
		}
		projected = append(projected, h.messages...)
		payload["messages"] = projected
	}
	metric["wire_bytes"] = len(workflowJSON(payload))
	h.calls = append(h.calls, metric)
	return metric
}

func (h *chainHistoryProjection) finished(metric M, raw []byte, elapsed time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var content strings.Builder
	done := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if line == "[DONE]" {
			done = true
			continue
		}
		var event M
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		if len(obj(event, "usage")) > 0 {
			metric["usage"] = event["usage"]
		}
		for _, choice := range workflowRecords(event["choices"]) {
			content.WriteString(str(obj(choice, "delta"), "content"))
		}
	}
	metric["seconds"] = elapsed.Seconds()
	metric["stream_complete"] = done
	if h.mode == "events" && boolean(metric, "primary") && done && content.Len() > 0 {
		message := M{"role": "assistant", "content": content.String()}
		h.messages = append(h.messages, message)
		h.appendEvent("assistant_proposal", message)
	}
	check(os.WriteFile(filepath.Join(h.directory, "calls.json"), workflowJSON(h.calls), 0600))
}

type chainCaptureBody struct {
	io.ReadCloser
	file   *os.File
	buffer bytes.Buffer
	once   sync.Once
	finish func([]byte)
}

func (b *chainCaptureBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		_, _ = b.file.Write(p[:n])
		_, _ = b.buffer.Write(p[:n])
	}
	return n, err
}
func (b *chainCaptureBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() { _ = b.file.Close(); b.finish(b.buffer.Bytes()) })
	return err
}

func chainHistoryProxy(t *testing.T, s *Server, mode string) *chainHistoryProjection {
	t.Helper()
	directory := filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), strings.ReplaceAll(t.Name(), "/", "_"))
	check(os.MkdirAll(directory, 0700))
	h := &chainHistoryProjection{mode: mode, directory: directory, state: M{}}
	var cfg M
	policyJob(t, s, func(q *request) { cfg = q.llmRoute("chat_program_plan") })
	target := must(url.Parse(str(cfg, "base_url")))
	basePath := target.EscapedPath()
	target.Path = ""
	target.RawPath = ""
	proxy := httputil.NewSingleHostReverseProxy(target)
	director := proxy.Director
	type requestKey struct{}
	type requestState struct {
		metric M
		start  time.Time
		index  int
	}
	proxy.Director = func(r *http.Request) {
		raw := must(io.ReadAll(r.Body))
		check(r.Body.Close())
		var payload M
		check(json.Unmarshal(raw, &payload))
		h.mu.Lock()
		h.sequence++
		index := h.sequence
		h.mu.Unlock()
		check(os.WriteFile(filepath.Join(directory, fmt.Sprintf("%03d-original-request.json", index)), raw, 0600))
		metric := h.project(payload, index)
		body := chainProjectionWireBody(raw, payload, mode)
		metric["original_bytes"] = len(raw)
		metric["wire_bytes"] = len(body)
		check(os.WriteFile(filepath.Join(directory, fmt.Sprintf("%03d-wire-request.json", index)), body, 0600))
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Length", strconv.Itoa(len(body)))
		*r = *r.WithContext(context.WithValue(r.Context(), requestKey{}, requestState{metric: metric, start: time.Now(), index: index}))
		director(r)
		r.Host = target.Host
	}
	proxy.ModifyResponse = func(r *http.Response) error {
		state := r.Request.Context().Value(requestKey{}).(requestState)
		state.metric["http_status"] = r.StatusCode
		file, err := os.OpenFile(filepath.Join(directory, fmt.Sprintf("%03d-response.sse", state.index)), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		r.Body = &chainCaptureBody{ReadCloser: r.Body, file: file, finish: func(raw []byte) { h.finished(state.metric, raw, time.Since(state.start)) }}
		return nil
	}
	endpoint := httptest.NewServer(proxy)
	t.Cleanup(endpoint.Close)
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE llm_connections SET base_url=$1 WHERE enabled", endpoint.URL+basePath)
	})
	return h
}

func chainInstallMermaid(t *testing.T, s *Server) {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "mermaid.secretary-plugin")
	for _, command := range [][]string{{"npm", "run", "build", "--prefix", "../../../plugins/mermaid"}, {"python3", "../../../plugins/mermaid/build_plugin.py", "--output", archive}} {
		if out, err := exec.CommandContext(t.Context(), command[0], command[1:]...).CombinedOutput(); err != nil {
			t.Fatal("mermaid package build failed", err, string(out))
		}
	}
	uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
}

func TestLiveLLMEventHistoryChain(t *testing.T) {
	repetitions := 1
	if raw := os.Getenv("LLM_CHAIN_REPETITIONS"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 3 {
			t.Fatal("LLM_CHAIN_REPETITIONS must be 1..3")
		}
		repetitions = value
	}
	results := []M{}
	for pair := 0; pair < repetitions; pair++ {
		modes := []string{"snapshot", "events"}
		if pair%2 == 1 {
			modes = []string{"events", "snapshot"}
		}
		for _, mode := range modes {
			label := fmt.Sprintf("%02d-%s", pair+1, mode)
			t.Run(label, func(t *testing.T) {
				started := time.Now()
				record := M{"run": label, "mode": mode, "success": false, "scope": "real two-turn chat workflow including planning; JSON decision transport in both arms"}
				s := livePackageServer(t, "drawio")
				chainInstallMermaid(t, s)
				projection := chainHistoryProxy(t, s, mode)
				defer func() {
					record["seconds"] = time.Since(started).Seconds()
					projection.mu.Lock()
					record["calls"] = projection.calls
					record["event_count"] = len(projection.journal)
					record["history_generations"] = projection.generation
					if mode == "events" && len(projection.journal) > 0 {
						state, messages, generation, err := chainReplayJournal(must(os.ReadFile(filepath.Join(projection.directory, "events.jsonl"))))
						recovered := err == nil && hash(state) == hash(projection.state) && hash(messages) == hash(projection.messages) && generation == projection.generation
						record["durable_history_recovered"] = recovered
						if !recovered {
							t.Error("durable history does not recover the live projection", err)
						}
					}
					projection.mu.Unlock()
					policyJob(t, s, func(q *request) {
						record["model_requests"] = q.rows("SELECT request_type,outcome,model,duration_ms,input_tokens,output_tokens,input_bytes,output_bytes FROM llm_recent_requests ORDER BY started_at")
					})
					record["success"] = !t.Failed()
					results = append(results, record)
					journeyArtifact(t, "chain-"+label+"-result", record)
					journeyArtifact(t, "event-chain-summary", M{"repetitions": repetitions, "results": results})
					t.Logf("CHAIN run=%s success=%v seconds=%.1f calls=%d events=%v", label, record["success"], time.Since(started).Seconds(), len(projection.calls), record["event_count"])
				}()
				session := journeySession(t, s)
				record["session_id"] = session
				first := journeyTurnWithin(t, s, session, chainFirstQuery, 20*time.Minute)
				record["first_request_id"] = first["id"]
				firstSource := ""
				if match := regexp.MustCompile("(?s)```mermaid\\s*(.*?)```").FindStringSubmatch(str(first, "answer")); len(match) == 2 {
					firstSource = match[1]
				}
				if len(regexp.MustCompile(`(?m)^\s*(?:Person|System|System_Ext)\(`).FindAllString(firstSource, -1)) != 8 || len(regexp.MustCompile(`(?m)^\s*Rel\(`).FindAllString(firstSource, -1)) != 9 {
					t.Fatal("first answer does not contain the requested 8-node, 9-relation Mermaid model")
				}
				check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "chain-"+label+"-source.mmd"), []byte(firstSource), 0600))
				policyJob(t, s, func(q *request) {
					if num(q.one("SELECT count(*) AS n FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.filename LIKE '%.drawio'", session), "n") != 0 {
						t.Fatal("first turn created drawio before request")
					}
				})
				second := journeyTurnWithin(t, s, session, chainSecondQuery, 20*time.Minute)
				record["second_request_id"] = second["id"]
				var fileID string
				policyJob(t, s, func(q *request) {
					activity := q.rows("SELECT kind,details FROM chat_activity WHERE request_id=$1 AND kind IN ('tool','result') ORDER BY id", second["id"])
					created, previewIDs := map[string]bool{}, []string{}
					for _, a := range activity {
						d := obj(a, "details")
						if a["kind"] == "result" && d["tool_id"] == "drawio:create_drawio" && obj(d, "result")["status"] == "saved" {
							created[str(obj(d, "result"), "id")] = true
						}
						if a["kind"] == "tool" && d["tool_id"] == "drawio:preview_drawio" {
							fileID = str(obj(d, "arguments"), "file_id")
						}
						if a["kind"] == "result" && d["tool_id"] == "drawio:preview_drawio" && obj(d, "result")["status"] == "rendered" {
							previewIDs = append(previewIDs, str(obj(d, "result"), "preview_id"))
						}
					}
					if len(created) != 1 || fileID == "" || len(previewIDs) == 0 {
						t.Fatal("second turn did not create exactly one file and preview it", len(created), len(previewIDs))
					}
					pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.session_id=$1 AND v.request_id=$2 AND v.id=ANY($3::uuid[])", session, second["id"], previewIDs)
					if len(pages) != 1 {
						t.Fatal("no single drawio PNG in the second turn")
					}
					data := q.pluginFileReadBytes(pages[0])
					if !validPreviewPNG(data) {
						t.Fatal("bad drawio PNG")
					}
					check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "chain-"+label+"-preview.png"), data, 0600))
					file := q.one("SELECT * FROM plugin_files WHERE id=$1", fileID)
					check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "chain-"+label+".drawio"), q.pluginFileReadBytes(file), 0600))
					record["created_files"] = len(created)
					record["drawio_previews"] = len(previewIDs)
					for _, id := range []any{second["id"]} {
						plans := num(q.one("SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind IN ('execution_plan_created','execution_plan_revised')", id), "n")
						if plans < 1 {
							t.Fatal("chat did not plan the user turn")
						}
					}
				})
				inspection := waitEditorTestRun(t, s, previewRun(t, s, second, "drawio:inspect_drawio", M{"file_id": fileID}))
				var graph M
				check(json.Unmarshal([]byte(str(inspection, "text")), &graph))
				if problem := chainGraphProblem(graph); problem != "" {
					t.Fatal(problem)
				}
				journeyArtifact(t, "chain-"+label+"-graph", graph)
			})
		}
	}
}
