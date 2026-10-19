package server

// The palette node is permanent; its executable provider is selected separately.
func (q *request) workflowConfluenceTarget(n workflowNode) M {
	for _, component := range q.workflowCatalog() {
		if component["package_id"] == "confluence_resources" && boolean(component, "is_adapter") && component["id"] == str(n.Parameters, "plugin_id")+":publish_page" {
			return component
		}
	}
	fail(422, "Выберите настроенное и включённое подключение Confluence с поддержкой публикации")
	return nil
}
func (q *request) workflowConfluencePublish(n workflowNode, env, step, run M) (string, []int) {
	target := q.workflowConfluenceTarget(n)
	pinned := obj(n.Component, "target")
	if len(pinned) == 0 || pinned["id"] != target["id"] || pinned["digest"] != target["digest"] {
		fail(409, "Подключение Confluence изменилось; запустите процесс заново")
	}
	delegated := n
	delegated.Type = str(target, "id")
	delegated.Component = pinned
	delegated.Parameters = workflowClone(n.Parameters)
	delete(delegated.Parameters, "plugin_id")
	delegated.Parameters = workflowNodeParameters(delegated)
	if !workflowValidateSchema(obj(target, "parameters_schema"), delegated.Parameters) {
		fail(422, "Проверьте параметры публикации в Confluence")
	}
	return q.workflowPluginNode(delegated, env, step, run, delegated.Type)
}
