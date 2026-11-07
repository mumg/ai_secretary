package server

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"sort"
	"strings"
	"unicode/utf8"
)

func skillAuthoringComponents() []M {
	file := toolObject(M{"path": M{"type": "string", "minLength": 1, "maxLength": 512}, "content": M{"type": "string", "maxLength": 65536}}, "path", "content")
	parameters := toolObject(M{
		"skill_id":          M{"type": "string", "minLength": 1, "maxLength": 64},
		"files":             M{"type": "array", "minItems": 1, "maxItems": 32, "items": file},
		"remove_paths":      M{"type": "array", "maxItems": 128, "items": M{"type": "string", "maxLength": 512}},
		"replace_digest":    M{"type": "string", "maxLength": 64},
		"allow_custom_name": M{"type": "boolean", "description": "Для нового навыка без my-: true только если пользователь явно выбрал другое имя. По умолчанию используйте my-."},
	}, "skill_id", "files")
	result := []M{}
	for _, operation := range []string{"preview", "save"} {
		name, instructions := "Проверить черновик навыка", "Проверяет текстовые файлы навыка штатным валидатором пакетов без установки. По умолчанию новый skill_id начинается с my-; allow_custom_name=true используется только для другого имени, явно выбранного пользователем. files — изменяемые файлы с path и content; SKILL.md содержит YAML name/description. Для существующего skill_id неизменённые ресурсы, включая бинарные, сохраняются; remove_paths явно удаляет ресурсы. Возвращает digest кандидата, existing.digest текущей версии, changes, совместимость и зависимости. Эти данные нужны для просмотра результата перед сохранением."
		if operation == "save" {
			name, instructions = "Сохранить навык", "Создаёт или обновляет навык приложения по просьбе пользователя. Для нового навыка используй my- по умолчанию; allow_custom_name=true разрешает другое имя, явно выбранное пользователем. Передай проверенные файлы из core.skills.preview; replace_digest — existing.digest просмотренной версии для обновления. Указанные files заменяют файлы с теми же путями; остальные ресурсы сохраняются, remove_paths удаляет только явно перечисленные. Проверяет пути, UTF-8, лимиты, совместимость и запрет исполняемого кода; ничего не исполняет. Конфликт версии требует перечитать навык и согласовать изменения, не подставляй новый хеш вслепую. Сохранение делает методику доступной другим чатам; не включай секреты и личные данные из примеров. Отключённый навык остаётся отключённым."
		}
		result = append(result, M{"id": "core.skills." + operation, "name": name, "version": 1, "builtin": true, "tool": true,
			"llm_instructions": instructions, "parameters_schema": parameters, "output_schema": M{"type": "object"},
			"side_effects": operation == "save", "idempotent": true, "outputs": []string{"Далее"}, "writes": []string{"context.tool_result"}, "icon": "/admin/assets/workflow-icons/core.review.svg"})
	}
	return result
}

// Reuse the package installer and its concurrency/compatibility policy. Text
// edits do not require resending or decoding existing binary resources.
func (q *request) skillAuthoringPackage(args M) skillPackage {
	id := str(args, "skill_id")
	if len(id) > 64 || !skillNamePattern.MatchString(id) {
		fail(422, "Некорректный ID навыка")
	}
	if !strings.HasPrefix(id, "my-") && !boolean(args, "allow_custom_name") && len(q.rows("SELECT id FROM installed_skills WHERE id=$1", id)) == 0 {
		fail(422, "По умолчанию ID нового навыка начинается с my-. Для имени, явно выбранного пользователем, передайте allow_custom_name=true")
	}
	files := map[string][]byte{}
	for _, row := range q.rows("SELECT path,encode(content,'base64') AS bytes FROM skill_files WHERE skill_id=$1", id) {
		files[str(row, "path")] = must(base64.StdEncoding.DecodeString(str(row, "bytes")))
	}
	changes := workflowRecords(args["files"])
	if len(changes) == 0 || len(changes) > 32 {
		fail(422, "Передайте от 1 до 32 текстовых файлов")
	}
	seen, size := map[string]bool{}, 0
	for _, file := range changes {
		name := str(file, "path")
		text, ok := file["content"].(string)
		if !ok || !skillPackagePath(name) || seen[strings.ToLower(name)] || !skillTextFile(name, skillMediaType(name)) || !utf8.ValidString(text) || len(text) > 64<<10 {
			fail(422, "Некорректный текстовый ресурс навыка")
		}
		seen[strings.ToLower(name)] = true
		size += len(text)
		if size > 256<<10 {
			fail(422, "Изменяемые ресурсы превышают 256 КиБ")
		}
		files[name] = []byte(text)
	}
	removed := stringsArray(args["remove_paths"])
	if len(removed) > 128 {
		fail(422, "Слишком много удаляемых ресурсов")
	}
	for _, name := range removed {
		if !skillPackagePath(name) || seen[strings.ToLower(name)] || name == "SKILL.md" {
			fail(422, "Некорректный путь удаления ресурса")
		}
		delete(files, name)
	}
	if len(files) > 128 {
		fail(422, "В навыке допускается до 128 файлов")
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	names := make([]string, 0, len(files))
	size = 0
	for name, data := range files {
		size += len(data)
		if size > maxSkillPackageBytes {
			fail(422, "Ресурсы навыка превышают 32 МиБ")
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		writer := must(archive.CreateHeader(header))
		_, err := writer.Write(files[name])
		check(err)
	}
	check(archive.Close())
	p, err := inspectSkillPackage(buffer.Bytes())
	if err != nil {
		fail(422, err.Error())
	}
	if p.Name != id {
		fail(422, "name в SKILL.md должен совпадать с skill_id")
	}
	return p
}

func (q *request) skillAuthoring(args M, save bool) M {
	p := q.skillAuthoringPackage(args)
	if save {
		return q.installSkillPackage(p, str(args, "replace_digest"), nil)
	}
	preview := q.previewSkillPackage(p)
	changes := []M{}
	old := map[string]string{}
	for _, file := range q.rows("SELECT path,sha256 FROM skill_files WHERE skill_id=$1", p.Name) {
		old[str(file, "path")] = str(file, "sha256")
	}
	for name, data := range p.Files {
		state := "added"
		if digest, exists := old[name]; exists {
			state = "unchanged"
			if digest != ragDigest(string(data)) {
				state = "updated"
			}
		}
		changes = append(changes, M{"path": name, "change": state})
	}
	for name := range old {
		if _, exists := p.Files[name]; !exists {
			changes = append(changes, M{"path": name, "change": "removed"})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return str(changes[i], "path") < str(changes[j], "path") })
	preview["changes"] = changes
	return preview
}
