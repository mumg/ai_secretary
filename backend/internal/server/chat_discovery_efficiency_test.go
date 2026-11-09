package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestChatDiscoveryKeepsNamedPackageAndFileTools(t *testing.T) {
	catalog := []M{}
	for _, kind := range []string{"xlsx", "docx", "pptx"} {
		catalog = append(catalog, M{"id": "office:create_" + kind, "name": "Создать файл", "instructions": "drawio create_drawio diagram files list"})
	}
	for _, kind := range []string{"create", "edit", "inspect", "layout", "export", "preview"} {
		catalog = append(catalog, M{"id": "diagram:" + kind + "_diagram", "name": kind + " diagram", "source_label": "Diagram Maker"})
	}
	catalog = append(catalog, M{"id": "core.files.list"}, M{"id": "core.files.read_text"})
	for i := 0; i < 40; i++ {
		catalog = append(catalog, M{"id": fmt.Sprint("unrelated:", i), "instructions": strings.Repeat("Unrelated synthetic instructions. ", 100)})
	}
	hints := chatRelevantTools(catalog, "Создать Diagram Maker файл, список файлов", 8)
	if len(hints) == 0 || !strings.HasPrefix(str(hints[0], "id"), "diagram:") {
		t.Fatal("named package lost to generic file tools", hints)
	}
	available := chatAvailableTools(catalog, hints, 16384)
	seen := stringSet{}
	for _, tool := range available {
		seen[str(tool, "id")] = true
	}
	// File tools are added for attached files or found by the script itself.
	for _, id := range []string{"diagram:create_diagram", "diagram:inspect_diagram", "diagram:preview_diagram"} {
		if !seen[id] {
			t.Fatal("requires another discovery call for", id)
		}
	}
	if len(chatRelevantTools(catalog, "нужно мне это", 8)) != 0 {
		t.Fatal("stop words preload unrelated tools")
	}
	removed := chatAvailableTools(catalog, []M{{"id": "removed:tool"}}, 16384)
	for _, tool := range removed {
		if tool["id"] == "removed:tool" {
			t.Fatal("stale loaded contract restored")
		}
	}
}

func TestChatDiscoveryRetainsSmallLoadedContractsBeyondEight(t *testing.T) {
	catalog, loaded := []M{}, []M{}
	for i := 0; i < 12; i++ {
		tool := M{"id": fmt.Sprint("synthetic:tool", i)}
		catalog = append(catalog, tool)
		loaded = append(loaded, tool)
	}
	catalog = append(catalog, M{"id": "large:unrelated", "instructions": strings.Repeat("Unrelated synthetic instructions. ", 3000)})
	if got := chatAvailableTools(catalog, loaded, 16384); len(got) != 12 {
		t.Fatal("small discovered contracts dropped", len(got))
	}
}

func TestChatGoalReviewReusesOnlyUnchangedEvidence(t *testing.T) {
	s := testServer(t)
	checks := 0
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, func(M) any { checks++; return M{"faithful": true, "issues": []string{}} })
	policyJob(t, s, func(q *request) {
		original := M{"query": "Read synthetic material"}
		current := M{}
		agent := M{}
		understanding := M{"goal": "Read synthetic material", "completion_criteria": []string{"Read"}, "scope": []string{"Read only"}}
		for i := 0; i < 3; i++ {
			q.chatGoalReview(original, current, understanding, nil, agent)
		}
		if checks != 1 {
			t.Fatal("unchanged scope checked repeatedly", checks)
		}
		current["user_updates"] = []M{{"text": "Use another synthetic source"}}
		q.chatGoalReview(original, current, understanding, nil, agent)
		if checks != 2 {
			t.Fatal("user correction did not invalidate review", checks)
		}
		understanding["goal"] = "Read another synthetic material"
		q.chatGoalReview(original, current, understanding, nil, agent)
		if checks != 3 {
			t.Fatal("changed understanding reused old approval", checks)
		}
		original["object_context"] = M{"type": "synthetic", "revision": 2}
		q.chatGoalReview(original, current, understanding, nil, agent)
		if checks != 4 {
			t.Fatal("changed source context reused old approval", checks)
		}
	})
}
