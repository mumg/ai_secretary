package server

import (
	"sort"
	"strings"
)

const artifactDownloadMedia = "application/vnd.ai-secretary.download-link+json"

// These are source-format declarations, not renderers. Readable describes
// whether showing the source itself is useful; UTF-8 XML need not be readable.
func artifactSourceFormats() []M {
	return []M{
		{"media_type": "application/vnd.jgraph.mxfile", "readable": false, "language": "xml", "source_text": true},
		{"media_type": "text/vnd.mermaid", "readable": true, "language": "mermaid", "source_text": true},
		{"media_type": "text/x-mermaid", "readable": true, "language": "mermaid", "source_text": true},
		{"media_type": "text/x-plantuml", "readable": true, "language": "plantuml", "source_text": true},
		{"media_type": "text/vnd.plantuml", "readable": true, "language": "plantuml", "source_text": true},
		{"media_type": "text/plain", "readable": true, "language": "text", "source_text": true},
		{"media_type": "text/markdown", "readable": true, "language": "markdown", "source_text": true},
		{"media_type": "application/json", "readable": true, "language": "json", "source_text": true},
	}
}

func artifactFormat(media string, catalog []M) M {
	for _, tool := range catalog {
		a := obj(tool, "artifact_io")
		if a["output_kind"] == "file" && a["output_media_type"] == media && boolean(a, "output_readable") {
			return M{"media_type": media, "readable": true, "source_text": true, "language": a["output_language"]}
		}
	}
	for _, format := range artifactSourceFormats() {
		if format["media_type"] == media {
			return workflowClone(format)
		}
	}
	return M{"media_type": media, "readable": false}
}

func artifactDeliveryRank(media string) int {
	switch media {
	case "image/png":
		return 0
	case "text/plain":
		return 1
	case artifactDownloadMedia:
		return 2
	}
	return 99
}

// Keep a compatible primary delivery, including its semantic queries and
// separate render/store/show steps. Fallback search must not replace it just
// because another graphical path happens to be shorter.
func artifactPlannedDelivery(steps []M, media string, value bool, catalog []M, format M) []M {
	result := []M{}
	derivative := ""
	for i, original := range steps {
		if original["kind"] != "tool" {
			return nil
		}
		input := media
		if original["input"] == "rendered" {
			input = derivative
		}
		if input == "" {
			return nil
		}
		outputKind := "file"
		if i == len(steps)-1 {
			outputKind = "preview"
		}
		found := false
		for _, tool := range catalog {
			a := obj(tool, "artifact_io")
			if boolean(a, "updates_input") || a["operation"] != original["operation"] || a["output_kind"] != outputKind || a["output_media_type"] != original["media_type"] {
				continue
			}
			if a["input_kind"] == "value" {
				if !value || original["input"] != "value" {
					continue
				}
			} else if original["input"] == "value" || !artifactAcceptsMedia(a, input) {
				continue
			}
			readable := boolean(artifactFormat(input, catalog), "readable")
			if original["input"] != "rendered" {
				readable = boolean(format, "readable")
			}
			if boolean(a, "input_readable") && !readable {
				continue
			}
			found = true
			break
		}
		if !found {
			return nil
		}
		step := workflowClone(original)
		step["delivery_only"], step["output_kind"] = true, outputKind
		result = append(result, step)
		if outputKind == "file" {
			derivative = str(step, "media_type")
		}
	}
	if len(result) == 0 || artifactDeliveryRank(str(result[len(result)-1], "media_type")) == 99 {
		return nil
	}
	return result
}

// Find typed paths before semantic ranking chooses the concrete implementation
// of each step. A visual path always beats text or download, even if longer.
// Converter outputs are delivery derivatives: the requested file stays intact.
func artifactDeliveryPath(media string, value bool, catalog []M, declared ...M) []M {
	type candidate struct {
		media, input string
		steps        []M
		seen         map[string]bool
		readable     bool
	}
	format := artifactFormat(media, catalog)
	// A generated source is transported as plain text before its format-specific
	// method has parsed it. Its declared language/readability still governs the
	// fallback: XML drawio must not be presented as a readable prose document.
	if len(declared) > 0 && (declared[0]["media_type"] == media || media == "text/plain" && boolean(declared[0], "source_text")) {
		format = declared[0]
	}
	queue := []candidate{{media, "document", nil, map[string]bool{media: true}, boolean(format, "readable")}}
	var best []M
	bestRank := 99
	tools := append([]M{}, catalog...)
	sort.SliceStable(tools, func(i, j int) bool { return str(tools[i], "id") < str(tools[j], "id") })
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if len(c.steps) >= 4 {
			continue
		}
		for _, tool := range tools {
			a := obj(tool, "artifact_io")
			kind, operation, output := str(a, "input_kind"), str(a, "operation"), str(a, "output_media_type")
			input := c.input
			if kind == "value" {
				if !value || len(c.steps) != 0 || operation != "show" {
					continue
				}
				input = "value"
			} else if (kind != "file" && kind != "text") || !artifactAcceptsMedia(a, c.media) {
				continue
			}
			if boolean(a, "input_readable") && !c.readable {
				continue
			}
			if operation != "show" && operation != "render" && operation != "transform" || boolean(a, "updates_input") {
				continue
			}
			step := M{"kind": "tool", "operation": operation, "input": input, "format": "text", "media_type": output,
				"query": str(tool, "name") + " " + str(tool, "description"), "goal": "Предоставить сохранённый результат в чате", "delivery_only": true, "output_kind": a["output_kind"]}
			if kind == "value" {
				step["format"] = "json"
			}
			steps := append(append([]M{}, c.steps...), step)
			if a["output_kind"] == "preview" {
				rank := artifactDeliveryRank(output)
				if rank == 99 {
					continue
				}
				if rank < bestRank || rank == bestRank && (best == nil || len(steps) < len(best) || len(steps) == len(best) && steps[0]["input"] != "value" && best[0]["input"] == "value") {
					best, bestRank = steps, rank
				}
				continue
			}
			if a["output_kind"] != "file" || c.seen[output] {
				continue
			}
			seen := map[string]bool{}
			for key := range c.seen {
				seen[key] = true
			}
			seen[output] = true
			queue = append(queue, candidate{output, "rendered", steps, seen, boolean(artifactFormat(output, catalog), "readable")})
		}
	}
	return best
}

// Normalize only presentation steps. Never offer an intermediate JSON instead
// of a requested PPTX or skip required assembly/inspection to get a download.
func artifactPlanDelivery(plan, source M, catalog []M, rendered ...M) (M, string) {
	out := workflowClone(plan)
	if plan["final_media_type"] == artifactDownloadMedia {
		return nil, "final_media_type должен описывать файл, а не ссылку на скачивание. Для показа сохранённого документа используй его media_type; служебный MIME ссылки допустим только в show."
	}
	prefix := []M{}
	media, value := str(source, "media_type"), validUUID(str(source, "context_id"))
	unchanged := true
	steps := workflowRecords(plan["steps"])
	var primary []M
	for i, step := range steps {
		if step["operation"] == "render" && media != plan["final_media_type"] && step["media_type"] == plan["final_media_type"] {
			step["creates_requested_file"] = true
			media, unchanged = str(step, "media_type"), false
			prefix = append(prefix, step)
			continue
		}
		if step["operation"] == "render" || step["operation"] == "show" || boolean(step, "delivery_only") {
			primary = steps[i:]
			break
		}
		if step["kind"] == "generate" {
			unchanged = false
			media, value = str(step, "media_type"), step["format"] == "json"
			if value {
				media = "application/json"
			}
		} else if step["operation"] == "create" || step["operation"] == "transform" || step["operation"] == "edit" {
			if step["operation"] == "transform" && step["media_type"] == media {
				available := false
				for _, tool := range catalog {
					a := obj(tool, "artifact_io")
					available = available || a["operation"] == step["operation"] && a["output_media_type"] == media && artifactAcceptsMedia(a, media)
				}
				if !available { // Optional formatting, not a missing format conversion.
					continue
				}
			}
			media = str(step, "media_type")
			unchanged = false
		}
		prefix = append(prefix, step)
	}
	if media != str(plan, "final_media_type") {
		return nil, "До показа должен быть создан файл запрошенного формата"
	}
	format := artifactFormat(media, catalog)
	if unchanged && len(obj(obj(source, "validation"), "format")) > 0 {
		format = obj(obj(source, "validation"), "format")
	}
	path := artifactDeliveryPath(media, value, catalog, format)
	if candidate := artifactPlannedDelivery(primary, media, value, catalog, format); len(candidate) > 0 && (len(path) == 0 || artifactDeliveryRank(str(candidate[len(candidate)-1], "media_type")) <= artifactDeliveryRank(str(path[len(path)-1], "media_type"))) {
		path = candidate
	}
	if len(prefix) == 0 && len(rendered) > 0 && validUUID(str(rendered[0], "file_id")) {
		ref := obj(rendered[0], "source_ref")
		if ref["id"] == source["id"] && num(ref, "revision") == num(source, "revision") {
			ready := artifactDeliveryPath(str(rendered[0], "media_type"), false, catalog)
			if len(ready) > 0 && (len(path) == 0 || artifactDeliveryRank(str(ready[len(ready)-1], "media_type")) <= artifactDeliveryRank(str(path[len(path)-1], "media_type"))) {
				ready[0]["input"] = "rendered"
				path = ready
			}
		}
	}
	if len(path) == 0 {
		return nil, "Нет совместимого пути показа или скачивания сохранённого файла"
	}
	out["steps"] = append(prefix, path...)
	return out, ""
}

func (q *request) artifactPipelineFallbackDelivery(original, state M) bool {
	if semanticArtifact(state) {
		return q.artifactSemanticFallback(original, state)
	}
	current, doc := artifactPipelineCurrent(state), obj(state, "document")
	if current == nil || current["operation"] != "show" && current["operation"] != "render" || !validUUID(str(doc, "file_id")) || doc["media_type"] != obj(state, "plan")["final_media_type"] {
		return false
	}
	plan := workflowClone(obj(state, "plan"))
	plan["steps"] = []M{}
	adjusted, problem := artifactPlanDelivery(plan, doc, q.artifactPipelineCatalog(), obj(state, "rendered"))
	if problem != "" {
		return false
	}
	remaining := workflowRecords(obj(state, "plan")["steps"])[int(num(state, "cursor")):]
	if hash(remaining) == hash(adjusted["steps"]) {
		return false
	}
	state["plan"], state["cursor"], state["phase"] = adjusted, 0, "execute"
	q.artifactEvent(original, "delivery.fallback", M{"source_ref": pick(doc, "id", "revision"), "steps": adjusted["steps"]})
	return true
}

func artifactMediaMatches(pattern, media string) bool {
	return pattern == media || pattern == "*/*" || strings.HasSuffix(pattern, "/*") && strings.HasPrefix(media, strings.TrimSuffix(pattern, "*"))
}
