package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestChatKnowledgeFacetViewKeepsFactsAndSourceContinuation(t *testing.T) {
	s := testServer(t)
	items := []M{}
	for i := 0; i < 50; i++ {
		items = append(items, M{"id": fmt.Sprintf("DEMO_%d", i), "name": "Учебный компонент", "level": "контейнер", "documents": []M{{"id": newID(), "title": strings.Repeat("Нейтральные метаданные источника. ", 100)}}, "chain": []M{{"id": "DEMO", "level": "продукт", "name": strings.Repeat("Учебное наименование. ", 100)}}, "cards": []M{{"key": fmt.Sprintf("DEMO_%d.stack", i), "text": strings.Repeat("DemoStore 16.4; DemoRuntime 3.2. ", 20), "truncated": false}}})
	}
	runID := newID()
	rows := []M{{"tool_id": "core.knowledge.objects", "run_id": runID, "status": "COMPLETED", "arguments": M{"within": "DEMO", "aspect": "tech_stack"}, "result": M{"items": items, "total": 55, "next_offset": 50}}}
	before := hash(rows)
	policyJob(t, s, func(q *request) {
		for _, view := range [][]M{q.chatPolicyObservations(rows), q.toolModelObservations(rows), chatModelObservations(rows, 8192)} {
			result := obj(view[0], "result")
			projected := workflowRecords(result["items"])
			if hash(rows) != before || len(projected) != len(items) {
				t.Fatal("fact view changed durable data or dropped source objects")
			}
			for i, item := range projected {
				if hash(item["cards"]) != hash(items[i]["cards"]) || item["id"] != items[i]["id"] || item["name"] != items[i]["name"] {
					t.Fatal("fact bodies or object identity changed")
				}
			}
			if obj(obj(result, "metadata_reader"), "arguments")["run_id"] != runID || !boolean(result, "metadata_indexed") {
				t.Fatal("large metadata is not addressable by its original run")
			}
			if obj(result, "next_page")["tool_id"] != "core.knowledge.objects" || num(obj(obj(result, "next_page"), "arguments"), "offset") != 50 {
				t.Fatal("source cursor was confused with serialized-result pagination")
			}
			if len(workflowJSON(view))*2 >= len(workflowJSON(rows)) {
				t.Fatal("unrelated hierarchy metadata still dominates facet facts")
			}
		}
	})
}

func TestKnowledgeObjectNextPageKeepsScopeAndAspect(t *testing.T) {
	s := testServer(t)
	entry := memoryCardCoverageFixture(t, s)
	artifactTestJob(t, s, func(q *request) {
		doc := q.one("SELECT d.* FROM rag_documents d JOIN memory_entries m ON m.origin_document_id=d.id WHERE m.id=$1", entry["id"])
		analysis := obj(obj(doc, "metadata"), "knowledge_analysis")
		objects := workflowRecords(analysis["objects"])
		for i := 0; i < 53; i++ {
			objects = append(objects, M{"id": fmt.Sprintf("DEMO_EXTRA_%d", i), "name": "Учебный компонент", "level": "контейнер", "chain": []M{{"id": "DEMO_PRODUCT"}}})
		}
		analysis["objects"] = objects
		q.exec("UPDATE rag_documents SET metadata=jsonb_set(metadata,'{knowledge_analysis}',$2::jsonb) WHERE id=$1", doc["id"], workflowJSON(analysis))
		args := M{"within": "DEMO_PRODUCT", "aspect": "tech_stack", "level": "контейнер", "offset": 0}
		env := M{"original": M{}, "context": M{}}
		q.workflowKnowledgeObjects(workflowNode{Type: "core.knowledge.objects", Parameters: args}, env)
		result := obj(obj(env, "context"), "tool_result")
		next := obj(result, "next_page")
		if next["tool_id"] != "core.knowledge.objects" || num(obj(next, "arguments"), "offset") != 50 || num(result, "total") != 55 {
			t.Fatal("missing typed source continuation")
		}
		expected := workflowClone(args)
		expected["offset"] = 50
		if hash(next["arguments"]) != hash(expected) {
			t.Fatal("continuation changed the selected subtree or facet")
		}
		q.workflowKnowledgeObjects(workflowNode{Type: str(next, "tool_id"), Parameters: obj(next, "arguments")}, env)
		last := obj(obj(env, "context"), "tool_result")
		if last["next_offset"] != nil || last["next_page"] != nil || len(workflowRecords(last["items"])) != 5 {
			t.Fatal("source continuation did not finish the same enumeration")
		}
	})
}

func TestKnowledgeObjectListingUsesSourceLevelDictionary(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": []byte("---\nname: source-levels-demo\ndescription: Учебный словарь уровней\nmetadata:\n  secretary:\n    knowledge_levels:\n      - id: product\n        title: продукт\n---\n# Учебный словарь\n")}), "", 201)
	entry := memoryCardCoverageFixture(t, s)
	artifactTestJob(t, s, func(q *request) {
		doc := q.one("SELECT d.* FROM rag_documents d JOIN memory_entries m ON m.origin_document_id=d.id WHERE m.id=$1", entry["id"])
		analysis := obj(obj(doc, "metadata"), "knowledge_analysis")
		analysis["skill_ids"] = []string{"source-levels-demo"}
		analysis["objects"] = append(workflowRecords(analysis["objects"]), M{"id": "DEMO_OTHER", "name": "Другой учебный продукт", "level": "product"})
		q.exec("UPDATE rag_documents SET metadata=jsonb_set(metadata,'{knowledge_analysis}',$2::jsonb) WHERE id=$1", doc["id"], workflowJSON(analysis))
		before := hash(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"]))
		for _, level := range []string{"продукт", "product"} {
			env := M{"original": M{}, "context": M{}}
			q.workflowKnowledgeObjects(workflowNode{Type: "core.knowledge.objects", Parameters: M{"level": level}}, env)
			result := obj(obj(env, "context"), "tool_result")
			if num(result, "total") != 2 || num(obj(result, "levels"), "продукт") != 2 {
				t.Fatal("source level alias excluded an available product", level, result["total"])
			}
		}
		if hash(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"])) != before {
			t.Fatal("listing rewrote source analysis")
		}
	})
}

func TestKnowledgeObjectReferenceCannotEraseKnownOwnership(t *testing.T) {
	s := testServer(t)
	entry := memoryCardCoverageFixture(t, s)
	artifactTestJob(t, s, func(q *request) {
		source := q.one("SELECT d.* FROM rag_documents d JOIN memory_entries m ON m.origin_document_id=d.id WHERE m.id=$1", entry["id"])
		ref := q.ragPutDocument("file", "reference-demo", "coverage_demo", str(source, "folder_id"), "00-reference.yaml", "Учебная ссылка", M{"path": "00-reference.yaml"})
		analysis := M{"version": ref["version"], "objects": []M{{"id": "DEMO_A", "name": "Учебная ссылка", "level": "база данных"}}, "cards": []M{}}
		q.exec("UPDATE rag_documents SET state='READY',metadata=jsonb_set(metadata,'{knowledge_analysis}',$2::jsonb) WHERE id=$1", ref["id"], workflowJSON(analysis))
		before := hash(q.rows("SELECT id,metadata FROM rag_documents ORDER BY id"))
		env := M{"original": M{}, "context": M{}}
		q.workflowKnowledgeObjects(workflowNode{Type: "core.knowledge.objects", Parameters: M{"within": "DEMO_PRODUCT", "aspect": "tech_stack", "query": "DEMO_A"}}, env)
		r := obj(obj(env, "context"), "tool_result")
		items := workflowRecords(r["items"])
		if len(items) != 1 || len(workflowRecords(items[0]["cards"])) != 1 || !strings.Contains(str(workflowRecords(items[0]["cards"])[0], "text"), "DemoRuntime 3.2") {
			t.Fatal("an earlier ownership-free reference hid the defined object's technology card", r["total"])
		}
		if !knowledgeSubtree(items, "DEMO_PRODUCT")["DEMO_A"] {
			t.Fatal("the confirmed ownership chain was not retained")
		}
		if before != hash(q.rows("SELECT id,metadata FROM rag_documents ORDER BY id")) {
			t.Fatal("retrieval rewrote source analysis")
		}
	})
}

func TestChatFacetCardMetadataCompactionKeepsExactTextsAndPartialRanges(t *testing.T) {
	full := M{"key": "DEMO.full", "object_id": "DEMO", "aspects": []string{"tech_stack"}, "text": "DemoRuntime 3.2; DemoStore 16.4.\nИсходный текст.", "truncated": false, "offset": 0, "next_offset": nil, "total_chars": 57}
	partial := M{"key": "DEMO.partial", "text": "Начало другой карточки", "truncated": true, "offset": 0, "next_offset": 21, "total_chars": 200}
	row := M{"tool_id": "core.knowledge.objects", "run_id": newID(), "status": "COMPLETED", "arguments": M{"within": "DEMO", "aspect": "tech_stack"}, "result": M{"items": []M{{"id": "DEMO", "name": "Учебный продукт", "level": "продукт", "space": "Учебное пространство", "cards": []M{full, partial}}}, "next_offset": nil}}
	before := hash(row)
	view := chatKnowledgeFacetObservation(workflowClone(row))
	if !chatCompactKnowledgeFacetCards(view) {
		t.Fatal("full cards were not compacted")
	}
	result := obj(view, "result")
	item := workflowRecords(result["items"])[0]
	if obj(item, "complete_cards")["DEMO.full"] != full["text"] || hash(workflowRecords(item["cards"])[0]) != hash(partial) || item["id"] != "DEMO" || item["name"] != "Учебный продукт" {
		t.Fatal("compaction changed a source text, object identity or partial cursor")
	}
	if obj(obj(result, "metadata_reader"), "arguments")["run_id"] != row["run_id"] || hash(row) != before {
		t.Fatal("original metadata became unavailable or was mutated")
	}
	compacted := hash(view)
	if hash(chatKnowledgeFacetObservation(workflowClone(view))) != compacted {
		t.Fatal("repeated model projection erased compact full-card facts")
	}
	if chatCompactKnowledgeFacetCards(view) || hash(view) != compacted || boolean(view, "context_compacted") {
		t.Fatal("compaction was not idempotent or hid the visible facts")
	}
}

func TestChatFacetCardMetadataCompactionPreservesDuplicateKeys(t *testing.T) {
	row := M{"tool_id": "core.knowledge.objects", "run_id": newID(), "status": "COMPLETED", "arguments": M{"aspect": "tech_stack"}, "result": M{"items": []M{{"id": "DEMO", "cards": []M{{"key": "DEMO.stack", "text": "DemoRuntime 3.2", "truncated": false}, {"key": "DEMO.stack", "text": "DemoRuntime 4.0", "truncated": false}}}}}}
	chatCompactKnowledgeFacetCards(row)
	item := workflowRecords(obj(row, "result")["items"])[0]
	if obj(item, "complete_cards")["DEMO.stack"] != "DemoRuntime 3.2" || str(workflowRecords(item["cards"])[0], "text") != "DemoRuntime 4.0" {
		t.Fatal("a repeated key overwrote a different source text")
	}
	before := hash(row)
	chatCompactKnowledgeFacetCards(row)
	if hash(row) != before {
		t.Fatal("second packing pass overwrote an earlier full card")
	}
}

func TestChatFacetCompactionIndexesEmptyObjectsAndRepeatedInstructions(t *testing.T) {
	rows := []M{}
	for _, id := range []string{"DEMO_A", "DEMO_B"} {
		row := M{"tool_id": "core.knowledge.objects", "run_id": newID(), "status": "COMPLETED", "arguments": M{"aspect": "tech_stack"}, "result": M{"instruction": "Учебное правило чтения.", "items": []M{{"id": id, "name": "Учебный компонент", "level": "контейнер", "cards": []M{}}}}}
		if !chatCompactKnowledgeFacetCards(row) {
			t.Fatal("empty facet metadata was not indexed")
		}
		ids := stringsArray(obj(row, "result")["objects_without_cards"])
		if len(ids) != 1 || ids[0] != id || len(workflowRecords(obj(row, "result")["items"])) != 0 {
			t.Fatal("an object without a selected card disappeared from coverage")
		}
		rows = append(rows, row)
	}
	input := M{"observations": rows}
	text := str(obj(rows[0], "result"), "instruction")
	if !chatIndexFacetInstructions(input, rows) {
		t.Fatal("repeated method text was not indexed")
	}
	for _, row := range rows {
		result := obj(row, "result")
		if obj(input, "result_instructions")[str(result, "instruction_ref")] != text || result["instruction"] != nil {
			t.Fatal("instruction reference did not preserve the exact rule")
		}
	}
	before := hash(input)
	if chatIndexFacetInstructions(input, rows) || hash(input) != before {
		t.Fatal("instruction indexing was not idempotent")
	}
}

func TestChatFacetValueSetRulesFollowSourceEvidence(t *testing.T) {
	facet := M{"tool_id": "core.knowledge.objects", "status": "COMPLETED", "arguments": M{"aspect": "tech_stack"}}
	if !chatHasFacetEvidence([]M{facet}) || !strings.Contains(chatPipelinePrompt("assessment", M{"observations": []M{facet}}), chatFacetValueSetInstruction) {
		t.Fatal("facet aggregation may replace concrete versions with a range")
	}
	for _, row := range []M{{"tool_id": "core.knowledge.objects", "status": "FAILED", "arguments": M{"aspect": "tech_stack"}}, {"tool_id": "core.knowledge.objects", "status": "COMPLETED", "arguments": M{}}} {
		if chatHasFacetEvidence([]M{row}) || strings.Contains(chatPipelinePrompt("assessment", M{"observations": []M{row}}), chatFacetValueSetInstruction) {
			t.Fatal("a failed read or object inventory was treated as facet evidence")
		}
	}
}

func TestChatFacetReadbackIndexKeepsPrimaryFactsAndFreshMetadataRead(t *testing.T) {
	source, unrelated := newID(), newID()
	facet := M{"run_id": source, "tool_id": "core.knowledge.objects", "status": "COMPLETED", "result": M{"fact_metadata_compacted": true, "items": []M{{"id": "DEMO", "complete_cards": M{"DEMO.stack": "DemoRuntime 3.2"}}}}}
	read := func(id string) M {
		return M{"run_id": newID(), "tool_id": "core.execution.result", "status": "COMPLETED", "arguments": M{"run_id": id}, "result": M{"text": "Учебный исходный JSON", "offset": 0, "next_offset": nil, "total": 20}}
	}
	rows := []M{facet, read(source), read(unrelated), read(source)}
	fresh := hash(rows[3])
	other := hash(rows[2])
	facts := hash(facet)
	input := M{"observations": rows, "context_preparation": []M{read(source), read(source)}}
	preparation := workflowRecords(input["context_preparation"])
	latest := hash(preparation[0])
	chatIndexFacetReadbacks(input, rows)
	indexed := obj(rows[1], "result")
	if !boolean(rows[1], "context_compacted") || indexed["run_id"] != source || indexed["source_facts_run_id"] != source || indexed["text"] != nil || hash(rows[2]) != other || hash(rows[3]) != fresh || hash(facet) != facts {
		t.Fatal("readback indexing hid new metadata or unrelated primary facts")
	}
	actual := workflowRecords(input["context_preparation"])
	if hash(actual[0]) != latest || !boolean(actual[1], "context_compacted") {
		t.Fatal("fresh direct source preparation was hidden")
	}
}
