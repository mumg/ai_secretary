package server

import (
	"context"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/exchangeclient"
)

func toolObject(properties M, required ...string) M {
	if required == nil {
		required = []string{}
	}
	return M{"type": "object", "additionalProperties": false, "properties": properties, "required": required}
}
func calendarToolComponents() []M {
	text := M{"type": "string"}
	stamp := M{"type": "string", "format": "date-time"}
	emails := M{"type": "array", "minItems": 1, "maxItems": 100, "items": M{"type": "string", "format": "email"}}
	defs := []struct {
		id, name, instructions string
		input                  M
		effect                 bool
	}{
		{"core.calendar.list", "Найти календари", "Возвращает календари включённых Exchange-подключений, их источник и права. Если подходит только один календарь, используй его без уточнений. При нескольких учти явно указанный источник или запроси выбор через core.review. Занятость по email относится к основному календарю почтового ящика; дополнительные папки не подменяют его.", toolObject(M{}), false},
		{"core.calendar.availability", "Проверить занятость участников", "Низкоуровневая проверка занятости. Для подбора времени встречи предпочитай core.calendar.find_time, который возвращает готовый рейтинг без полной сетки календарей. Укажи SMTP email из справочника и период с часовым поясом. source_id можно опустить при единственном подключении. Возвращает busy, tentative, oof, unknown; complete=false не означает свободно. Не создаёт события. working_hours — данные сервера, они не всегда доступны.", toolObject(M{"source_id": text, "emails": emails, "start": stamp, "end": stamp}, "emails", "start", "end"), false},
		{"core.calendar.common_slots", "Найти окна по статусу занятости", "Сначала вызови core.calendar.availability и передай availability_id именно из его результата; person_id контакта и ID запуска не подходят. Для подбора времени встречи предпочитай core.calendar.find_time. Укажи duration_minutes и при необходимости windows — дополнительные ограничения времени. Инструмент всегда пересекает окна с рабочими часами всех участников из Exchange с учётом дней недели, часовых поясов и сезонного перевода часов. windows не разрешает нерабочее время. Если рабочие часы отсутствуют или некорректны, complete=false, working_hours_unknown содержит участников без достоверного расписания; свободные рабочие окна не выдумываются. При неизвестной занятости результат неполный, свободные окна не выдумываются. Обязательно укажи statuses — непустой массив из free, busy, tentative; несколько статусов означают ИЛИ (free | tentative передаётся как [\"free\",\"tentative\"]). Итоговый статус учитывает всех участников: busy при занятости хотя бы одного, иначе tentative при предварительной занятости хотя бы одного, иначе free. Каждый интервал возвращается с фактическим статусом. oof и unknown не подменяются этими статусами. allow_tentative оставлен только для старых workflow; в новых вызовах используй statuses. После выбора пользователя обнови занятость.", toolObject(M{"availability_id": M{"type": "string", "format": "uuid", "description": "Только availability_id из результата core.calendar.availability; не person_id контакта и не ID запуска"}, "duration_minutes": M{"type": "integer", "minimum": 5, "maximum": 480}, "statuses": M{"type": "array", "minItems": 1, "maxItems": 3, "uniqueItems": true, "items": M{"type": "string", "enum": []string{"free", "busy", "tentative"}}}, "allow_tentative": M{"type": "boolean", "description": "Для совместимости старых workflow; statuses имеет приоритет"}, "windows": M{"type": "array", "maxItems": 100, "items": toolObject(M{"start": stamp, "end": stamp}, "start", "end")}}, "availability_id", "duration_minutes", "statuses"), false},
		{"core.calendar.event_create", "Создать событие и календарные приглашения", "Создаёт событие Exchange; send_invitations=true отправляет приглашения, false только сохраняет событие. Применяй только по соответствующему поручению пользователя. Участники должны иметь проверенные email. Ссылку конференции бери из проверенного контекста исходной встречи или результата инструмента плагина. Если поручение и правила требуют переиспользовать существующую ссылку, создание новой конференции не нужно. Если календарь единственный, source_id/calendar_id можно опустить. Перед записью занятость проверяется заново. При automation_rules.outgoing_mail_to_drafts=true сервер сохраняет неотправленную встречу в календаре: status=draft, calendar_saved=true, invitations_sent=false. Это не отправка приглашений; не повторяй создание сохранённой встречи. allow_conflicts и allow_unknown разрешены только если пользователь явно согласился на конфликт/неизвестную занятость. Не повторяй вызов с неизвестным исходом. При calendar_saved=true/status=draft в ответе пользователю указывай открыть сохранённое событие в календаре, а не почтовую папку «Черновики»; не называй приглашения отправленными. Если в повестку добавляются итоги прошлой встречи, body содержит отдельные разделы результатов прошлого обсуждения и вопросов следующего; отличай предложения от принятых решений.", toolObject(M{"source_id": text, "calendar_id": text, "subject": M{"type": "string", "minLength": 1, "maxLength": 998}, "body": M{"type": "string", "maxLength": 20000, "description": "Описание и повестка в Markdown. Используй абзацы, заголовки и списки; сервер преобразует их в HTML для календаря. Не передавай готовый HTML."}, "location": M{"type": "string", "maxLength": 4000}, "attendees": emails, "start": stamp, "end": stamp, "send_invitations": M{"type": "boolean"}, "allow_conflicts": M{"type": "boolean"}, "allow_unknown": M{"type": "boolean"}}, "subject", "attendees", "start", "end", "send_invitations"), true},

		{"core.calendar.find_time", "Подобрать лучшее время встречи", "Предпочтительный инструмент подбора времени, в том числе для 50–100 участников. Сам запрашивает занятость по рабочим дням в окне start/end, учитывает рабочие часы всех участников и настройки рабочего дня, выбирает на каждый день слот заданной длительности с максимальным числом свободных участников. Останавливается в первый день с полностью свободным слотом и ранжирует найденные варианты по свободности. Возвращает компактный рейтинг и список занятых/предварительно занятых/неизвестных участников по каждому слоту, без полной сетки календарей. emails — проверенные SMTP-адреса всех участников, включая пользователя. Не рассчитывай пересечения и рейтинг в LLM; используй этот инструмент вместо загрузки сырых календарей. Поиск сам не создаёт встречи и не отправляет приглашения.", toolObject(M{"emails": emails, "source_id": text, "start": stamp, "end": stamp, "duration_minutes": M{"type": "integer", "minimum": 5, "maximum": 480}, "limit": M{"type": "integer", "minimum": 1, "maximum": 10}}, "emails", "start", "end", "duration_minutes"), false},
	}
	out := []M{}
	for _, d := range defs {
		out = append(out, M{"id": d.id, "name": d.name, "version": 1, "builtin": true, "tool": true, "llm_instructions": d.instructions, "parameters_schema": d.input, "output_schema": toolResultSchema(d.id), "outputs": []string{"Далее"}, "side_effects": d.effect, "idempotent": !d.effect, "reads": []string{"context"}, "writes": []string{"context.tool_result"}, "icon": "/admin/assets/workflow-icons/core.address_book.search.svg"})
		if d.id == "core.calendar.event_create" {
			out[len(out)-1]["reads"] = []string{"context.proposed_calendar_event"}
		}
	}
	return out
}
func calendarRange(args M) (time.Time, time.Time) {
	start, err := time.Parse(time.RFC3339, str(args, "start"))
	if err != nil {
		fail(422, "Начало должно содержать дату, время и часовой пояс")
	}
	end, err := time.Parse(time.RFC3339, str(args, "end"))
	if err != nil || !end.After(start) || end.Sub(start) > 31*24*time.Hour {
		fail(422, "Укажите период до 31 дня с окончанием после начала")
	}
	return start.UTC(), end.UTC()
}
func calendarTime(value string) (time.Time, error) {
	if t, e := time.Parse(time.RFC3339, value); e == nil {
		return t.UTC(), nil
	}
	return time.Parse("2006-01-02T15:04:05", value)
}
func (q *request) calendarSources() []M {
	return q.rows(`SELECT * FROM communication_sources WHERE source_type='exchange' AND enabled AND NOT configuration_deleted AND coalesce(settings->>'ews_url','')<>'' ORDER BY id`)
}
func (q *request) calendarSource(id string) M {
	rows := q.calendarSources()
	if id != "" {
		for _, s := range rows {
			if s["id"] == id {
				return s
			}
		}
		fail(422, "Источник календаря недоступен")
	}
	if len(rows) != 1 {
		fail(422, "Выберите источник календаря из core.calendar.list")
	}
	return rows[0]
}
func (q *request) calendarConfig(source M) exchangeclient.Config {
	settings := obj(source, "settings")
	password, _ := q.sourceTokens(source)
	return exchangeclient.Config{URL: str(settings, "ews_url"), Username: str(settings, "username"), Password: password, AuthType: str(settings, "auth_type")}
}
func (q *request) listCalendars(sourceIDs ...string) M {
	items, errors := []M{}, []M{}
	for _, source := range q.calendarSources() {
		if len(sourceIDs) > 0 && source["id"] != sourceIDs[0] {
			continue
		}
		func() {
			defer func() {
				if recover() != nil {
					errors = append(errors, M{"source_id": source["id"], "source_label": source["label"], "error": "unavailable"})
				}
			}()
			primary := q.ews(source, `<m:GetFolder><m:FolderShape><t:BaseShape>Default</t:BaseShape><t:AdditionalProperties><t:FieldURI FieldURI="folder:EffectiveRights"/></t:AdditionalProperties></m:FolderShape><m:FolderIds><t:DistinguishedFolderId Id="calendar"/></m:FolderIds></m:GetFolder>`)
			primaryID := primary.First("CalendarFolder").First("FolderId").Attr["Id"]
			root := q.ews(source, `<m:FindFolder Traversal="Deep"><m:FolderShape><t:BaseShape>Default</t:BaseShape><t:AdditionalProperties><t:FieldURI FieldURI="folder:EffectiveRights"/></t:AdditionalProperties></m:FolderShape><m:Restriction><t:IsEqualTo><t:FieldURI FieldURI="folder:FolderClass"/><t:FieldURIOrConstant><t:Constant Value="IPF.Appointment"/></t:FieldURIOrConstant></t:IsEqualTo></m:Restriction><m:ParentFolderIds><t:DistinguishedFolderId Id="msgfolderroot"/></m:ParentFolderIds></m:FindFolder>`)
			if root.First("RootFolder").Attr["IncludesLastItemInRange"] == "false" {
				errors = append(errors, M{"source_id": source["id"], "error": "truncated"})
			}
			for _, folder := range root.All("CalendarFolder") {
				rights := folder.First("EffectiveRights")
				items = append(items, M{"source_id": source["id"], "source_label": source["label"], "calendar_id": folder.First("FolderId").Attr["Id"], "is_default": folder.First("FolderId").Attr["Id"] == primaryID, "name": folder.First("DisplayName").Text, "owner_email": calendarOwner(source), "can_create": rights.First("CreateContents").Text == "true", "can_read": rights.First("Read").Text == "true", "availability_scope": "primary_mailbox_calendar"})
			}
		}()
	}
	return M{"items": items, "errors": errors, "complete": len(errors) == 0}
}
func exchangeAvailability(ctx context.Context, cfg exchangeclient.Config, emails []string, start, end time.Time) M {
	boxes := ""
	for _, email := range emails {
		boxes += `<t:MailboxData><t:Email><t:Address>` + esc(email) + `</t:Address><t:RoutingType>SMTP</t:RoutingType></t:Email><t:AttendeeType>Required</t:AttendeeType><t:ExcludeConflicts>false</t:ExcludeConflicts></t:MailboxData>`
	}
	// Request UTC explicitly: EWS free/busy timestamps often have no offset.
	tz := `<t:TimeZone><t:Bias>0</t:Bias><t:StandardTime><t:Bias>0</t:Bias><t:Time>00:00:00</t:Time><t:DayOrder>1</t:DayOrder><t:Month>0</t:Month><t:DayOfWeek>Sunday</t:DayOfWeek></t:StandardTime><t:DaylightTime><t:Bias>0</t:Bias><t:Time>00:00:00</t:Time><t:DayOrder>1</t:DayOrder><t:Month>0</t:Month><t:DayOfWeek>Sunday</t:DayOfWeek></t:DaylightTime></t:TimeZone>`
	operation := `<m:GetUserAvailabilityRequest>` + tz + `<m:MailboxDataArray>` + boxes + `</m:MailboxDataArray><t:FreeBusyViewOptions><t:TimeWindow><t:StartTime>` + start.Format("2006-01-02T15:04:05") + `</t:StartTime><t:EndTime>` + end.Format("2006-01-02T15:04:05") + `</t:EndTime></t:TimeWindow><t:RequestedView>FreeBusy</t:RequestedView></t:FreeBusyViewOptions></m:GetUserAvailabilityRequest>`
	status, body, _, err := exchangeclient.DoDetailedSpool(ctx, cfg, operation)
	var raw []byte
	if body != nil {
		defer body.Close()
		raw, err = io.ReadAll(io.LimitReader(body, (4<<20)+1))
		if len(raw) > 4<<20 {
			err = io.ErrShortBuffer
		}
	}
	result := M{"start": start.Format(time.RFC3339), "end": end.Format(time.RFC3339), "checked_at": time.Now().UTC().Format(time.RFC3339), "complete": true}
	var root *xmlNode
	if err == nil && status == 200 {
		root, err = parseXML(raw)
	}
	responses := []*xmlNode{}
	if root != nil {
		responses = root.All("FreeBusyResponse")
	}
	participants := []M{}
	for i, email := range emails {
		p := M{"email": email, "status": "unknown", "intervals": []M{}, "working_hours": nil}
		if err == nil && i < len(responses) {
			r := responses[i]
			view := r.First("FreeBusyView")
			kind := view.First("FreeBusyViewType").Text
			if r.First("ResponseCode").Text == "NoError" && (kind == "FreeBusy" || kind == "Detailed" || kind == "FreeBusyMerged" || kind == "DetailedMerged") {
				p["status"] = "available"
				intervals := []M{}
				for _, event := range view.All("CalendarEvent") {
					a, e1 := calendarTime(event.First("StartTime").Text)
					b, e2 := calendarTime(event.First("EndTime").Text)
					state := strings.ToLower(event.First("BusyType").Text)
					if e1 != nil || e2 != nil || !b.After(a) {
						p["status"] = "unknown"
						break
					}
					// Exchange can include adjacent events. Calendar ranges are
					// half-open: ending at the requested start is not a conflict.
					if !a.Before(end) || !b.After(start) {
						continue
					}
					switch state {
					case "free", "tentative", "busy", "oof":
					default:
						state = "unknown"
						p["status"] = "unknown"
					}
					intervals = append(intervals, M{"start": a.Format(time.RFC3339), "end": b.Format(time.RFC3339), "status": state})
				}
				p["intervals"] = intervals
				hours := view.First("WorkingHours")
				periods := []M{}
				for _, period := range hours.All("WorkingPeriod") {
					periods = append(periods, M{"days": period.First("DayOfWeek").Text, "start_minutes": period.First("StartTimeInMinutes").Text, "end_minutes": period.First("EndTimeInMinutes").Text})
				}
				if len(periods) > 0 {
					zone := hours.First("TimeZone")
					zoneValue := M{"bias": zone.First("Bias").Text}
					for _, key := range []string{"StandardTime", "DaylightTime"} {
						node := zone.First(key)
						value := M{}
						for _, field := range []string{"Bias", "Time", "DayOrder", "Month", "DayOfWeek", "Year"} {
							value[field] = node.First(field).Text
						}
						zoneValue[key] = value
					}
					p["working_hours"] = M{"timezone": zoneValue, "periods": periods}
				}
			}
		}
		if p["status"] == "unknown" {
			result["complete"] = false
		}
		participants = append(participants, p)
	}
	result["participants"] = participants
	return result
}
func commonCalendarSlots(args M) M {
	availability := obj(args, "availability")
	start, end := calendarRange(availability)
	duration := time.Duration(num(args, "duration_minutes")) * time.Minute
	if duration < 5*time.Minute || duration > 8*time.Hour {
		fail(422, "Недопустимая длительность")
	}
	people := workflowRecords(availability["participants"])
	statuses := calendarSlotStatuses(args)
	applied := []string{}
	for _, state := range []string{"free", "busy", "tentative"} {
		if statuses[state] {
			applied = append(applied, state)
		}
	}
	result := M{"slots": []M{}, "statuses": applied, "complete": boolean(availability, "complete"), "checked_at": availability["checked_at"], "working_hours_complete": false, "working_hours_unknown": []string{}}
	if !boolean(availability, "complete") || len(people) == 0 {
		result["complete"] = false
		return result
	}
	type interval struct {
		a, b  time.Time
		state string
	}
	blocked := []interval{}
	for _, p := range people {
		if p["status"] != "available" {
			result["complete"] = false
			return result
		}
		for _, busy := range workflowRecords(p["intervals"]) {
			a, b := calendarRange(busy)
			state := str(busy, "status")
			if state == "free" {
				continue
			}
			if state == "unknown" {
				result["complete"] = false
				return result
			}
			blocked = append(blocked, interval{a, b, state})
		}
	}
	working, unknown := calendarWorkingWindows(people, start, end)
	result["working_hours_unknown"] = unknown
	if len(unknown) > 0 {
		result["complete"] = false
		return result
	}
	result["working_hours_complete"] = true
	requested := workflowRecords(args["windows"])
	if len(requested) == 0 {
		requested = []M{{"start": start.Format(time.RFC3339), "end": end.Format(time.RFC3339)}}
	}
	// A model-supplied window only narrows the permitted working time. Merge
	// overlapping windows so arbitrary input order cannot change the nearest slot.
	allowed := []interval{}
	for _, window := range requested {
		a, b := calendarRange(window)
		for _, hours := range working {
			c, d := calendarRange(hours)
			if a.After(c) {
				c = a
			}
			if b.Before(d) {
				d = b
			}
			if d.After(c) {
				allowed = append(allowed, interval{a: c, b: d})
			}
		}
	}
	sort.Slice(allowed, func(i, j int) bool { return allowed[i].a.Before(allowed[j].a) })
	merged := []interval{}
	for _, window := range allowed {
		if len(merged) == 0 || window.a.After(merged[len(merged)-1].b) {
			merged = append(merged, window)
		} else if window.b.After(merged[len(merged)-1].b) {
			merged[len(merged)-1].b = window.b
		}
	}
	slots := []M{}
	for _, window := range merged {
		a, b := window.a, window.b
		if a.Before(start) {
			a = start
		}
		if b.After(end) {
			b = end
		}
		if !b.After(a) {
			continue
		}
		cuts := []time.Time{a, b}
		for _, block := range blocked {
			if block.a.After(a) && block.a.Before(b) {
				cuts = append(cuts, block.a)
			}
			if block.b.After(a) && block.b.Before(b) {
				cuts = append(cuts, block.b)
			}
		}
		sort.Slice(cuts, func(i, j int) bool { return cuts[i].Before(cuts[j]) })
		var slotStart time.Time
		slotStatus := ""
		flush := func(until time.Time) {
			if !slotStart.IsZero() && until.Sub(slotStart) >= duration && len(slots) < 100 {
				slots = append(slots, M{"start": slotStart.Format(time.RFC3339), "end": until.Format(time.RFC3339), "status": slotStatus})
			}
			slotStart = time.Time{}
			slotStatus = ""
		}
		for i := 0; i+1 < len(cuts); i++ {
			if !cuts[i+1].After(cuts[i]) {
				continue
			}
			state := "free"
			for _, block := range blocked {
				if block.a.Before(cuts[i+1]) && block.b.After(cuts[i]) {
					if block.state == "oof" {
						state = "oof"
						break
					}
					if block.state == "busy" || state == "free" {
						state = block.state
					}
				}
			}
			if !statuses[state] {
				flush(cuts[i])
				continue
			}
			if !slotStart.IsZero() && state != slotStatus {
				flush(cuts[i])
			}
			if slotStart.IsZero() {
				slotStart = cuts[i]
				slotStatus = state
			}
		}
		flush(b)
	}
	result["slots"] = slots
	result["truncated"] = len(slots) == 100
	return result
}

func calendarSlotStatuses(args M) map[string]bool {
	values := stringsArray(args["statuses"])
	if _, explicit := args["statuses"]; !explicit {
		// Saved workflows from before the explicit status filter retain their meaning.
		values = []string{"free"}
		if boolean(args, "allow_tentative") {
			values = append(values, "tentative")
		}
	}
	if len(values) == 0 {
		fail(422, "Укажите хотя бы один статус: free, busy, tentative")
	}
	statuses := map[string]bool{}
	for _, value := range values {
		if value != "free" && value != "busy" && value != "tentative" {
			fail(422, "Недопустимый фильтр статуса")
		}
		statuses[value] = true
	}
	return statuses
}

func (q *request) executeCalendarTool(n workflowNode, env, step, run M) (string, []int) {
	args := workflowNodeParameters(n)
	for k, v := range args {
		args[k] = workflowParameter(v, env)
	}
	if n.Type == "core.calendar.common_slots" && args["statuses"] == nil {
		args["statuses"] = []string{"free"}
		if boolean(args, "allow_tentative") {
			args["statuses"] = []string{"free", "tentative"}
		}
	}
	var descriptor M
	for _, c := range calendarToolComponents() {
		if c["id"] == n.Type {
			descriptor = c
		}
	}
	if !workflowValidateSchema(obj(descriptor, "parameters_schema"), args) {
		fail(422, "Аргументы инструмента календаря не соответствуют контракту")
	}
	if n.Type == "core.calendar.find_time" {
		return q.calendarFindTime(args, env, step, run)
	}
	result := M{}
	if run["mode"] == "simulation" && n.Type != "core.calendar.common_slots" {
		result = M{"status": "simulated", "complete": false, "items": []M{}, "invitations_sent": false}
		if n.Type == "core.calendar.availability" {
			result["availability_id"] = step["id"]
			result["start"] = args["start"]
			result["end"] = args["end"]
			result["participants"] = []M{}
			result["checked_at"] = time.Now().Format(time.RFC3339)
			q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET view=excluded.view,updated_at=now()`, "calendar-availability:"+str(step, "id"), workflowJSON(result))
		}
	} else {
		switch n.Type {
		case "core.calendar.list":
			result = q.listCalendars()
		case "core.calendar.availability":
			start, end := calendarRange(args)
			source := q.calendarSource(str(args, "source_id"))
			result = exchangeAvailability(q.Context, q.calendarConfig(source), workflowMailAddresses(args["emails"]), start, end)
			result["source_id"] = source["id"]
			result["availability_id"] = step["id"]
			q.wfExec(`DELETE FROM wf_sessions WHERE id LIKE 'calendar-availability:%' AND updated_at<now()-interval '2 days'`)
			q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET view=excluded.view,updated_at=now()`, "calendar-availability:"+str(step, "id"), workflowJSON(result))
			if len(workflowJSON(result)) > 64000 {
				summary := workflowClone(result)
				people := []M{}
				for _, p := range workflowRecords(result["participants"]) {
					people = append(people, pick(p, "email", "status", "working_hours"))
				}
				summary["participants"] = people
				summary["intervals_stored"] = true
				result = summary
			}
		case "core.calendar.common_slots":
			rows := q.wfRows(`SELECT view FROM wf_sessions WHERE id=$1 AND updated_at>now()-interval '2 days'`, "calendar-availability:"+str(args, "availability_id"))
			if len(rows) == 0 {
				fail(422, calendarAvailabilityMissing)
			}
			args["availability"] = rows[0]["view"]
			result = commonCalendarSlots(args)
		case "core.calendar.event_create":
			if !q.workflowActionFresh(run) {
				fail(409, "Объект действия изменился")
			}
			args = q.calendarDeliveryArgs(args)
			if str(args, "exchange_timezone") == "" {
				obj(env, "context")["tool_result"] = M{"status": "unavailable", "reason": "unsupported_timezone", "timezone": args["timezone"], "invitations_sent": false}
				return "COMPLETED", []int{0}
			}
			start, end := calendarRange(args)
			if end.Sub(start) > 24*time.Hour {
				fail(422, "Длительность события превышает сутки")
			}
			obj(env, "context")["proposed_calendar_event"] = workflowClone(args)
			if !q.workflowEffectApproved(n, env, step, run, descriptor) {
				return "WAITING_REVIEW", []int{}
			}
			source := q.calendarSource(str(args, "source_id"))
			args["source_id"] = source["id"]
			if str(args, "calendar_id") == "" {
				calendars := q.listCalendars(str(source, "id"))
				writable := []M{}
				for _, cal := range workflowRecords(calendars["items"]) {
					if boolean(cal, "can_create") {
						writable = append(writable, cal)
					}
				}
				if !boolean(calendars, "complete") || len(writable) != 1 {
					obj(env, "context")["tool_result"] = M{"status": "choice_required", "calendars": writable, "complete": calendars["complete"]}
					return "COMPLETED", []int{0}
				}
				args["calendar_id"] = writable[0]["calendar_id"]
			}
			q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(M{"kind": "calendar_create", "status": "PENDING", "payload": args, "side_effects": true}))
			return "WAITING_TOOL", []int{}
		}
	}
	obj(env, "context")["tool_result"] = result
	return "COMPLETED", []int{0}
}
func calendarCreateXML(args M) string {
	start, end := calendarRange(args)
	attendees := ""
	for _, email := range workflowMailAddresses(args["attendees"]) {
		attendees += `<t:Attendee><t:Mailbox><t:EmailAddress>` + esc(email) + `</t:EmailAddress></t:Mailbox></t:Attendee>`
	}
	mode := "SendToNone"
	if boolean(args, "send_invitations") {
		mode = "SendToAllAndSaveCopy"
	}
	timeZoneXML, descriptionXML := "", ""
	if zone := str(args, "exchange_timezone"); zone != "" {
		timeZoneXML = `<t:StartTimeZone Id="` + esc(zone) + `"/><t:EndTimeZone Id="` + esc(zone) + `"/>`
		descriptionXML = `<t:ExtendedProperty><t:ExtendedFieldURI DistinguishedPropertySetId="Appointment" PropertyId="33332" PropertyType="String"/><t:Value>` + esc(str(args, "timezone")) + `</t:Value></t:ExtendedProperty>`
	}
	folder := `<t:DistinguishedFolderId Id="calendar"/>`
	if id := str(args, "calendar_id"); id != "" {
		folder = `<t:FolderId Id="` + esc(id) + `"/>`
	}
	return `<m:CreateItem SendMeetingInvitations="` + mode + `"><m:SavedItemFolderId>` + folder + `</m:SavedItemFolderId><m:Items><t:CalendarItem><t:Subject>` + esc(str(args, "subject")) + `</t:Subject><t:Body BodyType="HTML">` + esc(markdownDocumentHTML(str(args, "body"))) + `</t:Body>` + descriptionXML + `<t:Start>` + start.UTC().Format(time.RFC3339) + `</t:Start><t:End>` + end.UTC().Format(time.RFC3339) + `</t:End><t:Location>` + esc(str(args, "location")) + `</t:Location><t:RequiredAttendees>` + attendees + `</t:RequiredAttendees>` + timeZoneXML + `</t:CalendarItem></m:Items></m:CreateItem>`
}

func calendarOwner(source M) string {
	for _, key := range []string{"primary_smtp_address", "username"} {
		if email := directoryEmail(str(obj(source, "settings"), key)); email != "" {
			return email
		}
	}
	return ""
}
