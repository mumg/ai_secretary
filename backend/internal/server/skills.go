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
	missing, public := []M{}, []M{}
	seen := map[string]bool{}
	for _, needed := range workflowRecords(requirements["tools"]) {
		matches := q.skillDependencyCatalog[str(needed, "package_id")+":"+str(needed, "tool_id")]
		if len(matches) == 0 {
			missing = append(missing, needed)
		}
		for _, tool := range matches {
			if !seen[str(tool, "id")] {
				seen[str(tool, "id")] = true
				public = append(public, tool)
			}
		}
	}
	return M{"available": len(missing) == 0, "missing_tools": missing, "tools": public}
}
func (q *request) skillPublic(skill M) M {
	result := pick(skill, "id", "description", "metadata", "requirements", "digest", "enabled", "created_at", "updated_at")
	result["dependencies"] = q.skillDependencies(obj(skill, "requirements"))
	return result
}
func (q *request) skillSearch(query string, limit int) []M {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	type candidate struct {
		record M
		score  int
	}
	matches := []candidate{}
	words := toolWords(query)
	for _, skill := range q.rows("SELECT id,description,digest FROM installed_skills WHERE enabled ORDER BY id") {
		score := 0
		hay := strings.ToLower(str(skill, "id") + " " + str(skill, "description"))
		for _, word := range words {
			if strings.Contains(hay, word) {
				score++
			}
		}
		if strings.Contains(strings.ToLower(query), str(skill, "id")) {
			score += 10
		}
		if score > 0 || len(words) == 0 {
			matches = append(matches, candidate{skill, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	result := []M{}
	for _, item := range matches {
		if len(result) >= limit {
			break
		}
		result = append(result, item.record)
	}
	return result
}
func (q *request) skillRead(id string) M {
	skill := q.skillRecord(id, true)
	result := q.skillPublic(skill)
	result["instructions"] = skill["instructions"]
	result["files"] = q.rows("SELECT "+skillFileColumns+" FROM skill_files WHERE skill_id=$1 ORDER BY path", id)
	result["tools"] = obj(result, "dependencies")["tools"]
	return result
}
func (q *request) skillReadFile(id string, offset, limit int) M {
	if !validUUID(id) || offset < 0 || offset > 16<<20 || limit < 1 || limit > 16000 {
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
	runes := []rune(string(data))
	if offset > len(runes) {
		offset = len(runes)
	}
	end := min(offset+limit, len(runes))
	file["offset"], file["total"] = offset, len(runes)
	file["text"] = string(runes[offset:end])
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
func (s *Server) skillRoutes() {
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
		requirements := workflowMap(p.Requirements)
		existing := q.rows("SELECT id,digest,enabled FROM installed_skills WHERE id=$1", p.Name)
		if q.r.URL.Query().Get("preview") == "true" {
			files := []M{}
			for name, data := range p.Files {
				files = append(files, M{"path": name, "size_bytes": len(data), "media_type": skillMediaType(name)})
			}
			sort.Slice(files, func(i, j int) bool { return str(files[i], "path") < str(files[j], "path") })
			var old any
			if len(existing) > 0 {
				old = existing[0]
			}
			return M{"id": p.Name, "description": p.Description, "instructions": p.Instructions, "metadata": p.Metadata, "requirements": requirements, "digest": p.Digest, "files": files, "existing": old, "dependencies": q.skillDependencies(requirements)}
		}
		q.exec("SELECT pg_advisory_xact_lock(hashtext('skills-install'))")
		existing = q.rows("SELECT * FROM installed_skills WHERE id=$1 FOR UPDATE", p.Name)
		if len(existing) > 0 && existing[0]["digest"] == p.Digest {
			return q.skillPublic(existing[0])
		}
		if len(existing) > 0 && q.r.URL.Query().Get("replace_digest") != str(existing[0], "digest") {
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
		q.exec(`INSERT INTO installed_skills(id,description,instructions,metadata,requirements,digest) VALUES($1,$2,$3,$4,$5,$6)
    ON CONFLICT(id) DO UPDATE SET description=excluded.description,instructions=excluded.instructions,metadata=excluded.metadata,requirements=excluded.requirements,digest=excluded.digest,updated_at=now()`, p.Name, p.Description, p.Instructions, workflowJSON(p.Metadata), workflowJSON(requirements), p.Digest)
		q.exec("DELETE FROM skill_files WHERE skill_id=$1", p.Name)
		for name, data := range p.Files {
			q.exec("INSERT INTO skill_files(id,skill_id,path,media_type,size_bytes,sha256,content) VALUES($1,$2,$3,$4,$5,$6,$7)", newID(), p.Name, name, skillMediaType(name), len(data), ragDigest(string(data)), data)
		}
		if len(existing) == 0 {
			q.status = 201
		}
		return q.skillPublic(q.skillRecord(p.Name, false))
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
