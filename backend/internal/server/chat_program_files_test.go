package server

import "testing"

func TestProgramFileMutationsNeedActualInput(t *testing.T) {
	saved := M{"type": "object", "properties": M{"status": M{"const": "saved"}}}
	create := M{"id": "synthetic:create", "input_schema": toolObject(M{"xml": M{"type": "string"}}, "xml"), "output_schema": saved}
	edit := M{"id": "synthetic:edit", "input_schema": toolObject(M{"file_id": M{"type": "string"}}, "file_id"), "output_schema": saved}
	preview := M{"id": "synthetic:preview", "input_schema": toolObject(M{"file_id": M{"type": "string"}}, "file_id"), "output_schema": M{"type": "object", "properties": M{"status": M{"const": "rendered"}}}}
	tools := chatProgramFileTools([]M{create, edit, preview}, nil)
	if chatProgramTool(tools, "synthetic:edit") != nil || chatProgramTool(tools, "synthetic:create") == nil || chatProgramTool(tools, "synthetic:preview") == nil {
		t.Fatal("new file path requires an existing file", tools)
	}
	if chatProgramTool(chatProgramFileTools([]M{create, edit, preview}, []M{{"id": newID()}}), "synthetic:edit") == nil {
		t.Fatal("existing file cannot be edited")
	}
}
func TestProgramMemoryIdDoesNotBecomeFileInput(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебная схема", false)
	policyJob(t, s, func(q *request) {
		ref := q.chatProgramStoreArtifact(original, "", "Synthetic memory", M{"xml": "<mxfile/>"})
		agent := M{}
		q.chatProgramRememberFile(agent, M{"id": ref["id"], "status": "saved", "media_type": "application/vnd.jgraph.mxfile", "filename": "example.drawio"})
		if len(chatProgramFileInputs(agent, original)) != 0 {
			t.Fatal("working-memory ID accepted as a file")
		}
	})
}
