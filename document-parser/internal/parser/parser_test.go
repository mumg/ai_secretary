package parser

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPythonCompatibility(t *testing.T) {
	var cases []struct {
		File      string
		Limit     int
		Text      string
		Truncated bool
		Metadata  map[string]any
	}
	data, err := os.ReadFile("../../testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, test := range cases {
		t.Run(test.File+"/"+strconv.Itoa(test.Limit), func(t *testing.T) {
			var input []byte
			if test.File == "blank.pdf" {
				input = blankPDF()
			} else {
				var err error
				input, err = os.ReadFile("../../testdata/" + test.File)
				if err != nil {
					t.Fatal(err)
				}
			}
			result, err := Extract(context.Background(), input, filepath.Ext(test.File), "", test.Limit)
			if err != nil {
				t.Fatal(err)
			}
			if result.Text != test.Text {
				t.Errorf("text mismatch\ngot  %q\nwant %q", result.Text, test.Text)
			}
			if result.Truncated != test.Truncated {
				t.Errorf("truncated=%v want %v", result.Truncated, test.Truncated)
			}
			metadata, _ := json.Marshal(result.Metadata)
			want, _ := json.Marshal(test.Metadata)
			if !bytes.Equal(metadata, want) {
				t.Errorf("metadata=%s want %s", metadata, want)
			}
			if result.MediaType != "application/octet-stream" {
				t.Fatal(result.MediaType)
			}
		})
	}
}

func blankPDF() []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << >> >>",
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return pdf.Bytes()
}

func TestRejectInvalidDocuments(t *testing.T) {
	for _, suffix := range []string{".pdf", ".docx", ".xlsx", ".txt"} {
		if _, err := Extract(context.Background(), []byte("invalid"), suffix, "", 100); err == nil {
			t.Errorf("accepted %s", suffix)
		}
	}
	for _, name := range []string{"encrypted.pdf", "encrypted-empty.pdf"} {
		data, err := os.ReadFile("../../testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Extract(context.Background(), data, ".pdf", "", 100); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
func TestArchiveAndXMLLimits(t *testing.T) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, name := range []string{"[Content_Types].xml", "../document.xml"} {
		file, _ := archive.Create(name)
		file.Write([]byte("<x/>"))
	}
	archive.Close()
	if _, err := openPackage(buffer.Bytes()); err == nil {
		t.Fatal("accepted traversal entry")
	}
	_, err := parseTree(context.Background(), strings.NewReader(strings.Repeat("<x>", 130)+strings.Repeat("</x>", 130)))
	if err == nil {
		t.Fatal("accepted deep XML")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := parseTree(ctx, strings.NewReader("<x/>")); err == nil {
		t.Fatal("ignored cancellation")
	}
}
func TestBoundedUnicode(t *testing.T) {
	text := NewText(4)
	if !text.Add("😀я") {
		t.Fatal("early truncation")
	}
	if text.Add("ёж") {
		t.Fatal("expected truncation")
	}
	if text.String() != "😀я\nё" || !text.Truncated {
		t.Fatalf("%+v", text)
	}
}

func TestRejectExpandedArchive(t *testing.T) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	file, err := archive.Create("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte("<Types/>"))
	_, err = archive.CreateRaw(&zip.FileHeader{Name: "word/document.xml", Method: zip.Store, UncompressedSize64: MaxExpandedBytes + 1})
	if err != nil {
		t.Fatal(err)
	}
	if err = archive.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = openPackage(buffer.Bytes()); err == nil {
		t.Fatal("accepted oversized archive")
	}
}
