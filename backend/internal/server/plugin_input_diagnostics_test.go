package server

import (
	"strings"
	"testing"
)

func TestUnavailablePluginInputNamesPathAndOnlyCurrentSkillCandidate(t *testing.T) {
	for _, kind := range []string{"typo", "truncated", "relative_path", "basename", "number"} {
		t.Run(kind, func(t *testing.T) {
			for _, workspace := range []bool{false, true} {
				t.Run(map[bool]string{false: "binary", true: "workspace"}[workspace], func(t *testing.T) {
					s, plugin, _, turn := inspectionFixture(t)
					for _, id := range []string{"synthetic-current-style", "synthetic-other-style"} {
						installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown(id), "assets/font.ttf": {0, 1, 0, 0, 0, 0}}), "", 201)
					}
					actual, wrong, other := "", "", ""
					pins := []M{}
					policyJob(t, s, func(q *request) {
						skill := q.skillRead("synthetic-current-style")
						pins = []M{pick(skill, "id", "digest")}
						actual = str(q.one(`SELECT id FROM skill_files WHERE skill_id=$1 AND path='assets/font.ttf'`, skill["id"]), "id")
						last := "0"
						if strings.HasSuffix(actual, last) {
							last = "1"
						}
						wrong = actual[:35] + last
						penultimate := "0"
						if wrong[34:35] == penultimate {
							penultimate = "1"
						}
						other = wrong[:34] + penultimate + wrong[35:]
						switch kind {
						case "truncated":
							wrong = actual[:32]
						case "relative_path":
							wrong = "assets/font.ttf"
						case "basename":
							wrong = "font.ttf"
						case "number":
							wrong = "not-a-string"
						}
						q.exec(`UPDATE skill_files SET id=$1 WHERE skill_id='synthetic-other-style' AND path='assets/font.ttf'`, other)
						if workspace {
							q.exec(`UPDATE plugin_installations SET package_manifest=jsonb_set(package_manifest,'{workspace_files}','true') WHERE id=$1`, plugin["id"])
						}
					})
					value := previewSpec()
					var resource any = wrong
					if kind == "number" {
						resource = 5
					}
					obj(value, "theme")["fonts"] = []M{{"file_id": resource}}
					saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
					policySQL(t, s, `UPDATE chat_context_items SET skill_refs=$2 WHERE id=$1`, saved["id"], workflowJSON(pins))
					run := previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 1})
					claimed := ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200)
					if claimed["step"] != nil {
						t.Fatal("unavailable input reached a plugin", claimed)
					}
					policyJob(t, s, func(q *request) {
						row := q.wfOne(`SELECT * FROM wf_steps WHERE run_id=$1 AND state='FAILED'`, run)
						problem := str(row, "error")
						if !strings.Contains(problem, "/theme/fonts/0/file_id") || (kind != "number" && !strings.Contains(problem, actual)) || strings.Contains(problem, other) || (kind == "number" && strings.Contains(problem, actual)) {
							t.Fatal("input diagnosis lost its path/candidate or disclosed another method", problem)
						}
						q.exec(`UPDATE chat_context_items SET skill_refs=$2 WHERE id=$1`, saved["id"], workflowJSON(append(pins, pick(q.skillRead("synthetic-other-style"), "id", "digest"))))
						ambiguous := q.pluginInputFileProblem(row, wrong)
						if strings.Contains(ambiguous, actual) || strings.Contains(ambiguous, other) {
							t.Fatal("ambiguous resource hint selected a file", ambiguous)
						}
						// Removing the active method removes its suggestion, even though both
						// neighboring UUIDs remain in the installation's skill registry.
						q.exec(`UPDATE chat_context_items SET skill_refs='[]' WHERE id=$1`, saved["id"])
						generic := q.pluginInputFileProblem(row, wrong)
						if strings.Contains(generic, actual) || strings.Contains(generic, other) {
							t.Fatal("hint leaked a resource without current method provenance", generic)
						}
						stored := q.chatContextRecord(str(saved, "id"), str(q.one(`SELECT session_id FROM chat_requests WHERE id=$1`, turn["id"]), "session_id"), false)
						if num(stored, "revision") != 1 || hash(stored["value"]) != hash(value) {
							t.Fatal("diagnosis silently replaced a resource ID")
						}
					})
				})
			}
		})
	}
}
