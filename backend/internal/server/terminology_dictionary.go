package server

import (
	"encoding/json"
	"sort"
	"strings"
)

const dictionaryWriteLock = 2026102202

func dictionaryValues(raw any) []string {
	values, ok := raw.([]any)
	if !ok || len(values) > 500 {
		fail(422, "Pronunciations must be an array of at most 500 strings")
	}
	seen := map[string]bool{}
	out := []string{}
	for _, item := range values {
		value, ok := item.(string)
		if !ok || len([]rune(value)) > 160 || strings.ContainsRune(value, 0) {
			fail(422, "Invalid pronunciation")
		}
		value = clean(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if !seen[key] {
			seen[key] = true
			out = append(out, value)
		}
	}
	return out
}

func (q *request) dictionaryTermRead(term M) M {
	term["variants"] = q.rows("SELECT * FROM terminology_variants WHERE term_id=$1 ORDER BY kind,value", term["id"])
	values := []string{}
	seen := map[string]bool{}
	for _, item := range term["variants"].([]M) {
		if item["origin"] == "manual" && !seen[strings.ToLower(str(item, "value"))] {
			values = append(values, str(item, "value"))
			seen[strings.ToLower(str(item, "value"))] = true
		}
	}
	term["user_pronunciations"] = values
	return term
}

func (q *request) addDictionaryTerm(canonical string, project any) (M, bool) {
	q.exec("SELECT pg_advisory_xact_lock($1)", dictionaryWriteLock)
	rows := q.rows(`SELECT * FROM terminology_terms WHERE lower(canonical)=lower($1) AND project_id IS NOT DISTINCT FROM $2::uuid FOR UPDATE`, canonical, project)
	if len(rows) > 0 {
		if rows[0]["status"] == "EXCLUDED" {
			q.exec("UPDATE terminology_terms SET origin='manual',status='CONFIRMED',revision=revision+1,updated_at=now() WHERE id=$1", rows[0]["id"])
			rows[0] = q.one("SELECT * FROM terminology_terms WHERE id=$1", rows[0]["id"])
		}
		return rows[0], false
	}
	term := q.ragReturning(`WITH changed AS (INSERT INTO terminology_terms(canonical,project_id,origin,status) VALUES($1,$2,'manual','CONFIRMED') RETURNING *) SELECT * FROM changed`, canonical, project)
	q.terminologyGeneratedVariants(str(term, "id"), canonical)
	return q.one("SELECT * FROM terminology_terms WHERE id=$1", term["id"]), true
}

func (q *request) dictionaryUserVariants(term M, values []string, replace bool) {
	wanted := map[string]bool{}
	for _, value := range values {
		wanted[strings.ToLower(value)] = true
	}
	if replace {
		for _, variant := range q.rows("SELECT * FROM terminology_variants WHERE term_id=$1 AND origin='manual'", term["id"]) {
			if wanted[strings.ToLower(str(variant, "value"))] {
				continue
			}
			q.exec("DELETE FROM terminology_variants WHERE id=$1", variant["id"])
			for _, generated := range stringsArray(term["generated_pronunciations"]) {
				if strings.EqualFold(generated, str(variant, "value")) {
					q.exec(`INSERT INTO terminology_variants(term_id,value,kind,status,policy,origin) VALUES($1,$2,'pronunciation','HYPOTHESIS','SUGGEST','generated') ON CONFLICT DO NOTHING`, term["id"], generated)
				}
			}
		}
	}
	for _, value := range values {
		if len(q.rows("SELECT id FROM terminology_variants WHERE term_id=$1 AND origin='manual' AND lower(value)=lower($2)", term["id"], value)) > 0 {
			continue
		}
		q.exec(`INSERT INTO terminology_variants(term_id,value,kind,status,policy,origin) VALUES($1,$2,'pronunciation','CONFIRMED','AUTO','manual')
 ON CONFLICT(term_id,kind,value) DO UPDATE SET status='CONFIRMED',origin='manual',policy='AUTO'`, term["id"], value)
	}
	q.exec("UPDATE terminology_terms SET revision=revision+1,updated_at=now() WHERE id=$1", term["id"])
}

// Editing a saved calculated list is an explicit dictionary action. Only new
// readings are confirmed; unchanged hypotheses keep their original policy.
func (q *request) dictionaryGeneratedEdits(term M, values []string) {
	old, wanted := map[string]bool{}, map[string]bool{}
	for _, value := range stringsArray(term["generated_pronunciations"]) {
		old[strings.ToLower(value)] = true
	}
	for _, value := range values {
		wanted[strings.ToLower(value)] = true
	}
	for _, variant := range q.rows("SELECT * FROM terminology_variants WHERE term_id=$1 AND origin='generated' AND kind='pronunciation'", term["id"]) {
		if !wanted[strings.ToLower(str(variant, "value"))] {
			q.exec("DELETE FROM terminology_variants WHERE id=$1", variant["id"])
		}
	}
	for _, value := range values {
		if old[strings.ToLower(value)] {
			continue
		}
		q.exec(`INSERT INTO terminology_variants(term_id,value,kind,status,policy,origin)
 VALUES($1,$2,'pronunciation','CONFIRMED','AUTO','generated')
 ON CONFLICT(term_id,kind,value) DO UPDATE SET status='CONFIRMED',policy='AUTO' WHERE terminology_variants.origin='generated'`, term["id"], value)
	}
	q.exec("UPDATE terminology_terms SET generated_pronunciations=$2,origin='manual',status='CONFIRMED',revision=revision+1,updated_at=now() WHERE id=$1", term["id"], must(json.Marshal(values)))
}

func (s *Server) dictionaryRoutes() {
	s.route("PUT /api/v1/terminology/terms/{id}", true, func(q *request) any {
		m := q.body()
		q.exec("SELECT pg_advisory_xact_lock($1)", dictionaryWriteLock)
		id := q.id("id")
		term := q.one("SELECT * FROM terminology_terms WHERE id=$1", id)
		if _, ok := m["canonical"]; ok {
			textField(m, "canonical", 2, 160, true)
			canonical := clean(str(m, "canonical"))
			if len([]rune(canonical)) < 2 || strings.ContainsRune(canonical, 0) {
				fail(422, "Term is empty")
			}
			if len(q.rows("SELECT id FROM terminology_terms WHERE lower(canonical)=lower($1) AND project_id IS NOT DISTINCT FROM $2::uuid AND id<>$3", canonical, term["project_id"], id)) > 0 {
				fail(409, "Term already exists")
			}
			q.exec("UPDATE terminology_terms SET canonical=$2,origin='manual',status='CONFIRMED',revision=revision+1,updated_at=now() WHERE id=$1", id, canonical)
		}
		if raw, ok := m["generated_pronunciations"]; ok {
			q.dictionaryGeneratedEdits(term, dictionaryValues(raw))
			term = q.one("SELECT * FROM terminology_terms WHERE id=$1", id)
		}
		if raw, ok := m["user_pronunciations"]; ok {
			q.dictionaryUserVariants(term, dictionaryValues(raw), true)
			q.exec("UPDATE terminology_terms SET origin='manual',status='CONFIRMED' WHERE id=$1", id)
		}
		return q.dictionaryTermRead(q.one("SELECT * FROM terminology_terms WHERE id=$1", id))
	})
	s.route("DELETE /api/v1/terminology/terms", true, func(q *request) any {
		if !boolean(q.body(), "confirm") {
			fail(422, "Explicit confirmation is required")
		}
		q.exec("SELECT pg_advisory_xact_lock($1)", dictionaryWriteLock)
		count := q.one("SELECT count(*) AS n FROM terminology_terms")["n"]
		q.exec("DELETE FROM terminology_terms")
		return M{"deleted": count}
	})
	s.route("GET /api/v1/terminology/export", false, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		items := []M{}
		for _, term := range q.rows("SELECT * FROM terminology_terms WHERE status<>'EXCLUDED' ORDER BY lower(canonical),id") {
			term = q.dictionaryTermRead(term)
			items = append(items, M{"canonical": term["canonical"], "generated_pronunciations": term["generated_pronunciations"], "user_pronunciations": term["user_pronunciations"]})
		}
		return M{"format": "ai-secretary-dictionary", "version": 1, "terms": items}
	})
	s.route("POST /api/v1/terminology/import", true, func(q *request) any {
		m := q.body()
		if str(m, "format") != "ai-secretary-dictionary" || num(m, "version") != 1 {
			fail(422, "Unsupported dictionary format")
		}
		items, ok := m["terms"].([]any)
		if !ok || len(items) > 10000 {
			fail(422, "Invalid dictionary terms")
		}
		q.exec("SELECT pg_advisory_xact_lock($1)", dictionaryWriteLock)
		added, merged := 0, 0
		for _, raw := range items {
			fields, ok := raw.(map[string]any)
			if !ok {
				fail(422, "Invalid dictionary entry")
			}
			entry := M(fields)
			textField(entry, "canonical", 2, 160, true)
			canonical := clean(str(entry, "canonical"))
			if len([]rune(canonical)) < 2 || strings.ContainsRune(canonical, 0) {
				fail(422, "Invalid dictionary entry")
			}
			generated, user := []string{}, []string{}
			if values, ok := entry["generated_pronunciations"]; ok {
				generated = dictionaryValues(values)
			}
			if values, ok := entry["user_pronunciations"]; ok {
				user = dictionaryValues(values)
			}
			rows := q.rows("SELECT * FROM terminology_terms WHERE lower(canonical)=lower($1) ORDER BY project_id NULLS FIRST,id FOR UPDATE", canonical)
			if len(rows) == 0 {
				term, _ := q.addDictionaryTerm(canonical, nil)
				rows = []M{term}
				added++
			} else {
				merged++
			}
			for _, term := range rows {
				all := stringsArray(term["generated_pronunciations"])
				seen := map[string]bool{}
				for _, value := range all {
					seen[strings.ToLower(value)] = true
				}
				for _, value := range generated {
					if seen[strings.ToLower(value)] {
						continue
					}
					seen[strings.ToLower(value)] = true
					all = append(all, value)
					q.exec(`INSERT INTO terminology_variants(term_id,value,kind,status,policy,origin) VALUES($1,$2,'pronunciation','HYPOTHESIS','SUGGEST','generated') ON CONFLICT DO NOTHING`, term["id"], value)
				}
				sort.Strings(all)
				encoded := must(json.Marshal(all))
				q.exec("UPDATE terminology_terms SET generated_pronunciations=$2,origin='manual',status='CONFIRMED',updated_at=now() WHERE id=$1", term["id"], encoded)
				q.dictionaryUserVariants(term, user, false)
			}
		}
		return M{"added": added, "merged": merged}
	})
}

func sortedPronunciations(canonical string) []string {
	values := pronunciationHypotheses(canonical)
	if values == nil {
		values = []string{}
	}
	sort.Strings(values)
	return values
}
