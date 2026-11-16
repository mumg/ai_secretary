package server

func toolContextReferenceSchema() M {
	return M{"type": "object", "required": []string{"id", "revision"}, "properties": M{
		"id": M{"type": "string", "format": "uuid"}, "revision": M{"type": "integer", "minimum": 1},
		"previous_revision": M{"type": "integer", "minimum": 1}, "title": M{"type": "string"},
		"applied_changes": M{"type": "object"},
	}, "description": "Подтверждённая ядром запись рабочего контекста. Для следующего вызова используй id как context_id и revision как context_revision; после context_patch это новая сохранённая версия."}
}

func toolAcceptsContextReference(component M) bool {
	properties := obj(obj(component, "parameters_schema"), "properties")
	return component["file_transport"] == "binary" && properties["context_id"] != nil && properties["context_revision"] != nil
}

// The processor schema describes its raw transport response, before storage.
// Model-facing contracts describe the final result returned by tools.call.
// Validate raw constraints in pluginBinaryOutput; they must not reject metadata
// added by the host (e.g. additionalProperties:false or raw-only alternatives).
func toolCatalogResultSchema(component M) M {
	if format := str(component, "preview_format"); format == "text" || format == "download" {
		properties := M{"id": M{"type": "string", "format": "uuid"}, "preview_id": M{"type": "string", "format": "uuid"}, "status": M{"const": format}, "format": M{"const": format}, "pages": M{"type": "array", "maxItems": 0}, "source_file": M{"type": "object", "required": []string{"id", "filename", "download_url"}}, "text_url": M{"type": "string"}, "language": M{"type": "string"}}
		required := []string{"id", "preview_id", "status", "format", "pages", "source_file"}
		if format == "text" {
			required = append(required, "text_url")
		}
		return M{"type": "object", "required": required, "properties": properties}
	}
	if str(component, "preview_format") != "" {
		previewRef := toolContextReferenceSchema()
		// Inline and file-backed previews also use context_ref, without a
		// working-record ID/revision. Keep those existing forms valid.
		delete(previewRef, "required")
		return M{"type": "object", "required": []string{"id", "preview_id", "status", "pages"}, "properties": M{
			"context_ref": previewRef,
			"id":          M{"type": "string", "format": "uuid", "description": "Идентификатор предпросмотра, не исходного файла."},
			"preview_id":  M{"type": "string", "format": "uuid", "description": "Идентификатор показанного в чате предпросмотра."},
			"status":      M{"type": "string", "const": "rendered"},
			"title":       M{"type": "string"},
			"instruction": M{"type": "string"},
			"source_file": M{"type": "object", "description": "Метаданные исходного файла, если предпросмотр связан с редактором."},
			"pages": M{"type": "array", "items": M{"type": "object", "properties": M{
				"page_key": M{"type": "string"}, "position": M{"type": "integer"}, "title": M{"type": "string"},
				"file_id":   M{"type": "string", "format": "uuid", "description": "Файл изображения страницы, не исходник документа."},
				"image_url": M{"type": "string"}, "download_url": M{"type": "string"}, "media_type": M{"type": "string", "const": "image/png"},
			}}},
		}}
	}
	if !boolean(component, "binary_output") && !toolAcceptsContextReference(component) {
		return obj(component, "output_schema")
	}
	raw := obj(component, "output_schema")
	properties := workflowClone(obj(raw, "properties"))
	if properties == nil {
		properties = M{}
	}
	if toolAcceptsContextReference(component) {
		properties["context_ref"] = toolContextReferenceSchema()
	}
	if !boolean(component, "binary_output") {
		result := M{"type": "object", "properties": properties}
		if required := stringsArray(raw["required"]); len(required) > 0 {
			result["required"] = required
		}
		return result
	}
	hostProperties := M{
		"id":       M{"type": "string", "format": "uuid", "description": "Идентификатор сохранённого файла. Для следующего инструмента с входным file_id передай result.id. Поле result.file_id не предоставляется файловым контрактом."},
		"status":   M{"type": "string", "const": "saved"},
		"filename": M{"type": "string"}, "download_url": M{"type": "string"},
		"media_type": M{"type": "string"}, "size_bytes": M{"type": "integer"}, "sha256": M{"type": "string"},
		"editor": M{"type": "object", "description": "Данные редактора и ревизии, если файл поддерживает редактирование."},
	}
	for key, value := range hostProperties {
		properties[key] = value
	}
	return M{"type": "object", "properties": properties, "required": []string{"id", "status", "filename", "download_url"}}
}
