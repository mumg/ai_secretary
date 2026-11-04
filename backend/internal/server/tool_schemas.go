package server

func toolResultSchema(id string) M {
	text := M{"type": "string"}
	flag := M{"type": "boolean"}
	object := M{"type": "object"}
	stamp := M{"type": "string", "format": "date-time"}
	interval := M{"type": "object", "required": []string{"start", "end", "status"}, "properties": M{"start": stamp, "end": stamp, "status": M{"type": "string", "enum": []string{"free", "tentative", "busy", "oof", "unknown"}}}}
	list := func(item M) M { return M{"type": "array", "items": item} }
	props := M{}
	switch id {
	case "core.processing.status":
		props = M{"checked_at": stamp, "paused": flag, "queues": object, "llm": object, "items": list(M{"type": "object", "properties": M{"queue": text, "id": text, "title": text, "source_id": text, "status": text, "next_at": M{"type": []string{"string", "null"}}, "error": M{"type": []string{"string", "null"}}}}), "truncated": flag, "complete": flag}
	case "core.processing.prioritize":
		props = M{"queue": text, "id": text, "status": M{"type": "string", "enum": []string{"prioritized", "running", "busy", "unchanged", "simulated"}}, "started": flag, "paused": flag}
	case "core.processing.clear_preview":
		props = M{"status": text, "snapshot_id": text, "queues": object, "selected": M{"type": "integer"}, "total": M{"type": "integer"}, "truncated": flag, "expires_at": stamp, "active_jobs_preserved": flag, "source_data_preserved": flag}
	case "core.processing.clear":
		props = M{"status": text, "snapshot_id": text, "queues": object, "cleared": M{"type": "integer"}, "skipped": M{"type": "integer"}, "truncated": flag, "active_jobs_preserved": flag, "source_data_preserved": flag}
	case "core.processing.pause":
		props = M{"paused": flag, "status": text}
	case "core.processing.force":
		props = M{"released": M{"type": "integer"}, "queues": object, "status": text}
	case "core.calendar.find_time":
		count := M{"type": "integer", "minimum": 0}
		slot := M{"type": "object", "properties": M{"start": stamp, "end": stamp, "free_count": count, "busy_count": count, "tentative_count": count, "unknown_count": count, "total_participants": count, "fully_free": flag, "free_percent": M{"type": "number"}, "busy_participants": list(M{"type": "object", "properties": M{"email": text, "status": M{"enum": []string{"busy", "tentative", "oof", "unknown"}}}})}}
		props = M{"status": text, "slots": list(slot), "complete": flag, "fully_free_found": flag, "stopped_early": flag, "total_participants": count, "checked_days": count, "skipped_days": count, "total_candidates": count, "working_hours_unknown": list(text), "checked_through": text, "checked_at": stamp, "timezone": text, "truncated": flag}
	case "core.review":
		props = M{"status": M{"type": "string", "enum": []string{"APPROVED", "REJECTED"}}, "selected_ids": list(text), "labels": list(text), "values": M{"type": "array"}, "text": text, "proposal": list(M{"type": "object", "properties": M{"label": text, "value": text}})}
	case "core.address_book.search":
		props = M{"items": list(M{"type": "object", "properties": M{"name": text, "email": text, "person_id": text, "provider_id": text, "provider_label": text, "close_circle": flag, "close_circle_score": M{"type": "number"}, "phones": list(object)}}), "complete": flag, "truncated": flag, "errors": list(object), "preferred_person_id": text}
	case "core.calendar.list":
		props = M{"items": list(M{"type": "object", "properties": M{"source_id": text, "source_label": text, "calendar_id": text, "name": text, "owner_email": text, "can_create": flag, "can_read": flag, "is_default": flag, "availability_scope": text}}), "complete": flag, "errors": list(object)}
	case "core.calendar.availability":
		props = M{"availability_id": text, "source_id": text, "start": stamp, "end": stamp, "checked_at": stamp, "complete": flag, "intervals_stored": flag, "participants": list(M{"type": "object", "properties": M{"email": text, "status": M{"enum": []string{"available", "unknown"}}, "intervals": list(interval), "working_hours": M{"type": []string{"object", "null"}}}})}
	case "core.calendar.common_slots":
		props = M{"slots": list(interval), "statuses": list(text), "complete": flag, "truncated": flag, "checked_at": stamp, "working_hours_complete": flag, "working_hours_unknown": list(text)}
	case "core.calendar.event_create":
		props = M{"status": M{"enum": []string{"created", "draft", "conflict", "unavailable", "forbidden", "simulated", "choice_required"}}, "event_id": text, "source_id": text, "calendar_id": text, "calendar_saved": flag, "draft_only": flag, "timezone": text, "invitations_sent": flag, "start": stamp, "end": stamp, "availability": object}
	default:
		return object
	}
	return M{"type": "object", "properties": props}
}
