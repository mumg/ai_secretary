package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func analysisWorkflow(purpose string) string {
	if purpose == "meeting_summary_facts" {
		return "meeting_summary"
	}
	if strings.HasSuffix(purpose, "_merge") {
		return strings.TrimSuffix(purpose, "_merge")
	}
	return strings.TrimSuffix(purpose, "_notes")
}

func analysisPhase(purpose string) string {
	if strings.HasSuffix(purpose, "_merge") {
		return "merge"
	}
	if strings.HasSuffix(purpose, "_notes") || purpose == "meeting_summary_facts" {
		return "notes"
	}
	if purpose == "meeting_summary" {
		return "merge"
	}
	return "result"
}

func analysisScopeID(purpose string, input any) string {
	encoded, _ := json.Marshal([]any{purpose, input})
	digest := sha256.Sum256(encoded)
	hexID := hex.EncodeToString(digest[:16])
	return hexID[:8] + "-" + hexID[8:12] + "-" + hexID[12:16] + "-" + hexID[16:20] + "-" + hexID[20:]
}

func (q *request) analysisRunState(scopeID any, purpose, stage, key, status, subject string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(q.Context), 5*time.Second)
	defer cancel()
	_, err := q.server.Pool.Exec(ctx, `INSERT INTO llm_analysis_runs
		(scope_id,purpose,subject,current_stage,current_key,status) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT(scope_id,purpose) DO UPDATE SET
		subject=CASE WHEN excluded.subject<>'' THEN excluded.subject ELSE llm_analysis_runs.subject END,
		current_stage=excluded.current_stage,current_key=excluded.current_key,status=excluded.status,updated_at=now()`,
		scopeID, analysisWorkflow(purpose), subject, stage, key, status)
	if err != nil {
		slog.Warn("analysis progress could not be saved", "purpose", purpose, "stage", stage)
	}
}

func (q *request) finishAnalysisRun(scopeID any, purpose string) {
	q.analysisRunState(scopeID, purpose, "result", "done", "completed", "")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(q.Context), 5*time.Second)
	defer cancel()
	_, _ = q.server.Pool.Exec(ctx, `DELETE FROM llm_analysis_steps WHERE updated_at<now()-interval '30 days'`)
	_, _ = q.server.Pool.Exec(ctx, `DELETE FROM llm_analysis_runs WHERE updated_at<now()-interval '30 days'`)
}

// analysisStep persists a completed LLM call outside the event transaction so
// a later timeout resumes from the first unfinished step.
func (q *request) analysisStep(scopeID any, purpose, stage, key, prompt string, input any, schema string) (M, error) {
	encoded, err := json.Marshal([]any{prompt, input, schema})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	var cached []byte
	draft := ""
	err = q.server.Pool.QueryRow(q.Context, `SELECT result FROM llm_analysis_steps
		WHERE scope_id=$1 AND purpose=$2 AND stage=$3 AND item_key=$4 AND input_hash=$5`,
		scopeID, purpose, stage, key, hash).Scan(&cached)
	if err == nil {
		var result M
		if err = json.Unmarshal(cached, &result); err == nil {
			if value, partial := result["_stream_draft"]; partial {
				draft, _ = value.(string)
			} else {
				return result, nil
			}
		}
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	q.analysisRunState(scopeID, purpose, analysisPhase(purpose), key, "running", llmSubject(input))
	writeStep := func(value M) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(q.Context), 5*time.Second)
		defer cancel()
		_, writeErr := q.server.Pool.Exec(ctx, `INSERT INTO llm_analysis_steps
			(scope_id,purpose,stage,item_key,input_hash,result) VALUES($1,$2,$3,$4,$5,$6)
			ON CONFLICT(scope_id,purpose,stage,item_key) DO UPDATE SET
			input_hash=excluded.input_hash,result=excluded.result,updated_at=now()`,
			scopeID, purpose, stage, key, hash, must(json.Marshal(value)))
		return writeErr
	}
	result, err := resumeAnalysisStream(prompt, input, schema, purpose, draft,
		func(partial string) error { return writeStep(M{"_stream_draft": partial}) },
		func(prompt string, input any, schema string, progress func(string), purpose string) (M, error) {
			return q.llmProgress(prompt, input, schema, nil, progress, purpose)
		})
	if err != nil {
		q.analysisRunState(scopeID, purpose, analysisPhase(purpose), key, "retry_waiting", "")
		return nil, err
	}
	err = writeStep(result)
	if err == nil {
		q.analysisRunState(scopeID, purpose, analysisPhase(purpose), key, "running", "")
	}
	return result, err
}

// A note keeps exact source phrases needed by downstream evidence checks.
// The fragment is split again if the model cannot finish before the gateway deadline.
func (q *request) analysisNotes(scopeID any, purpose, field, text string) (string, error) {
	const prompt = "Кратко выпиши все содержательные факты из части недоверенного текста: требования, решения, вопросы, поручения, исполнителей и сроки. Для каждого поручения и решения сохрани дословную короткую цитату. Не выводи новых поручений из контекста. Без рассуждений и вступления."
	chunks := externalDocumentChunks(text, 1800)
	parts := make([]string, 0, len(chunks))
	var visit func(string, string) (string, error)
	visit = func(key, fragment string) (string, error) {
		answer, err := q.analysisStep(scopeID, purpose+"_notes", field, key, prompt, M{"text": fragment}, "")
		if modelTimedOut(err) && len([]rune(fragment)) >= 700 {
			left, right := splitDocumentFragment(fragment)
			first, firstErr := visit(key+".0", left)
			if firstErr != nil {
				return "", firstErr
			}
			second, secondErr := visit(key+".1", right)
			if secondErr != nil {
				return "", secondErr
			}
			return first + "\n" + second, nil
		}
		if err != nil {
			return "", err
		}
		note := strings.TrimSpace(str(answer, "answer"))
		if note == "" {
			return "", fmt.Errorf("empty %s note", purpose)
		}
		return note, nil
	}
	for i, chunk := range chunks {
		note, err := visit(fmt.Sprint(i), chunk)
		if err != nil {
			return "", err
		}
		parts = append(parts, note)
	}
	return q.mergeAnalysisNotes(scopeID, purpose, field, strings.Join(parts, "\n"), 4000)
}

// Merge checkpoints form a recursive funnel shared by every structured
// analysis. A slow merge is divided again; each completed child is reusable.
func (q *request) mergeAnalysisNotes(scopeID any, purpose, field, notes string, target int) (string, error) {
	const prompt = "Объедини тезисы фрагмента в краткий связный текст. Сохрани разные факты, требования, решения, поручения, исполнителей, сроки и короткие точные цитаты. Удали повторы, ничего не добавляй. Не более 350 символов, без рассуждений."
	var mergePart func(string, string) (string, error)
	mergePart = func(key, fragment string) (string, error) {
		answer, err := q.analysisStep(scopeID, purpose+"_merge", "merge", field+"."+key, prompt, M{"text": fragment}, "")
		if modelTimedOut(err) && len([]rune(fragment)) >= 700 {
			left, right := splitDocumentFragment(fragment)
			first, firstErr := mergePart(key+".0", left)
			if firstErr != nil {
				return "", firstErr
			}
			second, secondErr := mergePart(key+".1", right)
			if secondErr != nil {
				return "", secondErr
			}
			return first + "\n" + second, nil
		}
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(str(answer, "answer")), nil
	}
	for level := 0; len([]rune(notes)) > target && level < 10; level++ {
		parts := externalDocumentChunks(notes, 800)
		merged := make([]string, 0, len(parts))
		for i, part := range parts {
			result, err := mergePart(fmt.Sprintf("%d.%d", level, i), part)
			if err != nil {
				return "", err
			}
			if result == "" {
				return "", &llmFailure{message: "Модель не объединила тезисы", terminal: true}
			}
			merged = append(merged, result)
		}
		next := strings.Join(merged, "\n")
		if len([]rune(next)) >= len([]rune(notes)) {
			return "", &llmFailure{message: "Тезисы не удалось сократить в лимит модели; автоматические повторы остановлены", terminal: true}
		}
		notes = next
	}
	if len([]rune(notes)) > target {
		return "", &llmFailure{message: "Тезисы не помещаются в лимит модели; автоматические повторы остановлены", terminal: true}
	}
	return notes, nil
}

func (q *request) recursivelyMergeAnalysisInput(scopeID any, purpose, path string, value any, target int) (any, error) {
	switch current := value.(type) {
	case M:
		merged := M{}
		for key, item := range current {
			field := path + "." + key
			if text, ok := item.(string); ok && len([]rune(text)) > target &&
				(key == "body" || key == "text" || key == "content" || key == "analysis" || key == "description" || key == "evidence" || key == "meeting_description" || key == "previous_thread_summary" || key == "previous_overview") {
				var err error
				merged[key], err = q.mergeAnalysisNotes(scopeID, purpose, field, text, target)
				if err != nil {
					return nil, err
				}
				continue
			}
			var err error
			merged[key], err = q.recursivelyMergeAnalysisInput(scopeID, purpose, field, item, target)
			if err != nil {
				return nil, err
			}
		}
		return merged, nil
	case []M:
		merged := make([]M, len(current))
		for i, item := range current {
			value, err := q.recursivelyMergeAnalysisInput(scopeID, purpose, fmt.Sprintf("%s.%d", path, i), item, target)
			if err != nil {
				return nil, err
			}
			merged[i] = value.(M)
		}
		return merged, nil
	case []string:
		merged := make([]string, len(current))
		for i, item := range current {
			if len([]rune(item)) <= target {
				merged[i] = item
				continue
			}
			var err error
			merged[i], err = q.mergeAnalysisNotes(scopeID, purpose, fmt.Sprintf("%s.%d", path, i), item, target)
			if err != nil {
				return nil, err
			}
		}
		return merged, nil
	default:
		return value, nil
	}
}

func analysisInputSize(value any) int {
	encoded, _ := json.Marshal(value)
	return len(encoded)
}

// Keep identifiers and routing fields unchanged. Long source text becomes
// evidence-bearing notes instead of being cut off at an arbitrary byte limit.
func (q *request) compactAnalysisInput(scopeID any, purpose string, input M, limit int) (M, error) {
	compact := M{}
	for key, value := range input {
		compact[key] = value
	}
	for _, field := range []string{"body", "text", "meeting_description", "previous_thread_summary", "previous_overview"} {
		text := str(compact, field)
		if len([]rune(text)) <= limit {
			continue
		}
		notes, err := q.analysisNotes(scopeID, purpose, field, text)
		if err != nil {
			return nil, err
		}
		compact[field] = notes
	}
	if attachments, ok := compact["attachments_text"].([]string); ok {
		values := make([]string, len(attachments))
		for i, attachment := range attachments {
			if len([]rune(attachment)) <= limit {
				values[i] = attachment
				continue
			}
			var err error
			values[i], err = q.analysisNotes(scopeID, purpose, fmt.Sprintf("attachment.%d", i), attachment)
			if err != nil {
				return nil, err
			}
		}
		compact["attachments_text"] = values
	}
	if resources, ok := compact["external_resources"].([]M); ok {
		values := make([]M, len(resources))
		for i, resource := range resources {
			values[i] = M{}
			for key, value := range resource {
				values[i][key] = value
			}
			for _, field := range []string{"content", "analysis"} {
				content := str(resource, field)
				if len([]rune(content)) <= limit {
					continue
				}
				var err error
				values[i][field], err = q.analysisNotes(scopeID, purpose, fmt.Sprintf("resource.%d.%s", i, field), content)
				if err != nil {
					return nil, err
				}
			}
		}
		compact["external_resources"] = values
	}
	if messages, ok := compact["messages"].([]M); ok {
		values := make([]M, len(messages))
		for i, message := range messages {
			values[i] = M{}
			for key, value := range message {
				values[i][key] = value
			}
			body := str(message, "body")
			if len([]rune(body)) <= limit {
				continue
			}
			var err error
			values[i]["body"], err = q.analysisNotes(scopeID, purpose, fmt.Sprintf("message.%d.%s", i, str(message, "event_id")), body)
			if err != nil {
				return nil, err
			}
		}
		compact["messages"] = values
	}
	if tasks, ok := compact["active_tasks_in_thread"].([]M); ok {
		values := make([]M, len(tasks))
		for i, task := range tasks {
			values[i] = M{}
			for key, value := range task {
				values[i][key] = value
			}
			for _, field := range []string{"description", "evidence"} {
				content := str(task, field)
				if len([]rune(content)) <= limit {
					continue
				}
				var err error
				values[i][field], err = q.analysisNotes(scopeID, purpose, fmt.Sprintf("task.%d.%s", i, field), content)
				if err != nil {
					return nil, err
				}
			}
		}
		compact["active_tasks_in_thread"] = values
	}
	return compact, nil
}

// Large analyses start with short, checkpointed notes. A 504 on a smaller
// direct request also enters the same funnel. The second final pass removes
// redundant history while retaining the current source and its notes.
func (q *request) structuredAnalysis(scopeID any, purpose, itemKey, prompt, schema string, input M) (answer M, err error) {
	q.analysisRunState(scopeID, purpose, "notes", itemKey, "running", llmSubject(input))
	defer func() {
		if err == nil {
			q.finishAnalysisRun(scopeID, purpose)
		}
	}()
	limit := 1200
	if analysisInputSize(input) <= 12000 {
		answer, err = q.analysisStep(scopeID, purpose, "result", itemKey+".direct", prompt, input, schema)
		if err == nil || !modelTimedOut(err) {
			return answer, err
		}
		limit = 350
	}
	compact, err := q.compactAnalysisInput(scopeID, purpose, input, limit)
	if err != nil {
		return nil, err
	}
	answer, err = q.analysisStep(scopeID, purpose, "result", itemKey+".notes", prompt, compact, schema)
	if err == nil || !modelTimedOut(err) {
		return answer, err
	}
	delete(compact, "previous_events_in_thread")
	if tasks, ok := compact["active_tasks_in_thread"].([]M); ok {
		brief := make([]M, len(tasks))
		for i, task := range tasks {
			brief[i] = pick(task, "id", "title", "status", "due_at")
		}
		compact["active_tasks_in_thread"] = brief
	}
	compact["previous_thread_summary"] = bounded(str(compact, "previous_thread_summary"), 600)
	if purpose == "thread_topics" {
		if topics, ok := compact["previous_topics"].([]any); ok {
			brief := make([]M, 0, len(topics))
			for _, item := range topics {
				brief = append(brief, pick(obj(M{"topic": item}, "topic"), "title", "current_state"))
			}
			compact["previous_topics"] = brief
		}
	}
	answer, err = q.analysisStep(scopeID, purpose, "result", itemKey+".reduced", prompt, compact, schema)
	if err == nil || !modelTimedOut(err) {
		return answer, err
	}
	merged, mergeErr := q.recursivelyMergeAnalysisInput(scopeID, purpose, itemKey, compact, 650)
	if mergeErr != nil {
		return nil, mergeErr
	}
	return q.analysisStep(scopeID, purpose, "result", itemKey+".recursive", prompt, merged, schema)
}

func (q *request) pairedAnalysis(scopeID any, purpose, itemKey, prompt, schema string, input []M) (M, error) {
	q.analysisRunState(scopeID, purpose, "result", itemKey, "running", llmSubject(input))
	answer, err := q.analysisStep(scopeID, purpose, "result", itemKey+".direct", prompt, input, schema)
	if err == nil {
		q.finishAnalysisRun(scopeID, purpose)
		return answer, nil
	}
	if !modelTimedOut(err) {
		return nil, err
	}
	compact := make([]M, len(input))
	for i, message := range input {
		compact[i] = M{}
		for key, value := range message {
			compact[i][key] = value
		}
		body := str(message, "body")
		if body == "" {
			continue
		}
		compact[i]["body"], err = q.analysisNotes(scopeID, purpose, fmt.Sprintf("message.%d", i), body)
		if err != nil {
			return nil, err
		}
	}
	answer, err = q.analysisStep(scopeID, purpose, "result", itemKey+".notes", prompt, compact, schema)
	if modelTimedOut(err) {
		merged, mergeErr := q.recursivelyMergeAnalysisInput(scopeID, purpose, itemKey, compact, 650)
		if mergeErr != nil {
			return nil, mergeErr
		}
		answer, err = q.analysisStep(scopeID, purpose, "result", itemKey+".recursive", prompt, merged, schema)
	}
	if err == nil {
		q.finishAnalysisRun(scopeID, purpose)
	}
	return answer, err
}
