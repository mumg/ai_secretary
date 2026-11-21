//go:build live_llm

package server

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const artifactPresentationQuery = `Сделай презентацию в формате МТС и покажи ее.
Презентация: Архитектура корпоративной ИТ-платформы 2027
От монолитных систем к микросервисам и искусственному интеллекту.
Ровно два слайда по следующему содержанию.
Слайд 1. Титульный
Архитектура корпоративной ИТ-платформы 2027
От монолитных приложений к масштабируемой, отказоустойчивой и интеллектуальной цифровой экосистеме.
Технологии: Kubernetes, Kafka, PostgreSQL, API Gateway, LLM, RAG.
Слайд 2. Вызовы современной ИТ-инфраструктуры
Основные проблемы традиционной архитектуры:
• Монолитные приложения ограничивают независимое развитие компонентов.
• Внедрение новых функций требует длительного тестирования.
• Масштабирование отдельных подсистем затруднено.
• Отказы одного компонента могут влиять на всю систему.
• Интеграции между приложениями становятся сложнее.
Текущие показатели:
• Среднее время выпуска релиза — 14 дней.
• Среднее время восстановления после сбоя — 4 часа.
• Доступность сервисов — 99,5%.
• Покрытие мониторингом — 68%.`

func artifactApplicationServer(t *testing.T) *Server {
	t.Helper()
	s := livePackageServer(t, "drawio")
	archive := filepath.Join(t.TempDir(), "office.secretary-plugin")
	for _, command := range [][]string{{"npm", "run", "build", "--prefix", "../../../plugins/office"}, {"python3", "../../../plugins/office/build_plugin.py", "--output", archive}} {
		if out, err := exec.CommandContext(t.Context(), command[0], command[1:]...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
	directory := t.TempDir()
	if out, err := exec.CommandContext(t.Context(), "python3", "../../../scripts/build_builtin_skills.py", directory).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for _, id := range []string{"mts-arch-c4", "mts-presentation"} {
		installSkill(t, s, must(os.ReadFile(filepath.Join(directory, id+".zip"))), "", 201)
	}
	liveLLMWireTrace(t, s)
	return s
}

func TestLiveArtifactApplicationJourneys(t *testing.T) {
	s := artifactApplicationServer(t)
	session := journeySession(t, s)
	var diagram M
	var diagramSource string
	for _, test := range []struct {
		name, query, skill, extension string
		pages                         int
	}{
		{"c4_drawio", "Нарисуй мне пример архитектуры C4 уровень 1 для ecom. Сделай в drawio и покажи диаграмму в чате.", "mts-arch-c4", ".drawio", 1},
		{"c4_drawio_edit", "В созданной диаграмме ecom измени только название системы в фокусе на «Учебный интернет-магазин». Остальные элементы и связи сохрани. Обнови тот же drawio и покажи результат.", "mts-arch-c4", ".drawio", 1},
		{"mts_presentation", artifactPresentationQuery, "mts-presentation", ".pptx", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := journeyTurnWithin(t, s, session, test.query, 20*time.Minute)
			policyJob(t, s, func(q *request) {
				events := q.rows("SELECT kind,data FROM chat_artifact_events WHERE request_id=$1 ORDER BY id", row["id"])
				journeyArtifact(t, test.name+"-artifact-events", M{"events": events, "request": row})
				if len(events) == 0 {
					t.Fatal("request did not use artifact executor")
				}
				skillsLoaded := false
				for _, event := range events {
					if event["kind"] == "skills.loaded" {
						for _, skill := range workflowRecords(obj(event, "data")["skills"]) {
							skillsLoaded = skillsLoaded || skill["id"] == test.skill
						}
					}
				}
				if !skillsLoaded {
					t.Fatal("required real skill was not loaded", test.skill)
				}
				semantic, reviewed, assembledRead, laidOut := false, false, false, false
				for _, event := range events {
					data := obj(event, "data")
					if event["kind"] == "plan.created" {
						semantic = semantic || data["protocol"] == "semantic-v1"
						for _, step := range workflowRecords(obj(data, "plan")["steps"]) {
							if len(step) != 2 || (step["kind"] != "llm" && step["kind"] != "tool") {
								t.Error("planner exposed execution interfaces", step)
							}
						}
					}
					if event["kind"] == "tool.completed" && strings.HasSuffix(str(data, "tool_id"), ":read_presentation") {
						assembledRead = true
					}
					if event["kind"] == "tool.completed" && strings.HasSuffix(str(data, "tool_id"), ":layout_drawio") {
						laidOut = true
					}
					if event["kind"] == "result.reviewed" {
						reviewed = true
					}
				}
				if !semantic {
					t.Error("application did not execute the semantic protocol")
				}
				if test.name == "c4_drawio" && !laidOut {
					t.Error("new diagram skipped required automatic layout")
				}
				if test.extension == ".pptx" && !assembledRead {
					t.Error("assembled presentation was not read back")
				}
				if test.extension == ".pptx" && !reviewed {
					t.Error("presentation inspection was not evaluated by LLM")
				}
				if test.extension == ".pptx" {
					for i := len(events) - 1; i >= 0; i-- {
						event := events[i]
						if event["kind"] != "tool.completed" || !strings.HasSuffix(str(obj(event, "data"), "tool_id"), ":inspect_presentation") {
							continue
						}
						result := obj(obj(event, "data"), "result")
						slides := workflowRecords(obj(result, "presentation")["slides"])
						if len(slides) > 0 {
							blocks := workflowRecords(slides[0]["blocks"])
							for _, adjustment := range workflowRecords(result["automatic_adjustments"]) {
								if adjustment["kind"] != "text_wrapping" || num(adjustment, "lines") <= 2 {
									continue
								}
								for j, block := range blocks {
									if num(block, "font_size") >= 40 && str(adjustment, "path") == fmt.Sprintf("/slides/0/blocks/%d", j) {
										t.Error("title exceeds two lines required by MTS skill", adjustment)
									}
								}
							}
						}
						break
					}
				}
				pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.request_id=$1 ORDER BY p.position", row["id"])
				if len(pages) != test.pages {
					t.Fatal("wrong preview page count", len(pages), test.pages)
				}
				for i, page := range pages {
					data := q.pluginFileReadBytes(page)
					if !validPreviewPNG(data) {
						t.Fatal("invalid preview")
					}
					check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), test.name+"-page-"+string(rune('1'+i))+".png"), data, 0600))
				}
				files := q.rows("SELECT f.* FROM plugin_files f JOIN chat_artifact_revisions r ON r.file_id=f.id WHERE r.request_id=$1 AND f.filename LIKE $2 AND f.deleted_at IS NULL ORDER BY r.revision DESC", row["id"], "%"+test.extension)
				if len(files) == 0 {
					t.Fatal("no final editable file")
				}
				if test.extension == ".drawio" {
					current := q.one("SELECT a.id,a.current_revision AS revision FROM chat_artifacts a JOIN chat_artifact_revisions r ON r.artifact_id=a.id AND r.revision=a.current_revision WHERE r.file_id=$1 AND a.session_id=$2", files[0]["id"], session)
					if test.name == "c4_drawio_edit" && (current["id"] != diagram["id"] || num(current, "revision") <= num(diagram, "revision")) {
						t.Fatal("edit lost artifact identity or revision", current, diagram)
					}
					diagram = current
				}
				data := q.pluginFileReadBytes(files[0])
				if test.name == "c4_drawio_edit" && !strings.Contains(string(data), "Учебный интернет-магазин") {
					t.Fatal("requested edit missing")
				}
				if test.name == "c4_drawio_edit" {
					beforeIDs, beforeEdges := artifactXMLIdentity(t, diagramSource)
					afterIDs, afterEdges := artifactXMLIdentity(t, string(data))
					if !reflect.DeepEqual(beforeIDs, afterIDs) || !reflect.DeepEqual(beforeEdges, afterEdges) {
						t.Fatal("title edit changed unrelated elements or relationships")
					}
				}
				if test.extension == ".drawio" {
					diagramSource = string(data)
					lower := strings.ToLower(diagramSource)
					if !strings.Contains(lower, "покупател") || !strings.Contains(lower, "person") {
						t.Error("C4 Context example omitted the main actor")
					}
					if strings.Contains(lower, "cylinder") || strings.Contains(lower, "[хранилище]") || strings.Contains(lower, "[контейнер]") {
						t.Error("C4 Context leaked internal container/database detail")
					}
					if strings.Contains(lower, "#e51400") {
						t.Error("fictional example invented MTS affiliation")
					}
				}
				check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), test.name+test.extension), data, 0600))
				if test.extension == ".pptx" {
					ref := q.one("SELECT artifact_id,context_id FROM chat_artifact_revisions WHERE file_id=$1 ORDER BY revision DESC LIMIT 1", files[0]["id"])
					if ref["artifact_id"] == diagram["id"] {
						t.Error("independent presentation overwrote the previous diagram")
					}
					value := obj(q.chatContextRecord(str(ref, "context_id"), session, false), "value")
					assertSemanticPresentationBrand(t, q, value)
					z := must(zip.NewReader(bytes.NewReader(data), int64(len(data))))
					var all strings.Builder
					var visible strings.Builder
					var coverText strings.Builder
					for _, f := range z.File {
						if strings.HasSuffix(f.Name, ".xml") {
							r := must(f.Open())
							xmlBytes := must(io.ReadAll(r))
							all.Write(xmlBytes)
							r.Close()
							if strings.HasPrefix(f.Name, "ppt/slides/slide") {
								decoder := xml.NewDecoder(bytes.NewReader(xmlBytes))
								for {
									token, err := decoder.Token()
									if err == io.EOF {
										break
									}
									if err != nil {
										t.Fatal(err)
									}
									if text, ok := token.(xml.CharData); ok {
										visible.Write(text)
										visible.WriteByte(' ')
										if f.Name == "ppt/slides/slide1.xml" {
											coverText.Write(text)
											coverText.WriteByte(' ')
										}
									}
								}
							}
						}
					}
					compact := strings.ToLower(strings.Join(strings.Fields(visible.String()), ""))
					cover := strings.ToLower(coverText.String())
					if !strings.Contains(cover, "2027") || !strings.Contains(cover, "платформ") {
						t.Error("cover lost the requested platform topic or year", cover)
					}
					compact = strings.ReplaceAll(compact, ".", ",")
					for _, fact := range []string{"14д", "4ч", "99,5%", "68%", "интеграц"} {
						if !strings.Contains(compact, fact) {
							t.Error("requested slide content exists only in notes or was lost", fact)
						}
					}
					for _, fact := range []string{"2027", "Kubernetes", "Kafka", "PostgreSQL", "API Gateway", "LLM", "RAG", "14", "4", "99,5", "68", "MTS Sans", "От монолитных систем к микросервисам и искусственному интеллекту"} {
						if !strings.Contains(all.String(), fact) {
							t.Error("presentation lost required fact or font", fact)
						}
					}
				}
				journeyArtifact(t, test.name+"-artifact-events", M{"events": events, "request": row})
			})
		})
	}
}

func assertSemanticPresentationBrand(t *testing.T, q *request, value M) {
	t.Helper()
	logo := q.one("SELECT id FROM skill_files WHERE skill_id='mts-presentation' AND path='assets/brand/mws-logo.png'")
	for i, slide := range workflowRecords(value["slides"]) {
		found := false
		coverTitle := false
		for _, block := range workflowRecords(slide["blocks"]) {
			found = found || block["type"] == "image" && block["file_id"] == logo["id"]
			if i == 0 && block["type"] == "text" && num(block, "y") <= 1.1 && num(block, "w") >= 4 {
				coverTitle = coverTitle || num(block, "font_size") >= 48 && num(block, "font_size") <= 54
			}
		}
		if !found {
			t.Errorf("slide %d lost the mandatory brand image", i+1)
		}
		if i == 0 && !coverTitle {
			t.Error("cover title does not retain the 48–54 pt required by the MTS skill")
		}
	}
}
