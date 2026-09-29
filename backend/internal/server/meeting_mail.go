package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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
	body.WriteString("# " + title + "\n\n" + start.In(loc).Format("02.01.2006 15:04") + "\n\n")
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
	images := []any{}
	for _, value := range meetingAttendees(obj(q.settings(), "mail_signature")["images"]) {
		image := meetingPerson(value)
		if strings.Contains(body, "[[image:"+str(image, "id")+"]]") {
			images = append(images, image)
		}
	}
	id := newID()
	q.exec("INSERT INTO meeting_result_mailings(id,result_id,revision,source_id,recipients,subject,body,inline_images,draft_only) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)", id, result["id"], result["edit_revision"], source["id"], must(json.Marshal(recipients)), subject, body, must(json.Marshal(images)), boolean(obj(q.settings(), "mail_delivery"), "draft_only"))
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
	body := meetingMailHTML(str(mailing, "body"), meetingAttendees(mailing["inline_images"]))
	disposition, folder := "SendAndSaveCopy", "sentitems"
	if saveDraft {
		disposition, folder = "SaveOnly", "drafts"
	}
	return `<m:CreateItem MessageDisposition="` + disposition + `"><m:SavedItemFolderId>` + ewsFolder(source, folder) + `</m:SavedItemFolderId><m:Items><t:Message><t:Subject>` + esc(str(mailing, "subject")) + `</t:Subject><t:Body BodyType="HTML">` + esc(body) + `</t:Body><t:ExtendedProperty><t:ExtendedFieldURI DistinguishedPropertySetId="InternetHeaders" PropertyName="X-AI-Secretary-Mail-ID" PropertyType="String"/><t:Value>` + esc(str(mailing, "id")) + `</t:Value></t:ExtendedProperty><t:ToRecipients>` + recipients.String() + `</t:ToRecipients></t:Message></m:Items></m:CreateItem>`
}

func ewsMeetingInlineAttachment(itemID, changeKey string, image M) string {
	parent := `<t:ItemId Id="` + esc(itemID) + `"`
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
	return `<m:CreateAttachment><m:ParentItemId>` + parent + `</m:ParentItemId><m:Attachments><t:FileAttachment><t:Name>signature-` + esc(id) + ext + `</t:Name><t:ContentType>` + esc(media) + `</t:ContentType><t:ContentId>signature-` + esc(id) + `@ai-secretary</t:ContentId><t:IsInline>true</t:IsInline><t:Content>` + esc(str(image, "data")) + `</t:Content></t:FileAttachment></m:Attachments></m:CreateAttachment>`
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
	stage := "создать черновик"
	sentAttempted := false
	_, err = s.job(ctx, func(q *request) bool {
		mailing := q.one("SELECT * FROM meeting_result_mailings WHERE id=$1", id)
		source := q.get("communication_sources", mailing["source_id"])
		images := meetingAttendees(mailing["inline_images"])
		draftOnly := boolean(mailing, "draft_only")
		if !draftOnly && len(images) == 0 {
			stage, sentAttempted = "отправить письмо", true
		}
		response := q.ews(source, ewsMeetingMail(mailing, source, draftOnly || len(images) > 0))
		itemID, changeKey := "", ""
		if draftOnly || len(images) > 0 {
			item := response.first("ItemId")
			itemID, changeKey = item.Attr["Id"], item.Attr["ChangeKey"]
			if itemID == "" {
				panic(fmt.Errorf("Exchange did not return a draft item ID"))
			}
		}
		if len(images) > 0 {
			stage = "добавить изображение в черновик"
			for _, value := range images {
				attachment := q.ews(source, ewsMeetingInlineAttachment(itemID, changeKey, meetingPerson(value)))
				if next := attachment.first("AttachmentId").Attr["RootItemChangeKey"]; next != "" {
					changeKey = next
				}
			}
		}
		if !draftOnly && len(images) > 0 {
			stage, sentAttempted = "отправить письмо", true
			q.ews(source, ewsSendMeetingDraft(itemID, changeKey, source))
		}
		if draftOnly {
			q.exec("UPDATE meeting_result_mailings SET status='DRAFT',error=NULL WHERE id=$1 AND status='SENDING'", id)
		} else {
			q.exec("UPDATE meeting_result_mailings SET status='SENT',sent_at=now(),error=NULL WHERE id=$1 AND status='SENDING'", id)
		}
		return true
	})
	if err != nil {
		status := "FAILED"
		if sentAttempted {
			status = "UNKNOWN"
		}
		reason := ""
		if strings.HasPrefix(err.Error(), "Exchange error ") || strings.HasPrefix(err.Error(), "Exchange HTTP ") {
			reason = ": " + err.Error()
		}
		_, updateErr := s.Pool.Exec(context.WithoutCancel(ctx), "UPDATE meeting_result_mailings SET status=$2,error=$3 WHERE id=$1 AND status='SENDING'", id, status, "Не удалось "+stage+reason)
		if updateErr != nil {
			slog.Error("cannot record meeting mail status", "error_type", fmt.Sprintf("%T", updateErr))
		}
		slog.Warn("meeting mail delivery failed", "mailing_id", id, "stage", stage, "error_type", fmt.Sprintf("%T", err))
	}
	return true
}
