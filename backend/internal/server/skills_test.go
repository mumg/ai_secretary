package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChatCompletionReviewKeepsOneSkillMethodAndActualEvidence(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-review-method")}), "", 201)
	row := chatContextFixture(t, s, "", "Подготовь нейтральный документ по исходным данным.", false)
	checked := false
	chatWorkflowModel(t, s, func(M) any {
		t.Fatal("Unexpected planning call during a completion review")
		return nil
	}, nil, nil, func(input M) any {
		checked = true
		active := workflowRecords(input["active_skills"])
		if len(active) != 1 || !strings.Contains(str(active[0], "instructions"), "Synthetic style") {
			t.Error("Current method missing from completion review", active)
		}
		observations := workflowRecords(input["observations"])
		first := obj(observations[0], "result")
		if first["instructions"] != nil || first["tools"] != nil || obj(first, "dependencies")["tools"] != nil || str(first, "instructions_location") == "" {
			t.Error("Method or dependency schemas repeated in review evidence", first)
		}
		if obj(observations[1], "arguments")["body"] != "Учебный показатель: 45 узлов." || !boolean(obj(observations[1], "result"), "created") {
			t.Error("Actual source evidence was shortened away", observations[1])
		}
		if strings.Contains(string(workflowJSON(input)), "DUPLICATE-CONTRACT-ONLY") {
			t.Error("Unneeded dependency contract reached the completion model")
		}
		return M{"valid": true, "issues": []string{}}
	})
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("synthetic-review-method")
		loaded["tools"] = []M{{"id": "synthetic.unused", "input_schema": M{"description": strings.Repeat("DUPLICATE-CONTRACT-ONLY", 100)}}}
		loaded["dependencies"] = M{"tools": loaded["tools"]}
		observations := []M{{"tool_id": "core.skills.read", "status": "COMPLETED", "result": loaded}, {"tool_id": "synthetic.write", "status": "COMPLETED", "arguments": M{"body": "Учебный показатель: 45 узлов."}, "result": M{"created": true}}}
		before := hash(observations)
		agent := M{"skills": []M{pick(loaded, "id", "digest")}, "understanding": M{"goal": row["query"]}}
		q.chatCompletionReview(row, M{}, agent, M{"answer": "Документ подготовлен.", "completion": M{"status": "achieved"}}, observations, nil)
		if before != hash(observations) {
			t.Fatal("Review compaction changed the durable observations")
		}
	})
	if !checked {
		t.Fatal("Completion model did not receive the evidence")
	}
}

func skillMarkdown(name string) []byte {
	return []byte("---\nname: " + name + "\ndescription: Synthetic presentation style\nmetadata:\n  author: Example team\n---\n# Synthetic style\nUse the theme from assets/theme.json and the supplied icon.\n")
}
func skillArchive(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, data := range files {
		entry, err := archive.Create(name)
		check(err)
		_, err = entry.Write(data)
		check(err)
	}
	check(archive.Close())
	return buffer.Bytes()
}
func installSkill(t *testing.T, s *Server, raw []byte, suffix string, status int) M {
	t.Helper()
	response := httptest.NewRecorder()
	request := httptest.NewRequest("POST", "/api/v1/admin/skills/packages"+suffix, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/octet-stream")
	s.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("skill package status=%d want=%d: %s", response.Code, status, response.Body.String())
	}
	var result M
	check(json.Unmarshal(response.Body.Bytes(), &result))
	return result
}
func TestSkillPackageValidation(t *testing.T) {
	raw := skillArchive(t, map[string][]byte{"example/SKILL.md": skillMarkdown("example-style"), "example/assets/theme.json": []byte(`{"accent":"008877"}`), "example/references/guide.md": []byte("Synthetic reference")})
	p, err := inspectSkillPackage(raw)
	if err != nil || p.Name != "example-style" || len(p.Files) != 3 {
		t.Fatal("valid package rejected", p, err)
	}
	reordered := skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("example-style"), "references/guide.md": []byte("Synthetic reference"), "assets/theme.json": []byte(`{"accent":"008877"}`)})
	if next, err := inspectSkillPackage(reordered); err != nil || next.Digest != p.Digest {
		t.Fatal("digest depends on wrapping/order")
	}
	for name, raw := range map[string][]byte{
		"missing header":     []byte("# No metadata"),
		"invalid name":       skillMarkdown("../unsafe"),
		"duplicate metadata": []byte("---\nname: first\nname: second\ndescription: text\n---\nBody"),
		"traversal":          skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("safe"), "../escape.txt": []byte("bad")}),
		"case collision":     skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("safe"), "assets/X.png": []byte("a"), "assets/x.png": []byte("b")}),
		"multiple skills":    skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("safe"), "other/SKILL.md": skillMarkdown("other")}),
		"invalid dependency": skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("safe"), "secretary.json": []byte(`{"tools":[{"package_id":"../../bad","tool_id":"read"}]}`)}),
		"extra config":       skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("safe"), "secretary.json": []byte(`{"tools":[],"install":"npm install bad"}`)}),
		"large instructions": append(skillMarkdown("safe"), bytes.Repeat([]byte("x"), 25<<10)...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := inspectSkillPackage(raw); err == nil {
				t.Fatal("invalid package accepted")
			}
		})
	}
}
func TestSkillsInstallUpdateDiscoveryAndActivation(t *testing.T) {
	s := testServer(t)
	raw := skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-style"), "assets/theme.json": []byte(`{"accent":"008877"}`), "secretary.json": []byte(`{"tools":[{"package_id":"missing_provider","tool_id":"create_pptx"}]}`)})
	preview := installSkill(t, s, raw, "?preview=true", 200)
	if str(preview, "instructions") == "" || boolean(obj(preview, "dependencies"), "available") {
		t.Fatal(preview)
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM installed_skills"), "n") != 0 {
			t.Fatal("preview installed package")
		}
	})
	installed := installSkill(t, s, raw, "", 201)
	var loaded M
	ragJob(t, s, func(q *request) {
		loaded = q.skillRead("synthetic-style")
		if len(q.skillSearch("presentation", 10)) != 1 {
			t.Fatal("skill not found")
		}
	})
	originalFiles := workflowRecords(loaded["files"])
	again := installSkill(t, s, raw, "", 200)
	if again["digest"] != installed["digest"] {
		t.Fatal("idempotent import changed digest")
	}
	ragJob(t, s, func(q *request) {
		if q.skillRead("synthetic-style")["digest"] != loaded["digest"] {
			t.Fatal("import changed skill")
		}
		if q.one("SELECT id FROM skill_files WHERE id=$1", originalFiles[0]["id"])["id"] != originalFiles[0]["id"] {
			t.Fatal("resource IDs changed")
		}
	})
	agent := M{}
	chatRememberSkill(agent, loaded)
	ragJob(t, s, func(q *request) {
		if q.chatActiveSkills(agent)[0]["status"] != "active" {
			t.Fatal("skill not active")
		}
	})
	updated := append(skillMarkdown("synthetic-style"), []byte("Updated synthetic rule")...)
	installSkill(t, s, updated, "", 409)
	installSkill(t, s, updated, "?replace_digest="+str(installed, "digest"), 200)
	ragJob(t, s, func(q *request) {
		active := q.chatActiveSkills(agent)[0]
		if active["status"] != "changed" || active["instructions"] != nil {
			t.Fatal("old instructions applied after upgrade")
		}
	})
	call(t, s, "PATCH", "/api/v1/admin/skills/synthetic-style", M{"enabled": false}, 200)
	ragJob(t, s, func(q *request) {
		if len(q.skillSearch("", 10)) != 0 || q.chatActiveSkills(agent)[0]["status"] != "unavailable" {
			t.Fatal("disabled skill exposed")
		}
	})
	call(t, s, "DELETE", "/api/v1/admin/skills/synthetic-style", nil, 204)
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM skill_files"), "n") != 0 {
			t.Fatal("resource data retained")
		}
	})
}
func TestSkillResourcesThroughToolsAndLeases(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p, step := fileTestPlugin(t, s, "synthetic_assets")
	raw := skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("asset-style"), "assets/icon.png": {137, 80, 78, 71, 0, 1}, "references/style.md": []byte("αβγδε"), "secretary.json": []byte(`{"tools":[{"package_id":"synthetic_assets","tool_id":"save"}]}`)})
	policySQL(t, s, "UPDATE plugin_installations SET package_id=id WHERE id=$1", p["id"])
	installSkill(t, s, raw, "", 201)
	graph := workflowLinear([]string{"core.trigger", "core.skills.read", "core.finish"})
	graph.Nodes[1].Parameters = M{"skill_id": "asset-style"}
	run := startStandaloneToolRun(t, s, graph)
	s.drainWorkflow(context.Background(), run)
	var loaded M
	ragJob(t, s, func(q *request) {
		loaded = obj(obj(obj(q.one("SELECT output FROM wf_runs WHERE id=$1 AND state='COMPLETED'", run), "output"), "context"), "tool_result")
	})
	if len(workflowRecords(loaded["tools"])) != 1 {
		t.Fatal("plugin requirement not resolved", loaded)
	}
	var icon, reference M
	for _, file := range workflowRecords(loaded["files"]) {
		switch file["path"] {
		case "assets/icon.png":
			icon = file
		case "references/style.md":
			reference = file
		}
	}
	invoke := func(status int) M {
		return ragReaderInvoke(t, s, p, "files:read", M{"step_id": step["id"], "lease_token": step["lease_token"], "file_id": icon["id"]}, status)
	}
	invoke(404)
	policySQL(t, s, "UPDATE wf_steps SET operation=jsonb_set(operation,'{parameters}',$2) WHERE id=$1", step["id"], workflowJSON(M{"blocks": []M{{"type": "image", "file_id": icon["id"]}}}))
	if invoke(200)["data_base64"] != base64.StdEncoding.EncodeToString([]byte{137, 80, 78, 71, 0, 1}) {
		t.Fatal("asset bytes changed")
	}
	ragJob(t, s, func(q *request) {
		part := q.skillReadFile(str(reference, "id"), 1, 2)
		if part["text"] != "βγ" || part["next_offset"] != 3 {
			t.Fatal("Unicode paging failed", part)
		}
	})
	call(t, s, "PATCH", "/api/v1/admin/skills/asset-style", M{"enabled": false}, 200)
	invoke(404)
}
func TestSkillInstructionsAreLoadedOnceAndInvalidated(t *testing.T) {
	s := testServer(t)
	raw := skillMarkdown("test-method")
	installSkill(t, s, raw, "", 201)
	ragJob(t, s, func(q *request) {
		loaded := q.skillRead("test-method")
		agent := M{}
		chatRememberSkill(agent, loaded)
		rows := []M{{"tool_id": "core.skills.read", "status": "COMPLETED", "result": loaded}}
		compact := q.chatSkillObservations(rows)
		if strings.Contains(string(workflowJSON(compact)), "# Synthetic style") {
			t.Fatal("skill instructions duplicated in observations")
		}
		if !strings.Contains(string(workflowJSON(q.chatActiveSkills(agent))), "# Synthetic style") {
			t.Fatal("active skill instructions missing")
		}
		if str(loaded, "instructions") == "" {
			t.Fatal("observation projection mutated stored result")
		}
	})
}

func TestSavedArtifactRestoresSkillAcrossTurnsAndServerRestart(t *testing.T) {
	s, _, session, turn := previewFixture(t)
	installSkill(t, s, skillMarkdown("synthetic-method"), "", 201)
	var saved M
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("synthetic-method")
		env := M{"original": M{"id": turn["id"]}, "context": M{"_active_skills": []M{pick(loaded, "id", "digest")}}}
		state, _ := q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Synthetic artifact", "value": previewSpec()}}, env, M{}, M{"object_type": "chat", "mode": "live"})
		if state != "COMPLETED" {
			t.Fatal(state)
		}
		saved = obj(obj(env, "context"), "tool_result")
	})
	next := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session, "query": "Собери сохранённый макет"}, 202).(map[string]any))
	s = New(s.Pool, s.Config, s.Version)
	policyJob(t, s, func(q *request) {
		pins := q.chatWorkingSkills(next)
		if len(pins) != 1 || pins[0]["working_context_id"] != saved["id"] {
			t.Fatal("Artifact method was lost", pins)
		}
		active := q.chatActiveSkills(M{"skills": pins})
		if len(active) != 1 || active[0]["status"] != "active" || !strings.Contains(str(active[0], "instructions"), "Synthetic style") {
			t.Fatal("Instructions were not restored", active)
		}
		q.exec("UPDATE installed_skills SET enabled=false WHERE id='synthetic-method'")
		if q.chatActiveSkills(M{"skills": pins})[0]["status"] != "unavailable" {
			t.Fatal("Disabled method stayed active")
		}
	})
	other := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	foreign := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": other["id"], "query": "Независимый запрос"}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		if len(q.chatWorkingSkills(foreign)) != 0 {
			t.Fatal("Another session inherited the method")
		}
	})
}

func TestSkillMethodUpdateKeepsUnchangedAssetReferences(t *testing.T) {
	s := testServer(t)
	files := map[string][]byte{"SKILL.md": skillMarkdown("synthetic-revision"), "assets/icon.png": {137, 80, 78, 71, 0, 1}, "assets/theme.json": []byte(`{"accent":"FF0032"}`)}
	installed := installSkill(t, s, skillArchive(t, files), "", 201)
	before := map[string]string{}
	policyJob(t, s, func(q *request) {
		for _, file := range q.rows("SELECT id,path FROM skill_files WHERE skill_id='synthetic-revision'") {
			before[str(file, "path")] = str(file, "id")
		}
	})
	call(t, s, "PATCH", "/api/v1/admin/skills/synthetic-revision", M{"enabled": false}, 200)
	files["SKILL.md"] = append(skillMarkdown("synthetic-revision"), []byte("\nUpdated method.\n")...)
	files["assets/theme.json"] = []byte(`{"accent":"000000"}`)
	updated := installSkill(t, s, skillArchive(t, files), "?replace_digest="+str(installed, "digest"), 200)
	if boolean(updated, "enabled") {
		t.Fatal("Method update enabled a disabled skill")
	}
	policyJob(t, s, func(q *request) {
		for _, file := range q.rows("SELECT id,path FROM skill_files WHERE skill_id='synthetic-revision'") {
			same := str(file, "id") == before[str(file, "path")]
			if (file["path"] == "assets/icon.png") != same {
				t.Fatal("Unchanged asset ID lost or modified asset silently reused", file)
			}
		}
	})
}

func TestDynamicChatLoadsRequestedSkillBeforePlanningAndResourceOnDemand(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-style"), "assets/theme.json": []byte(`{"accent":"112233"}`)}), "", 201)
	var calls atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			if len(workflowRecords(input["available_skills"])) != 1 {
				t.Error("Skill metadata absent from intent classification")
			}
			return M{"category": "tools"}
		}
		n := calls.Add(1)
		switch n {
		case 1:
			active := workflowRecords(input["active_skills"])
			if len(active) != 1 || !strings.Contains(str(active[0], "instructions"), "Synthetic style") || len(workflowRecords(input["skill_resources"])) != 0 {
				t.Error("Explicit method was not prepared before planning or its resource was loaded eagerly")
			}
			return M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-style"}}}}
		case 2:
			active := workflowRecords(input["active_skills"])
			if len(active) != 1 || !strings.Contains(str(active[0], "instructions"), "Synthetic style") {
				t.Error("Read skill not activated", active)
			}
			observations := workflowRecords(input["skill_preparation"])
			if len(observations) != 1 {
				t.Fatal("Missing skill result", observations)
			}
			result := obj(observations[0], "result")
			if str(result, "instructions") != "" {
				t.Error("Duplicate instructions")
			}
			for _, file := range workflowRecords(result["files"]) {
				if file["path"] == "assets/theme.json" {
					return M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read_file", "arguments": M{"file_id": file["id"]}}}}
				}
			}
			t.Fatal("Theme resource absent")
		default:
			obs := workflowRecords(input["skill_resources"])
			if len(obs) != 1 || !strings.Contains(str(obj(obs[0], "result"), "text"), "112233") {
				t.Error("Resource did not reach model", obs)
			}
			return M{"action": "answer", "answer": "112233", "completion": M{"status": "achieved", "basis": "Read theme from installed skill"}}
		}
		return nil
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Use $synthetic-style and tell me its accent color"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["answer"] != "112233" || calls.Load() != 3 {
		t.Fatal("Skill workflow failed", row["status"], row["error"], calls.Load())
	}
}

func TestSkillTextDetectionDoesNotExposeBinaryFormats(t *testing.T) {
	for _, name := range []string{"template.pdf", "template.pptx", "icon.png", "program.exe"} {
		if skillTextFile(name, skillMediaType(name)) {
			t.Errorf("Binary format exposed as text: %s", name)
		}
	}
	for _, name := range []string{"references/guide.md", "assets/theme.json", "script.py", "LICENSE"} {
		if !skillTextFile(name, skillMediaType(name)) {
			t.Errorf("Text resource hidden: %s", name)
		}
	}
}

func TestSkillExamplePackageMatchesOfficeContract(t *testing.T) {
	files := map[string][]byte{}
	root := "../../../plugin-sdk/examples/skills/presentation-style"
	check(filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = must(os.ReadFile(name))
		return nil
	}))
	p, err := inspectSkillPackage(skillArchive(t, files))
	if err != nil || p.Name != "presentation-style" {
		t.Fatal("Example cannot be installed", err)
	}
	var theme M
	check(json.Unmarshal(files["assets/theme.json"], &theme))
	var catalog []pluginTool
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &catalog))
	for _, tool := range catalog {
		if tool.ID == "create_pptx" {
			if !workflowValidateSchema(tool.InputSchema, M{"filename": "synthetic.pptx", "theme": theme, "slides": []M{{"title": "Example", "blocks": []M{}}}}) {
				t.Fatal("Example theme does not match tool")
			}
			return
		}
	}
	t.Fatal("Office tool not found")
}

func TestSkillUnicodeResourcePagesReachChatWithoutReadLoop(t *testing.T) {
	s := testServer(t)
	text := strings.Repeat("Нейтральное правило оформления. ", 600) + "Конечная метка."
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("paged-style"), "references/style.md": []byte(text)}), "", 201)
	var fileID, received string
	reads := 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		obs := workflowRecords(input["skill_preparation"])
		if len(obs) == 0 {
			return M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read", "arguments": M{"skill_id": "paged-style"}}}}
		}
		if obs[0]["tool_id"] == "core.skills.read" {
			for _, f := range workflowRecords(obj(obs[0], "result")["files"]) {
				if f["path"] == "references/style.md" {
					fileID = str(f, "id")
				}
			}
		} else {
			metadata := obj(obs[len(obs)-1], "result")
			result := M{}
			for _, resource := range workflowRecords(input["skill_resources"]) {
				if resource["file_id"] == metadata["id"] && num(resource, "offset") == num(metadata, "offset") {
					result = obj(resource, "result")
				}
			}
			page := str(result, "text")
			if page == "" || result["stored_result_run_id"] != nil {
				t.Fatal("bounded resource hidden from model", result)
			}
			if int(num(result, "offset")) != len([]rune(received)) {
				t.Fatal("resource cursor lost")
			}
			received += page
			reads++
			if result["next_offset"] == nil {
				if received != text {
					t.Fatal("resource was truncated or duplicated")
				}
				return M{"action": "answer", "answer": "Оформление прочитано полностью.", "completion": M{"status": "achieved", "basis": "Все порции прочитаны без повторов"}}
			}
		}
		return M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read_file", "arguments": M{"file_id": fileID, "offset": len([]rune(received)), "limit": 8000}}}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай правила $paged-style целиком"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 40)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || reads < 2 {
		t.Fatal("skill resource paging failed", row["status"], reads)
	}
}

func TestSkillOldResourcePageRetainsFileCursor(t *testing.T) {
	args := M{"file_id": newID(), "offset": 8000, "limit": 16000}
	rows := []M{{"tool_id": "core.skills.read_file", "arguments": args, "run_id": newID(), "status": "COMPLETED", "result": M{"id": args["file_id"], "path": "references/style.md", "text": strings.Repeat("Я", 16000), "offset": 8000, "total": 32000, "next_offset": 24000}}}
	for i := 0; i < 41; i++ {
		rows = append(rows, M{"tool_id": "core.context.refresh", "result": M{}})
	}
	result := obj(chatModelObservations(rows)[0], "result")
	if result["id"] != args["file_id"] || num(result, "next_offset") != 24000 || num(result, "offset") != 8000 || result["text"] != nil {
		t.Fatal("old skill page lost original cursor or repeated its body", result)
	}
	if str(obj(rows[0], "result"), "text") == "" {
		t.Fatal("compaction mutated stored resource")
	}
}

// The path-to-ID inventory reaches the planner through active_skills; tool
// observations must not repeat it on every decision.
func TestSkillInventoryKeepsResourceIDsForStepModel(t *testing.T) {
	files := []M{}
	for i := 0; i < 100; i++ {
		files = append(files, M{"id": newID(), "path": "assets/icons/" + strings.Repeat("icon", 12) + fmt.Sprint(i) + ".png", "media_type": "image/png", "sha256": strings.Repeat("a", 64)})
	}
	row := M{"tool_id": "core.skills.read", "status": "COMPLETED", "run_id": newID(), "result": M{"id": "synthetic-inventory", "files": files}}
	if len(workflowJSON(row["result"])) <= 8000 {
		t.Fatal("fixture must exceed ordinary result budget")
	}
	// The step model passes resource file_id values to plugin tools directly,
	// so the bounded path-to-ID inventory stays complete in its observation.
	actual := obj(chatModelObservations([]M{row})[0], "result")
	inventory := workflowRecords(actual["files"])
	if actual["id"] != "synthetic-inventory" || len(inventory) != len(files) || inventory[99]["id"] != files[99]["id"] {
		t.Fatal("skill inventory lost its identity or file IDs", actual)
	}
}
