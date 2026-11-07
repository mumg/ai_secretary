package server

import "golang.org/x/text/cases"

// Recursive SQL has no application depth cap. UNION deduplicates overlapping roots.
func (q *request) projectSubtree(ids []string) []string {
	if len(ids) > 50 {
		fail(422, "Слишком много пространств")
	}
	for _, id := range ids {
		if id == "" {
			fail(422, "Пространство не найдено")
		}
		q.memoryProject(id)
	}
	if len(ids) == 0 {
		return []string{}
	}
	rows := q.rows(`WITH RECURSIVE tree AS (
 SELECT id FROM tags WHERE id::text=ANY($1::text[])
 UNION SELECT t.id FROM tags t JOIN tree p ON t.parent_id=p.id)
 SELECT id FROM tree ORDER BY id`, ids)
	result := []string{}
	for _, row := range rows {
		result = append(result, str(row, "id"))
	}
	return result
}

// The unnamed chat space is the root of the tree. Keep this read policy
// separate from raw all_projects: session identity and memory write targets
// must not change when an existing root conversation is continued.
func chatReadsAllProjects(original M) bool {
	return boolean(original, "all_projects") || len(stringsArray(original["tag_ids"])) == 0
}

// Describe the same expanded read scope used by archive, knowledge and memory.
// all_projects takes precedence over project_ids; these are not write targets.
func chatSearchScope(original M, projects any) M {
	selected := stringsArray(original["tag_ids"])
	return M{"all_projects": chatReadsAllProjects(original), "selected_project_ids": selected,
		"project_ids": projects, "includes_descendants": true, "includes_common": true}
}

func (q *request) projectRows() []M {
	return q.rows(`WITH RECURSIVE tree AS (
 SELECT t.*,t.name::text AS path,0 AS depth,ARRAY[t.normalized_name::text,t.id::text] AS ordering FROM tags t WHERE parent_id IS NULL
 UNION ALL SELECT t.*,p.path||' / '||t.name,p.depth+1,p.ordering||ARRAY[t.normalized_name::text,t.id::text]
 FROM tags t JOIN tree p ON t.parent_id=p.id)
 SELECT id,name,parent_id,path,depth,created_at,updated_at,
 (SELECT count(DISTINCT source_id) FROM (SELECT source_id,tag_id AS project_id FROM communication_source_tags UNION ALL SELECT source_id,project_id FROM communication_thread_projects WHERE tracked) linked WHERE linked.project_id=tree.id) AS source_count FROM tree ORDER BY ordering`)
}
func (q *request) projectPaths() map[string]string {
	result := map[string]string{}
	for _, row := range q.projectRows() {
		result[str(row, "id")] = str(row, "path")
	}
	return result
}
func (s *Server) projectRoutes() {
	s.route("GET /api/v1/admin/tags", false, func(q *request) any { return q.projectRows() })
	for _, method := range []string{"POST", "PUT"} {
		path := "/api/v1/admin/tags"
		if method == "PUT" {
			path += "/{id}"
		}
		s.route(method+" "+path, true, func(q *request) any {
			// Serialize moves and deletion before reading the tree; concurrent moves cannot form a cycle.
			q.exec("LOCK TABLE tags IN SHARE ROW EXCLUSIVE MODE")
			m := q.body()
			m["name"] = clean(str(m, "name"))
			textField(m, "name", 1, 100, true)
			id := newID()
			var parent any
			if method == "PUT" {
				id = q.id("id")
				parent = q.get("tags", id)["parent_id"]
			}
			if value, present := m["parent_id"]; present {
				parent = q.memoryProject(value)
			}
			if parent != nil {
				row := q.one(`WITH RECURSIVE ancestors AS (SELECT id,parent_id FROM tags WHERE id=$1
      UNION SELECT t.id,t.parent_id FROM tags t JOIN ancestors a ON t.id=a.parent_id)
      SELECT EXISTS(SELECT 1 FROM ancestors WHERE id=$2) AS cycle`, parent, id)
				if boolean(row, "cycle") {
					fail(422, "Пространство нельзя поместить в себя или своё вложенное пространство")
				}
			}
			normalized := cases.Fold().String(str(m, "name"))
			if len(q.rows("SELECT id FROM tags WHERE parent_id IS NOT DISTINCT FROM $1::uuid AND normalized_name=$2 AND id<>$3", parent, normalized, id)) > 0 {
				fail(409, "Пространство с таким названием уже существует в этой ветке")
			}
			if method == "POST" {
				q.exec("INSERT INTO tags(id,name,normalized_name,parent_id) VALUES($1,$2,$3,$4)", id, m["name"], normalized, parent)
				q.status = 201
			} else {
				q.exec("UPDATE tags SET name=$2,normalized_name=$3,parent_id=$4,updated_at=now() WHERE id=$1", id, m["name"], normalized, parent)
			}
			for _, row := range q.projectRows() {
				if str(row, "id") == id {
					return row
				}
			}
			return nil
		})
	}
	s.route("DELETE /api/v1/admin/tags/{id}", true, func(q *request) any {
		q.exec("LOCK TABLE tags IN SHARE ROW EXCLUSIVE MODE")
		id := q.id("id")
		q.get("tags", id)
		if len(q.rows("SELECT id FROM tags WHERE parent_id=$1", id)) > 0 {
			fail(409, "Сначала перенесите или удалите вложенные пространства")
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE project_id=$1 UNION ALL SELECT id FROM rag_folders WHERE project_id=$1 UNION ALL SELECT project_id AS id FROM communication_thread_projects WHERE project_id=$1", id)) > 0 {
			fail(409, "Сначала перенесите источники-папки и удалите память пространства")
		}
		q.exec("DELETE FROM tags WHERE id=$1", id)
		q.status = 204
		return nil
	})
}
