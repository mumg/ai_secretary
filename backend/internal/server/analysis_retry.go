package server

import "strings"

// Eligibility and the corresponding retry mutation share the same condition.
// The status page therefore cannot offer a retry that its handler rejects
// because of a separately maintained state predicate.
type analysisRetryRule struct {
	Kind      AnalysisRetryKind
	Table     string
	Condition string
	Set       string
}

var analysisRetryRules = []analysisRetryRule{
	{RetryEvent, "communication_events", "analysis_state IN ('PENDING','FAILED')", "analysis_state='PENDING',analysis_attempts=0,analysis_error=NULL,next_analysis_at=NULL"},
	{RetryTaskExtraction, "communication_events", "analysis_state='COMPLETED' AND analysis_result::jsonb->'task_extraction'->>'status'='PENDING'", `analysis_result=jsonb_set(analysis_result::jsonb,'{task_extraction}',(analysis_result::jsonb->'task_extraction') - 'next_at' - 'error' || '{"attempts":0}'::jsonb)`},
	{RetryThreadTopics, "conversation_threads", "topic_summary_status IN ('PENDING','FAILED')", "topic_summary_status='PENDING',topic_summary_retry_at=NULL,topic_summary_attempts=0,topic_summary_error=NULL"},
}

func analysisRetryEligibilitySQL() string {
	var out strings.Builder
	out.WriteString("CASE ")
	for _, rule := range analysisRetryRules {
		out.WriteString("WHEN outcome='timeout' AND retry_kind='" + string(rule.Kind) + "' THEN EXISTS(SELECT 1 FROM " + rule.Table + " WHERE id=retry_id AND " + rule.Condition + ") ")
	}
	out.WriteString("ELSE false END")
	return out.String()
}

func (rule analysisRetryRule) updateSQL() string {
	return "UPDATE " + rule.Table + " SET " + rule.Set + ",updated_at=now() WHERE id=$1 AND " + rule.Condition
}
