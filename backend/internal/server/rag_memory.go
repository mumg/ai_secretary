package server

import (
	"encoding/json"
	"regexp"
	"strings"
)

func (q *request) rememberChatCommand(m M) (M, bool) {
	match := regexp.MustCompile(`(?is)^запомни( для всех (?:пространств|проектов))?\s*:\s*(.+)$`).FindStringSubmatch(str(m, "query"))
	if match == nil {
		return nil, false
	}
	projects := stringsArray(m["tag_ids"])
	var project any
	if match[1] == "" {
		if boolean(m, "all_projects") || len(projects) > 1 {
			return M{"answer": "Выберите одно пространство или используйте «Запомни для всех пространств: …».", "references": []M{}}, true
		}
		if len(projects) == 1 {
			project = q.memoryProject(projects[0])
		}
	}
	content := strings.TrimSpace(match[2])
	entry := q.ragReturning(`WITH changed AS (INSERT INTO memory_entries(project_id,title,content,kind,status,edited)
        VALUES($1,$2,$3,'decision','ACTIVE',true) RETURNING *) SELECT * FROM changed`, project, bounded(content, 120), content)
	q.memoryIndex(entry)
	scope := "общую личную память"
	if project != nil {
		scope = "память выбранного пространства"
	}
	return M{"answer": "Сохранено в " + scope + ". Запись доступна во вкладке «Память» [E1].", "references": []M{{"key": "E1", "kind": "memory", "id": entry["id"], "title": entry["title"], "source_label": "Память", "occurred_at": nil, "snippet": bounded(content, 1000), "source_url": nil}}}, true
}

func (q *request) memoryProject(value any) any {
	if value == nil || value == "" {
		return nil
	}
	id, ok := value.(string)
	if !ok || len(q.rows("SELECT id FROM tags WHERE id::text=$1", id)) == 0 {
		fail(422, "Пространство не найдено")
	}
	return id
}

// Generated summaries remain REVIEW until the owner explicitly accepts them.
func (q *request) ragRememberAnalysis(doc M) {
	if doc["kind"] != "thread" && doc["kind"] != "result" {
		return
	}
	projects := q.rows("SELECT unnest(rag_source_projects($1,$2,$3)) AS id", doc["kind"], doc["origin_id"], doc["source_id"])
	if len(projects) == 0 {
		projects = []M{{"id": nil}}
	}
	for _, p := range projects {
		scope := "common"
		if p["id"] != nil {
			scope = str(p, "id")
		}
		if len(q.rows("SELECT scope FROM memory_forgotten WHERE origin_key=$1 AND scope=$2", ragDigest(str(doc, "kind")+":"+str(doc, "origin_id")), scope)) > 0 {
			continue
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE origin_document_id=$1 AND project_id IS NOT DISTINCT FROM $2::uuid", doc["id"], p["id"])) > 0 {
			continue
		}
		q.exec(`INSERT INTO memory_entries(project_id,title,content,kind,status,origin_document_id,origin_version)
          VALUES($1,$2,$3,'summary','REVIEW',$4,$5) ON CONFLICT DO NOTHING`, p["id"], doc["title"], doc["content"], doc["id"], doc["version"])
	}
}

func (q *request) memoryReadable() string {
	return `(m.origin_document_id IS NULL OR EXISTS(SELECT 1 FROM rag_documents d WHERE d.id=m.origin_document_id
      AND d.metadata->>'stale' IS DISTINCT FROM 'true'
      AND (d.folder_id IS NULL OR EXISTS(SELECT 1 FROM rag_folders f WHERE f.id=d.folder_id AND f.enabled AND f.analyze_documents))
      AND (d.source_id IS NULL OR (EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=d.source_id AND s.enabled)
        AND ((m.project_id IS NULL AND cardinality(rag_source_projects(d.kind,d.origin_id,d.source_id))=0)
          OR m.project_id::text=ANY(rag_source_projects(d.kind,d.origin_id,d.source_id)))))))`
}

func (q *request) memoryGet(id string) M {
	entry := q.one("SELECT m.*,t.name AS project_name FROM memory_entries m LEFT JOIN tags t ON t.id=m.project_id WHERE m.id=$1 AND "+q.memoryReadable(), id)
	if entry["project_id"] != nil {
		entry["project_name"] = q.projectPaths()[str(entry, "project_id")]
	}
	entry["history"] = q.rows("SELECT revision,snapshot,created_at FROM memory_history WHERE entry_id=$1 ORDER BY revision DESC LIMIT 50", id)
	if entry["origin_document_id"] != nil {
		doc := q.one("SELECT title,metadata,version FROM rag_documents WHERE id=$1", entry["origin_document_id"])
		entry["origin"] = doc
		entry["stale"] = doc["version"] != entry["origin_version"]
	}
	return entry
}

// Both the memory UI and chat tools forget the search index and prevent an
// automatically derived entry from being recreated on the next indexing pass.
func (q *request) memoryForgetEntry(entry M) {
	id := str(entry, "id")
	if entry["origin_document_id"] != nil {
		scope := "common"
		if entry["project_id"] != nil {
			scope = str(entry, "project_id")
		}
		doc := q.one("SELECT kind,origin_id FROM rag_documents WHERE id=$1", entry["origin_document_id"])
		q.exec("INSERT INTO memory_forgotten(origin_key,scope) VALUES($1,$2) ON CONFLICT DO NOTHING", ragDigest(str(doc, "kind")+":"+str(doc, "origin_id")), scope)
	}
	q.exec("DELETE FROM rag_documents WHERE kind='memory' AND origin_id=$1", id)
	q.exec("DELETE FROM memory_entries WHERE id=$1", id)
}

func (q *request) memoryIndex(entry M) {
	// Non-active entries remain visible in the memory UI, never as effective context.
	q.ragPutDocument("memory", str(entry, "id"), "", "", str(entry, "title"), str(entry, "content"),
		M{"kind": "memory", "source_record_id": entry["id"], "memory_kind": entry["kind"], "status": entry["status"], "revision": entry["revision"]})
}

func (q *request) ragActiveMemory(projects []string, all bool) []M {
	projects = q.projectSubtree(projects)
	return q.rows(`SELECT m.id,m.title,left(m.content,1500) AS content,m.kind,m.project_id,m.revision
      FROM memory_entries m WHERE m.status='ACTIVE' AND (m.expires_at IS NULL OR m.expires_at>now())
      AND ($2 OR m.project_id IS NULL OR m.project_id::text=ANY($1::text[])) AND `+q.memoryReadable()+`
      AND (m.origin_document_id IS NULL OR m.origin_version=(SELECT version FROM rag_documents WHERE id=m.origin_document_id))
      ORDER BY (m.project_id IS NOT NULL) DESC,m.updated_at DESC LIMIT 8`, projects, all)
}

func (s *Server) memoryRoutes() {
	s.route("GET /api/v1/memory", false, func(q *request) any {
		v := q.r.URL.Query()
		project := q.memoryProject(v.Get("project_id"))
		projects := []string{}
		if project != nil {
			projects = q.projectSubtree([]string{project.(string)})
		}
		limit := q.paramInt("limit", 30, 1, 100)
		offset := q.paramInt("offset", 0, 0, 100000)
		status := v.Get("status")
		kind := v.Get("kind")
		where := `((cardinality($1::text[])=0 AND m.project_id IS NULL) OR m.project_id::text=ANY($1::text[])) AND ` + q.memoryReadable() + `
          AND ($2='' OR m.title ILIKE '%'||$2||'%' OR m.content ILIKE '%'||$2||'%')
          AND (($3='' AND m.status='ACTIVE') OR $3='ALL' OR m.status=$3)
          AND ($4='' OR m.kind=$4)`
		rows := q.rows("SELECT m.*,t.name AS project_name FROM memory_entries m LEFT JOIN tags t ON t.id=m.project_id WHERE "+where+" ORDER BY m.updated_at DESC,m.id LIMIT $5 OFFSET $6", projects, v.Get("q"), status, kind, limit+1, offset)
		paths := q.projectPaths()
		for _, row := range rows {
			if row["project_id"] != nil {
				row["project_name"] = paths[str(row, "project_id")]
			}
		}
		more := len(rows) > limit
		if more {
			rows = rows[:limit]
		}
		counts := q.rows("SELECT m.status,count(*) AS count FROM memory_entries m WHERE ((cardinality($1::text[])=0 AND m.project_id IS NULL) OR m.project_id::text=ANY($1::text[])) AND "+q.memoryReadable()+" GROUP BY m.status", projects)
		return M{"items": rows, "has_more": more, "counts": counts}
	})
	s.route("GET /api/v1/memory/{id}", false, func(q *request) any { return q.memoryGet(q.id("id")) })
	s.route("POST /api/v1/memory", true, func(q *request) any {
		m := q.body()
		m["title"] = strings.TrimSpace(str(m, "title"))
		m["content"] = strings.TrimSpace(str(m, "content"))
		textField(m, "title", 1, 300, true)
		textField(m, "content", 1, 50000, true)
		if m["kind"] == nil {
			m["kind"] = "decision"
		}
		enum(m, "kind", "preference", "decision", "constraint", "question", "summary")
		project := q.memoryProject(m["project_id"])
		if m["status"] == nil {
			m["status"] = "ACTIVE"
		}
		enum(m, "status", "ACTIVE", "PROPOSED", "REVIEW", "CANCELLED", "SUPERSEDED")
		dateField(m, "expires_at", false)
		entry := q.ragReturning(`WITH changed AS (INSERT INTO memory_entries(project_id,title,content,kind,status,edited,expires_at)
          VALUES($1,$2,$3,$4,$5,true,$6) RETURNING *) SELECT * FROM changed`, project, m["title"], m["content"], m["kind"], m["status"], m["expires_at"])
		q.memoryIndex(entry)
		q.status = 201
		return entry
	})
	s.route("PATCH /api/v1/memory/{id}", true, func(q *request) any {
		id := q.id("id")
		q.exec("SELECT id FROM memory_entries WHERE id=$1 FOR UPDATE", id)
		previous := q.memoryGet(id)
		m := q.body()
		if value, supplied := m["project_id"]; supplied && q.memoryProject(value) != previous["project_id"] {
			fail(422, "Create a separate memory entry to change its project")
		}
		if num(m, "revision") != num(previous, "revision") {
			fail(409, "Memory changed; reload before saving")
		}
		for _, field := range []string{"title", "content", "kind", "status"} {
			if _, ok := m[field]; !ok {
				m[field] = previous[field]
			}
		}
		m["title"] = strings.TrimSpace(str(m, "title"))
		m["content"] = strings.TrimSpace(str(m, "content"))
		textField(m, "title", 1, 300, true)
		textField(m, "content", 1, 50000, true)
		enum(m, "kind", "preference", "decision", "constraint", "question", "summary")
		enum(m, "status", "ACTIVE", "PROPOSED", "REVIEW", "CANCELLED", "SUPERSEDED")
		dateField(m, "expires_at", false)
		if _, ok := m["expires_at"]; !ok {
			m["expires_at"] = previous["expires_at"]
		}
		q.exec("INSERT INTO memory_history(entry_id,revision,snapshot) VALUES($1,$2,$3)", id, previous["revision"], must(json.Marshal(pick(previous, "title", "content", "kind", "status", "origin_version", "expires_at"))))
		entry := q.ragReturning(`WITH changed AS (UPDATE memory_entries SET title=$2,content=$3,kind=$4,status=$5,
          expires_at=$6,edited=true,revision=revision+1,updated_at=now(),
          origin_version=CASE WHEN origin_document_id IS NULL THEN NULL ELSE (SELECT version FROM rag_documents WHERE id=origin_document_id) END
          WHERE id=$1 RETURNING *) SELECT * FROM changed`, id, m["title"], m["content"], m["kind"], m["status"], m["expires_at"])
		q.memoryIndex(entry)
		return entry
	})
	s.route("DELETE /api/v1/memory/{id}", true, func(q *request) any {
		id := q.id("id")
		entry := q.memoryGet(id)
		q.memoryForgetEntry(entry)
		q.status = 204
		return nil
	})
}
