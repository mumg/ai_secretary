package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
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
	body.WriteString(start.In(loc).Format("02.01.2006 15:04") + "\n\n")
	body.WriteString("## Резюме\n\n" + strings.TrimSpace(str(result, "summary")) + "\n")
	for _, section := range []struct{ title, key string }{{"Решения", "decisions"}, {"Договорённости", "agreements"}} {
		values := stringsArray(visible[section.key])
		if len(values) == 0 {
			continue
		}
		body.WriteString("\n## " + section.title + "\n\n")
		for _, value := range values {
			body.WriteString("- " + strings.ReplaceAll(value, "\n", "\n  ") + "\n")
		}
	}
	if summaries, ok := visible["participant_summaries"].([]M); result["origin_type"] == "mts_transcript" && ok && len(summaries) > 0 {
		body.WriteString("\n## Дополнения участников\n\n")
		for _, summary := range summaries {
			body.WriteString("### " + str(summary, "author") + "\n\n" + str(summary, "summary") + "\n\n")
		}
	}
	if signature := strings.TrimSpace(str(obj(q.settings(), "mail_signature"), "text")); signature != "" {
		body.WriteString("\n---\n\n" + signature + "\n")
	}
	return subject, body.String()
}

func (q *request) queueMeetingMail(result M, automatic bool) M {
	q.one(`SELECT id FROM meeting_results WHERE id=$1 FOR UPDATE`, result["id"])
	if str(result, "summary") == "" || result["calendar_meeting_id"] == nil {
		if !automatic {
			fail(409, "Сначала сформируйте резюме и свяжите его с календарной встречей")
		}
		return nil
	}
	mode := str(obj(q.settings(), "meeting_results"), "automation")
	if automatic && (mode == "none" || !boolean(result, "auto_send_eligible") || result["origin_type"] != "mts_transcript") {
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
	recipients := meetingRecipients(q.enrichLocalDirectoryMeeting(meeting), source)
	if len(recipients) == 0 {
		if !automatic {
			fail(409, "У встречи нет адресатов, кроме отправителя")
		}
		return nil
	}
	subject, body := q.meetingMailContent(result, meeting)
	images := []any{}
	for _, value := range meetingAttendees(obj(q.settings(), "mail_signature")["images"]) {
		image := meetingPerson(value)
		if strings.Contains(body, "[[image:"+str(image, "id")+"]]") {
			images = append(images, image)
		}
	}
	id := newID()
	q.exec("INSERT INTO meeting_result_mailings(id,result_id,revision,source_id,recipients,subject,body,inline_images,draft_only) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", id, result["id"], result["edit_revision"], source["id"], must(json.Marshal(recipients)), subject, body, must(json.Marshal(images)), automatic && mode == "draft" || q.outgoingMailDraftOnly())
	mailing := q.one("SELECT * FROM meeting_result_mailings WHERE id=$1", id)
	q.workflowEmit("meeting_mail.created", mailing)
	return mailing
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
	result["needs_summary_send"] = boolean(result, "is_organizer") && str(result, "summary") != "" && result["send_status"] != "SENT" && result["send_status"] != "DRAFT"
}

var signatureImageMarker = regexp.MustCompile(`\[\[image:([A-Za-z0-9_-]{1,64})\]\]`)

func meetingMailHTML(body string, images []any) string {
	var rendered bytes.Buffer
	markdown := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(html.WithHardWraps()))
	check(markdown.Convert([]byte(body), &rendered))
	available := map[string]bool{}
	for _, value := range images {
		available[str(meetingPerson(value), "id")] = true
	}
	content := signatureImageMarker.ReplaceAllStringFunc(rendered.String(), func(marker string) string {
		id := marker[len("[[image:") : len(marker)-2]
		if !available[id] {
			return ""
		}
		return `<img src="cid:signature-` + id + `@ai-secretary" alt="Изображение в подписи" style="max-width:100%;height:auto">`
	})
	return `<html><body><div style="font-family:Arial,sans-serif;font-size:14px;line-height:1.5;color:#202124">` + content + `</div></body></html>`
}

func ewsMeetingMail(mailing, source M, saveDraft bool) string {
	var recipients strings.Builder
	for _, address := range stringsArray(mailing["recipients"]) {
		recipients.WriteString("<t:Mailbox><t:EmailAddress>" + esc(address) + "</t:EmailAddress></t:Mailbox>")
	}
	var copies strings.Builder
	for _, field := range []struct{ key, tag string }{{"cc", "CcRecipients"}, {"bcc", "BccRecipients"}} {
		addresses := stringsArray(mailing[field.key])
		if len(addresses) == 0 {
			continue
		}
		copies.WriteString("<t:" + field.tag + ">")
		for _, address := range addresses {
			copies.WriteString("<t:Mailbox><t:EmailAddress>" + esc(address) + "</t:EmailAddress></t:Mailbox>")
		}
		copies.WriteString("</t:" + field.tag + ">")
	}
	body := meetingMailHTML(str(mailing, "body"), meetingAttendees(mailing["inline_images"]))
	disposition, folder := "SendAndSaveCopy", "sentitems"
	if saveDraft {
		disposition, folder = "SaveOnly", "drafts"
	}
	return `<m:CreateItem MessageDisposition="` + disposition + `"><m:SavedItemFolderId>` + ewsFolder(source, folder) + `</m:SavedItemFolderId><m:Items><t:Message><t:Subject>` + esc(str(mailing, "subject")) + `</t:Subject><t:Body BodyType="HTML">` + esc(body) + `</t:Body><t:ExtendedProperty><t:ExtendedFieldURI DistinguishedPropertySetId="InternetHeaders" PropertyName="X-AI-Secretary-Mail-ID" PropertyType="String"/><t:Value>` + esc(str(mailing, "id")) + `</t:Value></t:ExtendedProperty><t:ToRecipients>` + recipients.String() + `</t:ToRecipients>` + copies.String() + `</t:Message></m:Items></m:CreateItem>`
}

func ewsMeetingInlineAttachment(itemID, changeKey string, image M) string {
	parent := `<m:ParentItemId Id="` + esc(itemID) + `"`
	if changeKey != "" {
		parent += ` ChangeKey="` + esc(changeKey) + `"`
	}
	parent += `/>`
	id, media := str(image, "id"), str(image, "content_type")
	ext := ".png"
	if media == "image/jpeg" {
		ext = ".jpg"
	} else if media == "image/gif" {
		ext = ".gif"
	}
	return `<m:CreateAttachment>` + parent + `<m:Attachments><t:FileAttachment><t:Name>signature-` + esc(id) + ext + `</t:Name><t:ContentType>` + esc(media) + `</t:ContentType><t:ContentId>signature-` + esc(id) + `@ai-secretary</t:ContentId><t:IsInline>true</t:IsInline><t:Content>` + esc(str(image, "data")) + `</t:Content></t:FileAttachment></m:Attachments></m:CreateAttachment>`
}

func ewsSendMeetingDraft(itemID, changeKey string, source M) string {
	item := `<t:ItemId Id="` + esc(itemID) + `"`
	if changeKey != "" {
		item += ` ChangeKey="` + esc(changeKey) + `"`
	}
	item += `/>`
	return `<m:SendItem SaveItemToFolder="true"><m:ItemIds>` + item + `</m:ItemIds><m:SavedItemFolderId>` + ewsFolder(source, "sentitems") + `</m:SavedItemFolderId></m:SendItem>`
}

func (s *Server) dispatchMeetingMail(ctx context.Context) bool {
	// Meeting mail uses the same graph step and durable transport as any email.
	runs := []string{}
	_, prepareErr := s.job(ctx, func(q *request) bool {
		q.workflowSeed()
		for _, mailing := range q.rows(`SELECT * FROM meeting_result_mailings m WHERE status='PENDING' AND NOT EXISTS(SELECT 1 FROM wf_steps s WHERE s.id=m.id) ORDER BY requested_at LIMIT 20`) {
			q.workflowEmit("meeting_mail.created", mailing)
			for _, run := range q.wfRows(`SELECT id FROM wf_runs WHERE mode='live' AND object_type='meeting_mail' AND object_id=$1 AND state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')`, mailing["id"]) {
				runs = append(runs, str(run, "id"))
			}
		}
		return len(runs) > 0
	})
	if prepareErr != nil {
		return false
	}
	for _, run := range runs {
		s.drainWorkflow(ctx, run)
	}
	return s.dispatchWorkflowMail(ctx) || len(runs) > 0
}
