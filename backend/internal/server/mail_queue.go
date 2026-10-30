package server

import (
	"container/heap"
	"sort"
	"strings"
	"time"
)

const mailQueueThreadVersion = 1

// The index is prepared without model calls after the source snapshot is complete.
// Native thread IDs and reply links take precedence over an exact-subject fallback.
func (q *request) prepareSourceMailQueue(sourceID string) {
	rows := q.rows(`SELECT e.id,e.source_type,e.external_id,e.thread_external_id,e.subject,e.raw_headers,e.analysis_state,e.occurred_at,e.updated_at,
  EXISTS(SELECT 1 FROM wf_runs w WHERE w.mode='live' AND w.object_type='event' AND w.object_id=e.id::text
   AND w.state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')) AS claimed
  FROM communication_events e WHERE e.source_id=$1 AND e.event_type='email'
  AND e.analysis_state NOT IN ('SKIPPED','IGNORED') AND NOT e.is_mailing
  ORDER BY e.occurred_at,e.id`, sourceID)
	if len(rows) == 0 {
		return
	}
	parent := make([]int, len(rows))
	strong := make([]bool, len(rows))
	native := make([]bool, len(rows))
	sizes := make([]int, len(rows))
	keys := map[string]int{}
	for i := range rows {
		parent[i] = i
		sizes[i] = 1
	}
	var root func(int) int
	root = func(i int) int {
		if parent[i] != i {
			parent[i] = root(parent[i])
		}
		return parent[i]
	}
	join := func(a, b int) {
		a, b = root(a), root(b)
		if a != b {
			if sizes[a] < sizes[b] {
				a, b = b, a
			}
			sizes[a] += sizes[b]
			parent[b] = a
			native[a] = native[a] || native[b]
		}
	}
	bind := func(key string, i int) {
		if key == "" {
			return
		}
		if previous, ok := keys[key]; ok {
			join(i, previous)
		} else {
			keys[key] = i
		}
	}
	subjects := map[string][]int{}
	for i, row := range rows {
		headers := obj(row, "raw_headers")
		marker := obj(headers, "Mail-Queue-Thread")
		thread := str(row, "thread_external_id")
		messageID := strings.TrimSpace(str(headers, "Message-ID"))
		if messageID == "" {
			messageID = str(row, "external_id")
		}
		bind("message:"+messageID, i)
		if thread != "" {
			bind("thread:"+thread, i)
			bind("message:"+thread, i)
		}
		for _, original := range []string{str(marker, "original_thread_id"), str(headers, "Original-Thread-Id")} {
			if original != "" {
				bind("thread:"+original, i)
				bind("message:"+original, i)
			}
		}
		refs := strings.Fields(str(headers, "References"))
		reply := strings.TrimSpace(str(headers, "In-Reply-To"))
		for _, ref := range refs {
			bind("message:"+ref, i)
		}
		if reply != "" {
			bind("message:"+reply, i)
		}
		strong[i] = str(marker, "basis") == "source" || len(refs) > 0 || reply != "" || strings.HasPrefix(thread, "thread-index:") ||
			(thread != "" && thread != messageID && thread != str(row, "external_id") && !strings.HasPrefix(thread, "subject:"))
		native[root(i)] = native[root(i)] || strong[i]
		if key := subjectKey(str(row, "subject")); key != "" {
			subjects[key] = append(subjects[key], i)
		}
	}
	// A generic shared title cannot merge two different native conversations.
	for _, group := range subjects {
		anchors := map[int]bool{}
		weak := []int{}
		for _, i := range group {
			if native[root(i)] {
				anchors[root(i)] = true
			} else {
				weak = append(weak, i)
			}
		}
		if len(anchors) <= 1 {
			for anchor := range anchors {
				weak = append(weak, anchor)
			}
		}
		for i := 1; i < len(weak); i++ {
			join(weak[0], weak[i])
		}
	}
	groups := map[int][]int{}
	for i := range rows {
		groups[root(i)] = append(groups[root(i)], i)
	}
	existing := map[string]M{}
	for _, thread := range q.rows("SELECT thread_external_id,event_count,last_event_at FROM conversation_threads WHERE source_id=$1", sourceID) {
		existing[str(thread, "thread_external_id")] = thread
	}
	updates := []M{}
	affected := map[string]bool{}
	for _, group := range groups {
		positions := mailQueuePositions(rows, group)
		basis := "subject"
		target := ""
		active := map[string]bool{}
		for _, i := range group {
			row := rows[i]
			if strong[i] {
				basis = "source"
			}
			if (mailQueueActiveRow(row) || boolean(row, "claimed")) && str(row, "thread_external_id") != "" {
				active[str(row, "thread_external_id")] = true
			}
		}
		// Existing executions keep their identities. An ambiguous join waits for them.
		if len(active) > 1 {
			continue
		}
		for key := range active {
			target = key
		}
		if target == "" {
			for _, i := range group {
				row := rows[i]
				if num(obj(obj(row, "raw_headers"), "Subject-Thread-Match"), "version") == 2 && str(row, "thread_external_id") != "" {
					target = str(row, "thread_external_id")
					break
				}
			}
		}
		if target == "" && basis == "source" {
			for _, i := range group {
				if strong[i] && str(rows[i], "thread_external_id") != "" {
					target = str(rows[i], "thread_external_id")
					break
				}
			}
		}
		if target == "" {
			target = subjectKey(str(rows[group[0]], "subject"))
		}
		if target == "" {
			target = str(rows[group[0]], "thread_external_id")
		}
		if target == "" {
			target = str(rows[group[0]], "external_id")
		}
		if target == "" {
			target = str(rows[group[0]], "id")
		}
		indexed := existing[target]
		last := timestamp(rows[group[len(group)-1]]["occurred_at"])
		stored := timestamp(indexed["last_event_at"])
		if indexed == nil || num(indexed, "event_count") != float64(len(group)) || last == nil || stored == nil || !last.Equal(*stored) {
			affected[target] = true
		}
		for _, i := range group {
			row := rows[i]
			headers := obj(row, "raw_headers")
			old := str(row, "thread_external_id")
			prior := obj(headers, "Mail-Queue-Thread")
			if old == target && num(prior, "version") == mailQueueThreadVersion && str(prior, "basis") == basis && str(prior, "thread_id") == target && prior["position"] != nil && num(prior, "position") == float64(positions[i]) {
				continue
			}
			if mailQueueActiveRow(row) || boolean(row, "claimed") {
				continue
			}
			original := str(prior, "original_thread_id")
			if original == "" {
				original = str(headers, "Original-Thread-Id")
			}
			if original == "" {
				original = old
			}
			headers["Mail-Queue-Thread"] = M{"version": mailQueueThreadVersion, "basis": basis, "thread_id": target, "original_thread_id": original, "position": positions[i]}
			updates = append(updates, M{"id": row["id"], "thread": target, "headers": headers, "key": subjectKey(str(row, "subject"))})
			if old != target {
				affected[old] = true
				affected[target] = true
			}
		}
	}
	// One bounded update per packet, with no waits on rows used by active work.
	for offset := 0; offset < len(updates); offset += 500 {
		batch := updates[offset:min(offset+500, len(updates))]
		q.exec(`WITH changes AS (SELECT * FROM jsonb_to_recordset($1::jsonb) AS x(id uuid,thread text,headers jsonb,key text)),
   available AS (SELECT e.id FROM communication_events e JOIN changes c ON c.id=e.id
    WHERE (e.analysis_state<>'PROCESSING' OR e.updated_at<now()-interval '15 minutes') FOR NO KEY UPDATE OF e SKIP LOCKED)
   UPDATE communication_events e SET thread_external_id=c.thread,subject_key=c.key,raw_headers=c.headers,updated_at=CASE WHEN e.analysis_state='PROCESSING' THEN e.updated_at ELSE now() END
   FROM changes c,available a WHERE e.id=c.id AND e.id=a.id`, workflowJSON(batch))
	}
	keysToRebuild := []string{}
	for key := range affected {
		keysToRebuild = append(keysToRebuild, key)
	}
	sort.Strings(keysToRebuild)
	for _, key := range keysToRebuild {
		q.rebuildThread(M{"source_id": sourceID, "source_type": rows[0]["source_type"], "thread_external_id": key}, M{})
	}
}

func (q *request) prepareQueuedMail() {
	sources := q.rows(`SELECT s.id FROM communication_sources s WHERE NOT s.sync_in_progress
  AND EXISTS(SELECT 1 FROM communication_events e WHERE e.source_id=s.id AND e.event_type='email'
   AND e.analysis_state NOT IN ('SKIPPED','IGNORED') AND NOT e.is_mailing
   AND (coalesce(e.raw_headers::jsonb->'Mail-Queue-Thread'->>'version','')<>'1' OR coalesce(e.raw_headers::jsonb->'Mail-Queue-Thread'->>'thread_id','') IS DISTINCT FROM e.thread_external_id OR coalesce(e.raw_headers::jsonb->'Mail-Queue-Thread'->>'position','') !~ '^[0-9]{1,10}$'))
  ORDER BY s.id LIMIT 8`)
	for _, source := range sources {
		locked, err := q.db.Query(q.Context, `SELECT id FROM communication_sources WHERE id=$1 AND NOT sync_in_progress FOR UPDATE SKIP LOCKED`, source["id"])
		check(err)
		present := locked.Next()
		check(locked.Err())
		locked.Close()
		if present {
			q.prepareSourceMailQueue(str(source, "id"))
		}
	}
}

func mailQueueReadySQL(alias string) string {
	return `(` + alias + `.event_type<>'email' OR (` + alias + `.raw_headers::jsonb->'Mail-Queue-Thread'->>'version'='1' AND ` + alias + `.raw_headers::jsonb->'Mail-Queue-Thread'->>'thread_id'=` + alias + `.thread_external_id AND ` + alias + `.raw_headers::jsonb->'Mail-Queue-Thread'->>'position' ~ '^[0-9]{1,10}$'))`
}
func mailQueueActivitySQL(alias string) string {
	return `coalesce((SELECT t.last_event_at FROM conversation_threads t WHERE t.source_id=` + alias + `.source_id
 AND t.thread_external_id=` + alias + `.thread_external_id),` + alias + `.occurred_at)`
}

// Promoting a reply promotes its unfinished prefix, never bypassing it.
func mailQueuePrioritySQL(alias string) string {
	return `(SELECT max(p.updated_at) FROM wf_sessions p JOIN communication_events member
 ON p.id='processing-priority:events:'||member.id::text
 WHERE member.id=` + alias + `.id OR (` + alias + `.event_type='email' AND member.event_type='email'
 AND member.source_id=` + alias + `.source_id AND member.thread_external_id=` + alias + `.thread_external_id)) DESC NULLS LAST,`
}

// Kahn ordering uses the original chronological order for independent nodes,
// while explicit reply links always keep a parent before its descendants.
type mailOrderHeap []int

func (h mailOrderHeap) Len() int           { return len(h) }
func (h mailOrderHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h mailOrderHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *mailOrderHeap) Push(v any)        { *h = append(*h, v.(int)) }
func (h *mailOrderHeap) Pop() any          { a := *h; v := a[len(a)-1]; *h = a[:len(a)-1]; return v }
func mailQueuePositions(rows []M, group []int) map[int]int {
	ids := map[string]int{}
	for _, i := range group {
		ids[str(rows[i], "external_id")] = i
		if id := str(obj(rows[i], "raw_headers"), "Message-ID"); id != "" {
			ids[id] = i
		}
	}
	pending := map[int]int{}
	children := map[int][]int{}
	for _, i := range group {
		headers := obj(rows[i], "raw_headers")
		refs := append(strings.Fields(str(headers, "References")), str(headers, "In-Reply-To"), str(rows[i], "thread_external_id"))
		seen := map[int]bool{}
		for _, ref := range refs {
			if parent, ok := ids[ref]; ok && parent != i && !seen[parent] {
				seen[parent] = true
				pending[i]++
				children[parent] = append(children[parent], i)
			}
		}
	}
	ready := &mailOrderHeap{}
	heap.Init(ready)
	for _, i := range group {
		if pending[i] == 0 {
			heap.Push(ready, i)
		}
	}
	order := map[int]int{}
	for ready.Len() > 0 {
		i := heap.Pop(ready).(int)
		order[i] = len(order)
		for _, child := range children[i] {
			pending[child]--
			if pending[child] == 0 {
				heap.Push(ready, child)
			}
		}
	}
	// Malformed cyclic headers must not deadlock the entire source.
	for _, i := range group {
		if _, ok := order[i]; !ok {
			order[i] = len(order)
		}
	}
	return order
}
func mailQueuePositionSQL(alias string) string {
	return `(CASE WHEN ` + alias + `.raw_headers::jsonb->'Mail-Queue-Thread'->>'position' ~ '^[0-9]{1,10}$'
 THEN (` + alias + `.raw_headers::jsonb->'Mail-Queue-Thread'->>'position')::bigint ELSE 0 END)`
}
func mailQueuePosition(event M) int64 {
	return int64(num(obj(obj(event, "raw_headers"), "Mail-Queue-Thread"), "position"))
}

func mailQueueActiveRow(row M) bool {
	if row["analysis_state"] != "PROCESSING" {
		return false
	}
	updated := timestamp(row["updated_at"])
	return updated == nil || updated.After(time.Now().Add(-15*time.Minute))
}
