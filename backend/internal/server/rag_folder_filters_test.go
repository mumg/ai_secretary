package server

import (
	"testing"
)

// Documents are indexed from every folder; source code only when the folder
// opts in; lockfiles and logs never join the corpus.
func TestRAGIndexedFileHonoursIncludeCode(t *testing.T) {
	cases := []struct {
		path                  string
		withoutCode, withCode bool
	}{
		{"notes.md", true, true},
		{"README.TXT", true, true},
		{"guide.rst", true, true},
		{"report.pdf", true, true},
		{"memo.docx", true, true},
		{"table.xlsx", true, true},
		{"main.go", false, true},
		{"app.ts", false, true},
		{"styles.css", false, true},
		{"config.yaml", false, true},
		{"schema.json", false, true},
		{"deploy.sh", false, true},
		{"package-lock.json", false, false},
		{"pnpm-lock.yaml", false, false},
		{"debug.log", false, false},
		{"archive.zip", false, false},
		{"photo.png", false, false},
		{"Makefile", false, false},
		{"", false, false},
	}
	for _, tc := range cases {
		if got := ragIndexedFile(tc.path, false); got != tc.withoutCode {
			t.Errorf("ragIndexedFile(%q, includeCode=false) = %v, want %v", tc.path, got, tc.withoutCode)
		}
		if got := ragIndexedFile(tc.path, true); got != tc.withCode {
			t.Errorf("ragIndexedFile(%q, includeCode=true) = %v, want %v", tc.path, got, tc.withCode)
		}
	}
}

// ragTextFile decides the UTF-8 branch of ragExtract and must stay consistent
// with the walk filter: everything the walk can index as text must be text.
func TestRAGTextFileMatchesWalkFilter(t *testing.T) {
	for _, path := range []string{"notes.md", "notes.txt", "guide.rst", "main.go", "config.json", "deploy.sh"} {
		if !ragTextFile(path) {
			t.Errorf("ragTextFile(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"report.pdf", "memo.docx", "table.xlsx", "debug.log", "package-lock.json"} {
		if ragTextFile(path) {
			t.Errorf("ragTextFile(%q) = true, want false", path)
		}
	}
}

func TestFolderIncludeCodeValidation(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  bool
		fails bool
	}{
		{"отсутствует", nil, false, false},
		{"явный null", nil, false, false},
		{"false", false, false, false},
		{"true", true, true, false},
		{"строка", "true", false, true},
		{"число", 1, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := M{}
			if tc.name != "отсутствует" {
				settings["include_code"] = tc.value
			}
			var caught apiError
			got := func() (value bool) {
				defer func() { caught, _ = recover().(apiError) }()
				return folderIncludeCode(settings)
			}()
			if tc.fails {
				if caught.Status != 422 {
					t.Fatalf("expected 422, got %d (detail %q)", caught.Status, caught.Detail)
				}
				return
			}
			if caught.Status != 0 {
				t.Fatalf("unexpected failure: %s", caught.Detail)
			}
			if got != tc.want {
				t.Fatalf("folderIncludeCode = %v, want %v", got, tc.want)
			}
		})
	}
}
