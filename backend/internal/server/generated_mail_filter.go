package server

import (
	"net/mail"
	"strings"
)

const secretaryMailHeader = "X-AI-Secretary-Mail-ID"

func secretaryMailID(headers M) string {
	for key := range headers {
		if strings.EqualFold(key, secretaryMailHeader) {
			return strings.TrimSpace(str(headers, key))
		}
	}
	return ""
}

func (q *request) secretaryMailFilter(event M) M {
	if event["event_type"] != "email" {
		return nil
	}
	result := obj(event, "analysis_result")
	id := secretaryMailID(obj(event, "raw_headers"))
	storedOrigin := obj(result, "filter")
	generated := boolean(result, "generated_meeting_summary") || storedOrigin["kind"] == "secretary_generated_mail"
	if id == "" && storedOrigin["kind"] == "secretary_generated_mail" {
		id = str(storedOrigin, "value")
	}
	// The sent folder is the source of outgoing direction. The marker must
	// remain effective after its old workflow or delivery receipt was removed.
	if id != "" && event["direction"] == "OUTGOING" {
		generated = true
	}
	// A copied incoming message requires a known local delivery and its sender.
	// A marker supplied by an unrelated external sender is not an exclusion.
	if !generated && id != "" && event["direction"] == "INCOMING" && validUUID(id) {
		rows := q.rows(`SELECT source_id FROM meeting_result_mailings WHERE id=$1::uuid AND status IN ('SENDING','SENT','UNKNOWN','DRAFT')
 UNION SELECT coalesce(s.operation->'payload'->>'source_id',s.operation->'mail'->>'source_id') AS source_id
 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE s.id=$1::uuid AND r.mode='live'
 AND s.operation->>'kind'='send_mail' AND s.operation->>'status' IN ('SENDING','SENT','UNKNOWN','DRAFT')`, strings.ToLower(id))
		for _, receipt := range rows {
			for _, source := range q.rows(`SELECT * FROM communication_sources WHERE id=$1`, receipt["source_id"]) {
				owner := calendarOwner(source)
				if owner == "" {
					continue
				}
				generated = generated || sameMailSender(str(event, "author"), owner)
			}
		}
		messageID := strings.TrimSpace(str(obj(event, "raw_headers"), "Message-ID"))
		if !generated && messageID != "" {
			for _, sent := range q.rows(`SELECT author FROM communication_events WHERE event_type='email' AND direction='OUTGOING'
 AND coalesce(nullif(btrim(raw_headers::jsonb->>'X-AI-Secretary-Mail-ID'),''),
 CASE WHEN analysis_result::jsonb->'filter'->>'kind'='secretary_generated_mail' THEN analysis_result::jsonb->'filter'->>'value' END)=$1
 AND raw_headers::jsonb->>'Message-ID'=$2`, id, messageID) {
				generated = generated || sameMailSender(str(event, "author"), str(sent, "author"))
			}
		}
	}
	if !generated {
		return nil
	}
	return M{"kind": "secretary_generated_mail", "value": id, "state": "SKIPPED"}
}

func sameMailSender(first, second string) bool {
	a, _ := mail.ParseAddressList(first)
	b, _ := mail.ParseAddressList(second)
	for _, left := range a {
		for _, right := range b {
			if strings.EqualFold(left.Address, right.Address) {
				return true
			}
		}
	}
	return false
}

func filteredEventAnalysis(event, filter M) M {
	result := M{}
	if filter["kind"] == "secretary_generated_mail" {
		// Excluding our own copy must not erase its historical result or provenance.
		result = copyMap(obj(event, "analysis_result"))
	}
	result["skipped"], result["filter"] = true, pick(filter, "kind", "value")
	return result
}

func copyExchangeMailMarker(event M, item *xmlNode) {
	for _, property := range item.All("ExtendedProperty") {
		field := property.First("ExtendedFieldURI")
		internetHeaders := strings.EqualFold(field.Attr["DistinguishedPropertySetId"], "InternetHeaders") || strings.EqualFold(strings.Trim(field.Attr["PropertySetId"], "{}"), "00020386-0000-0000-c000-000000000046")
		if internetHeaders && strings.EqualFold(field.Attr["PropertyName"], secretaryMailHeader) {
			if value := strings.TrimSpace(property.First("Value").Text); value != "" {
				headers := obj(event, "raw_headers")
				headers[secretaryMailHeader] = value
				event["raw_headers"] = headers
			}
		}
	}
}
