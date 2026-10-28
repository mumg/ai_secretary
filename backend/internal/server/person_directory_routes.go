package server

import "strings"

func (s *Server) personDirectoryRoutes() {
	s.personCircleRoutes()
	s.route("GET /api/v1/persons", false, func(q *request) any {
		offset, limit, query := q.pagination()
		return page(q.rows(`SELECT d.*,coalesce((SELECT jsonb_agg(to_jsonb(a)) FROM person_aliases a WHERE a.person_id=d.id),'[]') AS aliases,
coalesce((SELECT jsonb_agg(o.contact_details ORDER BY o.observed_at DESC) FROM person_observations o WHERE o.email=d.primary_email AND o.contact_details<>'{}'::jsonb),'[]') AS contact_details
FROM person_directory d WHERE $1='' OR strpos(lower(d.display_name||' '||d.primary_email),lower($1))>0 OR EXISTS(SELECT 1 FROM person_aliases a WHERE a.person_id=d.id AND strpos(lower(a.value),lower($1))>0) ORDER BY d.display_name,d.primary_email OFFSET $2 LIMIT $3`, query, offset, limit+1), offset, limit)
	})
	s.route("POST /api/v1/persons/resolve", false, func(q *request) any {
		body := q.body()
		source := str(body, "source_id")
		return q.resolveDirectoryPerson(source, obj(body, "person"))
	})
	s.route("POST /api/v1/persons", true, func(q *request) any {
		body := q.body()
		textField(body, "name", 0, 500, false)
		textField(body, "email", 3, 320, true)
		email := directoryEmail(str(body, "email"))
		if email == "" {
			fail(422, "Укажите почтовый адрес")
		}
		q.observeDirectoryPerson("", M{"name": body["name"], "email": email})
		person := q.one(`SELECT d.* FROM person_aliases a JOIN person_directory d ON d.id=a.person_id WHERE a.kind='email' AND a.normalized=$1`, email)
		if name := clean(str(body, "name")); name != "" {
			q.exec(`UPDATE person_directory SET display_name=$2,name_locked=true,updated_at=now() WHERE id=$1`, person["id"], name)
		}
		return q.one(`SELECT * FROM person_directory WHERE id=$1`, person["id"])
	})
	s.route("PATCH /api/v1/persons/{id}", true, func(q *request) any {
		id := q.id("id")
		q.one(`SELECT id FROM person_directory WHERE id=$1 FOR UPDATE`, id)
		body := q.body()
		textField(body, "name", 1, 500, true)
		name := clean(str(body, "name"))
		q.directoryAlias(id, "name", name, "", "manual")
		q.exec(`UPDATE person_directory SET display_name=$2,name_locked=true,updated_at=now() WHERE id=$1`, id, name)
		return q.one(`SELECT * FROM person_directory WHERE id=$1`, id)
	})
	s.route("POST /api/v1/persons/{id}/aliases", true, func(q *request) any {
		id := q.id("id")
		q.one(`SELECT id FROM person_directory WHERE id=$1 FOR UPDATE`, id)
		body := q.body()
		enum(body, "kind", "name", "email", "login", "external_id")
		textField(body, "value", 1, 500, true)
		if str(body, "kind") == "name" && len(nameWords(str(body, "value"))) < 2 {
			fail(422, "Для сопоставления нужны имя и фамилия")
		}
		if str(body, "kind") == "login" && !directoryLogin.MatchString(str(body, "value")) && directoryEmail(str(body, "value")) == "" {
			fail(422, "Некорректный логин")
		}
		source := str(body, "source_id")
		if body["kind"] == "external_id" {
			if source == "" {
				fail(422, "Укажите источник идентификатора")
			}
			q.get("communication_sources", source)
		}
		q.directoryAlias(id, str(body, "kind"), str(body, "value"), source, "manual")
		return M{"saved": true}
	})
	s.route("GET /api/v1/persons/observations", false, func(q *request) any {
		offset, limit, query := q.pagination()
		rows := q.rows(`SELECT o.*,coalesce(s.label,o.source_id) AS source_label FROM person_observations o LEFT JOIN communication_sources s ON s.id=o.source_id WHERE $1='' OR strpos(lower(o.name||' '||o.login||' '||o.email),lower($1))>0 ORDER BY o.observed_at DESC,o.id OFFSET $2 LIMIT $3`, query, offset, limit+1)
		for _, row := range rows {
			row["resolution"] = q.resolveLocalDirectoryPerson(str(row, "source_id"), row)
		}
		return page(rows, offset, limit)
	})
	s.route("GET /api/v1/persons/transcripts/{id}", false, func(q *request) any {
		event := q.get("communication_events", q.id("id"))
		if event["event_type"] != "meeting_transcript" {
			fail(422, "Объект не является транскрипцией")
		}
		return M{"event_id": event["id"], "checks": q.transcriptPersonChecks(event), "original_preserved": true}
	})
	s.route("GET /api/v1/persons/status", false, func(q *request) any {
		return q.one(`SELECT (SELECT count(*) FROM person_directory) AS persons,(SELECT count(*) FROM person_observations) AS observations,(SELECT count(*) FROM communication_events e LEFT JOIN person_directory_imports i ON i.event_id=e.id WHERE i.fingerprint IS DISTINCT FROM ` + directoryFingerprint + `) AS pending_events`)
	})
}

func (q *request) directoryAuthor(event M) M {
	p := obj(event, "resolved_author")
	if len(p) > 0 {
		return p
	}
	people := authorPeople(strings.TrimSpace(str(event, "author")))
	if len(people) == 1 {
		return q.enrichDirectoryPerson(str(event, "source_id"), people[0])
	}
	return M{}
}
