package server

import (
	"encoding/json"
	"time"
)

// The domain input has named fields; maps are produced only at the JSON and
// memory-enrichment boundary, where plugin-defined additional data is valid.
type messageAnalysisInput struct {
	CurrentDatetime       time.Time        `json:"current_datetime"`
	Timezone              string           `json:"timezone"`
	UserIdentity          analysisIdentity `json:"user_identity"`
	AssignmentSignals     M                `json:"assignment_signals"`
	Workday               M                `json:"workday"`
	Relationships         any              `json:"relationships"`
	WorkRole              any              `json:"work_role"`
	SourceType            string           `json:"source_type"`
	EventType             string           `json:"event_type"`
	Direction             string           `json:"direction"`
	Subject               any              `json:"subject"`
	Author                any              `json:"author"`
	Participants          any              `json:"participants"`
	Body                  string           `json:"body"`
	AttachmentsText       []string         `json:"attachments_text"`
	PreviousThreadSummary string           `json:"previous_thread_summary"`
	PreviousEvents        []M              `json:"previous_events_in_thread"`
	ActiveTasks           []M              `json:"active_tasks_in_thread"`
	ExternalResources     any              `json:"external_resources"`
	ExternalResourceGaps  any              `json:"external_resource_gaps"`
}

type analysisIdentity struct {
	Names     []string `json:"names"`
	Addresses []string `json:"addresses"`
}

func (input messageAnalysisInput) payload() M {
	var payload M
	check(json.Unmarshal(must(json.Marshal(input)), &payload))
	// Keep domain records typed until the final provider serialization;
	// delegation analysis projects []M records before constructing its input.
	payload["previous_events_in_thread"] = input.PreviousEvents
	payload["active_tasks_in_thread"] = input.ActiveTasks
	return payload
}

// messageAnalysisContext owns the shared evidence and bounds used by initial
// message analysis, focused task extraction and delegation analysis. Callers
// add only stage-specific inputs; source facts are collected once by this rule.
type messageAnalysisContext struct {
	Payload    M
	Previous   []M
	Tasks      []M
	Assignment M
	Names      []string
	Addresses  []string
}

const previousThreadSummaryLimit = 4000

func (q *request) messageAnalysisContext(event M) messageAnalysisContext {
	resolved := q.enrichDirectoryEvent(event)
	event["participants"], event["resolved_author"] = resolved["participants"], resolved["resolved_author"]
	rows := q.rows(`SELECT id,occurred_at,author,direction,subject,body,participants,semantic_summary
		FROM communication_events WHERE source_id=$1 AND thread_external_id=$2
		AND (occurred_at,id)<($4,$3) AND NOT is_mailing
		AND analysis_state NOT IN ('IGNORED','SKIPPED')
		ORDER BY occurred_at DESC,id DESC LIMIT 8`, event["source_id"], event["thread_external_id"], event["id"], event["occurred_at"])
	previousBody, summary := "", ""
	modelContext := []M{}
	for i, row := range rows {
		row["source_id"] = event["source_id"]
		rows[i] = q.enrichDirectoryEvent(row)
		row = rows[i]
		if i == 0 {
			previousBody = str(row, "body")
		}
		if summary == "" {
			summary = str(row, "semantic_summary")
		}
		if i < 3 {
			context := pick(row, "occurred_at", "author", "direction", "subject", "participants", "semantic_summary")
			context["semantic_summary"] = bounded(str(row, "semantic_summary"), 800)
			modelContext = append(modelContext, context)
		}
		delete(row, "semantic_summary")
		row["body"] = bounded(str(row, "body"), 4000)
	}
	tasks := q.rows(`SELECT t.* FROM tasks t JOIN communication_events e ON e.id=t.source_event_id
		WHERE e.source_id=$1 AND e.thread_external_id=$2 AND t.status NOT IN ('CANCELLED','COMPLETED')`, event["source_id"], event["thread_external_id"])
	active := make([]M, 0, len(tasks))
	for _, task := range tasks {
		active = append(active, pick(task, "id", "title", "status", "priority", "due_at", "description", "evidence"))
	}
	assignment := q.assignment(event, rows...)
	names, addresses := q.identity()
	settings := q.settings()
	body := str(event, "body")
	if event["event_type"] == "email" {
		body = emailDelta(body, previousBody)
		event["analysis_delta"] = body
	}
	// Focused extraction reuses the resource facts accepted by initial analysis.
	// Initial/repeated analysis replaces them with freshly prepared facts.
	external := obj(obj(event, "analysis_result"), "external_context")
	var resources, gaps any = []M{}, []M{}
	if external["resources"] != nil {
		resources = external["resources"]
	}
	if external["gaps"] != nil {
		gaps = external["gaps"]
	}
	payload := messageAnalysisInput{
		CurrentDatetime: q.now(), Timezone: str(obj(settings, "server"), "timezone"),
		UserIdentity: analysisIdentity{names, addresses}, AssignmentSignals: assignment,
		Workday: obj(settings, "calendar"), Relationships: settings["relationships"], WorkRole: settings["work_role"],
		SourceType: str(event, "source_type"), EventType: str(event, "event_type"), Direction: str(event, "direction"),
		Subject: event["subject"], Author: event["author"], Participants: event["participants"],
		Body: body, AttachmentsText: q.attachmentTexts(event),
		PreviousThreadSummary: bounded(summary, previousThreadSummaryLimit),
		PreviousEvents:        modelContext, ActiveTasks: active,
		ExternalResources: resources, ExternalResourceGaps: gaps,
	}.payload()
	payload["resolved_author"] = event["resolved_author"]
	if event["event_type"] == "meeting_transcript" {
		checks := event["person_checks"]
		if checks == nil {
			checks = q.transcriptPersonChecks(event)
		}
		payload["person_directory"] = M{"policy": directoryPromptPolicy, "checks": checks}
	} else {
		payload["person_directory"] = M{"policy": directoryPromptPolicy}
	}
	return messageAnalysisContext{payload, rows, tasks, assignment, names, addresses}
}
