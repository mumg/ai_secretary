package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	routing := q.llmRoutingSignature(purpose)
	encoded, err := json.Marshal([]any{prompt, input, schema, routing})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	// A retry advances the clock even when the source did not change. Match
	// drafts without this volatile field, then restore their exact saved input.
	// Completed results still require the full input hash.
	stableInput := input
	if fields, ok := input.(M); ok {
		copy := M{}
		for field, value := range fields {
			if field != "current_datetime" {
				copy[field] = value
			}
		}
		stableInput = copy
	}
	stableEncoded, err := json.Marshal([]any{prompt, stableInput, schema, routing})
	if err != nil {
		return nil, err
	}
	stableDigest := sha256.Sum256(stableEncoded)
	draftHash := hex.EncodeToString(stableDigest[:])
	var cached []byte
	draft := ""
	err = q.server.Pool.QueryRow(q.Context, `SELECT result FROM llm_analysis_steps
		WHERE scope_id=$1 AND purpose=$2 AND stage=$3 AND item_key=$4
		AND (input_hash=$5 OR (input_hash=$6 AND result ? '_stream_draft'))`,
		scopeID, purpose, stage, key, hash, draftHash).Scan(&cached)
	if err == nil {
		var result M
		if err = json.Unmarshal(cached, &result); err == nil {
			if value, partial := result["_stream_draft"]; partial {
				draft, _ = value.(string)
				if original, ok := result["_stream_input"]; ok && draft != "" {
					input = original
					if fields, ok := original.(map[string]any); ok {
						input = M(fields)
					}
				}
			} else {
				return result, nil
			}
		}
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	q.analysisRunState(scopeID, purpose, analysisPhase(purpose), key, "running", llmSubject(input))
	writeStep := func(value M, inputHash string) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(q.Context), 5*time.Second)
		defer cancel()
		_, writeErr := q.server.Pool.Exec(ctx, `INSERT INTO llm_analysis_steps
			(scope_id,purpose,stage,item_key,input_hash,result) VALUES($1,$2,$3,$4,$5,$6)
			ON CONFLICT(scope_id,purpose,stage,item_key) DO UPDATE SET
			input_hash=excluded.input_hash,result=excluded.result,updated_at=now()`,
			scopeID, purpose, stage, key, inputHash, must(json.Marshal(value)))
		return writeErr
	}
	result, err := resumeAnalysisStream(prompt, input, schema, purpose, draft,
		func(partial string) error {
			return writeStep(M{"_stream_draft": partial, "_stream_input": input}, draftHash)
		},
		func(prompt string, input any, schema string, progress func(string), purpose string) (M, error) {
			return q.llmProgress(prompt, input, schema, nil, progress, purpose)
		})
	if err != nil {
		q.analysisRunState(scopeID, purpose, analysisPhase(purpose), key, "retry_waiting", "")
		return nil, err
	}
	err = writeStep(result, hash)
	if err == nil {
		q.analysisRunState(scopeID, purpose, analysisPhase(purpose), key, "running", "")
	}
	return result, err
}

// Analyze the original input in one streamed request. Persisted drafts allow a
// later attempt to continue the response without replacing source facts with notes.
func (q *request) structuredAnalysis(scopeID any, purpose, itemKey, prompt, schema string, input M) (M, error) {
	return q.directAnalysis(scopeID, purpose, itemKey, prompt, schema, input)
}

func (q *request) pairedAnalysis(scopeID any, purpose, itemKey, prompt, schema string, input []M) (M, error) {
	return q.directAnalysis(scopeID, purpose, itemKey, prompt, schema, input)
}

func (q *request) directAnalysis(scopeID any, purpose, itemKey, prompt, schema string, input any) (M, error) {
	q.analysisRunState(scopeID, purpose, "result", itemKey, "running", llmSubject(input))
	answer, err := q.analysisStep(scopeID, purpose, "result", itemKey+".stream-v2", prompt, input, schema)
	if err == nil {
		q.finishAnalysisRun(scopeID, purpose)
	}
	return answer, err
}
