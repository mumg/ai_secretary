package server

func workflowRequireEditable(d M) {
	if d["deleted_at"] != nil {
		fail(409, "Процесс удалён. Доступна только история запусков.")
	}
}

func (s *Server) workflowDeleteRoutes() {
	s.route("DELETE /api/v1/admin/workflows/{workflow}", true, func(q *request) any {
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1 FOR UPDATE`, q.r.PathValue("workflow"))
		if boolean(d, "builtin") || boolean(d, "fallback") {
			fail(409, "Базовые процессы нельзя удалять")
		}
		if str(d, "owner_plugin_id") != "" {
			fail(409, "Процесс поставляется плагином и удаляется вместе с ним")
		}
		if len(q.wfRows(`SELECT id FROM wf_runs WHERE definition_id=$1 AND state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') LIMIT 1`, d["id"])) > 0 {
			fail(409, "Сначала завершите или отмените активные запуски процесса")
		}
		q.wfExec(`UPDATE wf_definitions SET enabled=false,deleted_at=coalesce(deleted_at,now()),pending_update=NULL,updated_at=now() WHERE id=$1`, d["id"])
		q.status = 204
		return nil
	})
}
