package server

import (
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

// Validate the declared delivery path against the installed contracts.
func artifactPlannedDelivery(steps []M, media string, value bool, catalog []M, format M, derivative string) []M {
	result := []M{}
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

// Bind storage roles for the steps chosen by the model. Incompatible
// contracts are returned to the planner without substituting another path.
func artifactPlanDelivery(plan, source M, catalog []M, rendered ...M) (M, string) {
	out := workflowClone(plan)
	if plan["final_media_type"] == artifactDownloadMedia {
		return nil, "final_media_type должен описывать файл, а не ссылку на скачивание. Для показа сохранённого документа используй его media_type; служебный MIME ссылки допустим только в show."
	}
	prefix := []M{}
	media, value := str(source, "media_type"), validUUID(str(source, "context_id"))
	unchanged := true
	var derivative string
	steps := workflowRecords(out["steps"])
	var primary []M
	for i, step := range steps {
		if step["operation"] == "render" && media != plan["final_media_type"] && step["media_type"] == plan["final_media_type"] {
			step["creates_requested_file"] = true
			media, unchanged = str(step, "media_type"), false
			derivative = media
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
	if len(rendered) > 0 {
		item := rendered[0]
		ref := obj(item, "source_ref")
		if validUUID(str(item, "file_id")) && ref["id"] == source["id"] && ref["revision"] == source["revision"] && unchanged {
			derivative = str(item, "media_type")
		}
	}
	path := artifactPlannedDelivery(primary, media, value, catalog, format, derivative)
	if len(path) == 0 {
		return nil, "Запрошенные шаги показа несовместимы с входами и выходами capabilities. Уточни план по доступным контрактам."
	}
	out["steps"] = append(prefix, path...)
	return out, ""
}

func artifactMediaMatches(pattern, media string) bool {
	return pattern == media || pattern == "*/*" || strings.HasSuffix(pattern, "/*") && strings.HasPrefix(media, strings.TrimSuffix(pattern, "*"))
}
