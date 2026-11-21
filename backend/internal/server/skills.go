package server

import (
	"encoding/base64"
	"io"
	"mime"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

const skillFileColumns = "id,skill_id,path,media_type,size_bytes,sha256"

func skillMediaType(name string) string {
	value := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
	if value == "" {
		return "application/octet-stream"
	}
	return value
}
func skillTextFile(name, media string) bool {
	if strings.HasPrefix(media, "text/") {
		return true
	}
	switch strings.ToLower(path.Ext(name)) {
	case "", ".md", ".json", ".yaml", ".yml", ".toml", ".ini", ".xml", ".svg", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".py", ".sh", ".ps1", ".sql", ".go":
		return true
	}
	return false
}
func (q *request) skillRecord(id string, enabled bool) M {
	rows := q.rows("SELECT * FROM installed_skills WHERE id=$1 AND (NOT $2 OR enabled)", id, enabled)
	if len(rows) == 0 {
		fail(404, "Навык не найден или отключён")
	}
	return rows[0]
}
func (q *request) skillDependencies(requirements M) M {
	if len(workflowRecords(requirements["tools"])) == 0 {
		return M{"available": true, "missing_tools": []M{}, "tools": []M{}}
	}
	if q.skillDependencyCatalog == nil {
		q.skillDependencyCatalog = map[string][]M{}
		public := map[string]M{}
		for _, tool := range q.toolCatalog() {
			public[str(tool, "id")] = tool
		}
		for _, tool := range q.workflowCatalog() {
			if !boolean(tool, "tool") || str(tool, "package_id") == "" {
				continue
			}
			key := str(tool, "package_id") + ":" + strings.TrimPrefix(str(tool, "id"), str(tool, "plugin_id")+":")
			if contract := public[str(tool, "id")]; contract != nil {
				q.skillDependencyCatalog[key] = append(q.skillDependencyCatalog[key], contract)
			}
		}
	}
	missing, optional, public := []M{}, []M{}, []M{}
	seen := map[string]bool{}
	for _, needed := range workflowRecords(requirements["tools"]) {
		matches := q.skillDependencyCatalog[str(needed, "package_id")+":"+str(needed, "tool_id")]
		if len(matches) == 0 {
			if boolean(needed, "optional") {
				optional = append(optional, needed)
			} else {
				missing = append(missing, needed)
			}
		}
		for _, tool := range matches {
			if !seen[str(tool, "id")] {
				seen[str(tool, "id")] = true
				public = append(public, tool)
			}
		}
	}
	return M{"available": len(missing) == 0, "missing_tools": missing, "missing_optional_tools": optional, "tools": public}
}
func (q *request) skillPublic(skill M) M {
	result := pick(skill, "id", "description", "metadata", "requirements", "digest", "enabled", "origin_catalog_id", "origin_url", "created_at", "updated_at")
	result["dependencies"] = q.skillDependencies(obj(skill, "requirements"))
	return result
}
func (q *request) skillSearch(query string, limit int) []M {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	if strings.TrimSpace(query) == "" {
		return q.rows("SELECT id,description,digest FROM installed_skills WHERE enabled ORDER BY id LIMIT $1", limit)
	}
	words := []string{}
	for _, word := range toolWords(query) {
		if !toolStopWord(word) {
			words = append(words, word)
		}
	}
	// Stem the query and descriptions in the database's UTF-8 dictionaries.
	// Russian stop words must not survive through the English dictionary.
	rows := q.rows(`WITH terms AS (
 SELECT DISTINCT unnest(tsvector_to_array(to_tsvector(
 CASE WHEN term ~ '[А-Яа-яЁё]' THEN 'russian'::regconfig ELSE 'english'::regconfig END,term))) AS lexeme
 FROM unnest($1::text[]) term
 ) SELECT s.id,s.description,s.digest,(SELECT count(*) FROM terms q WHERE q.lexeme=ANY(tsvector_to_array(
 to_tsvector('russian',s.id||' '||s.description)||to_tsvector('english',s.id||' '||s.description)))) AS match_score
 FROM installed_skills s WHERE s.enabled ORDER BY s.id`, words)
	matches := []M{}
	for _, row := range rows {
		if skillExplicitlyNamed(query, str(row, "id")) {
			row["match_score"] = num(row, "match_score") + 10
		}
		if num(row, "match_score") > 0 {
			matches = append(matches, row)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return num(matches[i], "match_score") > num(matches[j], "match_score") })
	if len(matches) > limit {
		matches = matches[:limit]
	}
	for _, row := range matches {
		delete(row, "match_score")
	}
	return matches
}

func (q *request) skillRead(id string) M {
	skill := q.skillRecord(id, true)
	result := q.skillPublic(skill)
	result["instructions"] = skill["instructions"]
	files := q.rows("SELECT "+skillFileColumns+" FROM skill_files WHERE skill_id=$1 ORDER BY path", id)
	result["files"] = files
	if paths := stringsArray(obj(obj(obj(skill, "metadata"), "metadata"), "secretary")["required_resources"]); len(paths) > 0 {
		byPath := make(map[string]M, len(files))
		for _, file := range files {
			byPath[str(file, "path")] = file
		}
		resources := make([]M, 0, len(paths))
		for _, path := range paths {
			if file := byPath[path]; file != nil {
				resources = append(resources, M{"path": path, "read_call": M{"tool_id": "skills.read_file", "arguments": M{"file_id": file["id"]}}})
			}
		}
		result["required_resources"] = resources
	}
	result["tools"] = obj(result, "dependencies")["tools"]
	return result
}

const skillFileIDRequired = "Для file_id укажите UUID из files[].id результата core.skills.read. Путь к файлу указан отдельно в files[].path."

func (q *request) skillReadFile(id string, offset, limit float64) M {
	if !validUUID(id) {
		fail(422, skillFileIDRequired)
	}
	if offset < 0 || limit < 0 {
		fail(422, "Некорректные параметры чтения ресурса")
	}
	rows := q.rows("SELECT "+skillFileColumns+",encode(content,'base64') AS bytes FROM skill_files WHERE id=$1 AND EXISTS(SELECT 1 FROM installed_skills s WHERE s.id=skill_id AND s.enabled)", id)
	if len(rows) == 0 {
		fail(404, "Ресурс навыка недоступен")
	}
	file := rows[0]
	data := must(base64.StdEncoding.DecodeString(str(file, "bytes")))
	delete(file, "bytes")
	text := skillTextFile(str(file, "path"), str(file, "media_type")) && utf8.Valid(data) && !strings.ContainsRune(string(data), 0)
	file["text_available"] = text
	if !text {
		file["usage"] = "Передайте id как file_id в поддерживающий этот формат инструмент плагина"
		return file
	}
	file["usage"] = "Это текстовый ресурс: используй text как содержимое. Передавай id в файловый инструмент только при совпадении формата ресурса с контрактом инструмента; Markdown-инструкция не является диаграммой или документом-шаблоном."
	runes := []rune(string(data))
	start := int(min(offset, float64(len(runes))))
	end := len(runes)
	if limit > 0 {
		end = start + int(min(limit, float64(end-start)))
	}
	file["offset"], file["total"] = start, len(runes)
	file["text"] = string(runes[start:end])
	file["next_offset"] = nil
	if end < len(runes) {
		file["next_offset"] = end
	}
	return file
}
func skillArgumentFile(value any, id string) bool {
	switch x := value.(type) {
	case M:
		for key, v := range x {
			if key == "file_id" && v == id {
				return true
			}
			if skillArgumentFile(v, id) {
				return true
			}
		}
	case map[string]any:
		return skillArgumentFile(M(x), id)
	case []any:
		for _, v := range x {
			if skillArgumentFile(v, id) {
				return true
			}
		}
	}
	return false
}
func (q *request) pluginSkillFileInput(step M, id string) M {
	if !validUUID(id) || !skillArgumentFile(obj(obj(step, "operation"), "parameters"), id) {
		return nil
	}
	rows := q.rows("SELECT "+skillFileColumns+",encode(content,'base64') AS bytes FROM skill_files WHERE id=$1 AND EXISTS(SELECT 1 FROM installed_skills s WHERE s.id=skill_id AND s.enabled)", id)
	if len(rows) == 0 {
		return nil
	}
	file := rows[0]
	data := must(base64.StdEncoding.DecodeString(str(file, "bytes")))
	return M{"file": M{"id": id, "filename": path.Base(str(file, "path")), "media_type": file["media_type"], "size_bytes": file["size_bytes"], "sha256": file["sha256"]}, "data_base64": base64.StdEncoding.EncodeToString(data)}
}
func (q *request) installSkillPackage(p skillPackage, replaceDigest string, origin M) M {
	compatibility := q.skillCompatibility(p)
	if !boolean(compatibility, "installable") {
		fail(422, "Навык несовместим: "+strings.Join(compatibility["issues"].([]string), "; "))
	}
	requirements := workflowMap(p.Requirements)
	q.exec("SELECT pg_advisory_xact_lock(hashtext('skills-install'))")
	existing := q.rows("SELECT * FROM installed_skills WHERE id=$1 FOR UPDATE", p.Name)
	if len(existing) > 0 && existing[0]["digest"] == p.Digest {
		return q.skillPublic(existing[0])
	}
	if len(existing) > 0 && replaceDigest != str(existing[0], "digest") {
		fail(409, "Навык уже установлен; проверьте новую версию и подтвердите замену")
	}
	budget := q.one("SELECT (SELECT count(*) FROM installed_skills WHERE id<>$1) AS count,coalesce(sum(size_bytes),0) AS bytes FROM skill_files WHERE skill_id<>$1", p.Name)
	size := 0
	for _, data := range p.Files {
		size += len(data)
	}
	if num(budget, "count") >= 128 || num(budget, "bytes")+float64(size) > 256<<20 {
		fail(422, "Превышен лимит установленных навыков или ресурсов")
	}
	q.exec(`INSERT INTO installed_skills(id,description,instructions,metadata,requirements,digest,origin_catalog_id,origin_url) VALUES($1,$2,$3,$4,$5,$6,$7,$8)
    ON CONFLICT(id) DO UPDATE SET description=excluded.description,instructions=excluded.instructions,metadata=excluded.metadata,requirements=excluded.requirements,digest=excluded.digest,origin_catalog_id=excluded.origin_catalog_id,origin_url=excluded.origin_url,updated_at=now()`, p.Name, p.Description, p.Instructions, workflowJSON(p.Metadata), workflowJSON(requirements), p.Digest, origin["catalog_id"], str(origin, "url"))
	unchanged := map[string]bool{}
	for _, file := range q.rows("SELECT id,path,sha256 FROM skill_files WHERE skill_id=$1", p.Name) {
		name := str(file, "path")
		data, exists := p.Files[name]
		if exists && str(file, "sha256") == ragDigest(string(data)) {
			unchanged[name] = true
			continue
		}
		q.exec("DELETE FROM skill_files WHERE id=$1", file["id"])
	}
	for name, data := range p.Files {
		if unchanged[name] {
			continue
		}
		q.exec("INSERT INTO skill_files(id,skill_id,path,media_type,size_bytes,sha256,content) VALUES($1,$2,$3,$4,$5,$6,$7)", newID(), p.Name, name, skillMediaType(name), len(data), ragDigest(string(data)), data)
	}
	if p.Name == "merge-request-review" {
		q.workflowInstallMRSkill()
	}
	if len(existing) == 0 {
		q.status = 201
	}
	return q.skillPublic(q.skillRecord(p.Name, false))
}
func (q *request) previewSkillPackage(p skillPackage) M {
	files := []M{}
	for name, data := range p.Files {
		files = append(files, M{"path": name, "size_bytes": len(data), "media_type": skillMediaType(name)})
	}
	sort.Slice(files, func(i, j int) bool { return str(files[i], "path") < str(files[j], "path") })
	var existing any
	if rows := q.rows("SELECT id,digest,enabled FROM installed_skills WHERE id=$1", p.Name); len(rows) > 0 {
		existing = rows[0]
	}
	return M{"id": p.Name, "description": p.Description, "instructions": p.Instructions, "metadata": p.Metadata,
		"requirements": workflowMap(p.Requirements), "digest": p.Digest, "files": files, "existing": existing,
		"dependencies": q.skillDependencies(workflowMap(p.Requirements)), "compatibility": q.skillCompatibility(p)}
}

func (s *Server) skillRoutes() {
	s.skillCatalogRoutes()
	s.route("GET /api/v1/skills/{skill}/files/{path...}", true, func(q *request) any {
		name := q.r.PathValue("path")
		if !skillPackagePath(name) {
			fail(422, "Некорректный путь ресурса")
		}
		rows := q.rows(`SELECT f.path,f.media_type,encode(f.content,'base64') AS bytes FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE s.enabled AND s.id=$1 AND f.path=$2`, q.r.PathValue("skill"), name)
		if len(rows) == 0 {
			fail(404, "Ресурс навыка недоступен")
		}
		file := rows[0]
		return pluginFileDownload{must(base64.StdEncoding.DecodeString(str(file, "bytes"))), path.Base(name), str(file, "media_type")}
	})
	s.route("GET /api/v1/admin/skills", true, func(q *request) any {
		items := []M{}
		for _, skill := range q.rows("SELECT * FROM installed_skills ORDER BY id") {
			items = append(items, q.skillPublic(skill))
		}
		return M{"items": items}
	})
	s.route("POST /api/v1/admin/skills/packages", true, func(q *request) any {
		raw := must(io.ReadAll(io.LimitReader(q.r.Body, maxSkillPackageBytes+1)))
		p, err := inspectSkillPackage(raw)
		if err != nil {
			fail(422, err.Error())
		}
		if q.r.URL.Query().Get("preview") == "true" {
			return q.previewSkillPackage(p)
		}
		return q.installSkillPackage(p, q.r.URL.Query().Get("replace_digest"), nil)
	})
	s.route("GET /api/v1/admin/skills/{skill}", true, func(q *request) any {
		skill := q.skillRecord(q.r.PathValue("skill"), false)
		result := q.skillPublic(skill)
		result["instructions"] = skill["instructions"]
		result["files"] = q.rows("SELECT "+skillFileColumns+" FROM skill_files WHERE skill_id=$1 ORDER BY path", skill["id"])
		return result
	})
	s.route("PATCH /api/v1/admin/skills/{skill}", true, func(q *request) any {
		skill := q.skillRecord(q.r.PathValue("skill"), false)
		enabled, ok := q.body()["enabled"].(bool)
		if !ok {
			fail(422, "Укажите enabled")
		}
		q.exec("UPDATE installed_skills SET enabled=$2,updated_at=now() WHERE id=$1", skill["id"], enabled)
		return q.skillPublic(q.skillRecord(str(skill, "id"), false))
	})
	s.route("DELETE /api/v1/admin/skills/{skill}", true, func(q *request) any {
		skill := q.skillRecord(q.r.PathValue("skill"), false)
		q.exec("DELETE FROM installed_skills WHERE id=$1", skill["id"])
		q.status = 204
		return nil
	})
	s.route("GET /api/v1/admin/skill-files/{id}", true, func(q *request) any {
		rows := q.rows("SELECT path,media_type,encode(content,'base64') AS bytes FROM skill_files WHERE id=$1", q.id("id"))
		if len(rows) == 0 {
			fail(404, "Ресурс не найден")
		}
		file := rows[0]
		return pluginFileDownload{must(base64.StdEncoding.DecodeString(str(file, "bytes"))), path.Base(str(file, "path")), str(file, "media_type")}
	})
}
