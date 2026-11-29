package server

import "strings"

// Planning decides the order of the work and its executors. A method may state
// that order for the planner in metadata.secretary.plan_brief; a planning
// decision then reads the statement instead of the whole method and its
// manuals, which the executing steps receive. With the whole presentation
// method in a planning request the local model reasoned for 28 thousand tokens
// and crossed the generation limit (measured 2026-11-27).
func chatPlanningSkillView(skills, resources []M, brief func(id, digest string) string) ([]M, []M) {
	briefed := map[string]bool{}
	views := make([]M, 0, len(skills))
	for _, skill := range skills {
		view := copyMap(skill)
		if statement := brief(str(skill, "id"), str(skill, "digest")); skill["status"] == "active" && statement != "" {
			briefed[str(skill, "id")] = true
			view["instructions"] = bounded(statement, 4000)
			view["instructions_omitted"] = "Для планирования передан порядок работ методики. Полные инструкции передаются на шагах выполнения."
		}
		views = append(views, view)
	}
	entries := make([]M, 0, len(resources))
	for _, entry := range resources {
		view := copyMap(entry)
		if briefed[str(entry, "skill_id")] && entry["status"] == "loaded" {
			result := obj(entry, "result")
			view["result"] = M{"path": result["path"], "size_bytes": result["size_bytes"], "text_omitted": "Текст руководства передается на шагах выполнения."}
		}
		entries = append(entries, view)
	}
	return views, entries
}

func (q *request) chatPlanningBrief(id, digest string) string {
	row := q.one("SELECT metadata FROM installed_skills WHERE id=$1 AND digest=$2", id, digest)
	return strings.TrimSpace(str(obj(obj(obj(row, "metadata"), "metadata"), "secretary"), "plan_brief"))
}
