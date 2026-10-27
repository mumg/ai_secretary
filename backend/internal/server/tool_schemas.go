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
	case "core.review":
		props = M{"status": M{"type": "string", "enum": []string{"APPROVED", "REJECTED"}}, "selected_ids": list(text), "labels": list(text), "values": M{"type": "array"}, "text": text}
	case "core.address_book.search":
		props = M{"items": list(M{"type": "object", "properties": M{"name": text, "email": text, "person_id": text, "provider_id": text, "provider_label": text, "close_circle": flag, "close_circle_score": M{"type": "number"}, "phones": list(object)}}), "complete": flag, "truncated": flag, "errors": list(object), "preferred_person_id": text}
	case "core.calendar.list":
		props = M{"items": list(M{"type": "object", "properties": M{"source_id": text, "source_label": text, "calendar_id": text, "name": text, "owner_email": text, "can_create": flag, "can_read": flag, "is_default": flag, "availability_scope": text}}), "complete": flag, "errors": list(object)}
	case "core.calendar.availability":
		props = M{"availability_id": text, "source_id": text, "start": stamp, "end": stamp, "checked_at": stamp, "complete": flag, "intervals_stored": flag, "participants": list(M{"type": "object", "properties": M{"email": text, "status": M{"enum": []string{"available", "unknown"}}, "intervals": list(interval), "working_hours": M{"type": []string{"object", "null"}}}})}
	case "core.calendar.common_slots":
		props = M{"slots": list(interval), "statuses": list(text), "complete": flag, "truncated": flag, "checked_at": stamp, "working_hours_complete": flag, "working_hours_unknown": list(text)}
	case "core.calendar.event_create":
		props = M{"status": M{"enum": []string{"created", "conflict", "unavailable", "forbidden", "simulated", "choice_required"}}, "event_id": text, "source_id": text, "invitations_sent": flag, "start": stamp, "end": stamp, "availability": object}
	default:
		return object
	}
	return M{"type": "object", "properties": props}
}
