package server

import (
	"strings"
	"testing"
)

func TestToolArgumentsIdentifyOnlyUniqueDeclaredSibling(t *testing.T) {
	tools := []M{
		{"id": "synthetic:deck", "input_schema": toolObject(M{"filename": M{"type": "string", "pattern": `\.pptx$`}, "slides": M{"type": "array"}}, "filename", "slides")},
		{"id": "synthetic:document", "input_schema": toolObject(M{"filename": M{"type": "string", "pattern": `\.docx$`}, "blocks": M{"type": "array"}}, "filename", "blocks")},
	}
	args := M{"filename": "synthetic.docx", "blocks": []M{{"type": "paragraph", "text": "Учебный текст"}}}
	if hint := chatToolArgumentHint(tools, "synthetic:deck", args); !strings.Contains(hint, "synthetic:document") {
		t.Fatal("the exact sibling contract is not identified", hint)
	}
	foreign := workflowClone(tools[1])
	foreign["id"] = "foreign:document"
	if chatToolArgumentHint([]M{tools[0], foreign}, "synthetic:deck", args) != "" {
		t.Fatal("hint crosses plugin ownership")
	}
	ambiguous := workflowClone(tools[1])
	ambiguous["id"] = "synthetic:alternate"
	if chatToolArgumentHint(append(tools, ambiguous), "synthetic:deck", args) != "" {
		t.Fatal("ambiguous arguments selected an action")
	}
}
