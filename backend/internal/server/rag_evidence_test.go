package server

import (
	"strings"
	"testing"
)

func TestKnowledgeEvidenceSourceReferences(t *testing.T) {
	const text = "id: DEMO_42\nname: demo_store\ntech: PostgreSQL\nkind: db\ndesc: Данные банеров\nspec: https://"
	doc := knowledgeEvidenceSource("document", "v1", "model.yaml", text)
	schema := knowledgeEvidenceSource("schema-1", "s1", "schemas/example.json", "{\n  \"format\": \"uri\"\n}")
	sources := map[string]M{"document": doc, "schema-1": schema}
	ref := func(id, version string, start, end int) M {
		return M{"source_id": id, "version": version, "start_line": start, "end_line": end}
	}
	cases := []struct {
		name  string
		refs  []M
		valid bool
	}{
		{"nonadjacent fields stay separate", []M{ref("document", "v1", 1, 2), ref("document", "v1", 4, 4)}, true},
		{"list fragments stay separate", []M{ref("document", "v1", 1, 1), ref("document", "v1", 4, 4), ref("document", "v1", 6, 6)}, true},
		{"source typo preserved", []M{ref("document", "v1", 5, 5)}, true},
		{"schema evidence has its own source", []M{ref("document", "v1", 6, 6), ref("schema-1", "s1", 2, 2)}, true},
		{"schema alone cannot ground a document fact", []M{ref("schema-1", "s1", 2, 2)}, false},
		{"unread resource", []M{ref("document", "v1", 1, 1), ref("unread", "s1", 1, 1)}, false},
		{"miscopied document version uses the read version", []M{ref("document", "v0", 1, 1)}, true},
		{"miscopied schema version uses the read version", []M{ref("document", "v1", 1, 1), ref("schema-1", "s0", 1, 1)}, true},
		{"bad range", []M{ref("document", "v1", 1, 99)}, false},
		{"reversed range", []M{ref("document", "v1", 4, 2)}, false},
		{"zero based range", []M{ref("document", "v1", 0, 1)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notes, issues := resolveKnowledgeEvidence(M{"notes": []M{{"key": "container", "title": "Демонстрация", "content": "Описание контейнера", "evidence": tc.refs}}}, sources)
			if (len(issues) == 0) != tc.valid {
				t.Fatal("reference validation", issues)
			}
			if !tc.valid {
				return
			}
			for i, e := range workflowRecords(notes[0]["evidence_details"]) {
				source := sources[str(e, "source_id")]
				if !strings.Contains(str(source, "text"), str(e, "quote")) || e["version"] != source["version"] || !boolean(e, "matches_source") {
					t.Fatal("unverified evidence", e)
				}
				if str(e, "source_id") != str(tc.refs[i], "source_id") {
					t.Fatal("source lost")
				}
			}
			if tc.name == "source typo preserved" && stringsArray(notes[0]["evidence"])[0] != "desc: Данные банеров" {
				t.Fatal("source was corrected")
			}
		})
	}
	// Every invalid card gets a precise repair hint, not just the first failure.
	bad := func(key string) M {
		return M{"key": key, "title": "Неверная ссылка", "content": "Факт", "evidence": []M{ref("document", "v1", 100, 100)}}
	}
	notes, issues := resolveKnowledgeEvidence(M{"notes": []M{bad("a"), bad("b")}}, sources)
	failure := knowledgeEvidenceFailure(M{"version": "v1", "content": text}, notes, issues)
	if len(workflowRecords(failure.diagnostic["cards"])) != 2 || len(issues) != 4 {
		t.Fatal("lost card diagnostics", failure.diagnostic)
	}
}

func TestKnowledgeEvidenceUnicodeColumns(t *testing.T) {
	text := strings.Repeat("я", 5000) + "Факт" + strings.Repeat("ю", 5000)
	source := knowledgeEvidenceSource("document", "v1", "one-line.json", text)
	ref := M{"source_id": "document", "version": "v1", "start_line": 1, "end_line": 1, "start_column": 5001, "end_column": 5004}
	result := M{"notes": []M{{"key": "fact", "title": "Факт", "content": "Факт", "evidence": []M{ref}}}}
	notes, issues := resolveKnowledgeEvidence(result, map[string]M{"document": source})
	if len(issues) > 0 || stringsArray(notes[0]["evidence"])[0] != "Факт" {
		t.Fatal("Unicode range failed", notes, issues)
	}
	ref["end_column"] = 5000
	if _, issues = resolveKnowledgeEvidence(result, map[string]M{"document": source}); len(issues) == 0 {
		t.Fatal("empty/reversed column range accepted")
	}
	ref["end_column"] = 99999
	if _, issues = resolveKnowledgeEvidence(result, map[string]M{"document": source}); len(issues) == 0 {
		t.Fatal("out-of-range column accepted")
	}
}
