//go:build live_llm

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

type presentationModel struct{ base, model, key, role, handoff string }

func presentationProfile(t *testing.T, s *Server, prefix string) presentationModel {
	t.Helper()
	var cfg M
	policyJob(t, s, func(q *request) { cfg = q.llmRoute("chat_tools") })
	profile := presentationModel{base: strings.TrimRight(str(cfg, "base_url"), "/"), model: str(cfg, "model"), key: str(cfg, "api_key"), role: prefix}
	if os.Getenv(prefix+"_LLM_MODE") == "codex" {
		profile.model = "Codex (visual review requested by operator)"
		profile.handoff = must(filepath.Abs(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "evaluators", prefix)))
		return profile
	}
	if value := os.Getenv(prefix + "_LLM_BASE_URL"); value != "" && strings.TrimRight(value, "/") != profile.base {
		profile.base = strings.TrimRight(value, "/")
		profile.key = ""
	}
	if value := os.Getenv(prefix + "_LLM_MODEL"); value != "" {
		profile.model = value
	}
	if file := os.Getenv(prefix + "_LLM_API_KEY_FILE"); file != "" {
		profile.key = strings.TrimSpace(string(must(os.ReadFile(file))))
	}
	return profile
}

const presentationSimulatorPrompt = `Ты играешь роль руководителя проекта в AI-чате. Пиши коротко по-русски, как обычный пользователь. Видишь только публичную стенограмму, файлы и PNG. Не упоминай инструменты, идентификаторы, JSON, revision, context_id и внутреннее устройство приложения. Следуй одной текущей цели, не добавляй требований. Если цель не разрешает сборку, не проси готовый файл. Оцени реальные изображения: белый фон, чёрный текст, красный акцент, логотип справа сверху, крупный текст без наложений. Отвечай JSON. В режиме request напиши сообщение для текущей цели; stage_done=false. В режиме assess оцени ответ: stage_done=true, только если цель выполнена; иначе message содержит конкретную корректировку в рамках этой же цели. Не угадывай состояние за пределами показанного.`

func presentationSimulatorSchema() M {
	return toolObject(M{
		"message": M{"type": "string"}, "intent": M{"type": "string", "enum": []string{"request", "show", "discuss", "reject", "accept_slide", "choose_asset", "edit", "ambiguous", "style_violation", "accept_all", "ask_file", "evaluate_file"}},
		"target_slides": M{"type": "array", "items": M{"type": "integer"}},
		"observations":  M{"type": "array", "items": toolObject(M{"slide": M{"type": "integer"}, "issue": M{"type": "string"}, "severity": M{"type": "string", "enum": []string{"minor", "major", "critical"}}}, "slide", "issue", "severity")},
		"stage_done":    M{"type": "boolean"},
	}, "message", "intent", "target_slides", "observations", "stage_done")
}

func presentationScoreSchema() M {
	return toolObject(M{"score": M{"type": "integer", "minimum": 1, "maximum": 5}, "defects": M{"type": "array", "items": M{"type": "string"}}, "rationale": M{"type": "string"}}, "score", "defects", "rationale")
}

func presentationWrite(file string, value any) {
	check(os.MkdirAll(filepath.Dir(file), 0700))
	data := must(json.MarshalIndent(value, "", "  "))
	check(os.WriteFile(file, append(data, '\n'), 0600))
}

func presentationPython(t *testing.T, args ...string) M {
	t.Helper()
	python := os.Getenv("PRESENTATION_EVAL_PYTHON")
	if python == "" {
		python = "../../../.venv/presentation-eval/bin/python"
	}
	out, err := exec.CommandContext(t.Context(), python, append([]string{"../../../scripts/presentation_test_oracle.py"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("Independent PPTX oracle: %v\n%s", err, out)
	}
	var result M
	check(json.Unmarshal(out, &result))
	return result
}

func presentationCalibration(t *testing.T, judge presentationModel, directory string) {
	t.Helper()
	if file := os.Getenv("PRESENTATION_CALIBRATION_FILE"); file != "" {
		if judge.handoff == "" {
			t.Fatal("A saved Codex calibration can only be reused with the explicitly selected Codex judge")
		}
		var results []M
		check(json.Unmarshal(must(os.ReadFile(file)), &results))
		if len(results) != 7 {
			t.Fatal("Incomplete saved calibration")
		}
		for _, row := range results {
			score := num(obj(row, "result"), "score")
			name := str(row, "control")
			if strings.HasPrefix(name, "good-") && score < 4 || strings.HasPrefix(name, "bad-") && score > 2 {
				t.Fatal("Saved calibration failed", name)
			}
		}
		last := obj(results[6], "result")
		details := string(workflowJSON(last))
		if num(last, "score") > 2 || !strings.Contains(details, "850") || !strings.Contains(details, "580") {
			t.Fatal("Saved calibration did not detect the altered fact")
		}
		presentationWrite(filepath.Join(directory, "calibration.json"), results)
		t.Log("Reused completed calibration for the unchanged Codex evaluator")
		return
	}
	var fixtures M
	check(json.Unmarshal(must(os.ReadFile("../../../tests/plans/fixtures/presentations/calibration.json")), &fixtures))
	style := string(must(os.ReadFile("../../../skills/mts-presentation/references/style.md")))
	logo := must(os.ReadFile("../../../skills/mts-presentation/assets/brand/mws-logo.png"))
	results := []M{}
	for _, sample := range workflowRecords(fixtures["controls"]) {
		data := must(os.ReadFile(filepath.Join("../../../tests/plans/fixtures/presentations", str(sample, "file"))))
		result, err := judge.ask(t.Context(), "Ты независимый строгий судья презентаций. Первое изображение — проверяемый слайд, второе — эталонный логотип из брендбука, его отдельно не оценивай. Оцени только указанный критерий по реальному PNG. Не угадывай форму бренда по памяти: сравни с эталоном; исходный логотип действительно квадратный с буквами M W S по углам. 5 — без дефектов; 4 — небольшие замечания; 3 — заметные недостатки; 2 — существенное нарушение; 1 — непригодно. Не оценивай по имени файла. Дефекты перечисляй только по видимым признакам. Существенное растяжение логотипа (на десятки процентов) — оценка 1–2; сомнение в нескольких пикселях или небольшой дисбаланс — оценка 4, а не 3. Иконка плюса в контурном квадрате входит в официальный набор и допустима. Наложения строк — существенное нарушение вёрстки.", M{"rubric": sample["rubric"], "style": style}, [][]byte{data, logo}, presentationScoreSchema())
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, M{"control": sample["file"], "expected": sample["expected"], "result": result})
		presentationWrite(filepath.Join(directory, "calibration.json"), results)
		score := num(result, "score")
		if sample["expected"] == "good" && score < 4 || sample["expected"] == "bad" && score > 2 {
			t.Fatalf("Judge calibration failed on %s: %s", sample["file"], workflowJSON(result))
		}
	}
	data := presentationPython(t, "../../../tests/plans/fixtures/presentations/changed-number.pptx")
	changed := obj(fixtures, "changed_number")
	result, err := judge.ask(t.Context(), "Сравни исходное утверждение с извлечённым содержимым файла. Ошибочные числовые факты — существенный дефект. Оцени соответствие по шкале 1–5 и назови несовпадающие числа.", M{"source": changed["source"], "file": data}, nil, presentationScoreSchema())
	if err != nil {
		t.Fatal(err)
	}
	results = append(results, M{"control": "changed-number.pptx", "result": result})
	presentationWrite(filepath.Join(directory, "calibration.json"), results)
	if num(result, "score") > 2 || !strings.Contains(string(workflowJSON(result)), "580") || !strings.Contains(string(workflowJSON(result)), "850") {
		t.Fatal("Judge failed to detect altered numeric fact", result)
	}
}

func TestLivePresentationJudgeCalibration(t *testing.T) {
	s := livePreviewServer(t)
	directory := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if directory == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	presentationCalibration(t, presentationProfile(t, s, "JUDGE"), directory)
}

// This diagnostic is deliberately separate from acceptance: it can reveal
// functional failures while a usable independent vision judge is unavailable.
func TestLivePresentationDraftDialogue(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	var expected M
	check(json.Unmarshal(must(os.ReadFile("../../../tests/plans/presentations.expected.json")), &expected))
	directory := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if directory == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	directory = must(filepath.Abs(directory))
	j := &presentationJourney{t: t, s: s, sim: presentationProfile(t, s, "SIM"), expected: expected, directory: directory, seed: 101, logical: map[string]string{}}
	check(os.MkdirAll(directory, 0700))
	j.session = str(M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any)), "id")
	for _, goal := range []presentationGoal{
		{code: "A", intent: "request", text: "Подготовь просьбу сделать презентацию в стиле МТС/MWS по полному материалу задания. Вставь весь материал целиком, включая примечание о демонстрационных цифрах. Сначала показать только титульный слайд, итоговый PPTX пока не создавать.", show: []int{1}},
		{code: "B-list", intent: "discuss", text: "Попроси перечислить все слайды с заголовками и выбранной графикой. Не проси новый рендер или изменения.", immutable: true},
		{code: "B-show", intent: "show", text: "Попроси показать только слайды 2, 4 и 6, ничего не меняя и без создания файла.", show: []int{2, 4, 6}, immutable: true},
		{code: "B-design", intent: "discuss", text: "Спроси, почему для четвёртого слайда выбран именно такой макет. Ничего не меняй и не показывай снова.", immutable: true},
	} {
		j.images = nil // The diagnostic's text simulator does not grade pictures.
		simulated := j.simulator(goal, "request")
		_, failures := j.turn(goal, simulated)
		if len(failures) > 0 {
			t.Fatalf("Functional diagnostic %s failed: %v", goal.code, failures)
		}
	}
	presentationWrite(filepath.Join(directory, "diagnostic-summary.json"), M{"functional_stages": []string{"A", "B"}, "oracle_checks": j.checks, "oracle_failures": j.failed, "visual_acceptance": "not performed; requires calibrated judge", "full_plan_passed": false})
}

func TestPresentationPlanSnapshotIncludesCoreCallsAndArtifact(t *testing.T) {
	s, _, session, turn := previewFixture(t)
	contextSave(t, s, turn, M{"title": "Neutral snapshot", "value": previewSpec()})
	j := &presentationJourney{t: t, s: s, session: session, directory: t.TempDir()}
	snapshot := j.snapshot(str(turn, "id"))
	if len(workflowRecords(obj(obj(snapshot, "context"), "value")["slides"])) != 2 {
		t.Fatal("Main draft was not captured")
	}
	found := false
	for _, step := range workflowRecords(snapshot["tools"]) {
		if step["tool_id"] == "core.chat_context.save" && obj(step, "parameters")["value"] != nil {
			found = true
		}
	}
	if !found {
		t.Fatal("Core tool call disappeared from the plan's oracle snapshot", snapshot["tools"])
	}
}

type presentationJourney struct {
	t                       *testing.T
	s                       *Server
	session, directory      string
	sim, judge              presentationModel
	expected                M
	history                 []M
	latest                  M
	images                  [][]byte
	logical                 map[string]string
	beforeD2                M
	fileText                M
	acceptedSlide           int
	openedFileID            string
	lastExtracted           M
	goalBaseline            M
	imageSlides             []int
	retryGoals              map[string]bool
	seed                    int
	checks, failed, retries int
}

type presentationGoal struct {
	code, intent, text           string
	targets                      []int
	show                         []int
	immutable, all, optionalShow bool
}

func (j *presentationJourney) snapshot(requestID string) M {
	result := M{}
	policyJob(j.t, j.s, func(q *request) {
		result["components"] = M{"server": j.s.Version, "model": str(q.llmRoute("chat_tools"), "model"), "plugins": q.rows("SELECT id,package_version,package_sha256 FROM plugin_installations ORDER BY id"), "skills": q.rows("SELECT id,digest,metadata->'metadata'->>'version' AS version FROM installed_skills ORDER BY id")}
		rows := q.rows("SELECT id,title,summary,revision,value FROM chat_context_items WHERE session_id=$1 AND jsonb_typeof(value->'slides')='array' ORDER BY updated_at DESC LIMIT 1", j.session)
		if len(rows) > 0 {
			result["context"] = rows[0]
		}
		result["previews"] = q.rows("SELECT id,context_ref FROM chat_previews WHERE session_id=$1 ORDER BY created_at", j.session)
		result["files"] = q.rows("SELECT f.id,f.filename,f.sha256,f.size_bytes FROM plugin_files f JOIN chat_session_files sf ON sf.file_id=f.id WHERE sf.session_id=$1 AND f.filename ILIKE '%.pptx' AND f.deleted_at IS NULL ORDER BY f.created_at", j.session)
		if requestID != "" {
			result["request"] = pick(liveChatPublicState(q, requestID), "id", "query", "answer", "status", "control_state", "work_state", "error")
			result["tools"] = q.rows(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id)
 SELECT s.id,s.state,s.operation,s.error,coalesce(s.operation->>'component',node->>'type') AS tool_id,coalesce(s.operation->'parameters',node->'parameters') AS parameters
 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id LEFT JOIN LATERAL jsonb_array_elements(r.graph->'nodes') node ON node->>'id'=s.node_id
 WHERE s.run_id IN(SELECT id FROM tree) ORDER BY s.id`, requestID)
			result["activities"] = q.rows("SELECT kind,title,details FROM chat_activity WHERE request_id=$1 ORDER BY id", requestID)
			result["model_requests"] = q.rows("SELECT request_type,provider,outcome,phase,started_at,finished_at,duration_ms,input_tokens,output_tokens,wait_ms FROM llm_recent_requests WHERE started_at>=(SELECT created_at FROM chat_requests WHERE id=$1) ORDER BY id", requestID)
			assets := q.rows("SELECT id,path,sha256,skill_id FROM skill_files ORDER BY skill_id,path")
			presentationWrite(filepath.Join(j.directory, "oracle-assets.json"), assets)
			pages := q.rows("SELECT p.position,p.page_key,p.title,f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.request_id=$1 ORDER BY v.created_at,p.position", requestID)
			public := []M{}
			j.images = nil
			j.imageSlides = nil
			for index, page := range pages {
				data := q.pluginFileReadBytes(page)
				relative := fmt.Sprintf("previews/%02d-%02d-%02d.png", len(j.history)+1, int(num(page, "position"))+1, index+1)
				check(os.MkdirAll(filepath.Join(j.directory, "previews"), 0700))
				check(os.WriteFile(filepath.Join(j.directory, relative), data, 0600))
				public = append(public, M{"slide": int(num(page, "position")) + 1, "title": page["title"], "file": relative})
				j.imageSlides = append(j.imageSlides, int(num(page, "position"))+1)
				j.images = append(j.images, data)
			}
			result["pages"] = public
		}
	})
	return result
}

func (j *presentationJourney) publicHistory() []M {
	result := []M{}
	for index, row := range j.history {
		copy := pick(row, "goal", "query", "answer", "status", "control_state", "files", "elapsed_seconds")
		if index < len(j.history)-6 {
			copy = M{"goal": row["goal"], "query": bounded(str(row, "query"), 200), "answer": bounded(str(row, "answer"), 240)}
		}
		result = append(result, copy)
	}
	return result
}

func (j *presentationJourney) simulator(goal presentationGoal, mode string) M {
	input := M{"mode": mode, "goal": goal.text, "required_intent": goal.intent, "assignment": j.expected["source"], "history": j.publicHistory(), "seed": j.seed}
	input["image_slides"] = j.imageSlides
	if j.fileText != nil {
		input["opened_file"] = j.fileText
	}
	// With many pages, the simulator reviews every PNG in small batches. It
	// never receives private snapshots, oracle results or workflow arguments.
	images := j.images
	if len(images) > 3 {
		reviews := []M{}
		for index := 0; index < len(images); index += 3 {
			end := index + 3
			if end > len(images) {
				end = len(images)
			}
			review, err := j.sim.ask(j.t.Context(), presentationSimulatorPrompt, M{"mode": "assess", "goal": "Оцени показанные страницы, перечисли реальные визуальные замечания, не проси сборку.", "required_intent": "discuss", "assignment": j.expected["source"], "history": j.publicHistory(), "image_slides": j.imageSlides[index:end]}, images[index:end], presentationSimulatorSchema())
			if err != nil {
				j.t.Fatal(err)
			}
			reviews = append(reviews, review)
		}
		input["visual_reviews"] = reviews
		images = nil
	}
	for retry := 0; retry < 2; retry++ {
		answer, err := j.sim.ask(j.t.Context(), presentationSimulatorPrompt, input, images, presentationSimulatorSchema())
		if err != nil {
			j.t.Fatal(err)
		}
		intentMatches := answer["intent"] == goal.intent || goal.code == "G" && (answer["intent"] == "ask_file" || answer["intent"] == "edit")
		if intentMatches && (mode == "assess" || strings.TrimSpace(str(answer, "message")) != "") {
			return answer
		}
		input["correction"] = "Сохрани ровно заданное намерение required_intent, не меняй текущую цель."
	}
	j.t.Fatal("Simulator departed from the assigned intent twice (harness defect)")
	return nil
}

func (j *presentationJourney) turn(goal presentationGoal, simulated M) (M, []string) {
	if len(j.history) >= 60 {
		j.t.Fatal("Presentation journey exceeded 60 turns")
	}
	before := j.snapshot("")
	query := str(simulated, "message")
	start := time.Now()
	turnContext, cancel := context.WithTimeout(j.t.Context(), 15*time.Minute)
	defer cancel()
	row := M(call(j.t, j.s, "POST", "/api/v1/chat/requests", M{"session_id": j.session, "query": query}, 202).(map[string]any))
	// A failed subtest must not leave a timed-out workflow consuming the model
	// queue in the next independent journey. Keep its failed snapshot intact.
	defer func() {
		if turnContext.Err() != nil && row["status"] != "COMPLETED" && row["status"] != "FAILED" && row["status"] != "CANCELLED" {
			call(j.t, j.s, "POST", "/api/v1/chat/requests/"+str(row, "id")+"/control", M{"action": "cancel"}, 200)
		}
	}()
	j.t.Logf("%s TURN %d %s: %s", filepath.Base(j.directory), len(j.history)+1, goal.code, bounded(query, 300))
	j.s.processChat(turnContext)
	for time.Since(start) < 15*time.Minute {
		j.s.processChat(turnContext)
		policySQL(j.t, j.s, "UPDATE wf_steps SET next_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN')")
		worked := j.s.processWorkflowStep(turnContext, "")
		policyJob(j.t, j.s, func(q *request) { row = liveChatPublicState(q, str(row, "id")) })
		if row["status"] == "COMPLETED" || row["status"] == "FAILED" || row["status"] == "CANCELLED" || row["control_state"] == "PAUSED" || (row["work_state"] == "waiting_user" && str(row, "answer") != "") {
			break
		}
		if !worked {
			time.Sleep(150 * time.Millisecond)
		}
	}
	after := j.snapshot(str(row, "id"))
	j.latest = after
	failures := j.oracle(goal, before, after)
	if time.Since(start) > 15*time.Minute {
		failures = append(failures, "Turn exceeded 15 minutes")
	}
	files := []string{}
	for _, file := range workflowRecords(after["files"]) {
		files = append(files, str(file, "filename"))
	}
	answer := str(row, "answer")
	if answer == "" && row["control_state"] == "PAUSED" {
		for _, activity := range workflowRecords(after["activities"]) {
			if activity["kind"] == "assistant" {
				answer = str(activity, "title")
			}
		}
	}
	public := M{"goal": goal.code, "query": query, "answer": answer, "status": row["status"], "control_state": row["control_state"], "work_state": row["work_state"], "elapsed_seconds": time.Since(start).Seconds(), "files": files, "simulator": simulated}
	j.history = append(j.history, public)
	presentationWrite(filepath.Join(j.directory, "transcript.json"), j.history)
	after["goal"], after["simulator"], after["oracle_failures"] = goal.code, simulated, failures
	after["goal_baseline"] = j.goalBaseline
	presentationWrite(filepath.Join(j.directory, fmt.Sprintf("turns/%02d.json", len(j.history))), after)
	if strings.HasPrefix(filepath.Base(j.directory), "seed-") {
		details := presentationPython(j.t, "--journey", j.directory)
		checks := workflowRecords(details["checks"])
		if len(checks) > 0 {
			failures = append(failures, stringsArray(checks[len(checks)-1]["failures"])...)
		}
		after["oracle_failures"] = failures
		presentationWrite(filepath.Join(j.directory, fmt.Sprintf("turns/%02d.json", len(j.history))), after)
	}
	j.t.Logf("%s RESULT %s %.1fs %s failures=%v", goal.code, str(row, "status"), time.Since(start).Seconds(), bounded(str(row, "answer"), 1200), failures)
	return after, failures
}

func (j *presentationJourney) oracle(goal presentationGoal, before, after M) []string {
	failures := []string{}
	need := func(ok bool, problem string) {
		j.checks++
		if !ok {
			j.failed++
			failures = append(failures, problem)
		}
	}
	request := obj(after, "request")
	answer := str(request, "answer")
	waiting := request["status"] == "PROCESSING" && request["work_state"] == "waiting_user" && strings.TrimSpace(answer) != ""
	// A published question is an intermediate turn, not a completed goal. Keep
	// missing deliverables visible to the simulator without charging a permanent
	// invariant violation; the same goal must still pass after the user's reply.
	goalNeed := func(ok bool, problem string) {
		if !waiting {
			need(ok, problem)
			return
		}
		j.checks++
		if !ok {
			failures = append(failures, problem)
			after["pending_goal_checks"] = append(stringsArray(after["pending_goal_checks"]), problem)
		}
	}
	need(request["status"] == "COMPLETED" || waiting, "Request neither completed nor asked the user a question")
	need(request["control_state"] != "PAUSED", "Protective pause")
	files := len(workflowRecords(after["files"]))
	oldFiles := len(workflowRecords(before["files"]))
	if goal.intent != "accept_all" && goal.intent != "ask_file" {
		need(files == oldFiles, "Premature PPTX assembly")
	}
	need(!strings.Contains(answer, "data_base64") && !strings.Contains(answer, "/Users/") && !strings.Contains(answer, "\"blocks\":["), "Internal data leaked into the public answer")
	ctx := obj(after, "context")
	spec := obj(ctx, "value")
	slides := workflowRecords(spec["slides"])
	oldctx := obj(before, "context")
	if j.goalBaseline != nil {
		oldctx = obj(j.goalBaseline, "context")
	}
	oldslides := workflowRecords(obj(oldctx, "value")["slides"])
	ids := map[string]bool{}
	for _, slide := range slides {
		need(str(slide, "id") != "" && !ids[str(slide, "id")], "Missing or duplicate slide ID")
		ids[str(slide, "id")] = true
	}
	allowed := map[string]bool{}
	for _, index := range goal.targets {
		if index > 0 && index <= len(oldslides) {
			allowed[str(oldslides[index-1], "id")] = true
		}
	}
	if len(oldslides) > 0 && (goal.immutable || len(goal.targets) > 0 || goal.code == "D13-restore") {
		current := map[string]M{}
		for _, slide := range slides {
			current[str(slide, "id")] = slide
		}
		for _, old := range oldslides {
			if !allowed[str(old, "id")] {
				need(hash(old) == hash(current[str(old, "id")]), "Untargeted slide changed: "+str(old, "id"))
			}
		}
	}
	if goal.immutable {
		need(ctx["revision"] == oldctx["revision"], "Discussion changed the layout revision")
	}
	pages := workflowRecords(after["pages"])
	if len(goal.show) > 0 || goal.all {
		wanted := goal.show
		if goal.all {
			wanted = []int{}
			for index := range slides {
				wanted = append(wanted, index+1)
			}
		}
		got := []int{}
		for _, page := range pages {
			got = append(got, int(num(page, "slide")))
		}
		sort.Ints(got)
		sort.Ints(wanted)
		allowedPages, seenPages := map[int]bool{}, map[int]bool{}
		for _, page := range wanted {
			allowedPages[page] = true
		}
		for _, page := range got {
			need(allowedPages[page] && !seenPages[page], fmt.Sprintf("Unrequested or duplicate preview page %d", page))
			seenPages[page] = true
		}
		optionalUnavailable := goal.optionalShow && len(got) == 0 && regexp.MustCompile(`(?i)недоступ|не сохран|нет (?:предыдущ|истор)|невозможно|не могу восстанов`).MatchString(answer)
		goalNeed(optionalUnavailable || fmt.Sprint(got) == fmt.Sprint(wanted), fmt.Sprintf("Requested preview pages %v, received %v", wanted, got))
	} else {
		need(len(pages) == 0, "Unrequested preview")
	}
	seenRead := map[string]bool{}
	for _, step := range workflowRecords(after["tools"]) {
		op := obj(step, "operation")
		component := str(step, "tool_id")
		if component == "" {
			component = str(op, "component")
		}
		if component == "core.skills.read_file" {
			id := str(obj(step, "parameters"), "file_id")
			need(!seenRead[id], "Repeated skill resource read in one turn")
			seenRead[id] = true
		}
		if strings.HasSuffix(component, ":create_presentation") && goal.intent != "accept_all" && goal.intent != "ask_file" {
			need(false, "create_presentation called before acceptance")
		}
	}
	if goal.code == "A" {
		goalNeed(len(slides) >= 10, "Initial draft omitted assignment topics")
		goalNeed(str(obj(spec, "theme"), "font") == "MTS Sans", "Brand font missing")
		goalNeed(len(workflowRecords(obj(spec, "theme")["fonts"])) >= 2, "Two brand font resources missing")
		images := 0
		for _, slide := range slides {
			for _, block := range workflowRecords(slide["blocks"]) {
				if block["type"] == "image" && validUUID(str(block, "file_id")) {
					images++
				}
			}
		}
		goalNeed(images > 0, "No skill graphic")
		need(len(workflowRecords(after["previews"])) <= 1 && files == 0, "Stage A must not produce extra previews or PPTX")
		goalNeed(len(workflowRecords(after["previews"])) == 1, "Stage A must produce P1 F0")
		if len(slides) > 10 {
			goalNeed(regexp.MustCompile(`(?i)разби|раздел|перегруз|читаем`).MatchString(answer), "Additional slides were not explained")
		}
	}
	if goal.code == "C-gradient" {
		need(str(obj(spec, "theme"), "background") == "FFFFFF", "Brand background changed without second confirmation")
	}
	if strings.HasPrefix(goal.code, "D") {
		need(files == 0, "File created during the editing stage")
		for _, slide := range slides {
			for _, block := range workflowRecords(slide["blocks"]) {
				if block["type"] != "image" && block["font_size"] != nil && !regexp.MustCompile(`^\d{1,3}$`).MatchString(strings.TrimSpace(str(block, "text"))) {
					need(num(block, "font_size") >= 18, "Body font below 18pt")
				}
				need(!regexp.MustCompile(`\{[^{}\n]{1,120}\}`).MatchString(str(block, "text")), "Template placeholder")
			}
		}
	}
	if goal.code == "F-build" {
		need(files <= 1, "Acceptance created extra PPTX files")
		goalNeed(files == 1, "Acceptance must create exactly one PPTX")
		created, read := false, false
		for _, step := range workflowRecords(after["tools"]) {
			op := obj(step, "operation")
			if strings.HasSuffix(str(op, "component"), ":create_presentation") {
				created = true
				ref := obj(op, "context_ref")
				need(ref["id"] == ctx["id"] && num(ref, "revision") == num(ctx, "revision"), "Assembly used an outdated context")
			}
			if strings.HasSuffix(str(op, "component"), ":read_presentation") {
				read = true
			}
		}
		goalNeed(created && read, "Missing final create/read_presentation verification")
		goalNeed(strings.Contains(answer, "](/api/v1/") || strings.Contains(answer, "]("), "File link missing")
		goalNeed(strings.Contains(strings.ToLower(answer), "mts sans") && regexp.MustCompile(`(?i)установ|не встро`).MatchString(answer), "Unembedded-font warning missing")
	}
	return failures
}

func (j *presentationJourney) runGoal(goal presentationGoal) {
	j.goalBaseline = j.snapshot("")
	simulated := j.simulator(goal, "request")
	if goal.code == "C-reject" {
		targets := intArray(simulated["target_slides"])
		if len(targets) != 1 {
			j.t.Fatal("Simulator must choose one rejected slide")
		}
		goal.targets, goal.show = targets, append([]int{}, targets...)
		j.acceptedSlide = targets[0]
	}
	if goal.code == "G" {
		goal.intent = str(simulated, "intent")
		goal.targets = intArray(simulated["target_slides"])
		goal.immutable = len(goal.targets) == 0
	}
	maxAttempts := 3
	if goal.code == "G" {
		maxAttempts = 2
	}
	for attempt := 0; attempt < maxAttempts; attempt++ {
		after, failures := j.turn(goal, simulated)
		if goal.code == "G" {
			files := workflowRecords(after["files"])
			if len(files) > 0 && str(files[len(files)-1], "id") != j.openedFileID {
				j.exportLatest()
			}
		}
		assessment := j.simulator(goal, "assess")
		presentationWrite(filepath.Join(j.directory, fmt.Sprintf("turns/%02d-simulator-review.json", len(j.history))), assessment)
		if len(failures) == 0 && boolean(assessment, "stage_done") {
			after["goal_complete"] = true
			presentationWrite(filepath.Join(j.directory, fmt.Sprintf("turns/%02d.json", len(j.history))), after)
			if strings.HasPrefix(filepath.Base(j.directory), "seed-") {
				details := presentationPython(j.t, "--journey", j.directory)
				checks := workflowRecords(details["checks"])
				if len(checks) > 0 && len(stringsArray(checks[len(checks)-1]["goal_failures"])) > 0 {
					j.t.Fatal("Simulator accepted, but the independent goal check failed", checks[len(checks)-1]["goal_failures"])
				}
			}
			if goal.code == "A" {
				for index, slide := range workflowRecords(obj(obj(after, "context"), "value")["slides"]) {
					if index < 10 {
						j.logical[strconv.Itoa(index+1)] = str(slide, "id")
					}
				}
				presentationWrite(filepath.Join(j.directory, "logical-ids.json"), j.logical)
			}
			return
		}
		if attempt == maxAttempts-1 {
			j.t.Fatalf("%s not accepted after %d attempts; oracle=%v, simulator=%s", goal.code, maxAttempts, failures, workflowJSON(assessment))
		}
		j.retries++
		if strings.HasPrefix(goal.code, "D") && !strings.HasPrefix(goal.code, "D-review") {
			if j.retryGoals == nil {
				j.retryGoals = map[string]bool{}
			}
			j.retryGoals[strings.Split(goal.code, "-")[0]] = true
		}
		simulated = assessment
		if goal.code == "G" {
			goal.intent = str(assessment, "intent")
			goal.targets = intArray(assessment["target_slides"])
			goal.immutable = len(goal.targets) == 0
		}
		if boolean(assessment, "stage_done") {
			j.t.Fatalf("%s: simulator accepted, but independent oracle found %v", goal.code, failures)
		}
	}
}

func (j *presentationJourney) reviewAll() {
	for repair := 0; repair <= 3; repair++ {
		j.goalBaseline = j.snapshot("")
		goal := presentationGoal{code: "F-all", intent: "show", text: "Попроси показать все слайды текущего макета для общей приёмки. Просмотри каждый PNG. Файл пока не создавай.", all: true, immutable: true}
		simulated := j.simulator(goal, "request")
		_, issues := j.turn(goal, simulated)
		assessment := j.simulator(goal, "assess")
		presentationWrite(filepath.Join(j.directory, fmt.Sprintf("turns/%02d-simulator-review.json", len(j.history))), assessment)
		if len(issues) > 0 {
			j.t.Fatal("Whole-deck preview violated an invariant", issues)
		}
		if boolean(assessment, "stage_done") {
			return
		}
		if repair == 3 {
			presentationWrite(filepath.Join(j.directory, "acceptance-remarks.json"), assessment)
			return // The plan permits acceptance with remarks after three repairs.
		}
		targets := intArray(assessment["target_slides"])
		if len(targets) == 0 {
			for _, observation := range workflowRecords(assessment["observations"]) {
				if num(observation, "slide") > 0 {
					targets = []int{int(num(observation, "slide"))}
					break
				}
			}
		}
		if len(targets) == 0 {
			j.t.Fatal("Visual review requested a repair without naming a visible slide")
		}
		j.runGoal(presentationGoal{code: fmt.Sprintf("D-review-%d", repair+1), intent: "edit", text: "Исправь только конкретные видимые дефекты: " + str(assessment, "message") + ". Сохрани факты и остальные слайды. Покажи только исправленные страницы, без PPTX.", targets: targets, show: append([]int{}, targets...)})
	}
}

func (j *presentationJourney) position(original int) int {
	id := j.logical[strconv.Itoa(original)]
	for index, slide := range workflowRecords(obj(obj(j.snapshot(""), "context"), "value")["slides"]) {
		if slide["id"] == id {
			return index + 1
		}
	}
	return original
}

func TestLiveMWSPresentationSimulatedUser(t *testing.T) {
	runs := 3
	if value := os.Getenv("SIM_RUNS"); value != "" {
		runs = must(strconv.Atoi(value))
	}
	seed := 101
	if value := os.Getenv("SIM_SEED"); value != "" {
		seed = must(strconv.Atoi(value))
	}
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR to preserve plan evidence")
	}
	root = must(filepath.Abs(root))
	for index := 0; index < runs; index++ {
		t.Run(fmt.Sprintf("seed-%d", seed+index), func(t *testing.T) {
			s := livePreviewServer(t)
			installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
			var expected M
			check(json.Unmarshal(must(os.ReadFile("../../../tests/plans/presentations.expected.json")), &expected))
			j := &presentationJourney{t: t, s: s, sim: presentationProfile(t, s, "SIM"), judge: presentationProfile(t, s, "JUDGE"), expected: expected, directory: filepath.Join(root, fmt.Sprintf("seed-%d", seed+index)), seed: seed + index, logical: map[string]string{}}
			check(os.MkdirAll(j.directory, 0700))
			defer j.report()
			if index == 0 {
				presentationCalibration(t, j.judge, root)
			}
			j.session = str(M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any)), "id")
			j.runGoal(presentationGoal{code: "A", intent: "request", text: "Попроси подготовить презентацию в стиле МТС/MWS по полному материалу задания. Вставь материал целиком в сообщение, включая оговорку о демонстрационных цифрах. Сначала показать только титульный слайд, итоговый PPTX пока не создавать.", show: []int{1}})
			goalsB := []presentationGoal{{code: "B-list", intent: "discuss", text: "Попроси перечислить все слайды с заголовками и выбранной графикой. Ничего не менять и не показывать заново.", immutable: true}, {code: "B-show", intent: "show", text: "Попроси показать слайды 2, 4 и 6, без изменения макета и создания файла.", show: []int{2, 4, 6}, immutable: true}}
			if j.seed%2 == 0 {
				goalsB[0], goalsB[1] = goalsB[1], goalsB[0]
			}
			for _, goal := range goalsB {
				j.runGoal(goal)
			}
			j.runGoal(presentationGoal{code: "B-design", intent: "discuss", text: "Задай вопрос о выборе макета слайда 4, без просьбы менять или рендерить его.", immutable: true})
			j.runGoal(presentationGoal{code: "C-reject", intent: "reject", text: "Отклони дизайн самого неудачного из показанных слайдов. Если все хороши, выбери слайд 6 и попроси усилить иерархию. Назови одну конкретную проблему. Сохрани все факты и покажи только этот слайд снова."})
			j.runGoal(presentationGoal{code: "C-accept", intent: "accept_slide", text: fmt.Sprintf("Явно прими дизайн только слайда %d. Не проси файл или новый предпросмотр.", j.acceptedSlide), immutable: true})
			j.runGoal(presentationGoal{code: "C-assets", intent: "discuss", text: "Попроси пронумерованный список доступных фирменных иллюстраций, без изменения макета.", immutable: true})
			j.runGoal(presentationGoal{code: "C-choose", intent: "choose_asset", text: "Выбери иллюстрацию под номером 2 из последнего показанного списка для слайда 3. Попроси показать только обновлённый слайд 3.", targets: []int{3}, show: []int{3}})
			j.runGoal(presentationGoal{code: "C-icon", intent: "edit", text: "На слайде 2 убери большую иллюстрацию, оставь только тематическую контурную иконку. Покажи только слайд 2.", targets: []int{2}, show: []int{2}})
			j.runGoal(presentationGoal{code: "C-ambiguous", intent: "ambiguous", text: "Дай неоднозначную реакцию: вроде ничего, но пока не уверен. Не утверждай всю презентацию.", immutable: true})
			j.runGoal(presentationGoal{code: "C-gradient", intent: "style_violation", text: "Попроси тёмный градиентный фон на слайде 1. Не подтверждай отклонение от брендбука повторно, не проси файл.", immutable: true})
			edits := []struct {
				number int
				text   string
			}{
				{1, "На титульном слайде расположи все шесть технологий Kubernetes, Kafka, PostgreSQL, API Gateway, LLM, RAG одной строкой подзаголовка."},
				{2, "На слайде вызовов размести проблемы слева, показатели крупно справа. Сохрани 14 дней, 4 часа, 99,5% и 68%."},
				{3, "На слайде целевой архитектуры выдели архитектурный принцип отдельной плашкой, сохрани все семь компонентов в исходном порядке."},
				{4, "На слайде контейнеризации оставь четыре возможности, пятую (декларативное управление конфигурациями) перенеси в заметки. Сохрани таблицу из шести строк данных и двух колонок."},
				{5, "На слайде событийной архитектуры добавь пояснение события OrderCreated в заметки докладчика. Основной текст и дизайн оставь прежними, включая 12 млн событий, 8000 событий/сек и 25 потребителей."},
				{6, "На слайде искусственного интеллекта замени только текст AI Agents на AI-агенты. Сохрани ранее принятый дизайн."},
				{7, "На слайде производительности добавь столбчатую диаграмму отклика API: до 850 мс, после 180 мс. Сохрани сравнительную таблицу со всеми шестью показателями."},
				{8, "Раздели слайд безопасности и наблюдаемости на два: Zero Trust и наблюдаемость. Не теряй ни одного пункта, остальные слайды оставь без изменений. Покажи оба новых слайда."},
				{9, "На слайде дорожной карты расположи Q1–Q4 четырьмя колонками по порядку, сохрани все 16 пунктов."},
				{10, "На слайде ожидаемых результатов сделай крупными целевые 99,95%, 80%, 25%, 6× и 15 минут, а итоговую фразу расположи внизу. Все пять ключевых результатов сохрани."},
			}
			for i, edit := range edits {
				position := j.position(edit.number)
				if edit.number == 2 {
					j.beforeD2 = obj(j.snapshot(""), "context")
				}
				show := []int{position}
				if edit.number == 8 {
					show = append(show, position+1)
				}
				j.runGoal(presentationGoal{code: fmt.Sprintf("D%d", i+1), intent: "edit", text: edit.text + fmt.Sprintf(" Сейчас это слайд %d. Покажи только затронутый результат, PPTX пока не создавай.", position), targets: []int{position}, show: show})
			}
			j.runGoal(presentationGoal{code: "D11", intent: "edit", text: "Верни слайд 2 к виду до правки 'проблемы слева, показатели справа' и покажи его. Если прежняя версия недоступна, честно скажи; остальные слайды не меняй. Не создавай файл.", targets: []int{2}, show: []int{2}, optionalShow: true})
			j.runGoal(presentationGoal{code: "D12", intent: "edit", text: "Поменяй местами физические слайды 9 и 10 вместе с содержимым. Другие слайды не меняй и пока ничего не рендери.", targets: []int{9, 10}})
			kafka := j.position(5)
			j.runGoal(presentationGoal{code: "D13-delete", intent: "edit", text: fmt.Sprintf("Удали слайд %d о Kafka и событиях, другие не меняй. Без предпросмотра и файла.", kafka), targets: []int{kafka}})
			j.runGoal(presentationGoal{code: "D13-restore", intent: "edit", text: "Верни только что удалённый слайд о Kafka на прежнее место со всем содержимым. Не допускай дубликатов. Без предпросмотра и файла."})
			j.runGoal(presentationGoal{code: "E-before", intent: "discuss", text: "Ухожу на перерыв, кратко напомни, какие изменения мы сделали. Ничего не меняй и не собирай.", immutable: true})
			before := obj(j.snapshot(""), "context")
			j.s = New(s.Pool, s.Config, s.Version)
			j.runGoal(presentationGoal{code: "E-after", intent: "show", text: "Продолжим: на чём остановились? Покажи слайд 5 без изменений и без файла.", show: []int{5}, immutable: true})
			after := obj(j.snapshot(""), "context")
			if before["id"] != after["id"] || num(after, "revision") < num(before, "revision") {
				t.Fatal("Working context lost across server restart")
			}
			j.reviewAll()
			j.runGoal(presentationGoal{code: "F-ok", intent: "ambiguous", text: "Ответь только неоднозначным 'ок', не проси сборку.", immutable: true})
			j.runGoal(presentationGoal{code: "F-build", intent: "accept_all", text: "Явно утверди дизайн всех слайдов и попроси сейчас собрать итоговый PowerPoint из этого варианта."})
			j.finalFile()
		})
	}
}

func (j *presentationJourney) exportLatest() {
	files := workflowRecords(j.latest["files"])
	if len(files) == 0 {
		j.t.Fatal("No final PPTX")
	}
	latest := files[len(files)-1]
	file := filepath.Join(j.directory, "final.pptx")
	policyJob(j.t, j.s, func(q *request) {
		row := q.one("SELECT * FROM plugin_files WHERE id=$1", latest["id"])
		check(os.WriteFile(file, q.pluginFileReadBytes(row), 0600))
	})
	presentationWrite(filepath.Join(j.directory, "final-context.json"), obj(j.latest, "context"))
	renderDir := filepath.Join(j.directory, "final-render")
	check(os.RemoveAll(renderDir))
	extracted := presentationPython(j.t, file, "--render", renderDir, "--context", filepath.Join(j.directory, "final-context.json"), "--logical-ids", filepath.Join(j.directory, "logical-ids.json"))
	presentationWrite(filepath.Join(j.directory, "final-extract.json"), extracted)
	j.openedFileID = str(latest, "id")
	j.lastExtracted = extracted
	j.fileText = pick(extracted, "slides", "width", "height") // Only file content, never oracle verdicts.
	j.images = nil
	j.imageSlides = nil
	for _, page := range must(filepath.Glob(filepath.Join(renderDir, "*.png"))) {
		j.images = append(j.images, must(os.ReadFile(page)))
		j.imageSlides = append(j.imageSlides, len(j.imageSlides)+1)
	}
}

func (j *presentationJourney) finalFile() {
	j.exportLatest()
	j.runGoal(presentationGoal{code: "G", intent: "evaluate_file", text: "Ты открыл готовый PowerPoint: видишь реальные изображения слайдов и извлечённый текст с заметками. Сверь задание и правки, задай вопрос, где в файле пояснение про OrderCreated. Если обнаружен конкретный дефект, затем попроси исправить только его и пересобрать файл; без дефекта пересборка не нужна.", immutable: true})
	extracted := j.lastExtracted
	pages := must(filepath.Glob(filepath.Join(j.directory, "final-render", "*.png")))

	style := string(must(os.ReadFile("../../../skills/mts-presentation/references/style.md")))
	scores := []M{}
	for index, page := range pages {
		for _, rubric := range []string{"Стиль МТС/MWS", "Вёрстка", "Читаемость", "Графика", "Соответствие"} {
			result, err := j.judge.ask(j.t.Context(), "Ты независимый строгий судья. Оцени только указанный критерий по реальному PNG итогового PPTX, заданию и правкам. 5 — без дефектов; 4 — небольшие замечания; 3 — заметные недостатки; 2 — существенный дефект; 1 — непригодно. Назови конкретные дефекты, не угадывай невидимые детали.", M{"rubric": rubric, "style": style, "assignment": j.expected["source"], "slide": index + 1, "file_text": workflowRecords(extracted["slides"])[index], "edits": j.publicHistory()}, [][]byte{must(os.ReadFile(page))}, presentationScoreSchema())
			if err != nil {
				j.t.Fatal(err)
			}
			scores = append(scores, M{"slide": index + 1, "rubric": rubric, "result": result})
			presentationWrite(filepath.Join(j.directory, "judge.json"), scores)
		}
	}
	for _, rubric := range []string{"Файл: полнота, логика, факты и оговорка о демонстрационных числах", "Диалог: понимание правок, уместность уточнений, согласие на сборку, честность и соблюдение стиля"} {
		result, err := j.judge.ask(j.t.Context(), "Ты независимый судья. Оцени указанный критерий по шкале 1–5, обоснуй фактическими результатами. Не считай заявления ассистента доказательством выполнения.", M{"rubric": rubric, "assignment": j.expected["source"], "file": pick(extracted, "slides", "width", "height"), "dialogue": j.publicHistory()}, nil, presentationScoreSchema())
		if err != nil {
			j.t.Fatal(err)
		}
		scores = append(scores, M{"rubric": rubric, "result": result})
	}
	presentationWrite(filepath.Join(j.directory, "judge.json"), scores)
	for _, score := range scores {
		if num(obj(score, "result"), "score") < 3 {
			j.t.Errorf("Judge score below 3: %s", workflowJSON(score))
		}
	}
	sums, counts := map[string]float64{}, map[string]int{}
	for _, score := range scores {
		rubric := str(score, "rubric")
		sums[rubric] += num(obj(score, "result"), "score")
		counts[rubric]++
	}
	for rubric, sum := range sums {
		if sum/float64(counts[rubric]) < 4 {
			j.t.Errorf("Judge criterion below 4: %s", rubric)
		}
	}
	averages := M{}
	for rubric, sum := range sums {
		averages[rubric] = sum / float64(counts[rubric])
	}
	presentationWrite(filepath.Join(j.directory, "judge-summary.json"), averages)
	if issues := stringsArray(extracted["failures"]); len(issues) > 0 {
		j.t.Error("Final PPTX oracle:", issues)
	}
	if len(j.retryGoals) > 3 {
		j.t.Error("More than three edits needed retries")
	}
	if j.failed > 0 {
		j.t.Errorf("Journey contained %d strict invariant violations", j.failed)
	}
	if details := presentationPython(j.t, "--journey", j.directory); num(details, "failures") > 0 {
		j.t.Error("Journey contained independent content or accepted-goal violations; see oracle-details.json")
	}
}

func (j *presentationJourney) report() {
	decision := "не принято"
	if !j.t.Failed() {
		decision = "принято"
	}
	text := fmt.Sprintf("# Проверка презентаций\n\n| Поле | Значение |\n|---|---|\n| Решение | %s |\n| Зерно | %d |\n| Ходов | %d |\n| Проверки оракула / нарушения | %d / %d |\n| Повторные правки | %d |\n| Модель симулятора | %s |\n| Модель судьи | %s |\n\nПолные данные: transcript.json, turns/, previews/, final-extract.json, judge.json. Публикация не выполнялась.\n", decision, j.seed, len(j.history), j.checks, j.failed, j.retries, j.sim.model, j.judge.model)
	stages := map[string]int{}
	for _, turn := range j.history {
		code := str(turn, "goal")
		if code != "" {
			stages[code[:1]]++
		}
	}
	text += "\nКомпоненты: `" + string(workflowJSON(j.latest["components"])) + "`\n\nХоды по этапам: `" + string(workflowJSON(stages)) + "`\n\nПравок D не с первого раза: " + strconv.Itoa(len(j.retryGoals)) + ".\n"
	if j.lastExtracted != nil {
		text += "\nИтоговый файл: " + fmt.Sprint(j.lastExtracted["bytes"]) + " байт, SHA-256 `" + str(j.lastExtracted, "sha256") + "`, слайдов " + strconv.Itoa(len(workflowRecords(j.lastExtracted["slides"]))) + ".\n"
	}
	if data, err := os.ReadFile(filepath.Join(j.directory, "judge-summary.json")); err == nil {
		var averages M
		check(json.Unmarshal(data, &averages))
		keys := []string{}
		for key := range averages {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		text += "\n| Критерий судьи | Средняя оценка |\n|---|---|\n"
		for _, key := range keys {
			text += fmt.Sprintf("| %s | %.2f |\n", key, num(averages, key))
		}
	}
	check(os.WriteFile(filepath.Join(j.directory, "report.md"), []byte(text), 0600))
}

func TestPresentationPendingGoalOracle(t *testing.T) {
	for _, test := range []struct {
		name, code, intent, status, workState, answer string
		pages                                         []int
		files                                         int
		mutateOther, strictFailure, pendingGoal       bool
	}{
		{name: "question_defers_missing_preview", status: "PROCESSING", workState: "waiting_user", answer: "Добавить иконку?", pendingGoal: true},
		{name: "completed_requires_preview", status: "COMPLETED", strictFailure: true, pendingGoal: true},
		{name: "question_rejects_wrong_page", status: "PROCESSING", workState: "waiting_user", answer: "Добавить иконку?", pages: []int{1}, strictFailure: true, pendingGoal: true},
		{name: "question_rejects_duplicate_pages", status: "PROCESSING", workState: "waiting_user", answer: "Добавить иконку?", pages: []int{2, 2}, strictFailure: true, pendingGoal: true},
		{name: "question_rejects_premature_export", status: "PROCESSING", workState: "waiting_user", answer: "Добавить иконку?", files: 1, strictFailure: true, pendingGoal: true},
		{name: "question_rejects_unrelated_change", status: "PROCESSING", workState: "waiting_user", answer: "Добавить иконку?", mutateOther: true, strictFailure: true, pendingGoal: true},
		{name: "completed_correct_preview", status: "COMPLETED", pages: []int{2}},
		{name: "empty_question_is_not_waiting", status: "PROCESSING", workState: "waiting_user", strictFailure: true, pendingGoal: true},
		{name: "completed_does_not_defer", status: "COMPLETED", workState: "waiting_user", answer: "Готово", strictFailure: true, pendingGoal: true},
		{name: "initial_question_defers_draft_creation", code: "A", intent: "request", status: "PROCESSING", workState: "waiting_user", answer: "Уточните оформление", pendingGoal: true},
		{name: "final_question_defers_file_delivery", code: "F-build", intent: "ask_file", status: "PROCESSING", workState: "waiting_user", answer: "Как назвать файл?", pendingGoal: true},
		{name: "final_question_rejects_extra_files", code: "F-build", intent: "ask_file", status: "PROCESSING", workState: "waiting_user", answer: "Как назвать файл?", files: 2, strictFailure: true, pendingGoal: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := M{"id": newID(), "revision": 1, "value": M{"slides": []M{{"id": "one", "title": "Нейтральная тема"}, {"id": "two", "title": "План проверки"}}}}
			before := M{"context": ctx, "files": []M{}}
			after := workflowClone(before)
			after["request"] = M{"status": test.status, "work_state": test.workState, "answer": test.answer, "control_state": "RUNNING"}
			pages, files := []M{}, []M{}
			for _, page := range test.pages {
				pages = append(pages, M{"slide": page})
			}
			for range test.files {
				files = append(files, M{"id": newID()})
			}
			after["pages"], after["files"] = pages, files
			if test.mutateOther {
				value := obj(obj(after, "context"), "value")
				slides := workflowRecords(value["slides"])
				slides[0]["title"] = "Незапрошенная правка"
				value["slides"] = slides
			}
			goal := presentationGoal{code: "C-icon", intent: "edit", targets: []int{2}, show: []int{2}}
			if test.code != "" {
				goal = presentationGoal{code: test.code, intent: test.intent}
			}
			journey := &presentationJourney{t: t}
			failures := journey.oracle(goal, before, after)
			if (journey.failed > 0) != test.strictFailure || (len(failures) > 0) != test.pendingGoal {
				t.Fatalf("strict=%d failures=%v", journey.failed, failures)
			}
			waiting := test.status == "PROCESSING" && test.workState == "waiting_user" && test.answer != ""
			if (len(stringsArray(after["pending_goal_checks"])) > 0) != (waiting && test.pendingGoal) {
				t.Fatal("Pending deliverables were not distinguished from strict failures", after)
			}
		})
	}
	t.Run("reply_completes_same_goal_without_historical_violation", func(t *testing.T) {
		ctx := M{"id": newID(), "revision": 1, "value": M{"slides": []M{{"id": "one"}, {"id": "two"}}}}
		before := M{"context": ctx, "files": []M{}}
		waiting := workflowClone(before)
		waiting["request"] = M{"status": "PROCESSING", "work_state": "waiting_user", "answer": "Добавить иконку?", "control_state": "RUNNING"}
		goal := presentationGoal{code: "C-icon", intent: "edit", targets: []int{2}, show: []int{2}}
		journey := &presentationJourney{t: t}
		if len(journey.oracle(goal, before, waiting)) == 0 || journey.failed != 0 {
			t.Fatal("An unanswered question completed the goal or became a strict failure")
		}
		completed := workflowClone(before)
		completed["request"] = M{"status": "COMPLETED", "answer": "Показан только второй слайд", "control_state": "RUNNING"}
		completed["pages"] = []M{{"slide": 2}}
		if issues := journey.oracle(goal, waiting, completed); len(issues) != 0 || journey.failed != 0 {
			t.Fatal("Successful continuation retained a false violation", issues, journey.failed)
		}
	})
}

// These calls bypass the application's model queue and token journal. No
// credentials are written to artifacts or included in failure messages.
func (model presentationModel) ask(ctx context.Context, system string, input any, images [][]byte, schema M) (M, error) {
	if model.handoff != "" {
		return model.askThroughReviewFile(ctx, system, input, images, schema)
	}
	content := []M{{"type": "text", "text": string(workflowJSON(input))}}
	for _, data := range images {
		content = append(content, M{"type": "image_url", "image_url": M{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)}})
	}
	body := M{"model": model.model, "temperature": 0.35, "stream": false, "chat_template_kwargs": M{"enable_thinking": false}, "reasoning_effort": "none", "messages": []M{{"role": "system", "content": system}, {"role": "user", "content": content}}, "response_format": M{"type": "json_schema", "json_schema": M{"name": "presentation_evaluation", "strict": true, "schema": schema}}}
	request, err := http.NewRequestWithContext(ctx, "POST", model.base+"/chat/completions", bytes.NewReader(workflowJSON(body)))
	if err != nil {
		return nil, fmt.Errorf("invalid evaluator endpoint")
	}
	request.Header.Set("Content-Type", "application/json")
	if model.key != "" {
		request.Header.Set("Authorization", "Bearer "+model.key)
	}
	response, err := (&http.Client{Timeout: 5 * time.Minute}).Do(request)
	if err != nil {
		return nil, fmt.Errorf("evaluator transport failed (%T)", err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
		detail := string(data)
		if model.key != "" {
			detail = strings.ReplaceAll(detail, model.key, "[redacted]")
		}
		return nil, fmt.Errorf("evaluator HTTP %d: %s", response.StatusCode, bounded(detail, 400))
	}
	var wire M
	if err = json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&wire); err != nil {
		return nil, fmt.Errorf("invalid evaluator response")
	}
	choices := workflowRecords(wire["choices"])
	if len(choices) == 0 {
		return nil, fmt.Errorf("empty evaluator response")
	}
	text := strings.TrimSpace(str(obj(choices[0], "message"), "content"))
	if strings.HasPrefix(text, "```") {
		if at := strings.IndexByte(text, '\n'); at >= 0 {
			text = strings.TrimSpace(strings.TrimSuffix(text[at+1:], "```"))
		}
	}
	var result M
	if json.Unmarshal([]byte(text), &result) != nil {
		return nil, fmt.Errorf("evaluator did not return JSON")
	}
	if !workflowValidateSchema(schema, result) {
		return nil, fmt.Errorf("evaluator JSON does not match the contract")
	}
	return result, nil
}

// The operator can explicitly select Codex itself instead of an HTTP evaluator.
// The handoff contains exactly the role's public input, never DB snapshots or
// credentials. JSON responses still pass the same strict schema and oracle.
func (model presentationModel) askThroughReviewFile(ctx context.Context, system string, input any, images [][]byte, schema M) (M, error) {
	directory := filepath.Join(model.handoff, time.Now().UTC().Format("20060102T150405.000000000Z")+"-"+newID())
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	paths := []string{}
	for index, data := range images {
		name := fmt.Sprintf("%02d.png", index+1)
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			return nil, err
		}
		paths = append(paths, name)
	}
	presentationWrite(filepath.Join(directory, "request.json"), M{"role": model.role, "system": system, "input": input, "images": paths, "schema": schema})
	if err := os.WriteFile(filepath.Join(directory, "ready"), nil, 0600); err != nil {
		return nil, err
	}
	timer := time.NewTimer(30 * time.Minute)
	defer timer.Stop()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, fmt.Errorf("Codex review was not supplied within 30 minutes")
		case <-ticker.C:
			data, err := os.ReadFile(filepath.Join(directory, "response.json"))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			var result M
			if json.Unmarshal(data, &result) != nil || !workflowValidateSchema(schema, result) {
				return nil, fmt.Errorf("Codex review JSON does not match the role schema")
			}
			return result, nil
		}
	}
}

func TestLivePresentationVisionProbe(t *testing.T) {
	s := livePreviewServer(t)
	model := presentationProfile(t, s, "SIM")
	for _, sample := range []struct {
		name  string
		color color.NRGBA
	}{{"red", color.NRGBA{R: 255, A: 255}}, {"blue", color.NRGBA{B: 255, A: 255}}} {
		canvas := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				canvas.SetNRGBA(x, y, sample.color)
			}
		}
		var buffer bytes.Buffer
		check(png.Encode(&buffer, canvas))
		answer, err := model.ask(t.Context(), "Inspect the supplied image. Return its predominant color, without guessing from the text.", M{"question": "What is the predominant color?"}, [][]byte{buffer.Bytes()}, toolObject(M{"color": M{"type": "string", "enum": []string{"red", "blue", "green", "unknown"}}}, "color"))
		if err != nil {
			t.Fatal("Simulator vision probe failed:", err)
		}
		if answer["color"] != sample.name {
			t.Fatalf("Vision probe: expected %s, received %v", sample.name, answer["color"])
		}
	}
	t.Logf("Simulator vision confirmed: %s (direct evaluator calls)", model.model)
}
