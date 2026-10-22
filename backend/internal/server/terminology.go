package server

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

const terminologyOriginalDocumentSQL = `d.kind IN ('file','plugin')
	AND coalesce(d.metadata->>'source_kind','') NOT IN ('result','thread','meeting_transcript','transcript','summary')
	AND coalesce(d.metadata->>'kind','') NOT IN ('result','thread','meeting_transcript','transcript','summary')`

// Only an explicitly selected, original document is eligible to teach the
// dictionary. Results, meeting summaries, memory and transcripts never enter
// this queue, even when they are present in RAG.
func (q *request) terminologyDocument(id string) M {
	where, _ := q.ragScope(nil, true)
	rows := q.rows(`SELECT d.* FROM rag_documents d WHERE d.id=$1 AND `+terminologyOriginalDocumentSQL+` AND `+where, id)
	if len(rows) == 0 {
		fail(422, "Document is not an eligible terminology source")
	}
	doc := rows[0]
	return doc
}

func (s *Server) terminologyRoutes() {
	s.route("GET /api/v1/terminology/documents", false, func(q *request) any {
		where, _ := q.ragScope(nil, true)
		return M{"items": q.rows(`SELECT d.id,d.title,d.kind,d.version,d.source_id,
			coalesce(ts.enabled,false) AS selected,ts.indexed_at FROM rag_documents d
			LEFT JOIN terminology_sources ts ON ts.document_id=d.id
			WHERE ` + terminologyOriginalDocumentSQL + ` AND ` + where + ` ORDER BY d.updated_at DESC LIMIT 500`)}
	})
	s.route("GET /api/v1/terminology/sources", false, func(q *request) any {
		where, _ := q.ragScope(nil, true)
		return M{"items": q.rows(`SELECT ts.*,d.title,d.kind,d.origin_id,d.version,d.metadata FROM terminology_sources ts
			JOIN rag_documents d ON d.id=ts.document_id WHERE ` + where + ` ORDER BY d.title LIMIT 500`)}
	})
	s.route("POST /api/v1/terminology/sources", true, func(q *request) any {
		fail(410, "Словарь заполняется вручную")
		return nil
	})
	s.route("DELETE /api/v1/terminology/sources/{id}", true, func(q *request) any {
		id := q.id("id")
		q.exec("UPDATE terminology_sources SET enabled=false WHERE document_id=$1", id)
		q.exec("UPDATE terminology_evidence SET active=false,updated_at=now() WHERE document_id=$1", id)
		return M{"document_id": id, "enabled": false}
	})
	s.route("POST /api/v1/terminology/sources/{id}/scan", true, func(q *request) any {
		fail(410, "Словарь заполняется вручную")
		return nil
	})
	s.route("GET /api/v1/terminology/terms", false, func(q *request) any {
		limit, offset := q.paramInt("limit", 100, 1, 500), q.paramInt("offset", 0, 0, 1000000)
		query := bounded(q.r.URL.Query().Get("q"), 160)
		items := q.rows(`SELECT t.*,p.name AS project_name FROM terminology_terms t LEFT JOIN tags p ON p.id=t.project_id
          WHERE t.status<>'EXCLUDED' AND ($1='' OR t.canonical ILIKE '%'||$1||'%') ORDER BY lower(t.canonical),t.id LIMIT $2 OFFSET $3`, query, limit, offset)
		for i, term := range items {
			items[i] = q.dictionaryTermRead(term)
		}
		total := num(q.one("SELECT count(*) AS n FROM terminology_terms WHERE status<>'EXCLUDED' AND ($1='' OR canonical ILIKE '%'||$1||'%')", query), "n")
		all := q.one("SELECT count(*) AS n FROM terminology_terms")["n"]
		return M{"items": items, "total": total, "total_all": all, "has_more": offset+len(items) < int(total)}
	})
	s.route("POST /api/v1/terminology/terms", true, func(q *request) any {
		m := q.body()
		textField(m, "canonical", 2, 160, true)
		canonical := clean(str(m, "canonical"))
		if len([]rune(canonical)) < 2 || strings.ContainsRune(canonical, 0) {
			fail(422, "Term is empty")
		}
		var project any
		if m["project_id"] != nil {
			project = q.memoryProject(m["project_id"])
		}
		term, added := q.addDictionaryTerm(canonical, project)
		if raw, ok := m["user_pronunciations"]; ok {
			q.dictionaryUserVariants(term, dictionaryValues(raw), false)
		}
		if added {
			q.status = 201
		}
		return q.dictionaryTermRead(q.one("SELECT * FROM terminology_terms WHERE id=$1", term["id"]))
	})
	s.route("POST /api/v1/terminology/terms/{id}/confirm", true, func(q *request) any {
		id := q.id("id")
		term := q.one("SELECT * FROM terminology_terms WHERE id=$1 FOR UPDATE", id)
		if term["status"] != "CONFIRMED" {
			q.exec("UPDATE terminology_terms SET status='CONFIRMED',revision=revision+1,updated_at=now() WHERE id=$1", id)
		}
		return q.one("SELECT * FROM terminology_terms WHERE id=$1", id)
	})
	s.route("POST /api/v1/terminology/terms/{id}/exclude", true, func(q *request) any {
		id := q.id("id")
		q.exec("UPDATE terminology_terms SET status='EXCLUDED',revision=revision+1,updated_at=now() WHERE id=$1 AND status<>'EXCLUDED'", id)
		return q.one("SELECT * FROM terminology_terms WHERE id=$1", id)
	})
	s.route("POST /api/v1/terminology/terms/{id}/variants", true, func(q *request) any {
		id := q.id("id")
		q.one("SELECT id FROM terminology_terms WHERE id=$1", id)
		m := q.body()
		textField(m, "value", 1, 160, true)
		if m["kind"] == nil {
			fail(422, "Variant kind is required")
		}
		enum(m, "kind", "written", "pronunciation", "asr_error")
		enum(m, "policy", "SUGGEST", "AUTO", "BLOCK")
		value := clean(str(m, "value"))
		if value == "" {
			fail(422, "Variant is empty")
		}
		policy := str(m, "policy")
		if policy == "" {
			policy = "SUGGEST"
		}
		v := q.ragReturning(`WITH changed AS (INSERT INTO terminology_variants(term_id,value,kind,status,policy,origin)
			VALUES($1,$2,$3,'CONFIRMED',$4,'manual') ON CONFLICT(term_id,kind,value)
			DO UPDATE SET status='CONFIRMED',origin='manual',policy=excluded.policy RETURNING *) SELECT * FROM changed`, id, value, m["kind"], policy)
		q.exec("UPDATE terminology_terms SET revision=revision+1,updated_at=now() WHERE id=$1", id)
		return v
	})
	s.route("GET /api/v1/terminology/transcripts/{id}", false, func(q *request) any {
		id := q.id("id")
		event := q.one("SELECT id,body,content_hash,event_type FROM communication_events WHERE id=$1", id)
		if event["event_type"] != "meeting_transcript" {
			fail(422, "Event is not a transcript")
		}
		rows := q.rows(`SELECT * FROM transcript_corrections WHERE event_id=$1 AND original_hash=$2
			ORDER BY created_at DESC LIMIT 1`, id, event["content_hash"])
		if len(rows) == 0 {
			return M{"event_id": id, "original_body": event["body"], "corrected_body": event["body"], "replacements": []any{}, "ambiguous": []any{}, "status": "PENDING"}
		}
		rows[0]["original_body"] = event["body"]
		rows[0]["effective_body"] = q.effectiveCorrection(str(event, "body"), rows[0])
		rows[0]["utterances"] = q.rows("SELECT ordinal,text,speaker_id,speaker_name,spoken_at FROM transcript_utterances WHERE event_id=$1 AND original_hash=$2 ORDER BY ordinal", id, event["content_hash"])
		rows[0]["feedback"] = q.rows("SELECT replacement_index,accepted,created_at FROM transcript_correction_feedback WHERE correction_id=$1", rows[0]["id"])
		return rows[0]
	})
	s.route("POST /api/v1/terminology/transcripts/{id}/correct", true, func(q *request) any {
		id := q.id("id")
		event := q.one("SELECT * FROM communication_events WHERE id=$1", id)
		if event["event_type"] != "meeting_transcript" {
			fail(422, "Event is not a transcript")
		}
		q.correctedTranscript(event)
		rows := q.rows(`SELECT * FROM transcript_corrections WHERE event_id=$1 AND original_hash=$2
			ORDER BY created_at DESC LIMIT 1`, id, event["content_hash"])
		rows[0]["original_body"] = event["body"]
		rows[0]["effective_body"] = q.effectiveCorrection(str(event, "body"), rows[0])
		return rows[0]
	})
	s.route("POST /api/v1/terminology/transcripts/{id}/reanalyze", true, func(q *request) any {
		id := q.id("id")
		event := q.one("SELECT id,event_type FROM communication_events WHERE id=$1 FOR UPDATE", id)
		if event["event_type"] != "meeting_transcript" {
			fail(422, "Event is not a transcript")
		}
		q.exec(`UPDATE communication_events SET analysis_state='PENDING',analysis_error=NULL,
			next_analysis_at=NULL,analyzed_at=NULL,wf_run_id=NULL,updated_at=now() WHERE id=$1`, id)
		q.exec(`UPDATE meeting_results SET analyzed_at=NULL,updated_at=now()
			WHERE source_event_id=$1 AND edited_at IS NULL`, id)
		return M{"event_id": id, "queued": true}
	})
	s.route("POST /api/v1/terminology/transcripts/{id}/feedback", true, func(q *request) any {
		id := q.id("id")
		m := q.body()
		textField(m, "correction_id", 36, 36, true)
		if !validUUID(str(m, "correction_id")) {
			fail(422, "Invalid correction ID")
		}
		index, ok := m["replacement_index"].(float64)
		accepted, valid := m["accepted"].(bool)
		if !ok || !valid || index < 0 || index != float64(int(index)) {
			fail(422, "Invalid feedback")
		}
		rows := q.rows(`SELECT c.* FROM transcript_corrections c JOIN communication_events e ON e.id=c.event_id
			WHERE c.id=$1 AND c.event_id=$2 AND c.original_hash=e.content_hash`, m["correction_id"], id)
		if len(rows) == 0 {
			fail(422, "Correction no longer applies to this transcript")
		}
		correction := rows[0]
		if int(index) >= len(array(correction["replacements"])) {
			fail(422, "Unknown replacement")
		}
		q.exec(`INSERT INTO transcript_correction_feedback(event_id,correction_id,replacement_index,accepted)
			VALUES($1,$2,$3,$4) ON CONFLICT(correction_id,replacement_index)
			DO UPDATE SET accepted=excluded.accepted,created_at=now()`, id, correction["id"], int(index), accepted)
		return M{"saved": true}
	})
}

var terminologyNamePattern = regexp.MustCompile(`[A-Z][A-Za-z0-9]{1,}(?:[ .+/-][A-Z][A-Za-z0-9]{1,}){0,2}`)
var terminologyCyrillicAcronymPattern = regexp.MustCompile(`[А-ЯЁ]{2,}(?:[- ][А-ЯЁ0-9]{2,})?`)
var terminologyQuotedPattern = regexp.MustCompile(`[«"][^»"\n]{2,80}[»"]`)

var latinToRussian = map[rune]string{
	'a': "а", 'b': "б", 'c': "к", 'd': "д", 'e': "е", 'f': "ф", 'g': "г",
	'h': "х", 'i': "и", 'j': "дж", 'k': "к", 'l': "л", 'm': "м", 'n': "н",
	'o': "о", 'p': "п", 'q': "к", 'r': "р", 's': "с", 't': "т", 'u': "у",
	'v': "в", 'w': "в", 'x': "кс", 'y': "й", 'z': "з",
}

var latinLetterNames = map[rune]string{
	'a': "эй", 'b': "би", 'c': "си", 'd': "ди", 'e': "и", 'f': "эф", 'g': "джи",
	'h': "эйч", 'i': "ай", 'j': "джей", 'k': "кей", 'l': "эл", 'm': "эм", 'n': "эн",
	'o': "оу", 'p': "пи", 'q': "кью", 'r': "ар", 's': "эс", 't': "ти", 'u': "ю",
	'v': "ви", 'w': "дабл-ю", 'x': "экс", 'y': "уай", 'z': "зед",
}

// Generated readings are search hypotheses. They cannot authorize a rewrite
// until a separate dictionary action confirms the exact variant and policy.
func pronunciationHypotheses(canonical string) []string {
	words := strings.Fields(canonical)
	translit := []string{}
	result := map[string]bool{}
	for _, word := range words {
		var plain strings.Builder
		for _, r := range strings.ToLower(word) {
			value, ok := latinToRussian[r]
			if !ok {
				plain.Reset()
				break
			}
			plain.WriteString(value)
		}
		if plain.Len() == 0 {
			return nil
		}
		translit = append(translit, plain.String())
		if len(word) >= 2 && len(word) <= 4 && word == strings.ToUpper(word) {
			var letters strings.Builder
			for _, r := range strings.ToLower(word) {
				letters.WriteString(latinLetterNames[r])
			}
			result[letters.String()] = true
			if word == "EP" {
				result["епи"] = true
				result["йепи"] = true
			}
		}
	}
	result[strings.Join(translit, " ")] = true
	readings := make([]string, 0, len(result))
	for value := range result {
		if value != "" {
			readings = append(readings, value)
		}
	}
	return readings
}

func (q *request) terminologyGeneratedVariants(termID, canonical string) {
	values := sortedPronunciations(canonical)
	q.exec("UPDATE terminology_terms SET generated_pronunciations=$2 WHERE id=$1", termID, must(json.Marshal(values)))
	for _, value := range values {
		q.exec(`INSERT INTO terminology_variants(term_id,value,kind,status,policy,origin)
			VALUES($1,$2,'pronunciation','HYPOTHESIS','SUGGEST','generated')
			ON CONFLICT(term_id,kind,value) DO NOTHING`, termID, value)
	}
}

func terminologyCandidates(title, content string) map[string]string {
	result := map[string]string{}
	for _, line := range strings.Split(title+"\n"+content, "\n") {
		matches := append(terminologyNamePattern.FindAllString(line, 80), terminologyCyrillicAcronymPattern.FindAllString(line, 80)...)
		for _, quote := range terminologyQuotedPattern.FindAllString(line, 80) {
			matches = append(matches, strings.Trim(quote, "«»\""))
		}
		for _, match := range matches {
			name := clean(match)
			if utf8.RuneCountInString(name) > 160 || len(result) >= 500 {
				continue
			}
			result[name] = bounded(clean(line), 300)
		}
	}
	return result
}

// Retired entry point: old callers cannot restart automatic dictionary scans.
func (s *Server) processTerminologyDocuments(ctx context.Context) bool { return false }
