package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const maxExternalContextNodes = 12
const maxExternalContextDepth = 2

type activeResourceRule struct {
	PluginID string
	Prefix   string
	Pattern  string
	Type     string
}

type resourceReference struct {
	Reference  string
	Rule       activeResourceRule
	Relation   string
	Parent     string
	Depth      int
	SourceHash string
}

func resourceRuleConflict(a, b string) bool {
	return strings.HasPrefix(strings.ToLower(a), strings.ToLower(b)) ||
		strings.HasPrefix(strings.ToLower(b), strings.ToLower(a))
}

func (q *request) activeResourceRules() []activeResourceRule {
	rules := []activeResourceRule{}
	for _, row := range q.rows(`SELECT r.plugin_id,r.prefix,r.pattern,r.resource_type FROM plugin_resource_rules r
		JOIN plugin_installations p ON p.id=r.plugin_id JOIN communication_sources s ON s.id=p.source_id
		WHERE r.active AND r.pattern<>'' AND p.enabled AND s.enabled AND NOT p.is_adapter
		AND (p.adapter_id IS NULL OR EXISTS (SELECT 1 FROM plugin_installations a WHERE a.id=p.adapter_id AND a.enabled AND a.configuration_completed_at IS NOT NULL))
		ORDER BY length(r.prefix) DESC,r.plugin_id`) {
		rules = append(rules, activeResourceRule{str(row, "plugin_id"), str(row, "prefix"), str(row, "pattern"), str(row, "resource_type")})
	}
	return rules
}

func matchResourceRule(reference string, rules []activeResourceRule) (activeResourceRule, bool) {
	for _, rule := range rules {
		compiled, err := regexp.Compile(rule.Pattern)
		if err == nil && strings.HasPrefix(strings.ToLower(reference), strings.ToLower(rule.Prefix)) && compiled.MatchString(reference) {
			return rule, true
		}
	}
	return activeResourceRule{}, false
}

func extractResourceReferences(text string, rules []activeResourceRule) []resourceReference {
	if len(text) > 1<<20 {
		text = text[:1<<20]
	}
	out := []resourceReference{}
	seen := map[string]bool{}
	add := func(reference string, rule activeResourceRule) {
		if reference == "" || len(reference) > 2048 || seen[reference] || len(out) >= maxExternalContextNodes {
			return
		}
		seen[reference] = true
		out = append(out, resourceReference{Reference: reference, Rule: rule, Relation: "references"})
	}
	for _, rule := range rules {
		pattern, err := regexp.Compile(rule.Pattern)
		if err != nil {
			continue
		}
		for _, match := range pattern.FindAllString(text, -1) {
			reference := strings.TrimRight(match, ".,;:!?)]}")
			parsed, err := url.Parse(reference)
			if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
				continue
			}
			if winner, found := matchResourceRule(reference, rules); found && winner.PluginID == rule.PluginID && winner.Prefix == rule.Prefix {
				add(reference, rule)
			}
		}
	}
	return out
}

func (q *request) insertResourceReference(eventID any, ref resourceReference) {
	var plugin any
	state := "MISSING"
	if ref.Rule.PluginID != "" {
		plugin, state = ref.Rule.PluginID, "CHECK_PENDING"
	}
	q.exec(`INSERT INTO external_resource_contexts(event_id,reference,plugin_id,resource_type,relation,parent_reference,depth,state,source_hash)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(event_id,reference) DO NOTHING`,
		eventID, ref.Reference, plugin, ref.Rule.Type, ref.Relation, ref.Parent, ref.Depth, state, ref.SourceHash)
}

func (q *request) externalContextRows(eventID any) []M {
	return q.rows(`SELECT reference,plugin_id,resource_type,relation,parent_reference,depth,state,resource,detail,updated_at
		FROM external_resource_contexts WHERE event_id=$1 ORDER BY depth,reference`, eventID)
}

func (q *request) externalContextRead(eventID any) []M {
	result := []M{}
	analyses := map[string]string{}
	if event := q.one("SELECT analysis_result FROM communication_events WHERE id=$1", eventID); event != nil {
		context := obj(obj(event, "analysis_result"), "external_context")
		resources, _ := context["resources"].([]any)
		for _, value := range resources {
			resource := obj(M{"resource": value}, "resource")
			if analysis := str(resource, "analysis"); analysis != "" {
				analyses[str(resource, "reference")] = analysis
			}
		}
	}
	for _, row := range q.externalContextRows(eventID) {
		resource := obj(row, "resource")
		result = append(result, M{"reference": row["reference"], "relation": row["relation"],
			"parent_reference": row["parent_reference"], "state": row["state"], "detail": row["detail"],
			"resource_type": row["resource_type"], "title": resource["title"], "url": resource["url"],
			"version": resource["version"], "updated_at": resource["updated_at"],
			"content": bounded(str(resource, "content"), 1500), "analysis": analyses[str(row, "reference")]})
	}
	return result
}

func (q *request) prepareExternalContext(event M) (bool, []M) {
	source := str(event, "subject") + "\n" + str(event, "body") + "\n" + str(event, "source_url")
	digest := sha256.Sum256([]byte(source))
	hash := hex.EncodeToString(digest[:])
	q.exec(`DELETE FROM external_resource_contexts WHERE event_id=$1 AND EXISTS
		(SELECT 1 FROM external_resource_contexts root WHERE root.event_id=$1 AND root.depth=0
		AND root.source_hash IS DISTINCT FROM $2)`, event["id"], hash)
	rules := q.activeResourceRules()
	if len(rules) > 0 {
		for _, ref := range extractResourceReferences(source, rules) {
			ref.SourceHash = hash
			q.insertResourceReference(event["id"], ref)
		}
	}
	rows := q.externalContextRows(event["id"])
	if len(rows) == 0 {
		return false, rows
	}
	for _, row := range rows {
		switch str(row, "state") {
		case "CHECK_PENDING", "CHECKING", "GET_PENDING", "GETTING", "WAITING":
			q.update("communication_events", event["id"], M{"analysis_state": "WAITING_RESOURCE", "analysis_error": "Ожидание доступа к связанному источнику", "next_analysis_at": nil})
			return true, rows
		}
	}
	return false, rows
}

func (q *request) maybeResumeResourceEvent(eventID any) {
	rows := q.externalContextRows(eventID)
	for _, row := range rows {
		switch str(row, "state") {
		case "CHECK_PENDING", "CHECKING", "GET_PENDING", "GETTING", "WAITING":
			return
		}
	}
	rules := q.activeResourceRules()
	for _, row := range rows {
		owner, active := matchResourceRule(str(row, "reference"), rules)
		if str(row, "state") == "READY" && active && owner.PluginID == str(row, "plugin_id") && resourceStale(row) {
			q.exec(`UPDATE external_resource_contexts SET state='CHECK_PENDING',updated_at=now()
				WHERE event_id=$1 AND reference=$2`, eventID, row["reference"])
			return
		}
	}
	q.exec(`UPDATE communication_events SET analysis_state='PENDING',analysis_error=NULL,
		next_analysis_at=NULL,updated_at=now() WHERE id=$1 AND analysis_state='WAITING_RESOURCE'`, eventID)
}

func externalContextPayload(rows []M, maxCharacters int) (ready, gaps []M) {
	ready, gaps = []M{}, []M{}
	remaining := maxCharacters
	for _, row := range rows {
		base := M{"reference": row["reference"], "relation": row["relation"], "parent_reference": row["parent_reference"],
			"resource_type": row["resource_type"], "plugin_id": row["plugin_id"]}
		if str(row, "state") != "READY" {
			base["state"] = row["state"]
			base["detail"] = row["detail"]
			gaps = append(gaps, base)
			continue
		}
		resource := obj(row, "resource")
		text := bounded(str(resource, "content"), min(4000, remaining))
		remaining -= len([]rune(text))
		base["title"], base["content"], base["url"] = resource["title"], text, resource["url"]
		base["version"], base["updated_at"] = resource["version"], resource["updated_at"]
		ready = append(ready, base)
	}
	return ready, gaps
}

func validateExternalResource(value M, expectedType string) bool {
	if value == nil || str(value, "type") != expectedType || clean(str(value, "title")) == "" ||
		len(str(value, "title")) > 500 || clean(str(value, "content")) == "" || len(str(value, "content")) > 65536 ||
		str(value, "version") == "" || len(str(value, "version")) > 256 ||
		str(value, "url") == "" || len(str(value, "url")) > 2048 {
		return false
	}
	if timestamp(value["updated_at"]) == nil {
		return false
	}
	if raw := str(value, "url"); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return false
		}
	}
	links, ok := value["links"].([]any)
	if !ok && value["links"] != nil || len(links) > 20 {
		return false
	}
	for _, raw := range links {
		link, ok := raw.(map[string]any)
		if !ok || len(str(M(link), "reference")) > 2048 || str(M(link), "reference") == "" {
			return false
		}
		switch str(M(link), "relation") {
		case "parent", "related", "references", "attachment":
		default:
			return false
		}
	}
	encoded, err := json.Marshal(value)
	return err == nil && len(encoded) <= 96<<10
}

func (q *request) expandExternalLinks(row M, value M) {
	depth := int(num(row, "depth"))
	if depth >= maxExternalContextDepth {
		return
	}
	rules := q.activeResourceRules()
	links, _ := value["links"].([]any)
	for _, raw := range links {
		count := q.one("SELECT count(*) AS n FROM external_resource_contexts WHERE event_id=$1", row["event_id"])
		if num(count, "n") >= maxExternalContextNodes {
			return
		}
		link := M(raw.(map[string]any))
		reference := str(link, "reference")
		rule, _ := matchResourceRule(reference, rules)
		if rule.Type == "" {
			rule.Type = "document"
		}
		q.insertResourceReference(row["event_id"], resourceReference{Reference: reference, Rule: rule,
			Relation: str(link, "relation"), Parent: str(row, "reference"), Depth: depth + 1})
	}
}

func resourceContextState(status string) string {
	switch status {
	case "unavailable", "auth_required":
		return "WAITING"
	case "forbidden":
		return "DENIED"
	case "not_found":
		return "NOT_FOUND"
	default:
		return ""
	}
}

func (q *request) claimResourceJobs(pluginID string) []M {
	jobs := []M{}
	for _, row := range q.rows(`SELECT id,query FROM plugin_resource_searches WHERE plugin_id=$1
		AND (state='PENDING' OR (state='RUNNING' AND lease_until<now()))
		ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 5`, pluginID) {
		claimID := newID()
		q.exec(`UPDATE plugin_resource_searches SET state='RUNNING',claim_id=$2,
			lease_until=now()+interval '2 minutes',updated_at=now() WHERE id=$1`, row["id"], claimID)
		jobs = append(jobs, M{"search_id": row["id"], "query": row["query"],
			"operation": "search", "claim_id": claimID})
	}
	for _, row := range q.rows(`SELECT event_id,reference,resource_type,state,depth FROM external_resource_contexts
		WHERE plugin_id=$1 AND (state IN ('CHECK_PENDING','GET_PENDING') OR
			(state IN ('CHECKING','GETTING') AND lease_until<now()))
		ORDER BY updated_at,event_id FOR UPDATE SKIP LOCKED LIMIT 10`, pluginID) {
		operation := "availability"
		state := "CHECKING"
		if str(row, "state") == "GET_PENDING" || str(row, "state") == "GETTING" {
			operation, state = "get", "GETTING"
		}
		claimID := newID()
		q.exec(`UPDATE external_resource_contexts SET state=$3,claim_id=$4,lease_until=now()+interval '2 minutes',
			updated_at=now() WHERE event_id=$1 AND reference=$2`, row["event_id"], row["reference"], state, claimID)
		jobs = append(jobs, M{"event_id": row["event_id"], "reference": row["reference"], "resource_type": row["resource_type"],
			"operation": operation, "claim_id": claimID})
	}
	return jobs
}

func (q *request) completeResourceJob(pluginID string, body M) M {
	if str(body, "search_id") != "" {
		return q.completeResourceSearch(pluginID, body)
	}
	for _, key := range []string{"event_id", "claim_id", "reference", "status"} {
		textField(body, key, 1, 2048, true)
	}
	if !validUUID(str(body, "event_id")) || !validUUID(str(body, "claim_id")) {
		fail(422, "Invalid resource claim")
	}
	row := q.one(`SELECT * FROM external_resource_contexts WHERE event_id=$1 AND reference=$2 FOR UPDATE`,
		body["event_id"], body["reference"])
	if str(row, "plugin_id") != pluginID || str(row, "claim_id") != str(body, "claim_id") {
		fail(409, "Resource claim is no longer active")
	}
	status := str(body, "status")
	state := resourceContextState(status)
	if state == "" {
		if status != "available" || str(row, "state") != "CHECKING" && str(row, "state") != "GETTING" {
			fail(422, "Invalid resource status")
		}
		if str(row, "state") == "CHECKING" {
			state = "GET_PENDING"
		} else {
			resource, ok := body["resource"].(map[string]any)
			if !ok || !validateExternalResource(M(resource), str(row, "resource_type")) {
				fail(422, "Invalid resource")
			}
			state = "READY"
			q.exec(`UPDATE external_resource_contexts SET resource=$3 WHERE event_id=$1 AND reference=$2`,
				row["event_id"], row["reference"], must(json.Marshal(resource)))
			q.expandExternalLinks(row, M(resource))
		}
	} else if str(row, "state") != "CHECKING" && str(row, "state") != "GETTING" {
		fail(409, "Resource claim is no longer active")
	}
	detail := bounded(str(body, "detail"), 1000)
	q.exec(`UPDATE external_resource_contexts SET state=$3,detail=$4,claim_id=NULL,lease_until=NULL,
		updated_at=now() WHERE event_id=$1 AND reference=$2`, row["event_id"], row["reference"], state, detail)
	q.maybeResumeResourceEvent(row["event_id"])
	return M{"state": state}
}

func (q *request) resolvedResourceRules(id string, manifest M) []M {
	raw, _ := manifest["resource_rules"].([]any)
	if len(raw) == 0 {
		return nil
	}
	settings, err := q.server.effectivePluginSettings(q.Context, q.db, id)
	if err != nil {
		fail(409, "Настройте адрес источника перед включением")
	}
	rules := make([]M, 0, len(raw))
	for _, item := range raw {
		rule := M(item.(map[string]any))
		base, valid := pluginHTTPS(strings.TrimSpace(settings[str(rule, "url_setting")]))
		if !valid || base.RawQuery != "" {
			fail(422, "Некорректный адрес ресурса плагина")
		}
		prefix := strings.TrimRight(base.String(), "/") + "/"
		pattern := `(?i)` + regexp.QuoteMeta(prefix) + str(rule, "pattern")
		if _, err := regexp.Compile(pattern); err != nil {
			fail(422, "Некорректное правило извлечения ресурса")
		}
		rules = append(rules, M{"prefix": prefix, "pattern": pattern,
			"type": rule["type"], "operations": rule["operations"]})
	}
	return rules
}

func (q *request) activateResourceRules(id string, manifest M, replace bool) []M {
	role := q.one("SELECT is_adapter,adapter_id FROM plugin_installations WHERE id=$1", id)
	if boolean(role, "is_adapter") {
		return nil
	}
	raw := q.resolvedResourceRules(id, manifest)
	conflicts := []M{}
	for _, item := range raw {
		rule := item
		for _, existing := range q.rows(`SELECT r.plugin_id,r.prefix FROM plugin_resource_rules r JOIN plugin_installations p ON p.id=r.plugin_id WHERE r.active AND r.plugin_id<>$1 AND (p.adapter_id IS NULL OR p.adapter_id IS DISTINCT FROM (SELECT adapter_id FROM plugin_installations WHERE id=$1)) FOR UPDATE OF r`, id) {
			if resourceRuleConflict(str(rule, "prefix"), str(existing, "prefix")) {
				conflicts = append(conflicts, M{"plugin_id": existing["plugin_id"], "prefix": existing["prefix"]})
			}
		}
	}
	if len(conflicts) > 0 && !replace {
		return conflicts
	}
	for _, conflict := range conflicts {
		q.exec("UPDATE plugin_resource_rules SET active=false WHERE plugin_id=$1 AND prefix=$2", conflict["plugin_id"], conflict["prefix"])
		rows := q.rows(`SELECT DISTINCT event_id FROM external_resource_contexts WHERE plugin_id=$1
			AND left(lower(reference),length($2))=lower($2)`, conflict["plugin_id"], conflict["prefix"])
		q.exec(`UPDATE external_resource_contexts SET state='MISSING',resource=NULL,claim_id=NULL,lease_until=NULL,
			detail='Правило ресурса передано другому плагину' WHERE plugin_id=$1 AND left(lower(reference),length($2))=lower($2)`, conflict["plugin_id"], conflict["prefix"])
		for _, row := range rows {
			q.maybeResumeResourceEvent(row["event_id"])
		}
	}
	for _, item := range raw {
		rule := item
		q.exec(`INSERT INTO plugin_resource_rules(plugin_id,prefix,pattern,resource_type,operations,active)
			VALUES($1,$2,$3,$4,$5,true) ON CONFLICT(plugin_id,prefix) DO UPDATE SET
			pattern=EXCLUDED.pattern,resource_type=EXCLUDED.resource_type,operations=EXCLUDED.operations,active=true`,
			id, rule["prefix"], rule["pattern"], rule["type"], must(json.Marshal(rule["operations"])))
		rows := q.rows(`SELECT DISTINCT event_id FROM external_resource_contexts
			WHERE left(lower(reference),length($1))=lower($1) AND state='MISSING'`, rule["prefix"])
		q.exec(`UPDATE external_resource_contexts SET plugin_id=$1,resource_type=$3,
			state='CHECK_PENDING',detail=NULL,updated_at=now()
			WHERE left(lower(reference),length($2))=lower($2) AND state='MISSING'`, id, rule["prefix"], rule["type"])
		for _, row := range rows {
			q.exec(`UPDATE communication_events SET analysis_state='WAITING_RESOURCE',analysis_error='Ожидание доступа к связанному источнику',
				next_analysis_at=NULL,updated_at=now() WHERE id=$1 AND analysis_state IN ('PENDING','COMPLETED')`, row["event_id"])
		}
	}
	return nil
}

func (q *request) disableResourceRules(id string) {
	q.exec("UPDATE plugin_resource_rules SET active=false WHERE plugin_id=$1", id)
	rows := q.rows(`SELECT DISTINCT event_id FROM external_resource_contexts WHERE plugin_id=$1 AND state<>'MISSING'`, id)
	q.exec(`UPDATE external_resource_contexts SET state='MISSING',resource=NULL,claim_id=NULL,lease_until=NULL,
		detail='Плагин отключён',updated_at=now() WHERE plugin_id=$1 AND state<>'MISSING'`, id)
	for _, row := range rows {
		q.maybeResumeResourceEvent(row["event_id"])
	}
	q.exec(`UPDATE plugin_resource_searches SET state='CANCELLED',claim_id=NULL,lease_until=NULL,
		detail='Плагин отключён',updated_at=now() WHERE plugin_id=$1 AND state IN ('PENDING','RUNNING','WAITING')`, id)
}

func (q *request) resourceAvailabilityChanged(pluginID string) int {
	count := q.one(`SELECT
		(SELECT count(*) FROM external_resource_contexts WHERE plugin_id=$1 AND state='WAITING')+
		(SELECT count(*) FROM plugin_resource_searches WHERE plugin_id=$1 AND state='WAITING') AS n`, pluginID)
	q.exec(`UPDATE external_resource_contexts SET state='CHECK_PENDING',detail=NULL,updated_at=now()
		WHERE plugin_id=$1 AND state='WAITING'`, pluginID)
	q.exec(`UPDATE plugin_resource_searches SET state='PENDING',detail=NULL,updated_at=now()
		WHERE plugin_id=$1 AND state='WAITING'`, pluginID)
	return int(num(count, "n"))
}

func (q *request) completeResourceSearch(pluginID string, body M) M {
	if !validUUID(str(body, "search_id")) || !validUUID(str(body, "claim_id")) {
		fail(422, "Invalid search claim")
	}
	row := q.one(`SELECT * FROM plugin_resource_searches WHERE id=$1 FOR UPDATE`, body["search_id"])
	if str(row, "plugin_id") != pluginID || str(row, "claim_id") != str(body, "claim_id") || str(row, "state") != "RUNNING" {
		fail(409, "Search claim is no longer active")
	}
	state := "READY"
	var results any
	switch str(body, "status") {
	case "available":
		items, ok := body["results"].([]any)
		if !ok || len(items) > 20 {
			fail(422, "Invalid search results")
		}
		for _, item := range items {
			resource, ok := item.(map[string]any)
			if !ok || !validateExternalResource(M(resource), str(M(resource), "type")) {
				fail(422, "Invalid search result")
			}
		}
		results = must(json.Marshal(items))
	case "unavailable", "auth_required":
		state = "WAITING"
	case "forbidden":
		state = "DENIED"
	default:
		fail(422, "Invalid search status")
	}
	q.exec(`UPDATE plugin_resource_searches SET state=$2,results=$3,detail=$4,claim_id=NULL,
		lease_until=NULL,updated_at=now() WHERE id=$1`, body["search_id"], state, results, bounded(str(body, "detail"), 1000))
	return M{"state": state}
}

func resourceStale(row M) bool {
	updated := timestamp(row["updated_at"])
	return updated == nil || time.Since(*updated) > time.Hour
}
