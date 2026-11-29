package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const chatModelReferenceInstruction = `Ссылки на объекты — короткие непрозрачные идентификаторы ref_… текущего чата. Копируй их точно: они не являются выражениями или порядковыми номерами. Ресурс навыка из asset_codes (изображение, иконку, шрифт) передавай в file_id его кодом, например icon.cloud, в том числе внутри сохраняемого макета. Остальные файлы навыка адресуй выданной прямой ссылкой /api/v1/skills/…/files/…. Не придумывай UUID и коды, не сокращай ссылки. Сервер разрешает ссылки перед проверкой и вызовом инструмента; права доступа и ревизии проверяются отдельно. Ссылку на скачивание или просмотр копируй из download_url/preview_url, не составляй её из ref_… .`

type chatModelReferences struct {
	toModel map[string]string
	toStore map[string]string
}

func skillResourceURL(skill, name string) string {
	parts := strings.Split(name, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return "/api/v1/skills/" + url.PathEscape(skill) + "/files/" + strings.Join(parts, "/")
}

// Text supplied by the user or read from a document stays byte-for-byte intact.
// Only structured references are projected; URLs are already direct links.
func chatReferenceTextField(key string) bool {
	switch key {
	case "user_request", "query", "content", "text", "notes", "answer", "instructions", "llm_instructions", "description", "title", "name", "body", "source_text", "prompt":
		return true
	}
	return false
}

func chatReferenceField(key string) bool {
	return key == "id" || key == "ids" || strings.HasSuffix(key, "_id") || strings.HasSuffix(key, "_ids") || key == "ref" || strings.HasSuffix(key, "_refs") || key == "const" || key == "enum" || key == "revision"
}

// Never rewrite prose or substrings. A patch value inherits its reference field
// from the JSON Pointer, including replacing a single file_id rather than a map.
func chatWalkReferences(value any, key string, replace func(string, string) (string, error)) (any, error) {
	switch x := value.(type) {
	case string:
		if chatReferenceTextField(key) {
			return x, nil
		}
		return replace(x, key)
	case M:
		out := M{}
		for k, v := range x {
			name, err := replace(k, "map_key")
			if err != nil {
				return nil, err
			}
			field := k
			if k == "value" && str(x, "path") != "" {
				field = str(x, "path")[strings.LastIndex(str(x, "path"), "/")+1:]
			}
			if k == "value" && key == "argument_bindings" {
				field = str(x, "argument")
			}
			item, err := chatWalkReferences(v, field, replace)
			if err != nil {
				return nil, err
			}
			out[name] = item
		}
		return out, nil
	case map[string]any:
		item, err := chatWalkReferences(M(x), key, replace)
		if err != nil {
			return nil, err
		}
		return map[string]any(item.(M)), nil
	case []M:
		out := make([]M, len(x))
		for i, v := range x {
			item, err := chatWalkReferences(v, key, replace)
			if err != nil {
				return nil, err
			}
			out[i] = item.(M)
		}
		return out, nil
	case []string:
		out := make([]string, len(x))
		for i, v := range x {
			item, err := chatWalkReferences(v, key, replace)
			if err != nil {
				return nil, err
			}
			out[i] = item.(string)
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, v := range x {
			item, err := chatWalkReferences(v, key, replace)
			if err != nil {
				return nil, err
			}
			out[i] = item
		}
		return out, nil
	}
	return value, nil
}

func (q *request) chatModelReferenceSet(call AnalysisRequest, values ...any) *chatModelReferences {
	artifactPurpose := call.Purpose == "artifact_plan" || call.Purpose == "artifact_generate"
	if (!chatPurpose(call.Purpose) && !artifactPurpose) || q.workflowRun["object_type"] != "chat" || !validUUID(str(q.workflowRun, "object_id")) {
		return nil
	}
	rows := q.rows(`SELECT session_id FROM chat_requests WHERE id=$1`, q.workflowRun["object_id"])
	if len(rows) == 0 {
		return nil
	}
	session := rows[0]["session_id"]
	refs := &chatModelReferences{map[string]string{}, map[string]string{}}
	for _, row := range q.rows(`SELECT id,canonical_id FROM chat_model_references WHERE session_id=$1`, session) {
		alias := "ref_" + strconv.FormatInt(int64(num(row, "id")), 36)
		refs.toModel[str(row, "canonical_id")], refs.toStore[alias] = alias, str(row, "canonical_id")
	}
	ids := map[string]bool{}
	for id := range refs.toModel {
		ids[id] = true
	}
	for _, value := range values {
		_, _ = chatWalkReferences(value, "", func(s, key string) (string, error) {
			if validUUID(s) && (chatReferenceField(key) || key == "map_key") {
				ids[strings.ToLower(s)] = true
			}
			return s, nil
		})
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	// Canonical IDs stay unchanged in storage, public APIs and plugin transports.
	for _, id := range ordered {
		if refs.toModel[id] != "" {
			continue
		}
		var referenceID int64
		check(q.db.QueryRow(q.Context, `INSERT INTO chat_model_references(session_id,canonical_id) VALUES($1,$2) ON CONFLICT(session_id,canonical_id) DO UPDATE SET canonical_id=excluded.canonical_id RETURNING id`, session, id).Scan(&referenceID))
		alias := "ref_" + strconv.FormatInt(referenceID, 36)
		refs.toModel[id], refs.toStore[alias] = alias, id
	}
	// Resource links are resolved from the enabled installation on each inference.
	// Keep the short alias too, so earlier decisions in this chat remain readable.
	for _, file := range q.rows(`SELECT f.id,f.skill_id,f.path FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE s.enabled AND f.id=ANY($1::uuid[])`, ordered) {
		id := str(file, "id")
		link := skillResourceURL(str(file, "skill_id"), str(file, "path"))
		refs.toModel[id], refs.toStore[link] = link, id
	}
	q.chatRegisterAssetCodes(refs)
	return refs
}

// Catalogued skill resources are addressed by their short codes. Earlier
// direct links of the same files stay resolvable.
func (q *request) chatRegisterAssetCodes(refs *chatModelReferences) {
	index, owners := q.skillAssetIndex(), map[string]int{}
	for _, codes := range index {
		for code := range codes {
			owners[code]++
		}
	}
	for skill, codes := range index {
		for code, asset := range codes {
			id := str(asset, "id")
			refs.toStore[skillResourceURL(skill, str(asset, "path"))] = id
			if owners[code] == 1 {
				refs.toModel[id], refs.toStore[code] = code, id
			} else {
				refs.toModel[id] = skillResourceURL(skill, str(asset, "path"))
			}
		}
	}
}

func (refs *chatModelReferences) project(value any) any {
	if refs == nil {
		return value
	}
	result, _ := chatWalkReferences(value, "", func(s, key string) (string, error) {
		if chatReferenceField(key) || key == "map_key" {
			if replacement := refs.toModel[strings.ToLower(s)]; replacement != "" {
				return replacement, nil
			}
		}
		return s, nil
	})
	var contracts func(any)
	contracts = func(value any) {
		switch x := value.(type) {
		case M:
			for key, item := range x {
				if key == "input_schema" || key == "parameters_schema" || key == "output_schema" {
					chatRelaxReferenceSchema(item)
				} else {
					contracts(item)
				}
			}
		case map[string]any:
			contracts(M(x))
		case []any:
			for _, item := range x {
				contracts(item)
			}
		case []M:
			for _, item := range x {
				contracts(item)
			}
		}
	}
	contracts(result)
	return result
}

func (refs *chatModelReferences) resolve(value M) (M, error) {
	if refs == nil {
		return value, nil
	}
	result, err := chatWalkReferences(value, "", func(s, key string) (string, error) {
		if chatReferenceField(key) || key == "map_key" {
			if id := refs.toStore[s]; id != "" {
				return id, nil
			}
			if strings.HasPrefix(s, "ref_") || strings.HasPrefix(s, "/api/v1/skills/") {
				return "", fmt.Errorf("Неизвестная ссылка %q в поле %s: используй точную ссылку из текущего чата", s, key)
			}
			if chatLooksLikeAssetCode(key, s) {
				return "", fmt.Errorf("Неизвестный код ресурса %q в поле %s: используй код из asset_codes активного навыка", s, key)
			}
		}
		return s, nil
	})
	if err != nil {
		return nil, &llmFailure{message: err.Error(), invalidDecision: value}
	}
	return result.(M), nil
}

// UUID constraints describe internal transport. The model copies opaque refs;
// the original exact contracts validate the resolved decision before execution.
func (refs *chatModelReferences) schema(raw json.RawMessage) json.RawMessage {
	if refs == nil || len(raw) == 0 {
		return raw
	}
	var value any
	check(json.Unmarshal(raw, &value))
	value = refs.project(value)
	chatRelaxReferenceSchema(value)
	return workflowJSON(value)
}

func chatRelaxReferenceSchema(value any) {
	switch x := value.(type) {
	case M:
		if x["format"] == "uuid" {
			delete(x, "format")
			delete(x, "minLength")
			delete(x, "maxLength")
			delete(x, "pattern")
		}
		for _, item := range x {
			chatRelaxReferenceSchema(item)
		}
	case map[string]any:
		chatRelaxReferenceSchema(M(x))
	case []any:
		for _, item := range x {
			chatRelaxReferenceSchema(item)
		}
	case []M:
		for _, item := range x {
			chatRelaxReferenceSchema(item)
		}
	}
}
