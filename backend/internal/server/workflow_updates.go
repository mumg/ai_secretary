package server

import (
	"fmt"
	"strings"
)

func (q *request) workflowMergeValidation(g workflowGraph) (detail string) {
	defer func() {
		if value := recover(); value != nil {
			if failure, ok := value.(apiError); ok && failure.Status < 500 {
				detail = failure.Detail
			} else {
				panic(value)
			}
		}
	}()
	q.validateWorkflow(g)
	return ""
}

// Runtime pins and known format migrations are not user changes. Compare the
// draft and published graph independently so an unpublished edit is never lost.
func workflowUpdateGraphMatches(local, base workflowGraph, id string) bool {
	if hash(workflowMergeGraph(local)) == hash(workflowMergeGraph(base)) {
		return true
	}
	upgraded, _ := workflowUpgradeMeetingMail(workflowDecode(workflowMap(base)))
	upgraded, _ = workflowUpgradeObjectTriggers(upgraded, id)
	return hash(workflowMergeGraph(local)) == hash(workflowMergeGraph(upgraded))
}
func (q *request) workflowUpdateUnmodified(d M) bool {
	base := obj(d, "upstream_base")
	if len(base) == 0 || str(d, "name") != str(base, "name") || str(d, "description") != str(base, "description") {
		return false
	}
	original := workflowDecode(base["graph"])
	if !workflowUpdateGraphMatches(workflowDecode(d["draft"]), original, str(d, "id")) {
		return false
	}
	published := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=$2`, d["id"], d["published_version"])
	return workflowUpdateGraphMatches(workflowDecode(published["graph"]), original, str(d, "id"))
}
func workflowReplacementReport(incoming M) M {
	return M{"draft": incoming, "published_graph": incoming["graph"], "conflicts": []M{}, "unresolved": 0}
}

func (q *request) workflowUpdateReport(d, incoming M, choices M) M {
	base := obj(d, "upstream_base")
	if len(base) > 0 {
		base = workflowMergeDocument(str(base, "name"), str(base, "description"), workflowDecode(base["graph"]))
	}
	local := workflowMergeDocument(str(d, "name"), str(d, "description"), workflowDecode(d["draft"]))
	merger := workflowMerger{choices: choices, conflicts: []M{}}
	draft := merger.merge(workflowMergeValue{workflowJSONValue(base), len(base) > 0}, workflowMergeValue{workflowJSONValue(local), true}, workflowMergeValue{workflowJSONValue(incoming), true}, "/draft")
	published := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=$2`, d["id"], d["published_version"])
	publishedLocal := workflowMergeGraph(workflowDecode(published["graph"]))
	publishedGraph := merger.merge(workflowMergeValue{workflowJSONValue(base["graph"]), len(base) > 0}, workflowMergeValue{workflowJSONValue(publishedLocal), true}, workflowMergeValue{workflowJSONValue(incoming["graph"]), true}, "/published/graph")
	// Independently edited nodes and connections can still form an invalid
	// graph. Convert this into a whole-graph conflict rather than publish it.
	validate := func(value workflowMergeValue, localGraph, baseGraph, incomingGraph any, path string) workflowMergeValue {
		if detail := q.workflowMergeValidation(workflowDecode(value.value)); detail != "" {
			// A structural conflict supersedes field conflicts within this graph.
			kept := []M{}
			for _, c := range merger.conflicts {
				if !strings.HasPrefix(str(c, "path"), path+"/") && str(c, "path") != path {
					kept = append(kept, c)
				}
			}
			merger.conflicts = kept
			selected := merger.conflict(workflowMergeValue{baseGraph, len(base) > 0}, workflowMergeValue{localGraph, true}, workflowMergeValue{incomingGraph, true}, path, "invalid_graph: "+detail)
			return selected
		}
		return value
	}
	draftDocument := workflowMap(draft.value)
	draftGraph := validate(workflowMergeValue{draftDocument["graph"], true}, local["graph"], base["graph"], incoming["graph"], "/draft/graph")
	draftDocument["graph"] = draftGraph.value
	publishedGraph = validate(publishedGraph, publishedLocal, base["graph"], incoming["graph"], "/published/graph")
	unresolved := 0
	for _, c := range merger.conflicts {
		if !boolean(c, "resolved") {
			unresolved++
		}
	}
	return M{"draft": draftDocument, "published_graph": publishedGraph.value, "conflicts": merger.conflicts, "unresolved": unresolved}
}

func (q *request) workflowApplyUpdate(d, incoming, report M, version string) {
	draft := obj(report, "draft")
	textField(draft, "name", 1, 200, true)
	draftGraph, publishedGraph := workflowDecode(draft["graph"]), workflowDecode(report["published_graph"])
	q.validateWorkflow(draftGraph)
	q.validateWorkflow(publishedGraph)
	current := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=$2`, d["id"], d["published_version"])
	publishedVersion := int(num(d, "published_version"))
	if hash(workflowMergeGraph(workflowDecode(current["graph"]))) != hash(workflowMergeGraph(publishedGraph)) {
		pinned := q.workflowPin(publishedGraph)
		publishedVersion = int(num(q.wfOne(`SELECT max(version) AS version FROM wf_versions WHERE definition_id=$1`, d["id"]), "version")) + 1
		q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,$2,$3)`, d["id"], publishedVersion, workflowJSON(pinned))
	}
	changed := hash(workflowMergeDocument(str(d, "name"), str(d, "description"), workflowDecode(d["draft"]))) != hash(workflowMergeDocument(str(draft, "name"), str(draft, "description"), draftGraph))
	q.wfExec(`UPDATE wf_definitions SET name=$2,description=$3,draft=$4,draft_revision=draft_revision+CASE WHEN $8 THEN 1 ELSE 0 END,published_version=$5,upstream_base=$6,upstream_version=$7,pending_update=NULL,updated_at=now() WHERE id=$1`, d["id"], draft["name"], str(draft, "description"), workflowJSON(draftGraph), publishedVersion, workflowJSON(incoming), version, changed)
}

func (q *request) workflowSyncDefinition(id, name, description string, g workflowGraph, version, owner string, builtin, fallback bool) {
	incoming := workflowMergeDocument(name, description, g)
	rows := q.wfRows(`SELECT * FROM wf_definitions WHERE id=$1 FOR UPDATE`, id)
	if len(rows) == 0 {
		q.validateWorkflow(g)
		q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,owner_plugin_id,builtin,fallback,upstream_base,upstream_version) VALUES($1,$2,$3,$4,1,nullif($5,''),$6,$7,$8,$9)`, id, name, description, workflowJSON(g), owner, builtin, fallback, workflowJSON(incoming), version)
		q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,1,$2)`, id, workflowJSON(q.workflowPin(g)))
		return
	}
	d := rows[0]
	if str(d, "owner_plugin_id") != owner {
		fail(409, "Process source ownership changed")
	}
	if len(obj(d, "upstream_base")) == 0 && builtin {
		// Version 1 is the original shipped graph. Names are conservatively based
		// on the current template, so an unknown historic user rename is retained.
		original := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=1`, id)
		baseline := workflowMergeDocument(name, description, workflowDecode(original["graph"]))
		d["upstream_base"] = baseline
		q.wfExec(`UPDATE wf_definitions SET upstream_base=$2 WHERE id=$1`, id, workflowJSON(baseline))
	}
	baseline := obj(d, "upstream_base")
	if len(baseline) > 0 {
		d["upstream_base"] = workflowMergeDocument(str(baseline, "name"), str(baseline, "description"), workflowDecode(baseline["graph"]))
	}
	if hash(d["upstream_base"]) == hash(incoming) {
		q.wfExec(`UPDATE wf_definitions SET upstream_version=$2,pending_update=NULL WHERE id=$1 AND (upstream_version IS DISTINCT FROM $2 OR pending_update IS NOT NULL)`, id, version)
		return
	}
	if q.workflowUpdateUnmodified(d) {
		q.workflowApplyUpdate(d, incoming, workflowReplacementReport(incoming), version)
		return
	}
	report := q.workflowUpdateReport(d, incoming, nil)
	if num(report, "unresolved") == 0 {
		q.workflowApplyUpdate(d, incoming, report, version)
		return
	}
	pending := M{"id": hash([]any{incoming, version}), "version": version, "incoming": incoming}
	q.wfExec(`UPDATE wf_definitions SET pending_update=$2,updated_at=now() WHERE id=$1`, id, workflowJSON(pending))
}

func (q *request) workflowDefinitionUpdateRead(d M) M {
	if pending := obj(d, "pending_update"); len(pending) > 0 {
		report := q.workflowUpdateReport(d, obj(pending, "incoming"), nil)
		pending = workflowClone(pending)
		pending["conflicts"], pending["unresolved"] = report["conflicts"], report["unresolved"]
		// Candidate graphs are derived on the server when applying the choices.
		delete(pending, "incoming")
		d["pending_update"] = pending
	}
	delete(d, "upstream_base")
	return d
}

// Revisit pending updates produced before automatic format migrations were
// distinguished from user edits. Genuine conflicts remain for the editor.
func (q *request) workflowRefreshUnmodifiedUpdates() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('migration-direct-process-updates-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	for _, d := range q.wfRows(`SELECT * FROM wf_definitions WHERE pending_update IS NOT NULL AND deleted_at IS NULL FOR UPDATE`) {
		if !q.workflowUpdateUnmodified(d) {
			continue
		}
		pending := obj(d, "pending_update")
		incoming := obj(pending, "incoming")
		if len(incoming) == 0 || q.workflowMergeValidation(workflowDecode(incoming["graph"])) != "" {
			continue
		}
		q.workflowApplyUpdate(d, incoming, workflowReplacementReport(incoming), str(pending, "version"))
	}
}

func (q *request) workflowSyncBuiltinTemplates() {
	defaults := append(workflowDefaults(), workflowBackgroundDefaults()...)
	defaults = append(defaults, M{"id": "builtin.unhandled_object", "name": "Базовая обработка объекта", "description": "Создаёт задачу, если нет подходящего активного процесса", "graph": workflowFallbackGraph()})
	key := "builtin-templates:" + hash(defaults)
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES($1,'{}') ON CONFLICT DO NOTHING`), key)
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	for _, d := range defaults {
		q.workflowSyncDefinition(str(d, "id"), str(d, "name"), str(d, "description"), d["graph"].(workflowGraph), q.server.Version, "", true, d["id"] == "builtin.unhandled_object")
	}
}

func (s *Server) workflowUpdateRoutes() {
	handle := func(preview bool) func(*request) any {
		return func(q *request) any {
			body := q.body()
			d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1 FOR UPDATE`, q.r.PathValue("workflow"))
			workflowRequireEditable(d)
			pending := obj(d, "pending_update")
			if len(pending) == 0 || pending["id"] != body["update_id"] || num(d, "draft_revision") != num(body, "revision") {
				fail(409, "Процесс или обновление изменились. Обновите сравнение.")
			}
			choices := obj(body, "resolutions")
			if len(choices) > 1000 {
				fail(422, "Слишком много решений конфликтов")
			}
			for _, v := range choices {
				if v != "local" && v != "incoming" {
					fail(422, "Выберите свою версию или версию из обновления")
				}
			}
			incoming := obj(pending, "incoming")
			report := q.workflowUpdateReport(d, incoming, choices)
			initial := q.workflowUpdateReport(d, incoming, nil)
			known := map[string]bool{}
			for _, report := range []M{initial, report} {
				for _, c := range workflowRecords(report["conflicts"]) {
					known[str(c, "path")] = true
				}
			}
			for path := range choices {
				if !known[path] {
					fail(409, "Список конфликтов изменился. Обновите сравнение.")
				}
			}
			if preview {
				return M{"id": pending["id"], "version": pending["version"], "revision": d["draft_revision"], "conflicts": report["conflicts"], "unresolved": report["unresolved"]}
			}

			if num(report, "unresolved") > 0 {
				fail(422, fmt.Sprintf("Остались неразрешённые конфликты: %d", int(num(report, "unresolved"))))
			}
			q.workflowApplyUpdate(d, incoming, report, str(pending, "version"))
			return q.workflowDefinitionUpdateRead(q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, d["id"]))
		}
	}
	s.route("POST /api/v1/admin/workflows/{workflow}/preview-update", true, handle(true))
	s.route("POST /api/v1/admin/workflows/{workflow}/resolve-update", true, handle(false))
}
