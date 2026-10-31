package server

import (
	"fmt"
	"strings"
	"time"
)

type EventAnalysisState string

const (
	EventPending                       EventAnalysisState = "PENDING"
	EventProcessing                    EventAnalysisState = "PROCESSING"
	EventCompleted                     EventAnalysisState = "COMPLETED"
	EventIgnored                       EventAnalysisState = "IGNORED"
	EventSkipped                       EventAnalysisState = "SKIPPED"
	EventCancelled                     EventAnalysisState = "CANCELLED"
	EventFailed                        EventAnalysisState = "FAILED"
	maxEventAnalysisAttempts                              = 8
	currentSemanticVersion                                = 2
	currentTaskExtractionVersion                          = 2
	currentMailingVersion                                 = 1
	currentMeetingSummaryVersion                          = 2
	currentDelegationExtractionVersion                    = 4
)

var eventFinishedStates = []EventAnalysisState{EventCompleted, EventIgnored, EventSkipped, EventFailed, EventCancelled}

func eventBlocksFollowing(state EventAnalysisState, pendingExtraction bool) bool {
	for _, finished := range eventFinishedStates {
		if state == finished {
			return state == EventCompleted && pendingExtraction
		}
	}
	return true
}

func eventBlockingSQL(alias string, includeExtraction bool) string {
	states := []string{}
	for _, state := range eventFinishedStates {
		states = append(states, "'"+string(state)+"'")
	}
	pending := alias + ".analysis_state NOT IN (" + strings.Join(states, ",") + ")"
	if includeExtraction {
		pending = "(" + pending + " OR (" + alias + ".analysis_state='COMPLETED' AND " + alias + ".analysis_result::jsonb->'task_extraction'->>'status'='PENDING'))"
	}
	return pending
}

func eventSourceReadySQL(alias string) string {
	return "(" + alias + ".event_type<>'email' OR NOT EXISTS (SELECT 1 FROM communication_sources source WHERE source.id=" + alias + ".source_id AND source.sync_in_progress))"
}

func eventRetryDelay(attempts int) time.Duration {
	return time.Duration(min(3600, 30*(1<<min(max(attempts-1, 0), 7)))) * time.Second
}

func eventRetryStops(attempts int, terminal bool) bool {
	return terminal || attempts >= maxEventAnalysisAttempts
}

func eventClaimSQL() string {
	return `SELECT * FROM communication_events e
			WHERE event_type<>'message' AND ((analysis_state='PENDING' AND (next_analysis_at IS NULL OR next_analysis_at<=now() OR analysis_attempts>=` + fmt.Sprint(maxEventAnalysisAttempts) + `))
				OR (analysis_state='PROCESSING' AND updated_at<now()-interval '15 minutes'))
			AND ` + eventSourceReadySQL("e") + ` AND ` + mailQueueReadySQL("e") + `
			AND (e.event_type<>'email' OR NULLIF(e.thread_external_id,'') IS NULL OR NOT EXISTS (
				SELECT 1 FROM communication_events active WHERE active.source_id=e.source_id
				AND active.thread_external_id=e.thread_external_id AND active.id<>e.id
				AND active.analysis_state='PROCESSING'))
			AND (e.event_type<>'email' OR NULLIF(e.thread_external_id,'') IS NULL OR NOT EXISTS (
				SELECT 1 FROM communication_events earlier WHERE earlier.source_id=e.source_id
				AND earlier.thread_external_id=e.thread_external_id AND earlier.event_type='email'
				AND (` + mailQueuePositionSQL("earlier") + `,earlier.occurred_at,earlier.id)<(` + mailQueuePositionSQL("e") + `,e.occurred_at,e.id)
				AND ` + eventBlockingSQL("earlier", true) + `))
			ORDER BY ` + mailQueuePrioritySQL("e") + ` CASE WHEN event_type='meeting_invitation' THEN 0 WHEN (event_type='meeting_transcript')=$1 THEN 1 ELSE 2 END,
			` + mailQueueActivitySQL("e") + ` DESC,` + mailQueuePositionSQL("e") + `,occurred_at,id FOR NO KEY UPDATE SKIP LOCKED LIMIT 1`
}

func eventRequeueSQL() string {
	return fmt.Sprintf(`SELECT * FROM communication_events e WHERE analysis_state='COMPLETED' AND (wf_run_id IS NULL OR EXISTS(SELECT 1 FROM wf_runs r WHERE r.id=e.wf_run_id AND r.state='COMPLETED' AND EXISTS(SELECT 1 FROM jsonb_array_elements(r.graph->'nodes') n WHERE n->>'type'='builtin.event.analyze') AND EXISTS(SELECT 1 FROM jsonb_array_elements(r.graph->'nodes') n WHERE n->>'type'='builtin.event.save'))) AND event_type NOT IN ('meeting_invitation','message') AND NOT is_mailing AND (next_analysis_at IS NULL OR next_analysis_at<=now()) AND `+eventSourceReadySQL("e")+` AND `+mailQueueReadySQL("e")+` AND (semantic_version<%d OR NULLIF(btrim(semantic_summary),'') IS NULL OR (event_type='meeting_transcript' AND analysis_result::jsonb->>'meeting_summary_version' IS DISTINCT FROM '%d') OR ((event_type='meeting_transcript' OR (event_type='email' AND analysis_result::jsonb->'meeting_result'->>'detected'='true')) AND analysis_result::jsonb->>'delegation_extraction_version' IS DISTINCT FROM '%d') OR (event_type='email' AND direction='OUTGOING' AND analysis_result::jsonb->>'delegation_extraction_version' IS DISTINCT FROM '%d') OR (event_type='email' AND (mailing_version<%d OR NOT (analysis_result::jsonb ? 'task_extraction_version') OR NOT (analysis_result::jsonb ? 'delegation_extraction_version')))) ORDER BY `+mailQueueActivitySQL("e")+` DESC,`+mailQueuePositionSQL("e")+`,occurred_at ASC,e.id FOR NO KEY UPDATE SKIP LOCKED LIMIT 1`, currentSemanticVersion, currentMeetingSummaryVersion, currentDelegationExtractionVersion, currentDelegationExtractionVersion, currentMailingVersion)
}
