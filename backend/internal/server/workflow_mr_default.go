package server

func workflowMRDefault() workflowGraph {
	g := workflowLinear([]string{"core.trigger", "core.optional", "core.javascript", "core.create_task", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "merge_request"}
	g.Nodes[1].Name = "Опциональный вызов"
	g.Nodes[1].Parameters = M{"package_id": "mr_review_workflow", "component_id": "builtin.mr_review", "component_version": 1, "config": M{}}
	g.Nodes[2].Name = "Подготовить задачу"
	g.Nodes[2].Parameters = M{"code": `context.description = context.review?.summary || envelope.original.content || "Ревью кода пропущено: компонент недоступен.";`}
	g.Nodes[3].Parameters = M{"title": "=title", "description": "=context.description", "source_event_id": "=context.source_event_id", "reuse_source_task": true, "status": "NEW", "priority": "NORMAL"}
	return g
}
