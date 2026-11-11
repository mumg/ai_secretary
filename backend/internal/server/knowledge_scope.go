package server

// Search document names/paths AND the source/folder the user sees in settings.
// All document queries still apply ragScope before this predicate.
const knowledgeDocumentFilter = ` AND ($2='' OR d.source_id=$2 OR EXISTS(
 SELECT 1 FROM rag_folders f WHERE f.id=d.folder_id AND lower(f.label)=lower($2)) OR EXISTS(
 SELECT 1 FROM communication_sources s WHERE s.id=d.source_id AND lower(s.label)=lower($2)))
 AND ($3='' OR d.folder_id::text=$3)
 AND ($4='' OR strpos(lower(d.title),lower($4))>0 OR strpos(lower(coalesce(d.metadata->>'path','')),lower($4))>0
 OR strpos(lower(coalesce(d.source_id,'')),lower($4))>0
 OR EXISTS(SELECT 1 FROM rag_folders f WHERE f.id=d.folder_id AND strpos(lower(f.label),lower($4))>0)
 OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=d.source_id AND strpos(lower(s.label),lower($4))>0))`

// Operational source metadata is visible in the owner settings regardless of
// the chat's content scope. Expose only a bounded, explicitly requested match:
// never file paths, source excerpts, rejected cards or credentials outside scope.
func (q *request) knowledgePageScope(args, original M, projects any) M {
	all := chatReadsAllProjects(original)
	out := M{"scope": chatSearchScope(original, projects),
		"scope_notice":   "Область чата включает выбранные пространства и всех их потомков на любой глубине, а также общие материалы. Без выбора пространства «Общее пространство» означает корень дерева и включает все доступные пространства; all_projects=true также включает всё дерево. Список относится только к доступным документам этой области. Пустая страница не доказывает отсутствие источника или ошибок во всей системе. next_offset — продолжение, 50 записей не являются полным списком. source_matches содержит только сведения об указанных папках и счётчики; для содержимого вне области выберите её пространство или «Все пространства». Не ищите состояние индексации в переписке и не придумывайте отдельное окно диагностики.",
		"source_matches": []M{}, "source_matches_has_more": false}
	if str(args, "query") == "" && str(args, "source_id") == "" && str(args, "folder_id") == "" {
		return out
	}
	scope := `CASE WHEN f.source_id IS NOT NULL THEN rag_source_projects('file','',f.source_id)
 ELSE ARRAY(SELECT f.project_id::text WHERE f.project_id IS NOT NULL) END`
	rows := q.rows(`SELECT f.id AS folder_id,f.label AS folder_label,f.source_id,f.project_id,t.name AS project_name,
 f.enabled AND coalesce(s.enabled,true) AS enabled,
 ($5 OR cardinality(`+scope+`)=0 OR `+scope+` && $1::text[]) AS in_scope,
 (SELECT count(*) FROM rag_documents d WHERE d.folder_id=f.id AND d.state='FAILED') AS document_errors,
 (SELECT count(*) FROM rag_file_extractions j WHERE j.folder_id=f.id AND j.state='FAILED') AS file_read_errors
 FROM rag_folders f LEFT JOIN communication_sources s ON s.id=f.source_id LEFT JOIN tags t ON t.id=f.project_id
 WHERE NOT coalesce(s.configuration_deleted,false)
 AND ($2='' OR f.source_id=$2 OR lower(f.label)=lower($2) OR lower(s.label)=lower($2))
 AND ($3='' OR f.id::text=$3)
 AND ($4='' OR strpos(lower(f.label),lower($4))>0 OR strpos(lower(coalesce(s.label,'')),lower($4))>0 OR strpos(lower(coalesce(f.source_id,'')),lower($4))>0)
 ORDER BY f.label,f.id LIMIT 21`, projects, str(args, "source_id"), str(args, "folder_id"), str(args, "query"), all)
	if len(rows) > 20 {
		rows = rows[:20]
		out["source_matches_has_more"] = true
	}
	for _, row := range rows {
		row["requires_space_switch"] = !boolean(row, "in_scope")
	}
	out["source_matches"] = rows
	return out
}
