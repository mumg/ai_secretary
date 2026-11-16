//go:build live_llm

package server

// Opt-in prototype, not a replacement for the application's chat agent.
// LLM plans/generates; the host searches and executes real packaged tools.
import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func artifactPNGPackage(t *testing.T) []byte {
	t.Helper()
	output := filepath.Join(t.TempDir(), "plugin.cjs")
	command := exec.CommandContext(t.Context(), "../../../plugins/mermaid/node_modules/.bin/esbuild", "../../../regression/live/fixtures/png-preview/plugin.mjs", "--bundle", "--platform=node", "--target=node24", "--format=cjs", "--outfile="+output)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	files := map[string][]byte{"plugin.cjs": must(os.ReadFile(output)), "icon.png": must(os.ReadFile("../../../plugins/mermaid/dist/icon.png"))}
	sums := M{}
	for name, data := range files {
		sum := sha256.Sum256(data)
		sums[name] = hex.EncodeToString(sum[:])
	}
	input := toolObject(M{"file_id": M{"type": "string", "format": "uuid"}, "title": M{"type": "string", "maxLength": 500}}, "file_id")
	tool := M{"id": "show_png", "name": "Показать сохранённое PNG в чате", "version": 1,
		"description":  "Показывает уже сохранённый PNG-артефакт в текущем чате без повторного рендеринга XML или Mermaid.",
		"instructions": "Принимает file_id настоящего PNG до 4 МиБ из результата экспорта. Не принимает XML. Передаёт исходные PNG-байты в штатный preview_format pages; ядро сохраняет предпросмотр текущего запроса. Успех: status rendered и preview_id. Неверный формат отклоняется до показа. После успеха заверши показ.",
		"input_schema": input, "output_schema": toolObject(M{}), "side_effects": true, "idempotent": true, "requires_permission": "none", "preview_format": "pages"}
	manifest := M{"id": "lab_png_preview", "label": "LAB saved PNG preview", "version": "0.0.1", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "plugin.cjs", "icon": "icon.png", "kind": "tools", "source_mode": "on_demand", "file_transport": "binary", "permissions": []string{pluginWorkflowExecute}, "tools": []M{tool}, "sha256": sums}
	files["manifest.json"] = workflowJSON(manifest)
	var packed bytes.Buffer
	z := zip.NewWriter(&packed)
	for name, data := range files {
		f := must(z.Create(name))
		_, err := f.Write(data)
		check(err)
	}
	check(z.Close())
	return packed.Bytes()
}

func artifactLLM(t *testing.T, cfg M, directory, name, prompt string, input any, schema M) (string, M) {
	t.Helper()
	payload := M{"model": cfg["model"], "messages": []M{{"role": "system", "content": prompt}, {"role": "user", "content": string(workflowJSON(input))}}, "stream": true, "stream_options": M{"include_usage": true}, "temperature": 0, "chat_template_kwargs": M{"enable_thinking": true}}
	if schema != nil {
		payload["response_format"] = M{"type": "json_schema", "json_schema": M{"name": "artifact_plan", "schema": grammarPropertyOrder(ollamaGrammarSchema(workflowJSON(schema)))}}
	}
	check(os.WriteFile(filepath.Join(directory, name+"-request.json"), workflowJSON(payload), 0600))
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	request := must(http.NewRequestWithContext(ctx, "POST", openAIBaseURL(strings.TrimRight(str(cfg, "base_url"), "/"))+"/chat/completions", bytes.NewReader(workflowJSON(payload))))
	request.Header.Set("Content-Type", "application/json")
	if key := str(cfg, "api_key"); key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	started := time.Now()
	response := must(http.DefaultClient.Do(request))
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatalf("LLM HTTP %d", response.StatusCode)
	}
	f := must(os.OpenFile(filepath.Join(directory, name+"-response.sse"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600))
	defer f.Close()
	scanner := bufio.NewScanner(io.TeeReader(response.Body, f))
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	var content strings.Builder
	metric := M{"name": name, "http_status": response.StatusCode}
	complete := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if line == "[DONE]" {
			complete = true
			break
		}
		var event M
		check(json.Unmarshal([]byte(line), &event))
		if event["error"] != nil {
			t.Fatal("LLM stream error")
		}
		if len(obj(event, "usage")) > 0 {
			metric["usage"] = event["usage"]
		}
		for _, choice := range workflowRecords(event["choices"]) {
			content.WriteString(str(obj(choice, "delta"), "content"))
		}
		if content.Len() > 256<<10 {
			t.Fatal("LLM artifact exceeds prototype limit")
		}
	}
	if scanner.Err() != nil || !complete {
		t.Fatal("LLM stream incomplete", scanner.Err())
	}
	metric["seconds"] = time.Since(started).Seconds()
	metric["output_bytes"] = content.Len()
	check(os.WriteFile(filepath.Join(directory, name+"-output.txt"), []byte(content.String()), 0600))
	t.Logf("LLM %s %.1fs %d bytes", name, time.Since(started).Seconds(), content.Len())
	return content.String(), metric
}

func artifactPlanSchema() M {
	step := toolObject(M{"kind": M{"type": "string", "enum": []string{"llm", "tool"}}, "goal": M{"type": "string"}, "input": M{"type": "string", "enum": []string{"mermaid", "drawio_xml", "png"}, "description": "Тип входа, не ID файла."}, "output": M{"type": "string", "enum": []string{"drawio_xml", "png", "chat_preview"}, "description": "Тип выхода, не ID файла."}}, "kind", "goal", "input", "output")
	return toolObject(M{"steps": M{"type": "array", "minItems": 1, "maxItems": 4, "items": step}}, "steps")
}

// Identity belongs to the coordinator, not content generation. Called only
// after validating the exact model response against its declared wire schema.
func artifactPlanIDs(plan M, revision int) {
	steps := workflowRecords(plan["steps"])
	for i, step := range steps {
		step["id"] = fmt.Sprintf("plan-%d-step-%d", revision, i+1)
	}
	plan["steps"] = steps
}

func artifactSave(t *testing.T, s *Server, turn M, name, media string, data []byte) M {
	t.Helper()
	var file M
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		file = q.saveToolFileMedia(M{}, M{"filename": name, "destination": "temporary"}, data, nil, true, media)
		stored := q.one("SELECT * FROM plugin_files WHERE id=$1", file["id"])
		if !bytes.Equal(q.pluginFileReadBytes(stored), data) {
			t.Fatal("artifact bytes changed")
		}
	})
	return file
}

func artifactRun(t *testing.T, s *Server, turn M, tool string, args M, wantFailure bool) M {
	t.Helper()
	run := previewRun(t, s, turn, tool, args)
	if !wantFailure {
		return waitEditorTestRun(t, s, run)
	}
	var failure M
	for start := time.Now(); time.Since(start) < time.Minute; {
		s.drainWorkflow(t.Context(), run)
		policyJob(t, s, func(q *request) {
			failure = q.wfOne("SELECT state,error FROM wf_runs WHERE id=$1", run)
			failure["step_errors"] = q.wfRows("SELECT id,state,error FROM wf_steps WHERE run_id=$1 AND error<>'' ORDER BY created_at", run)
		})
		if failure["state"] == "FAILED" {
			return failure
		}
		if failure["state"] == "COMPLETED" {
			t.Fatal("negative probe unexpectedly succeeded")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("negative probe did not terminate")
	return nil
}

// Binding is deliberately a lab sidecar, not a claimed general inference from
// today's file_id:string schemas. Semantic ranking is real; adapters are explicit.
func artifactFind(t *testing.T, s *Server, goal, input, output string) M {
	t.Helper()
	var selected, search M
	policyJob(t, s, func(q *request) {
		search = q.searchTools(goal, 12)
		if search["mode"] != "hybrid" {
			t.Fatal("semantic search requires a complete real embedding index", search["mode"])
		}
		bindings := map[string][2]string{"drawio:export_png": {"drawio_xml", "png"}, "drawio:layout_drawio": {"drawio_xml", "drawio_xml"}, "lab_png_preview:show_png": {"png", "chat_preview"}}
		for _, candidate := range workflowRecords(search["items"]) {
			binding, known := bindings[str(candidate, "id")]
			if known && binding == [2]string{input, output} {
				selected = candidate
				break
			}
		}
	})
	journeyArtifact(t, "search-"+input+"-"+output, M{"goal": goal, "result": search, "selected": selected, "binding_scope": "explicit lab sidecar"})
	if selected == nil {
		t.Fatal("no compatible candidate found by semantic search")
	}
	t.Logf("SEMANTIC %s -> %s: %s", input, output, selected["id"])
	return selected
}

// Continue the persisted XML checkpoint after a human visual rejection. No
// first-turn regeneration or new LLM-generated XML is permitted in this replay.
func TestLiveLLMArtifactXMLLayoutRepair(t *testing.T) {
	checkpoint := os.Getenv("LLM_ARTIFACT_REPLAY_DIR")
	if checkpoint == "" {
		t.Fatal("set LLM_ARTIFACT_REPLAY_DIR to a saved artifact-pipeline directory")
	}
	original := must(os.ReadFile(filepath.Join(checkpoint, "architecture.drawio")))
	started := time.Now()
	s := livePackageServer(t, "drawio")
	uploadSourcePluginPackage(t, s, artifactPNGPackage(t), 201)
	directory := filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "artifact-layout-repair")
	check(os.MkdirAll(directory, 0700))
	journal := &chainHistoryProjection{directory: directory, generation: 1}
	summary := M{"success": false, "source_checkpoint": checkpoint, "new_architecture_generation_calls": 0}
	defer func() {
		summary["success"] = !t.Failed()
		summary["seconds"] = time.Since(started).Seconds()
		journeyArtifact(t, "artifact-layout-repair-summary", summary)
	}()
	var cfg M
	policyJob(t, s, func(q *request) {
		cfg = workflowClone(q.llmRoute("chat_program_plan"))
		profile, err := ragCurrentProfile(q.ragContext())
		if err != nil {
			t.Fatal(err)
		}
		items := q.toolCatalog()
		_, missing := q.toolEmbeddingIndex(q.ragContext(), profile, items, len(items))
		if missing != 0 {
			t.Fatal("semantic index incomplete", missing)
		}
	})
	turn := chatContextFixture(t, s, "", "Исправь наложения подписей в сохранённой C4-диаграмме и покажи результат. Содержание сохрани.", false)
	source := artifactSave(t, s, turn, "original.drawio", "application/vnd.jgraph.mxfile", original)
	artifactID, originalFileID := source["id"], source["id"]
	journal.appendEvent("artifact.imported", M{"artifact_id": artifactID, "revision": 1, "file": source, "source_checkpoint": checkpoint})
	// Continue the existing artifact: add only the missing C4 classification.
	// The original snapshot stays available; layout updates the same logical ID.
	metadataText := ""
	repairMetrics := []M{}
	if path := os.Getenv("LLM_ARTIFACT_CLASSIFIED_FILE"); path != "" {
		metadataText = string(must(os.ReadFile(path)))
		summary["classification_checkpoint"] = path
	} else {
		value, metric := artifactLLM(t, cfg, directory, "00-c4-metadata", `Исправь только C4-метаданные сохранённого XML. Верни полный raw XML mxfile без markdown/JSON. Сохрани все ID, вершины, связи, value, style и geometry без изменения. На двух mxCell людей добавь атрибуты c4Type="Person" и c1Side="top". На mxCell «Учебный магазин» добавь c4Type="Software System" и c1Side="center". На пяти внешних системах добавь c4Type="ExternalSystem" и c1Side="left". Метаданные нужны layout_drawio для классификации. Не создавай новые элементы, не меняй связи и подписи, не выполняй раскладку сам.`, M{"artifact": source, "xml": string(original)}, nil)
		metadataText = value
		repairMetrics = append(repairMetrics, metric)
	}
	source = artifactSave(t, s, turn, "classified.drawio", "application/vnd.jgraph.mxfile", []byte(metadataText))
	journal.appendEvent("artifact.updated", M{"artifact_id": artifactID, "revision": 2, "file": source, "previous_revision": 1, "reason": "missing C4 classification"})
	check(os.WriteFile(filepath.Join(directory, "classified.drawio"), []byte(metadataText), 0600))
	text, metric := artifactLLM(t, cfg, directory, "01-replan", `Перепланируй продолжение после визуального отказа. Исходный XML сохранён и содержит правильные восемь узлов и девять связей, но подписи пересекаются с узлами и друг с другом. Новая генерация XML не нужна. Ровно три tool-шага: найти инструмент автораскладки C4 (drawio_xml -> drawio_xml), отрендерить сохранённый исправленный XML (drawio_xml -> png), показать сохранённый PNG (png -> chat_preview). goal — смысловой поисковый запрос без tool_id. Только JSON.`, M{"source": source, "failure": "Visual review: edge labels overlap nodes and one another; content graph is correct."}, artifactPlanSchema())
	repairMetrics = append(repairMetrics, metric)
	summary["llm_calls"] = repairMetrics
	var plan M
	check(json.Unmarshal([]byte(text), &plan))
	if problem := workflowSchemaProblem(artifactPlanSchema(), plan); problem != "" {
		t.Fatal(problem)
	}
	artifactPlanIDs(plan, 1)
	steps := workflowRecords(plan["steps"])
	if len(steps) != 3 {
		t.Fatal("bad repair plan")
	}
	pairs := [][2]string{{"drawio_xml", "drawio_xml"}, {"drawio_xml", "png"}, {"png", "chat_preview"}}
	ids := map[string]bool{}
	for i, step := range steps {
		if ids[str(step, "id")] {
			t.Fatal("duplicate repair step ID", plan)
		}
		ids[str(step, "id")] = true
		if step["kind"] != "tool" || step["input"] != pairs[i][0] || step["output"] != pairs[i][1] {
			t.Fatal("repair plan has incompatible type bindings", plan)
		}
	}
	journal.appendEvent("plan.revised", M{"plan": plan, "source": source["id"]})
	layout := artifactFind(t, s, str(steps[0], "goal"), "drawio_xml", "drawio_xml")
	// Explicit fixture binding, including focus ID from this saved graph.
	center := ""
	decoder := xml.NewDecoder(bytes.NewReader(original))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "mxCell" {
			attrs := map[string]string{}
			for _, a := range start.Attr {
				attrs[a.Name.Local] = a.Value
			}
			if attrs["vertex"] == "1" && strings.Contains(attrs["value"], "Учебный магазин") {
				center = attrs["id"]
			}
		}
	}
	if center == "" {
		t.Fatal("missing C4 focus")
	}
	laid := artifactRun(t, s, turn, str(layout, "id"), M{"file_id": source["id"], "filename": "layout.drawio", "page": 0, "layout_options": M{"algorithm": "c1", "center": center, "system": center, "minGap": 250, "vgap": 100}}, false)
	reports := workflowRecords(laid["reports"])
	if len(reports) != 1 || num(reports[0], "persons") != 2 || num(reports[0], "left") != 5 {
		t.Fatal("C4 classification did not reach layout", reports)
	}
	journal.appendEvent("artifact.updated", M{"kind": "drawio_xml", "artifact_id": artifactID, "revision": 3, "previous_revision": 2, "file": laid})
	summary["xml_artifact"] = M{"id": artifactID, "revision": 3, "current_file_id": laid["id"], "original_file_id": originalFileID}
	summary["layout_result"] = laid
	policyJob(t, s, func(q *request) {
		data := q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", laid["id"]))
		check(os.WriteFile(filepath.Join(directory, "layout.drawio"), data, 0600))
		if !bytes.Equal(q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", originalFileID)), original) {
			t.Fatal("source was overwritten")
		}
	})
	render := artifactFind(t, s, str(steps[1], "goal"), "drawio_xml", "png")
	png := artifactRun(t, s, turn, str(render, "id"), M{"file_id": laid["id"], "filename": "layout.png", "page": 0, "width": 1600}, false)
	journal.appendEvent("artifact.saved", M{"kind": "png", "file": png, "derived_from": laid["id"]})
	summary["png_file"] = png
	var data []byte
	policyJob(t, s, func(q *request) {
		data = q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", png["id"]))
		if !validPreviewPNG(data) {
			t.Fatal("invalid PNG")
		}
		check(os.WriteFile(filepath.Join(directory, "layout.png"), data, 0600))
	})
	show := artifactFind(t, s, str(steps[2], "goal"), "png", "chat_preview")
	failure := artifactRun(t, s, turn, str(show, "id"), M{"file_id": source["id"]}, true)
	if !strings.Contains(string(workflowJSON(failure)), "Expected a saved PNG") {
		t.Fatal("wrong cause of injected show failure", failure)
	}
	journal.appendEvent("step.failed", M{"failure": failure, "fault_injection": "XML bound to PNG input", "attempted_arguments": M{"file_id": source["id"]}})
	retryText, retryMetric := artifactLLM(t, cfg, directory, "02-show-replan", `Перепланируй оставшуюся работу по фактическому отказу инструмента. XML, раскладка и PNG уже сохранены и проверены; повторять их не нужно. Незавершён только показ. Верни один tool-шаг input=png output=chat_preview и смысловую goal для поиска инструмента. Только JSON.`, M{"failure": failure, "attempted_file": source, "valid_png_artifact": png}, artifactPlanSchema())
	repairMetrics = append(repairMetrics, retryMetric)
	summary["llm_calls"] = repairMetrics
	var retryPlan M
	check(json.Unmarshal([]byte(retryText), &retryPlan))
	if problem := workflowSchemaProblem(artifactPlanSchema(), retryPlan); problem != "" {
		t.Fatal(problem)
	}
	artifactPlanIDs(retryPlan, 2)
	retrySteps := workflowRecords(retryPlan["steps"])
	if len(retrySteps) != 1 || retrySteps[0]["kind"] != "tool" || retrySteps[0]["input"] != "png" || retrySteps[0]["output"] != "chat_preview" {
		t.Fatal("show retry lost saved artifacts", retryPlan)
	}
	journal.appendEvent("plan.revised", M{"plan": retryPlan, "reuse_xml_artifact": artifactID, "reuse_xml_revision": 3, "reuse_png": png["id"]})
	show = artifactFind(t, s, str(retrySteps[0], "goal"), "png", "chat_preview")
	shown := artifactRun(t, s, turn, str(show, "id"), M{"file_id": png["id"], "title": "C4 после раскладки"}, false)
	policyJob(t, s, func(q *request) {
		pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.id=$1 AND v.request_id=$2 AND v.session_id=$3", shown["preview_id"], turn["id"], turn["session_id"])
		if len(pages) != 1 || !bytes.Equal(q.pluginFileReadBytes(pages[0]), data) {
			t.Fatal("wrong repair preview")
		}
	})
	inspection := artifactRun(t, s, turn, "drawio:inspect_drawio", M{"file_id": laid["id"]}, false)
	var graph M
	check(json.Unmarshal([]byte(str(inspection, "text")), &graph))
	if problem := chainGraphProblem(graph); problem != "" {
		t.Fatal(problem)
	}
	journeyArtifact(t, "artifact-layout-repair-graph", graph)
	journal.appendEvent("preview.attached", M{"preview": shown, "xml": laid["id"], "png": png["id"]})
	summary["preview"] = shown
	summary["graph_valid"] = true
}

func TestLiveLLMArtifactXMLPipeline(t *testing.T) {
	started := time.Now()
	s := livePackageServer(t, "drawio")
	uploadSourcePluginPackage(t, s, artifactPNGPackage(t), 201)
	directory := filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "artifact-pipeline")
	check(os.MkdirAll(directory, 0700))
	journal := &chainHistoryProjection{directory: directory, generation: 1}
	event := func(kind string, value M) { journal.appendEvent(kind, value) }
	metrics := []M{}
	summary := M{"success": false, "scope": "experimental artifact orchestrator; real model, embeddings, packaged tools, renderer and chat preview; existing chat agent unchanged"}
	defer func() {
		summary["success"] = !t.Failed()
		summary["seconds"] = time.Since(started).Seconds()
		summary["llm_calls"] = metrics
		summary["journal_events"] = len(journal.journal)
		journeyArtifact(t, "artifact-pipeline-summary", summary)
	}()
	var cfg M
	policyJob(t, s, func(q *request) {
		cfg = workflowClone(q.llmRoute("chat_program_plan"))
		profile, err := ragCurrentProfile(q.ragContext())
		if err != nil {
			t.Fatal(err)
		}
		items := q.toolCatalog()
		t.Logf("Indexing %d real tool contracts", len(items))
		_, missing := q.toolEmbeddingIndex(q.ragContext(), profile, items, len(items))
		if missing != 0 {
			t.Fatal("semantic index incomplete", missing)
		}
		summary["embedding_profile"] = profile
		summary["indexed_tools"] = len(items)
	})
	session := journeySession(t, s)
	first := chatContextFixture(t, s, session, chainFirstQuery, false)
	source, metric := artifactLLM(t, cfg, directory, "01-mermaid", "Верни только raw Mermaid C4Context по поручению. Без markdown-ограждений, JSON, комментариев или пояснений. Сохрани все указанные элементы, направления, подписи и протоколы.", M{"user_request": chainFirstQuery}, nil)
	metrics = append(metrics, metric)
	mermaid := artifactSave(t, s, first, "source.mmd", "text/vnd.mermaid", []byte(source))
	event("artifact.saved", M{"kind": "mermaid", "file": mermaid})
	check(os.WriteFile(filepath.Join(directory, "source.mmd"), []byte(source), 0600))
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer=$2 WHERE id=$1", first["id"], "```mermaid\n"+source+"\n```")
	turn := chatContextFixture(t, s, session, chainSecondQuery, false)
	planText, metric := artifactLLM(t, cfg, directory, "02-plan", `Составь план для экспериментального исполнителя. Ровно три шага: llm создаёт raw XML draw.io из сохранённого Mermaid (input=mermaid, output=drawio_xml); tool рендерит сохранённый XML в PNG (input=drawio_xml, output=png); tool показывает сохранённый PNG в текущем чате (input=png, output=chat_preview). goal каждого tool — естественный смысловой поисковый запрос без имени инструмента или tool_id. ID шагов уникальны. Не выбирай инструменты: их найдёт система. Только JSON по схеме.`, M{"user_request": chainSecondQuery, "artifacts": []M{mermaid}}, artifactPlanSchema())
	metrics = append(metrics, metric)
	var plan M
	check(json.Unmarshal([]byte(planText), &plan))
	if problem := workflowSchemaProblem(artifactPlanSchema(), plan); problem != "" {
		t.Fatal(problem)
	}
	artifactPlanIDs(plan, 1)
	steps := workflowRecords(plan["steps"])
	if len(steps) != 3 || steps[0]["kind"] != "llm" || steps[0]["input"] != "mermaid" || steps[0]["output"] != "drawio_xml" || steps[1]["input"] != "drawio_xml" || steps[1]["output"] != "png" || steps[2]["input"] != "png" || steps[2]["output"] != "chat_preview" {
		t.Fatal("invalid pipeline plan", plan)
	}
	event("plan.created", M{"revision": 1, "plan": plan})
	xmlText, metric := artifactLLM(t, cfg, directory, "03-xml", `Верни только raw XML mxfile draw.io, без markdown, JSON и пояснений. Перенеси исходный C4Context точно: восемь вершин, девять направленных связей, все русские имена, подписи и протоколы. Не добавляй вершины заголовка/легенды. Люди тёмно-синие, система синяя, внешние системы серые. Нужна одна diagram с несжатым mxGraphModel/root, служебными mxCell 0 и 1, устойчивыми ID; vertex=1 с mxGeometry width/height/x/y, edge=1 со source/target и mxGeometry relative=1. Применяй читаемую C4 Context раскладку с достаточными отступами. XML-атрибуты экранируй; не вставляй неэкранированный HTML. Вершины минимум 210x90.`, M{"source_artifact": mermaid, "mermaid": source}, nil)
	metrics = append(metrics, metric)
	// Persist exact generation BEFORE validation, discovery or plugin execution.
	xmlFile := artifactSave(t, s, turn, "architecture.drawio", "application/vnd.jgraph.mxfile", []byte(xmlText))
	summary["xml_file"] = xmlFile
	event("artifact.saved", M{"kind": "drawio_xml", "artifact_id": xmlFile["id"], "revision": 1, "file": xmlFile, "derived_from": mermaid["id"]})
	check(os.WriteFile(filepath.Join(directory, "architecture.drawio"), []byte(xmlText), 0600))
	decoder := xml.NewDecoder(strings.NewReader(xmlText))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal("saved XML is malformed", err)
		}
	}
	renderer := artifactFind(t, s, str(steps[1], "goal"), "drawio_xml", "png")
	event("step.started", M{"step": steps[1]["id"], "tool": renderer["id"], "input": xmlFile["id"]})
	png := artifactRun(t, s, turn, str(renderer, "id"), M{"file_id": xmlFile["id"], "filename": "architecture.png", "page": 0, "width": 1600}, false)
	if png["status"] != "saved" {
		t.Fatal("renderer did not save PNG", png)
	}
	event("artifact.saved", M{"kind": "png", "file": png, "derived_from": xmlFile["id"]})
	summary["png_file"] = png
	summary["render_calls"] = 1
	var pngBytes []byte
	policyJob(t, s, func(q *request) {
		pngBytes = q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", png["id"]))
		if !validPreviewPNG(pngBytes) {
			t.Fatal("invalid saved PNG")
		}
		if num(q.one("SELECT count(*) n FROM chat_previews WHERE request_id=$1", turn["id"]), "n") != 0 {
			t.Fatal("render stage already displayed a preview")
		}
		if !bytes.Equal(q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", xmlFile["id"])), []byte(xmlText)) {
			t.Fatal("render modified raw XML artifact")
		}
	})
	check(os.WriteFile(filepath.Join(directory, "architecture.png"), pngBytes, 0600))
	show := artifactFind(t, s, str(steps[2], "goal"), "png", "chat_preview")
	// Explicit injected binding fault. The actual packaged tool must reject XML
	// as a PNG and leave both correct artifacts available to the replanner.
	failure := artifactRun(t, s, turn, str(show, "id"), M{"file_id": xmlFile["id"]}, true)
	event("step.failed", M{"step": steps[2]["id"], "tool": show["id"], "error": failure, "fault_injection": "XML bound to PNG input"})
	replanText, metric := artifactLLM(t, cfg, directory, "04-replan", `Перепланируй только незавершённую часть. XML и PNG уже успешно сохранены, их менять и повторно рендерить не требуется. Последний шаг получил неверный вход: XML вместо PNG. Верни ровно один tool-шаг input=png, output=chat_preview, goal — смысловой запрос показа готового PNG в чате. Не выбирай tool_id. Только JSON по схеме.`, M{"plan": plan, "failure": failure, "artifacts": []M{xmlFile, png}}, artifactPlanSchema())
	metrics = append(metrics, metric)
	var replan M
	check(json.Unmarshal([]byte(replanText), &replan))
	if problem := workflowSchemaProblem(artifactPlanSchema(), replan); problem != "" {
		t.Fatal(problem)
	}
	artifactPlanIDs(replan, 2)
	remaining := workflowRecords(replan["steps"])
	if len(remaining) != 1 || remaining[0]["kind"] != "tool" || remaining[0]["input"] != "png" || remaining[0]["output"] != "chat_preview" {
		t.Fatal("replan did not reuse saved artifacts", replan)
	}
	event("plan.revised", M{"revision": 2, "plan": replan, "reuse": []any{xmlFile["id"], png["id"]}})
	// Simulate loss of coordinator memory: recover inputs from hash-checked disk.
	raw := must(os.ReadFile(filepath.Join(directory, "events.jsonl")))
	var recoveredPNG M
	previous := ""
	for i, line := range bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}) {
		var e M
		check(json.Unmarshal(line, &e))
		digest := str(e, "hash")
		delete(e, "hash")
		if hash(e) != digest || str(e, "previous_hash") != previous || int(num(e, "sequence")) != i+1 {
			t.Fatal("journal integrity failure")
		}
		previous = digest
		if e["kind"] == "artifact.saved" && obj(e, "message")["kind"] == "png" {
			recoveredPNG = obj(obj(e, "message"), "file")
		}
	}
	if recoveredPNG["id"] != png["id"] {
		t.Fatal("lost PNG after reload")
	}
	summary["durable_checkpoint_recovered"] = true
	show = artifactFind(t, s, str(remaining[0], "goal"), "png", "chat_preview")
	shown := artifactRun(t, s, turn, str(show, "id"), M{"file_id": recoveredPNG["id"], "title": "Учебная архитектура e-commerce"}, false)
	if shown["status"] != "rendered" || !validUUID(str(shown, "preview_id")) {
		t.Fatal("no confirmed preview", shown)
	}
	event("preview.attached", M{"request_id": turn["id"], "preview": shown, "source_xml": xmlFile["id"], "png": png["id"]})
	policyJob(t, s, func(q *request) {
		pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.id=$1 AND v.request_id=$2 AND v.session_id=$3", shown["preview_id"], turn["id"], session)
		if len(pages) != 1 || !bytes.Equal(q.pluginFileReadBytes(pages[0]), pngBytes) {
			t.Fatal("shown bytes differ from saved PNG")
		}
	})
	inspection := artifactRun(t, s, turn, "drawio:inspect_drawio", M{"file_id": xmlFile["id"]}, false)
	var graph M
	check(json.Unmarshal([]byte(str(inspection, "text")), &graph))
	if problem := chainGraphProblem(graph); problem != "" {
		t.Fatal(problem)
	}
	journeyArtifact(t, "artifact-pipeline-graph", graph)
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer=$2 WHERE id=$1", turn["id"], "Диаграмма draw.io сохранена и показана в чате.")
	summary["preview"] = shown
	summary["show_failure_recovered"] = true
	summary["graph_valid"] = true
	summary["generation_calls"] = 2
	summary["planning_calls"] = 2
	t.Logf("ARTIFACT PIPELINE completed %.1fs, LLM calls=%d, render=1, saved PNG reused after real rejection", time.Since(started).Seconds(), len(metrics))
}
