package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"
)

func (q *request) meetingMailSource(meeting M) M {
	preferred := q.rows("SELECT * FROM communication_sources WHERE id=$1 AND enabled AND source_type='exchange'", meeting["source_id"])
	if len(preferred) == 1 {
		return preferred[0]
	}
	sources := q.rows("SELECT * FROM communication_sources WHERE enabled AND source_type='exchange'")
	if len(sources) == 1 {
		return sources[0]
	}
	if len(sources) == 0 {
		fail(409, "Для отправки резюме нужен подключённый источник Exchange")
	}
	fail(409, "Выберите встречу из календаря нужного почтового ящика Exchange")
	return nil
}

func (q *request) meetingOrganizerIsOwner(meeting M) bool {
	organizer := strings.ToLower(strings.TrimSpace(str(obj(meeting, "organizer"), "address")))
	if organizer == "" {
		return false
	}
	_, addresses := q.identity()
	for _, address := range addresses {
		if address == organizer {
			return true
		}
	}
	return false
}

func meetingRecipients(meeting, source M) []string {
	self := strings.ToLower(strings.TrimSpace(str(obj(source, "settings"), "primary_smtp_address")))
	organizer := strings.ToLower(strings.TrimSpace(str(obj(meeting, "organizer"), "address")))
	seen := map[string]bool{}
	out := []string{}
	attendees, _ := meeting["attendees"].([]any)
	for _, attendee := range attendees {
		person := obj(M{"person": attendee}, "person")
		address := strings.ToLower(strings.TrimSpace(str(person, "address")))
		if parsed, err := mail.ParseAddress(address); err != nil || parsed.Address != address || address == self || address == organizer || seen[address] {
			continue
		}
		seen[address] = true
		out = append(out, address)
	}
	return out
}

func (q *request) meetingMailContent(result, meeting M) (string, string) {
	loc := must(time.LoadLocation(str(obj(q.settings(), "server"), "timezone")))
	start := timestamp(meeting["starts_at"])
	if start == nil {
		fail(409, "У встречи нет даты")
	}
	visible := q.resultRead(copyMap(result), true)
	title := str(meeting, "title")
	subject := "Итоги встречи: " + title
	var body strings.Builder
	body.WriteString(title + "\n" + start.In(loc).Format("02.01.2006 15:04") + "\n\n")
	body.WriteString("Резюме\n" + strings.TrimSpace(str(result, "summary")) + "\n")
	for _, section := range []struct{ title, key string }{{"Решения", "decisions"}, {"Договорённости", "agreements"}} {
		values := stringsArray(visible[section.key])
		if len(values) == 0 {
			continue
		}
		body.WriteString("\n" + section.title + "\n")
		for _, value := range values {
			body.WriteString("• " + value + "\n")
		}
	}
	if summaries, ok := visible["participant_summaries"].([]M); result["origin_type"] == "mts_transcript" && ok && len(summaries) > 0 {
		body.WriteString("\nДополнения участников\n")
		for _, summary := range summaries {
			body.WriteString(str(summary, "author") + "\n" + str(summary, "summary") + "\n")
		}
	}
	if signature := strings.TrimSpace(str(obj(q.settings(), "meeting_results"), "signature")); signature != "" {
		body.WriteString("\n-- \n" + signature + "\n")
	}
	return subject, body.String()
}

func (q *request) queueMeetingMail(result M, automatic bool) M {
	if str(result, "summary") == "" || result["calendar_meeting_id"] == nil {
		if !automatic {
			fail(409, "Сначала сформируйте резюме и свяжите его с календарной встречей")
		}
		return nil
	}
	if automatic && (!boolean(obj(q.settings(), "meeting_results"), "auto_send") || !boolean(result, "auto_send_eligible") || result["origin_type"] != "mts_transcript") {
		return nil
	}
	meeting := q.get("meetings", result["calendar_meeting_id"])
	if meeting["status"] == "CANCELLED" {
		return nil
	}
	if automatic {
		if !q.meetingOrganizerIsOwner(meeting) {
			return nil
		}
		event := q.get("communication_events", result["source_event_id"])
		if boolean(event, "notification_history") || len(q.rows("SELECT id FROM meeting_result_mailings WHERE result_id=$1 LIMIT 1", result["id"])) > 0 {
			return nil
		}
	}
	if existing := q.rows("SELECT * FROM meeting_result_mailings WHERE result_id=$1 AND revision=$2", result["id"], result["edit_revision"]); len(existing) > 0 {
		return existing[0]
	}
	if automatic {
		preferred := q.rows("SELECT id FROM communication_sources WHERE id=$1 AND enabled AND source_type='exchange'", meeting["source_id"])
		available := q.rows("SELECT id FROM communication_sources WHERE enabled AND source_type='exchange'")
		if len(preferred) == 0 && len(available) != 1 {
			return nil
		}
	}
	source := q.meetingMailSource(meeting)
	recipients := meetingRecipients(meeting, source)
	if len(recipients) == 0 {
		if !automatic {
			fail(409, "У встречи нет адресатов, кроме отправителя")
		}
		return nil
	}
	subject, body := q.meetingMailContent(result, meeting)
	id := newID()
	q.exec("INSERT INTO meeting_result_mailings(id,result_id,revision,source_id,recipients,subject,body) VALUES($1,$2,$3,$4,$5,$6,$7)", id, result["id"], result["edit_revision"], source["id"], must(json.Marshal(recipients)), subject, body)
	return q.one("SELECT * FROM meeting_result_mailings WHERE id=$1", id)
}

func (q *request) resultMailState(result M) {
	mailings := q.rows("SELECT revision,status,requested_at,sent_at,error FROM meeting_result_mailings WHERE result_id=$1 ORDER BY revision DESC LIMIT 1", result["id"])
	result["last_edited_at"] = result["edited_at"]
	result["send_status"] = "NOT_SENT"
	result["sent_at"] = nil
	result["send_error"] = nil
	result["edit_revision"] = result["edit_revision"]
	if len(mailings) > 0 {
		mailing := mailings[0]
		if mailing["revision"] == result["edit_revision"] {
			result["send_status"] = mailing["status"]
			result["send_error"] = mailing["error"]
		}
	}
	if sent := q.rows("SELECT sent_at FROM meeting_result_mailings WHERE result_id=$1 AND status='SENT' ORDER BY sent_at DESC LIMIT 1", result["id"]); len(sent) > 0 {
		result["sent_at"] = sent[0]["sent_at"]
	}
	result["is_organizer"] = false
	if result["calendar_meeting_id"] != nil {
		result["is_organizer"] = q.meetingOrganizerIsOwner(q.get("meetings", result["calendar_meeting_id"]))
	}
	result["needs_summary_send"] = boolean(result, "is_organizer") && str(result, "summary") != "" && result["send_status"] != "SENT"
}

func ewsMeetingMail(mailing, source M) string {
	var recipients strings.Builder
	for _, address := range stringsArray(mailing["recipients"]) {
		recipients.WriteString("<t:Mailbox><t:EmailAddress>" + esc(address) + "</t:EmailAddress></t:Mailbox>")
	}
	return `<m:CreateItem MessageDisposition="SendAndSaveCopy"><m:SavedItemFolderId>` + ewsFolder(source, "sentitems") + `</m:SavedItemFolderId><m:Items><t:Message><t:Subject>` + esc(str(mailing, "subject")) + `</t:Subject><t:Body BodyType="Text">` + esc(str(mailing, "body")) + `</t:Body><t:ExtendedProperty><t:ExtendedFieldURI DistinguishedPropertySetId="InternetHeaders" PropertyName="X-AI-Secretary-Mail-ID" PropertyType="String"/><t:Value>` + esc(str(mailing, "id")) + `</t:Value></t:ExtendedProperty><t:ToRecipients>` + recipients.String() + `</t:ToRecipients></t:Message></m:Items></m:CreateItem>`
}

func (s *Server) dispatchMeetingMail(ctx context.Context) bool {
	var id any
	worked, err := s.job(ctx, func(q *request) bool {
		rows := q.rows("SELECT * FROM meeting_result_mailings WHERE status='PENDING' ORDER BY requested_at FOR UPDATE SKIP LOCKED LIMIT 1")
		if len(rows) == 0 {
			return false
		}
		id = rows[0]["id"]
		q.exec("UPDATE meeting_result_mailings SET status='SENDING',claimed_at=now(),error=NULL WHERE id=$1", id)
		return true
	})
	if err != nil || !worked {
		if err != nil {
			slog.Error("cannot claim meeting mail", "error_type", fmt.Sprintf("%T", err))
		}
		return false
	}
	_, err = s.job(ctx, func(q *request) bool {
		mailing := q.one("SELECT * FROM meeting_result_mailings WHERE id=$1", id)
		source := q.get("communication_sources", mailing["source_id"])
		q.ews(source, ewsMeetingMail(mailing, source))
		q.exec("UPDATE meeting_result_mailings SET status='SENT',sent_at=now(),error=NULL WHERE id=$1 AND status='SENDING'", id)
		return true
	})
	if err != nil {
		_, updateErr := s.Pool.Exec(context.WithoutCancel(ctx), "UPDATE meeting_result_mailings SET status='UNKNOWN',error='Не удалось подтвердить отправку. Проверьте папку Sent.' WHERE id=$1 AND status='SENDING'", id)
		if updateErr != nil {
			slog.Error("cannot record meeting mail status", "error_type", fmt.Sprintf("%T", updateErr))
		}
		slog.Warn("meeting mail delivery uncertain", "mailing_id", id, "error_type", fmt.Sprintf("%T", err))
	}
	return true
}
