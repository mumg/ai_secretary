package server

import "strings"

// The planner needs resource names, while the VM receives the authoritative
// path-to-ID table. Keep one inventory and avoid copying UUIDs into repair code.
func chatNarrowCorrectionResources(input M) {
	for _, key := range []string{"active_skills", "skill_preparation", "observations"} {
		var narrow func(any) any
		narrow = func(value any) any {
			switch v := value.(type) {
			case M:
				out := M{}
				for name, item := range v {
					if name == "files" {
						if key != "active_skills" {
							continue
						}
						files := []M{}
						for _, file := range workflowRecords(item) {
							entry := pick(file, "path", "media_type", "size_bytes")
							path := strings.ToLower(str(file, "path"))
							if strings.HasPrefix(str(file, "media_type"), "text/") || strings.HasSuffix(path, ".md") || strings.HasSuffix(path, ".json") || strings.HasSuffix(path, ".txt") {
								entry["id"] = file["id"]
							}
							files = append(files, entry)
						}
						out[name] = files
					} else {
						out[name] = narrow(item)
					}
				}
				return out
			case map[string]any:
				return narrow(M(v))
			case []any:
				out := make([]any, len(v))
				for i, item := range v {
					out[i] = narrow(item)
				}
				return out
			case []M:
				out := make([]any, len(v))
				for i, item := range v {
					out[i] = narrow(item)
				}
				return out
			}
			return value
		}
		if value, present := input[key]; present {
			if key == "observations" {
				rows := workflowRecords(value)
				for i, row := range rows {
					if str(row, "tool_id") == "core.skills.read" {
						rows[i] = obj(M{"row": narrow(row)}, "row")
					}
				}
				input[key] = rows
			} else {
				input[key] = narrow(value)
			}
		}
	}
	input["resource_lookup"] = "В скрипте tools.resource(skill_id, exact_path) возвращает точный UUID активного ресурса. Здесь files содержит только пути; полный каталог ID доступен рантайму. Не копируй каталог в программу."
}
