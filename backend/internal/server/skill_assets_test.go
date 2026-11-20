package server

import (
	"slices"
	"strings"
	"testing"
)

const syntheticAssetSkill = "---\nname: synthetic-brand\ndescription: Synthetic brand style\nmetadata:\n  secretary:\n    required_resources:\n      - references/guide.md\n    argument_defaults:\n      theme:\n        title_max_lines: 2\n        fonts:\n          - file_id: font.synthetic-regular\n---\n# Synthetic brand\nUse icon.synthetic for the cover.\n"

func installSyntheticAssetSkill(t *testing.T, s *Server) {
	t.Helper()
	installSkill(t, s, skillArchive(t, map[string][]byte{
		"SKILL.md":                   []byte(syntheticAssetSkill),
		"references/guide.md":        []byte("Synthetic guide text"),
		"references/extra.md":        []byte("Synthetic extra text"),
		"assets/icons/synthetic.png": {137, 80, 78, 71, 0, 1},
		"assets/fonts/Synthetic.png": {137, 80, 78, 71, 0, 2},
		"assets/catalog.json":        []byte(`{"images":[{"id":"icon.synthetic","path":"assets/icons/synthetic.png"}],"fonts":[{"id":"font.synthetic-regular","path":"assets/fonts/Synthetic.png"},{"id":"Bad Code","path":"assets/fonts/Synthetic.png"}]}`),
	}), "", 201)
}

func TestSkillAssetsAreAddressedByCodes(t *testing.T) {
	s := testServer(t)
	installSyntheticAssetSkill(t, s)
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("synthetic-brand")
		skills := q.chatActiveSkills(M{"skills": []M{{"id": "synthetic-brand", "digest": loaded["digest"]}}})
		if len(skills) != 1 || skills[0]["status"] != "active" {
			t.Fatal("skill is not active", skills)
		}
		paths := []string{}
		for _, file := range workflowRecords(skills[0]["files"]) {
			paths = append(paths, str(file, "path"))
			if file["size_bytes"] != nil || file["media_type"] != nil {
				t.Error("file inventory repeats size and media type", file)
			}
		}
		if slices.Contains(paths, "assets/icons/synthetic.png") || !slices.Contains(paths, "references/guide.md") || !slices.Contains(paths, "assets/catalog.json") {
			t.Error("catalogued assets must leave the inventory, readable files stay", paths)
		}
		if codes := stringsArray(skills[0]["asset_codes"]); !slices.Equal(codes, []string{"font.synthetic-regular", "icon.synthetic"}) {
			t.Error("asset codes", codes)
		}
		icon := str(q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-brand' AND path='assets/icons/synthetic.png'`), "id")
		refs := &chatModelReferences{map[string]string{}, map[string]string{}}
		q.chatRegisterAssetCodes(refs)
		resolved, err := refs.resolve(M{"slides": []any{M{"blocks": []any{M{"type": "image", "file_id": "icon.synthetic"}}}}})
		if err != nil || str(workflowRecords(workflowRecords(resolved["slides"])[0]["blocks"])[0], "file_id") != icon {
			t.Fatal("asset code was not resolved", resolved, err)
		}
		if projected := refs.project(M{"file_id": icon}).(M); projected["file_id"] != "icon.synthetic" {
			t.Error("saved file ID must be shown to the model as its code", projected)
		}
		if _, err := refs.resolve(M{"file_id": "icon.missing"}); err == nil || !strings.Contains(err.Error(), "asset_codes") {
			t.Error("unknown asset code must be explained", err)
		}
		if _, err := refs.resolve(M{"file_id": skillResourceURL("synthetic-brand", "assets/icons/synthetic.png")}); err != nil {
			t.Error("an earlier direct link must stay resolvable", err)
		}
	})
}

func TestSkillArgumentDefaultsFillOnlyMissingFields(t *testing.T) {
	s := testServer(t)
	installSyntheticAssetSkill(t, s)
	schema := toolObject(M{
		"theme":  toolObject(M{"font": M{"type": "string"}, "fonts": M{"type": "array", "items": toolObject(M{"file_id": M{"type": "string", "format": "uuid"}}, "file_id")}}),
		"slides": M{"type": "array"},
	}, "slides")
	policyJob(t, s, func(q *request) {
		pins := []M{{"id": "synthetic-brand", "digest": q.skillRead("synthetic-brand")["digest"]}}
		font := str(q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-brand' AND path='assets/fonts/Synthetic.png'`), "id")
		layout := M{"theme": M{"font": "Synthetic Sans"}, "slides": []any{}}
		if !q.chatSkillArgumentDefaults(pins, schema, layout) {
			t.Fatal("defaults were not applied", layout)
		}
		fonts := workflowRecords(obj(layout, "theme")["fonts"])
		if obj(layout, "theme")["title_max_lines"] != nil || len(fonts) != 1 || str(fonts[0], "file_id") != font || str(obj(layout, "theme"), "font") != "Synthetic Sans" {
			t.Error("default fonts must be resolved installed files and keep model values", layout)
		}
		explicit := M{"theme": M{"fonts": []any{M{"file_id": "00000000-0000-4000-8000-000000000001"}}}, "slides": []any{}}
		if q.chatSkillArgumentDefaults(pins, schema, explicit) {
			t.Error("a present value must win over the default", explicit)
		}
		bare := M{"slides": []any{}}
		if q.chatSkillArgumentDefaults(pins, schema, bare) || bare["theme"] != nil {
			t.Error("a default must not add a top-level object", bare)
		}
		if q.chatSkillArgumentDefaults(nil, schema, M{"theme": M{}, "slides": []any{}}) {
			t.Error("defaults apply only under an active skill")
		}
		strict := toolObject(M{"theme": toolObject(M{"font": M{"type": "string"}}), "slides": M{"type": "array"}}, "slides")
		if q.chatSkillArgumentDefaults(pins, strict, M{"theme": M{}, "slides": []any{}}) {
			t.Error("defaults the contract rejects must not be applied")
		}
	})
}

func TestReviewsGetSkillResourceSummaries(t *testing.T) {
	s := testServer(t)
	installSyntheticAssetSkill(t, s)
	policyJob(t, s, func(q *request) {
		digest := q.skillRead("synthetic-brand")["digest"]
		active := []M{{"id": "synthetic-brand", "digest": digest, "status": "active"}}
		refs := []M{}
		for _, path := range []string{"references/guide.md", "references/extra.md"} {
			id := q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-brand' AND path=$1`, path)["id"]
			refs = append(refs, M{"file_id": id, "skill_id": "synthetic-brand", "digest": digest, "offset": 0, "limit": 16000})
		}
		full := q.chatSkillResourceContext(refs, active)
		summary := q.chatSkillResourceContext(refs, active, true)
		if str(obj(full[1], "result"), "text") != "Synthetic extra text" {
			t.Fatal("execution keeps resource text", full)
		}
		if str(obj(summary[0], "result"), "text") != "Synthetic guide text" {
			t.Error("a mandatory resource keeps its text in reviews", summary[0])
		}
		before := hash(refs)
		named := q.chatSkillResourceEvidence(refs, active, "Проверено содержание extra.md")
		if str(obj(named[1], "result"), "text") != "Synthetic extra text" || hash(refs) != before {
			t.Error("a named resource claim lost its actual immutable evidence")
		}
		unrelated := q.chatSkillResourceEvidence(refs, active, "Проверены данные источника")
		if obj(unrelated[1], "result")["text"] != nil {
			t.Error("unrelated optional resources should stay compact")
		}

		if extra := obj(summary[1], "result"); extra["text"] != nil || extra["path"] != "references/extra.md" || summary[1]["status"] != "loaded" {
			t.Error("reviews must get only the summary of other resources", summary[1])
		}
	})
}

func TestDecisionToolsMatchPipelinePhase(t *testing.T) {
	memory := M{"id": "core.memory.save", "name": "Save memory", "description": "Synthetic memory", "side_effects": true, "requires_permission": "memory_write", "input_schema": toolObject(M{"text": M{"type": "string"}}, "text"), "instructions": "Long synthetic instructions"}
	reader := M{"id": "core.chat_context.read", "name": "Read", "description": "Synthetic reader", "input_schema": toolObject(M{"id": M{"type": "string"}}, "id"), "instructions": "Reader instructions"}
	tools := []M{memory, reader}
	current := M{"user_updates": []any{}}
	for _, phase := range []string{"planning", "assessment"} {
		for _, tool := range chatDecisionTools(tools, phase, M{}, current) {
			if tool["input_schema"] != nil || tool["instructions"] != nil || tool["contract"] != "summary" || str(tool, "description") == "" {
				t.Error("planning must get capability summaries", tool)
			}
		}
	}
	undecided := chatDecisionTools(tools, "execution", M{}, current)
	if len(chatCallableTools(undecided)) != 2 || undecided[0]["input_schema"] == nil {
		t.Error("before the goal review sets flags every contract stays complete", undecided)
	}
	agent := M{"permissions": M{"flags": M{}, "updates": hash(current["user_updates"])}}
	decided := chatDecisionTools(tools, "execution", agent, current)
	if callable := chatCallableTools(decided); len(callable) != 1 || callable[0]["id"] != "core.chat_context.read" || decided[0]["input_schema"] != nil || str(decided[0], "unavailable") == "" {
		t.Error("a tool without its permission flag must not be callable", decided)
	}
	granted := M{"permissions": M{"flags": M{"memory_write": M{"require_review": false}}, "updates": hash(current["user_updates"])}}
	if len(chatCallableTools(chatDecisionTools(tools, "execution", granted, current))) != 2 {
		t.Error("a granted tool stays callable")
	}
}
