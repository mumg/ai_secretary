package server

import "fmt"

// Installed methods may declare mandatory resources. Preparation belongs to
// the planner; it never advances a domain step or executes domain tools.
func (q *request) chatPrepareRequiredSkillResources(agent, original M) string {
	for _, active := range q.chatActiveSkills(agent) {
		if active["status"] != "active" {
			continue
		}
		skill := q.one("SELECT metadata FROM installed_skills WHERE id=$1 AND digest=$2", active["id"], active["digest"])
		paths := stringsArray(obj(obj(obj(skill, "metadata"), "metadata"), "secretary")["required_resources"])
		if len(paths) > 16 {
			return "Навык объявляет более 16 обязательных ресурсов"
		}
		for _, path := range paths {
			files := q.rows("SELECT id FROM skill_files WHERE skill_id=$1 AND path=$2", active["id"], path)
			if len(files) != 1 {
				return fmt.Sprintf("Обязательный ресурс навыка %s недоступен: %s", str(active, "id"), path)
			}
			id := files[0]["id"]
			offset := 0
			for pageIndex := 0; pageIndex < 64; pageIndex++ {
				loaded := false
				for _, ref := range workflowRecords(agent["skill_resource_refs"]) {
					loaded = loaded || ref["file_id"] == id && ref["digest"] == active["digest"] && int(num(ref, "offset")) == offset && num(ref, "limit") >= 16000
				}
				var page M
				if loaded {
					page = q.skillReadFile(str(files[0], "id"), float64(offset), 16000)
				} else {
					args := M{"file_id": id, "offset": offset, "limit": 16000}
					var problem string
					page, problem = q.chatPrepareSkillCall(M{"tool_id": "core.skills.read_file", "arguments": args}, agent, original)
					if problem != "" {
						return problem
					}
					q.chatActivity(original["id"], newID(), "skill_preparation", "Обязательный ресурс навыка прочитан", M{"tool_id": "core.skills.read_file", "arguments": args, "result": page, "required_by_skill": active["id"]})
				}
				if page["next_offset"] == nil {
					break
				}
				next := int(num(page, "next_offset"))
				if next <= offset || pageIndex == 63 {
					return "Не удалось дочитать обязательный ресурс навыка"
				}
				offset = next
			}
		}
	}
	return ""
}
