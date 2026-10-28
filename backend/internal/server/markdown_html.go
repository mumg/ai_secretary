package server

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

// Mail and calendar bodies share the same safe Markdown rendering. Raw HTML
// and unsafe link destinations remain disabled by Goldmark's defaults.
func markdownDocumentHTML(body string) string {
	var rendered bytes.Buffer
	markdown := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(html.WithHardWraps()))
	check(markdown.Convert([]byte(body), &rendered))
	return `<html><body><div style="font-family:Arial,sans-serif;font-size:14px;line-height:1.5;color:#202124">` + rendered.String() + `</div></body></html>`
}
