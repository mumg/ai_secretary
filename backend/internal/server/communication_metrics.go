package server

import "strings"

type communicationMetricsProvider struct{}

func (communicationMetricsProvider) Definitions() []sourceMetricDefinition {
	return []sourceMetricDefinition{
		{Key: "source_events", Label: "Записей", Format: "integer", Summary: true},
		{Key: "source_pending", Label: "Ожидают анализа", Format: "integer", Summary: true},
		{Key: "source_tasks_active", Label: "Активных задач", Format: "integer", Summary: true},
		{Key: "source_threads", Label: "Переписок", Format: "integer", Summary: true},
		{Key: "source_events_24h", Label: "Новых за сутки", Format: "integer"},
		{Key: "source_failed", Label: "Ошибок анализа", Format: "integer"},
		{Key: "source_tasks", Label: "Задач", Format: "integer"},
		{Key: "source_meeting_results", Label: "Итогов встреч", Format: "integer"},
		{Key: "poll_records", Label: "Записей при опросе", Format: "integer"},
		{Key: "poll_candidates", Label: "Подходящих записей", Format: "integer"},
		{Key: "poll_created", Label: "Добавлено", Format: "integer"},
		{Key: "poll_updated", Label: "Обновлено", Format: "integer"},
		{Key: "poll_unchanged", Label: "Без изменений", Format: "integer"},
	}
}

// Source counters are computed from persisted records, independently of the
// most recent poll. This also covers plugins that have not reported status yet.
func (communicationMetricsProvider) Collect(q *request) map[string]M {
	stats := map[string]M{}
	for _, source := range q.rows("SELECT id FROM communication_sources") {
		values := M{}
		for _, definition := range (communicationMetricsProvider{}).Definitions() {
			if strings.HasPrefix(definition.Key, "source_") {
				values[definition.Key] = 0
			}
		}
		stats[str(source, "id")] = values
	}
	add := func(sourceID string, row M) {
		if stats[sourceID] == nil {
			stats[sourceID] = M{}
		}
		for key, value := range row {
			if key != "source_id" {
				stats[sourceID][key] = value
			}
		}
	}
	for _, row := range q.rows(`SELECT source_id,count(*) AS source_events,
		count(*) FILTER (WHERE created_at>=now()-interval '24 hours') AS source_events_24h,
		count(*) FILTER (WHERE analysis_state IN ('PENDING','PROCESSING')) AS source_pending,
		count(*) FILTER (WHERE analysis_state='FAILED') AS source_failed
		FROM communication_events GROUP BY source_id`) {
		add(str(row, "source_id"), row)
	}
	for _, row := range q.rows(`SELECT e.source_id,count(*) AS source_tasks,
		count(*) FILTER (WHERE t.status NOT IN ('COMPLETED','CANCELLED')) AS source_tasks_active
		FROM tasks t JOIN communication_events e ON e.id=t.source_event_id GROUP BY e.source_id`) {
		add(str(row, "source_id"), row)
	}
	for _, row := range q.rows("SELECT source_id,count(*) AS source_threads FROM conversation_threads GROUP BY source_id") {
		add(str(row, "source_id"), row)
	}
	for _, row := range q.rows("SELECT source_id,count(*) AS source_meeting_results FROM meeting_results GROUP BY source_id") {
		add(str(row, "source_id"), row)
	}
	return stats
}
