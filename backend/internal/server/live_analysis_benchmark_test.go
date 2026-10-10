//go:build livebench

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Live benchmarks deliberately load private cases and credentials only from
// paths outside the checkout. The test output contains aggregate measurements;
// the full model answers remain in the private results file.
type liveBenchFile struct {
	Cases []struct {
		Label           string `json:"label"`
		TargetReference string `json:"target_reference"`
		Event           M      `json:"event"`
		Prior           []M    `json:"prior"`
		Resources       []M    `json:"resources"`
		Attachments     []any  `json:"attachments"`
		ActiveTasks     []M    `json:"active_tasks"`
		SourceAddresses []any  `json:"source_addresses"`
		SavedNotes      []M    `json:"saved_notes"`
	} `json:"cases"`
	Settings M `json:"settings"`
}

type liveBenchConfig struct {
	Providers []struct {
		Name           string `json:"name"`
		Provider       string `json:"provider"`
		BaseURL        string `json:"base_url"`
		Model          string `json:"model"`
		APIKey         string `json:"api_key"`
		TimeoutSeconds int    `json:"timeout_seconds"`
		Enabled        bool   `json:"enabled"`
	} `json:"providers"`
	Modes                []string `json:"modes"`
	CaseLabels           []string `json:"case_labels"`
	MaxStepCalls         int      `json:"max_step_calls"`
	DocumentAnalysisPath string   `json:"document_analysis_path"`
	DocumentAnalysisMode string   `json:"document_analysis_mode"`
}

func privateBenchPath(t *testing.T, path string) string {
	t.Helper()
	if path == "" {
		t.Fatal("set ANALYSIS_BENCH_CASES, ANALYSIS_BENCH_CONFIG and ANALYSIS_BENCH_OUTPUT")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(abs); resolveErr == nil {
		abs = resolved
	} else if parent, parentErr := filepath.EvalSymlinks(filepath.Dir(abs)); parentErr == nil {
		abs = filepath.Join(parent, filepath.Base(abs))
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(repo); resolveErr == nil {
		repo = resolved
	}
	if abs == repo || strings.HasPrefix(abs, repo+string(os.PathSeparator)) {
		t.Fatal("live benchmark files must be outside the repository")
	}
	return abs
}

func TestLiveAnalysisBenchmark(t *testing.T) {
	casePath := privateBenchPath(t, os.Getenv("ANALYSIS_BENCH_CASES"))
	configPath := privateBenchPath(t, os.Getenv("ANALYSIS_BENCH_CONFIG"))
	outputPath := privateBenchPath(t, os.Getenv("ANALYSIS_BENCH_OUTPUT"))
	var cases liveBenchFile
	data, err := os.ReadFile(casePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	var cfg liveBenchConfig
	data, err = os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cases.Cases) == 0 {
		t.Fatal("no cases")
	}
	var documentResults []M
	if cfg.DocumentAnalysisPath != "" {
		path := privateBenchPath(t, cfg.DocumentAnalysisPath)
		encoded, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if err := json.Unmarshal(encoded, &documentResults); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0700); err != nil {
		t.Fatal(err)
	}
	server := testServer(t)
	q := &request{Context: context.Background(), db: server.Pool, server: server}
	results := []M{}
	for _, provider := range cfg.Providers {
		if !provider.Enabled {
			continue
		}
		if provider.Provider == "openai" && provider.APIKey == "" {
			t.Logf("%s: token absent, skipped", provider.Name)
			continue
		}
		if provider.TimeoutSeconds < 10 {
			provider.TimeoutSeconds = 60
		}
		call(t, server, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{
			"provider": provider.Provider, "base_url": provider.BaseURL, "model": provider.Model,
			"context_length": 16384, "request_timeout_seconds": provider.TimeoutSeconds,
			"max_parallel_requests": 1, "temperature": 0.1,
		}}, "llm_api_key": provider.APIKey}, 200)
		for _, example := range cases.Cases {
			if len(cfg.CaseLabels) > 0 {
				selected := false
				for _, label := range cfg.CaseLabels {
					if label == example.Label {
						selected = true
					}
				}
				if !selected {
					continue
				}
			}
			for _, mode := range cfg.Modes {
				if mode != "document_direct" && mode != "document_funnel" && mode != "document_stream" && mode != "document_sample" && mode != "message_direct" && mode != "message_funnel" {
					t.Fatalf("unknown mode %q", mode)
				}
				started := time.Now()
				requestsBefore, timeoutsBefore, limitsBefore := benchLLMCounters(q.Context, server, provider.Provider, provider.Model)
				entry := M{"provider": provider.Name, "model": provider.Model, "case": example.Label, "mode": mode}
				var answer M
				var runErr error
				calls := 0
				if strings.HasPrefix(mode, "document_") {
					resource := largestBenchDocument(example.Resources, example.TargetReference)
					if resource == nil {
						continue
					}
					entry["source_characters"] = len([]rune(str(resource, "content")))
					if mode == "document_sample" {
						fragment := bounded(str(resource, "content"), 1000)
						entry["source_characters"] = len([]rune(fragment))
						calls++
						partial := ""
						answer, runErr = q.llmProgress("Без рассуждений выпиши краткие тезисы из фрагмента документа: требования, ограничения, решения и вопросы. Сохрани короткие точные опорные фразы. Не добавляй фактов.", M{"title": resource["title"], "content": fragment}, "", nil, func(s string) { partial = s }, "external_resource_analysis_chunk")
						if runErr != nil && partial != "" {
							answer = M{"answer": partial}
							entry["partial_answer"] = true
						}
					} else if mode == "document_direct" {
						calls++
						answer, runErr = q.llm("По полному документу составь краткий анализ: требования, ограничения, решения, противоречия, вопросы и практические выводы. Для выводов укажи опорные фразы. Без вымышленных фактов.", resource, "", nil, "external_resource_analysis_result")
					} else {
						steps := map[string]string{}
						checkpoint := documentAnalysisCheckpoint{
							load: func(stage, key string) (string, error) { return steps[stage+"/"+key], nil },
							save: func(stage, key, result string) error { steps[stage+"/"+key] = result; return nil },
						}
						if mode == "document_stream" {
							checkpoint.stream = func(stage, key, prompt string, input M, purpose string) (M, error) {
								return resumeAnalysisStream(prompt, input, "", purpose, steps["draft."+stage+"/"+key],
									func(s string) error { steps["draft."+stage+"/"+key] = s; return nil },
									func(p string, i any, s string, progress func(string), purpose string) (M, error) {
										if cfg.MaxStepCalls > 0 && calls >= cfg.MaxStepCalls {
											return nil, fmt.Errorf("benchmark step-call budget exceeded")
										}
										calls++
										return q.llmProgress(p, i, s, nil, progress, purpose)
									})
							}
						}
						result, err := analyzeExternalDocumentProgress(resource, func(p string, i any, s string, purpose string) (M, error) {
							if cfg.MaxStepCalls > 0 && calls >= cfg.MaxStepCalls {
								return nil, fmt.Errorf("benchmark step-call budget exceeded")
							}
							calls++
							return q.llm(p, i, s, nil, purpose)
						}, checkpoint)
						runErr = err
						answer = M{"answer": result}
						completed := 0
						for key := range steps {
							if !strings.HasPrefix(key, "draft.") {
								completed++
							}
						}
						entry["completed_steps"] = completed
						drafts := 0
						for key, value := range steps {
							if strings.HasPrefix(key, "draft.") {
								drafts += len([]rune(value))
							}
						}
						entry["draft_characters"] = drafts
					}
					notes := example.SavedNotes
					if mode == "document_sample" {
						notes = []M{}
						for _, note := range example.SavedNotes {
							if str(note, "key") == "0" {
								notes = append(notes, note)
							}
						}
					}
					entry["coverage"] = benchNoteCoverage(str(answer, "answer"), notes, example.TargetReference)
				} else {
					analysis := ""
					if cfg.DocumentAnalysisPath != "" {
						for _, result := range documentResults {
							if str(result, "provider") == provider.Name && str(result, "model") == provider.Model && str(result, "case") == example.Label && str(result, "mode") == cfg.DocumentAnalysisMode && boolean(result, "success") {
								analysis = str(obj(result, "answer"), "answer")
							}
						}
						if analysis == "" {
							t.Fatalf("successful document result missing for %s %s %s", provider.Name, example.Label, cfg.DocumentAnalysisMode)
						}
						analysis = bounded(analysis, 4000)
						entry["document_analysis_characters"] = len([]rune(analysis))
						entry["document_analysis_mode"] = cfg.DocumentAnalysisMode
					}
					payload := benchMessagePayload(example.Event, example.Prior, example.Resources, example.Attachments, example.ActiveTasks, example.SourceAddresses, cases.Settings, example.TargetReference, analysis)
					entry["assignment_eligible"] = boolean(obj(payload, "assignment_signals"), "eligible")
					entry["source_characters"] = len([]rune(str(payload, "body")))
					prompt := str(obj(llmDefinitions, "prompts"), "analyze")
					if mode == "message_direct" {
						calls++
						answer, runErr = q.llm(prompt, payload, "AnalysisResult", nil, "message_analysis")
					} else {
						answer, runErr = q.structuredAnalysis(analysisScopeID("message_analysis", payload), "message_analysis", "0", prompt, "AnalysisResult", payload)
					}
					entry["schema_valid"] = runErr == nil && str(answer, "summary") != "" && str(answer, "thread_summary") != ""
					entry["summary_characters"] = len([]rune(str(answer, "summary")))
					entry["thread_summary_characters"] = len([]rune(str(answer, "thread_summary")))
					if tasks, ok := answer["tasks"].([]any); ok {
						entry["tasks"] = len(tasks)
					}
					if decisions, ok := answer["decisions"].([]any); ok {
						entry["decisions"] = len(decisions)
					}
					entry["document_note_coverage"] = benchNoteCoverage(str(answer, "summary")+"\n"+str(answer, "thread_summary"), example.SavedNotes, example.TargetReference)
				}
				entry["seconds"] = time.Since(started).Seconds()
				requestsAfter, timeoutsAfter, limitsAfter := benchLLMCounters(q.Context, server, provider.Provider, provider.Model)
				entry["http_requests"] = requestsAfter - requestsBefore
				entry["timeouts"] = timeoutsAfter - timeoutsBefore
				entry["token_limits"] = limitsAfter - limitsBefore
				entry["steps_called"] = calls
				entry["success"] = runErr == nil
				if runErr != nil {
					entry["error"] = fmt.Sprint(runErr)
				}
				entry["answer"] = answer
				results = append(results, entry)
				encoded, _ := json.MarshalIndent(results, "", "  ")
				if err := os.WriteFile(outputPath, encoded, 0600); err != nil {
					t.Fatal(err)
				}
				t.Logf("%s %s %s: success=%v seconds=%.1f http_requests=%d", provider.Name, example.Label, mode, runErr == nil, entry["seconds"], requestsAfter-requestsBefore)
			}
		}
	}
}

func benchLLMCounters(ctx context.Context, server *Server, provider, model string) (requests, timeouts, limits int64) {
	_ = server.Pool.QueryRow(ctx, `SELECT coalesce(sum(http_requests),0),
		coalesce(sum(attempts) FILTER (WHERE outcome='timeout'),0),
		coalesce(sum(attempts) FILTER (WHERE outcome='token_limit'),0)
		FROM llm_metrics WHERE provider=$1 AND model=$2`, provider, model).Scan(&requests, &timeouts, &limits)
	return
}

func largestBenchDocument(rows []M, target string) M {
	var best M
	for _, row := range rows {
		if str(row, "state") != "READY" {
			continue
		}
		if target != "" && str(row, "reference") != target {
			continue
		}
		r := obj(row, "resource")
		if len([]rune(str(r, "content"))) > len([]rune(str(best, "content"))) {
			best = M{"title": r["title"], "url": r["url"], "content": r["content"]}
		}
	}
	return best
}

func benchMessagePayload(event M, prior, resources []M, attachments []any, activeTasks []M, sourceAddresses []any, settings M, targetReference, analysis string) M {
	previous := ""
	if len(prior) > 0 {
		previous = str(prior[0], "body")
	}
	previousSummary := ""
	modelContext := []M{}
	for i, row := range prior {
		if previousSummary == "" {
			previousSummary = str(row, "semantic_summary")
		}
		if i < 3 {
			context := pick(row, "occurred_at", "author", "direction", "subject", "participants", "semantic_summary")
			context["semantic_summary"] = bounded(str(context, "semantic_summary"), 800)
			modelContext = append(modelContext, context)
		}
	}
	names := stringsArray(obj(settings, "identity")["names"])
	addresses := []string{}
	seen := map[string]bool{}
	for _, raw := range sourceAddresses {
		value, _ := raw.(string)
		for _, address := range parseAddresses(value) {
			if !seen[address] {
				addresses = append(addresses, address)
				seen[address] = true
			}
		}
	}
	attachmentTexts := []string{}
	for _, value := range attachments {
		if text := str(obj(M{"item": value}, "item"), "text"); text != "" {
			attachmentTexts = append(attachmentTexts, text)
		}
	}
	tasks := []M{}
	for _, task := range activeTasks {
		tasks = append(tasks, pick(task, "id", "title", "status", "priority", "due_at", "description", "evidence"))
	}
	ready, gaps := externalContextPayload(resources, 8000)
	if analysis != "" {
		for _, resource := range ready {
			if str(resource, "reference") == targetReference {
				resource["analysis"] = analysis
				resource["content"] = bounded(str(resource, "content"), 1500)
			}
		}
	}
	return M{"current_datetime": time.Now(), "timezone": obj(settings, "server")["timezone"],
		"user_identity": M{"names": names, "addresses": addresses}, "assignment_signals": assignmentSignals(event, names, addresses, prior), "workday": settings["calendar"],
		"source_type": event["source_type"], "event_type": event["event_type"], "direction": event["direction"],
		"subject": event["subject"], "author": event["author"], "participants": event["participants"],
		"body": emailDelta(str(event, "body"), previous), "attachments_text": attachmentTexts,
		"previous_thread_summary": bounded(previousSummary, 4000), "previous_events_in_thread": modelContext, "active_tasks_in_thread": tasks,
		"work_role": settings["work_role"], "external_resources": ready, "external_resource_gaps": gaps,
		"relationships": settings["relationships"]}
}

// Coverage is a rough navigation aid for reviewing answers, not a correctness
// score: it counts saved source-note lines sharing at least two content words.
func benchNoteCoverage(answer string, notes []M, reference string) M {
	answerWords := map[string]bool{}
	for _, word := range emailWord.FindAllString(strings.ToLower(answer), -1) {
		if len([]rune(word)) >= 5 {
			answerWords[word] = true
		}
	}
	total, matched := 0, 0
	for _, note := range notes {
		if str(note, "stage") != "notes" {
			continue
		}
		if reference != "" && str(note, "reference") != "" && str(note, "reference") != reference {
			continue
		}
		for _, line := range strings.Split(str(note, "result"), "\n") {
			words := map[string]bool{}
			for _, word := range emailWord.FindAllString(strings.ToLower(line), -1) {
				if len([]rune(word)) >= 5 {
					words[word] = true
				}
			}
			if len(words) < 2 {
				continue
			}
			total++
			common := 0
			for word := range words {
				if answerWords[word] {
					common++
				}
			}
			if common >= 2 && common*2 >= len(words) {
				matched++
			}
		}
	}
	return M{"matched": matched, "total": total}
}

func TestBenchNoteCoverage(t *testing.T) {
	notes := []M{
		{"stage": "notes", "reference": "doc-a", "result": "Требование: кнопка открывает форму\nОграничение: запись хранится сутки"},
		{"stage": "notes", "reference": "doc-b", "result": "Несвязанная заметка об архиве"},
	}
	got := benchNoteCoverage("Кнопка открывает форму без задержки.", notes, "doc-a")
	if got["matched"] != 1 || got["total"] != 2 {
		t.Fatalf("unexpected coverage: %v", got)
	}
}
