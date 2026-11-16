package server

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

func TestKnowledgeExtractResearchesOneDocumentPartByPart(t *testing.T) {
	s := testServer(t)
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_extract_demo", "label": "Демонстрационные манифесты", "source_type": "folder", "settings": M{"root": t.TempDir()}}, 201).(map[string]any))
	var yaml strings.Builder
	yaml.WriteString("products:\n  - id: DEMO_1\n    name: Демонстрационный продукт\n    tech:\n")
	for i := 1; i <= 400; i++ {
		fmt.Fprintf(&yaml, "      - name: 'Технология %03d'\n        version: '%d.0'\n", i, i)
	}
	var calls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		calls.Add(1)
		document := obj(input, "document")
		if str(input, "task") == "" || str(document, "numbered_text") == "" {
			t.Error("Research step lacks its task or document part")
		}
		last := int(num(document, "last_line"))
		items := []M{}
		lines := strings.Split(str(document, "numbered_text"), "\n")
		for _, line := range lines {
			number, text, ok := strings.Cut(line, "\t")
			if !ok || !strings.Contains(text, "name: 'Технология") {
				continue
			}
			var n int
			fmt.Sscan(number, &n)
			name := strings.Trim(strings.TrimPrefix(strings.TrimSpace(text), "- name: "), "'")
			version := strings.TrimLeft(strings.TrimPrefix(name, "Технология "), "0") + ".0"
			if name == "Технология 007" {
				version = "99.9" // invented: not in the record's lines
			}
			if n+1 > last {
				continue // the version line belongs to the next part
			}
			items = append(items, M{"values": []M{{"field": "product", "value": "Демонстрационный продукт"}, {"field": "technology", "value": name}, {"field": "version", "value": version}}, "start_line": n, "end_line": n + 1})
		}
		return M{"status": "found", "items": items, "notes": ""}
	})
	ragJob(t, s, func(q *request) {
		doc := q.ragPutDocument("file", "extract-demo", "knowledge_extract_demo", str(obj(created, "folder"), "id"), "DEMO_1-prod-ARCHOPS.yaml", yaml.String(), M{"path": "DEMO_1-prod-ARCHOPS.yaml", "truncated": false})
		env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowKnowledgeExtract(workflowNode{Type: "core.knowledge.extract", Parameters: M{"id": doc["id"], "version": str(doc, "version")[:40], "task": "Перечисли технологии продукта и их версии", "fields": []string{"technology", "version"}}}, env)
		result := obj(obj(env, "context"), "tool_result")
		parts := int(num(result, "parts"))
		if parts < 2 || calls.Load() != int64(parts) || boolean(result, "incomplete") {
			t.Fatal("A large document was not researched part by part", parts, calls.Load(), result["incomplete"])
		}
		items := workflowRecords(result["items"])
		// A record whose version line falls into the next part is skipped by
		// the synthetic model; all others must survive the merge.
		if len(items) < 400-parts || result["status"] != "found" {
			t.Fatal("Records were lost between parts", len(items))
		}
		unverified := 0
		for _, item := range items {
			if !boolean(item, "verified") {
				unverified++
				if obj(item, "values")["technology"] != "Технология 007" || strings.Join(stringsArray(item["unverified_fields"]), ",") != "version" {
					t.Fatal("A literal record was not verified, or the invented field was not named", item)
				}
			}
		}
		if !boolean(result, "version_changed") {
			t.Fatal("A mistyped version was not reported")
		}
		if unverified != 1 || num(result, "unverified") != 1 {
			t.Fatal("An invented value was not flagged", unverified)
		}
	})
}

func TestKnowledgeExtractPartsKeepLineBoundaries(t *testing.T) {
	lines := []string{"a", "b", "c", "d", "e"}
	parts := knowledgeExtractParts(lines, 6, func(any) int { return 1 })
	if fmt.Sprint(parts) != "[[1 2] [3 4] [5 5]]" {
		t.Fatal("unexpected parts", parts)
	}
}

func TestArchiveKnowledgeRecordsOmitIndexingMetadata(t *testing.T) {
	body := "products:\n  - id: DEMO_2\n    tech:\n" + strings.Repeat("      - name: 'Демонстрационная технология'\n        version: '1.0'\n", 8)
	metadata := M{"kind": "document", "path": "DEMO_2-prod-ARCHOPS.yaml", "truncated": false,
		"knowledge_analysis": M{"reason": strings.Repeat("Обоснование выбора навыка. ", 60), "summary": strings.Repeat("Резюме. ", 120),
			"limitations": []string{"Не указаны технологии", strings.Repeat("Ограничение. ", 60)}, "skill_digests": M{"demo": strings.Repeat("a", 64)}}}
	provenance := knowledgeRecordProvenance(metadata)
	if provenance["knowledge_analysis"] != nil || provenance["path"] != "DEMO_2-prod-ARCHOPS.yaml" {
		t.Fatal("Indexing metadata reached the answer record", provenance)
	}
	records := []M{}
	for i := 0; i < 12; i++ {
		records = append(records, M{"reference_id": fmt.Sprintf("E%d", i+1), "kind": "document", "title": "DEMO_2-prod-ARCHOPS.yaml", "body": body, "provenance": provenance})
	}
	packed := fitRecords(records, 12*(llmTokenSize(records[0])+2))
	if len(packed) != 12 || str(packed[0], "body") != body {
		t.Fatal("A record that fits its share lost its own text")
	}
}

func TestKnowledgeListCarriesOnlyAnalysisOutcome(t *testing.T) {
	s := testServer(t)
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_list_compact", "label": "Демонстрационные манифесты", "source_type": "folder", "settings": M{"root": t.TempDir()}}, 201).(map[string]any))
	ragJob(t, s, func(q *request) {
		analysis := M{"method": folderKnowledgeRevision, "memory_status": "saved", "notes": 3, "elements": 5, "uncovered_elements": []string{"DEMO.a"},
			"reason": strings.Repeat("Обоснование. ", 80), "summary": strings.Repeat("Резюме. ", 80), "limitations": []string{strings.Repeat("Ограничение. ", 40)}}
		q.ragPutDocument("file", "list-compact", "knowledge_list_compact", str(obj(created, "folder"), "id"), "DEMO-prod-ARCHOPS.yaml", "products: []\n", M{"path": "DEMO-prod-ARCHOPS.yaml", "knowledge_analysis": analysis})
		env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.list", Parameters: M{}}, env)
		items := workflowRecords(obj(obj(env, "context"), "tool_result")["items"])
		if len(items) != 1 {
			t.Fatal("Document not listed", items)
		}
		got := obj(items[0], "analysis")
		if got["reason"] != nil || got["summary"] != nil || got["limitations"] != nil || got["memory_status"] != "saved" || num(got, "uncovered_elements") != 1 {
			t.Fatal("Listing carries more than the analysis outcome", got)
		}
	})
}
