package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

func (s *Server) job(ctx context.Context, fn func(*request) bool) (worked bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("worker operation failed (%T)", v)
			if e, ok := v.(*llmFailure); ok {
				err = e
			}
			if e, ok := v.(*sourceFailure); ok {
				err = e
			}
			if e, ok := v.(*documentKnowledgeFailure); ok {
				err = e
			}
			if e, ok := v.(apiError); ok && e.Status < 500 {
				err = e
			}
		}
	}()
	tx := must(s.Pool.Begin(ctx))
	defer func() { _ = tx.Rollback(context.Background()) }()
	q := &request{Context: ctx, db: tx, server: s}
	committed := false
	finalizeFiles := func(saved bool) {
		actions := q.fileFinalizers
		q.fileFinalizers = nil
		for _, finalize := range actions {
			finalize(saved)
		}
	}
	defer func() { finalizeFiles(committed) }()
	q.checkpointSource = func(sourceID string) {
		q.enqueueNotifications()
		check(tx.Commit(ctx))
		finalizeFiles(true)
		q.notifications = nil
		workerProgress(ctx)
		tx = must(s.Pool.Begin(ctx))
		q.db = tx
		q.exec("SELECT pg_advisory_xact_lock(hashtext($1))", "source:"+sourceID)
	}
	worked = fn(q)
	q.enqueueNotifications()
	check(tx.Commit(ctx))
	committed = true
	if worked {
		workerProgress(ctx)
	}
	return worked, nil
}
func (s *Server) Worker(ctx context.Context) {
	chat, err := s.newChatProcessor(ctx)
	if err != nil {
		slog.Error("cannot initialize dedicated chat processor")
		return
	}
	defer chat.Pool.Close()
	stopWatchdog := s.startWorkerWatchdog(ctx)
	defer stopWatchdog()
	go s.maintainLLMRecent(ctx)
	go chat.maintainLLMRecent(ctx)
	go s.maintainPluginFiles(ctx)
	workflowDone := make(chan struct{})
	go func() { defer close(workflowDone); s.workflowExecutorWithChat(ctx, chat) }()
	defer func() { <-workflowDone }()
	waiting := false
	for ctx.Err() == nil {
		ready, err := s.setupWizardReady(ctx)
		if err != nil {
			slog.Error("cannot check setup wizard state", "error", err)
		} else if ready {
			if waiting {
				slog.Info("setup wizard completed; starting worker jobs")
			}
			break
		} else if !waiting {
			slog.Info("worker jobs waiting for setup wizard")
			waiting = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	if ctx.Err() != nil {
		return
	}
	s.watchdog.mu.Lock()
	s.watchdog.ready = true
	s.watchdog.mu.Unlock()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); s.listenProcessingWake(ctx) }()
	wg.Add(1)
	go func() { defer wg.Done(); chat.listenProcessingWake(ctx) }()
	wg.Add(1)
	go func() { defer wg.Done(); s.maintainRAGFolderWatch(ctx) }()
	loop := func(name string, idle time.Duration, fn func(context.Context) bool) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				var wake <-chan struct{}
				if name == "chat" || name == "chat-controls" {
					wake = chat.processingWake.snapshot()
				} else if name == "rag-folders" {
					wake = s.folderWake.snapshot()
				} else if name == "thread-topics" || name == "task-extraction" || name == "contexts" || name == "analysis-filters" {
					wake = s.processingWake.snapshot()
				}
				worked := s.runWorkerCall(ctx, name, fn)
				delay := idle
				if name == "chat" {
					if worked {
						continue
					}
					delay = chat.chatNextWake(ctx)
				}
				if worked {
					delay = 100 * time.Millisecond
				}
				select {
				case <-ctx.Done():
					return
				case <-wake:
				case <-time.After(delay):
				}
			}
		}()
	}
	wg.Add(1)
	go func() { defer wg.Done(); s.eventWorkers(ctx) }()
	loop("thread-topics", 10*time.Second, s.processThreadTopics)
	loop("chat", 2*time.Second, chat.processChatQueued)
	loop("chat-controls", time.Second, chat.processChatControls)
	loop("chat-maintenance", 15*time.Second, s.processChatMaintenance)
	loop("chat-windows", time.Minute, chat.processChatServerWindows)
	loop("task-extraction", 2*time.Second, s.processTaskExtraction)
	loop("analysis-filters", 2*time.Second, s.processFilterReconciliation)
	loop("contexts", 15*time.Second, s.processContext)
	loop("rag-index", 10*time.Second, s.processRAG)
	loop("event-embeddings", 30*time.Second, s.processEventEmbeddings)
	loop("person-directory", 5*time.Second, s.processPersonDirectory)
	loop("rag-file-extraction", 2*time.Second, s.processRAGFileExtraction)
	loop("rag-folders", 15*time.Second, s.processRAGFolder)
	loop("sources", 10*time.Second, s.syncSources)
	loop("mcp-catalog", 5*time.Second, s.syncMCPCatalog)
	loop("skill-catalogs", 2*time.Second, s.processSkillCatalog)
	loop("maintenance", 30*time.Second, s.maintenance)
	loop("notifications", 10*time.Second, s.dispatchNotifications)
	loop("meeting-mail", 5*time.Second, s.dispatchMeetingMail)
	wg.Add(1)
	go func() { defer wg.Done(); s.supervisePlugins(ctx) }()
	wg.Wait()
}

// Keep one event handler per configured LLM slot. A stopped handler finishes its
// current event before exiting, so reducing the limit never cancels analysis.
func (s *Server) eventWorkers(ctx context.Context) {
	var workers []chan struct{}
	sequence := 0
	var wg sync.WaitGroup
	defer func() {
		for _, stop := range workers {
			close(stop)
		}
		wg.Wait()
	}()
	resize := func() {
		var capacity int
		_, err := s.job(ctx, func(q *request) bool {
			capacity = int(num(obj(q.settings(), "llm"), "max_parallel_requests"))
			return false
		})
		if err != nil {
			slog.Warn("cannot read event worker capacity")
			if len(workers) > 0 {
				return
			}
			capacity = 1
		}
		capacity = max(1, min(capacity, 16))
		for len(workers) > capacity {
			last := len(workers) - 1
			close(workers[last])
			workers = workers[:last]
		}
		for len(workers) < capacity {
			stop := make(chan struct{})
			name := fmt.Sprintf("events-%d", sequence)
			sequence++
			workers = append(workers, stop)
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { s.watchdog.mu.Lock(); delete(s.watchdog.workers, name); s.watchdog.mu.Unlock() }()
				for ctx.Err() == nil {
					wake := s.processingWake.snapshot()
					select {
					case <-stop:
						return
					default:
					}
					delay := 2 * time.Second
					if s.runWorkerCall(ctx, name, s.processEvent) {
						delay = 100 * time.Millisecond
					}
					select {
					case <-ctx.Done():
						return
					case <-stop:
						return
					case <-wake:
					case <-time.After(delay):
					}
				}
			}()
		}
	}
	resize()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			resize()
		}
	}
}
func (s *Server) processEvent(ctx context.Context) bool {
	var eventID any
	var workflowID string
	attempts := 0
	worked, e := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		q.prepareQueuedMail()
		// Rank complete conversations by their newest event, then keep the
		// original chronological order inside each conversation.
		rows := q.rows(eventClaimSQL(), s.eventPreferTranscript.Load())
		if len(rows) == 0 {
			rows = q.rows(eventRequeueSQL())
		}
		if len(rows) == 0 {
			return false
		}
		event := rows[0]
		if event["analysis_state"] == "PENDING" && int(num(event, "analysis_attempts")) >= maxEventAnalysisAttempts {
			q.exec(`UPDATE communication_events SET analysis_state='FAILED',analysis_error=coalesce(analysis_error,'Ошибка обработки') || '; автоматические повторы остановлены после 8 неудачных попыток',next_analysis_at=NULL,updated_at=now() WHERE id=$1`, event["id"])
			return true
		}
		s.eventPreferTranscript.Store(event["event_type"] != "meeting_transcript")
		eventID = event["id"]
		attempts = int(num(event, "analysis_attempts")) + 1
		q.update("communication_events", eventID, M{"analysis_state": "PROCESSING", "analysis_attempts": attempts, "next_analysis_at": nil})
		q.clearProcessingPriority("events", eventID)
		return true
	})
	if e == nil && worked && eventID != nil {
		// Commit the claim so status readers can see it. The row lock in this
		// transaction prevents stale-claim recovery from taking active work.
		worked, e = s.job(ctx, func(q *request) bool {
			preview := q.rows("SELECT * FROM communication_events WHERE id=$1 AND analysis_state='PROCESSING'", eventID)
			if len(preview) == 0 {
				return false
			}
			q.lockEventThread(preview[0])
			rows := q.rows("SELECT * FROM communication_events WHERE id=$1 AND analysis_state='PROCESSING' FOR NO KEY UPDATE SKIP LOCKED", eventID)
			if len(rows) == 0 {
				return false
			}
			event := rows[0]
			if q.filtered(event) == nil {
				event = q.reconcileThread(event)
			}
			if !q.eventThreadReady(event) {
				return false
			}
			workflowID = q.workflowStartEvent(event)
			return true
		})
	}
	if e == nil && workflowID != "" {
		s.drainWorkflow(ctx, workflowID)
	}
	if e != nil && eventID != nil {
		detail := "Ошибка обработки; будет повторено"
		var failure *llmFailure
		if errors.As(e, &failure) {
			detail = failure.Error() + "; будет повторено"
		}
		// Cancellation must also release a committed claim during shutdown.
		retryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if eventRetryStops(attempts, failure != nil && failure.terminal) {
			stopReason := fmt.Sprintf("Автоматические повторы остановлены после %d неудачных попыток", maxEventAnalysisAttempts)
			if failure != nil {
				stopReason = failure.Error()
			}
			_, updateErr := s.Pool.Exec(retryCtx, "UPDATE communication_events SET analysis_state='FAILED',analysis_error=$2,next_analysis_at=NULL,updated_at=now() WHERE id=$1 AND analysis_state='PROCESSING'", eventID, stopReason)
			if updateErr != nil {
				slog.Error("cannot mark event failed")
			}
			slog.Warn("event analysis stopped", "event_id", eventID, "reason", stopReason)
			return true
		}
		delay := eventRetryDelay(attempts)
		_, updateErr := s.Pool.Exec(retryCtx, "UPDATE communication_events SET analysis_state='PENDING',analysis_error=$2,analysis_attempts=$3,next_analysis_at=$4,updated_at=now() WHERE id=$1 AND analysis_state IN ('PENDING','PROCESSING','COMPLETED')", eventID, detail, attempts, time.Now().Add(delay))
		if updateErr != nil {
			slog.Error("cannot schedule event retry")
		}
		slog.Warn("event retry scheduled", "event_id", eventID, "attempt", attempts, "reason", detail)
	}
	return worked
}

// A second handler may claim the next message before the first claim commits.
// Serialize analysis of a mail thread and return that message to the queue
// until its older message has finished, preserving the previous summary.
func (q *request) lockEventThread(event M) {
	if event["event_type"] != "email" {
		return
	}
	key := subjectKey(str(event, "subject"))
	if key == "" {
		key = str(event, "thread_external_id")
	}
	if key != "" {
		// reconcileThread may update every message with this subject. Take the
		// advisory lock before the row lock to avoid an inverted lock order.
		q.exec("SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))", str(event, "source_id"), "event-thread:"+key)
	}
}
func (q *request) eventThreadReady(event M) bool {
	if event["event_type"] != "email" {
		return true
	}
	thread := str(event, "thread_external_id")
	subject := str(event, "subject")
	if thread == "" && subject == "" {
		return true
	}
	blocked := q.one(`SELECT EXISTS (
		SELECT 1 FROM communication_events earlier
		WHERE earlier.source_id=$1 AND earlier.id<>$2 AND earlier.event_type='email'
		AND (($3<>'' AND earlier.thread_external_id=$3) OR ($3='' AND $4<>'' AND earlier.subject=$4))
		AND `+eventBlockingSQL("earlier", true)+`
		AND (`+mailQueuePositionSQL("earlier")+`,earlier.occurred_at,earlier.id)<($6::bigint,$5,$2)
	) AS blocked`, event["source_id"], event["id"], thread, subject, event["occurred_at"], mailQueuePosition(event))
	prepared := obj(obj(event, "raw_headers"), "Mail-Queue-Thread")
	if !boolean(blocked, "blocked") && str(prepared, "thread_id") == thread {
		return true
	}
	q.update("communication_events", event["id"], M{"analysis_state": "PENDING", "analysis_attempts": max(0, int(num(event, "analysis_attempts"))-1), "next_analysis_at": time.Now().Add(time.Second)})
	return false
}
func (q *request) identity() ([]string, []string) {
	names := stringsArray(obj(q.settings(), "identity")["names"])
	addresses := []string{}
	seen := map[string]bool{}
	for _, source := range q.rows("SELECT settings FROM communication_sources") {
		for _, key := range []string{"primary_smtp_address", "username"} {
			for _, a := range parseAddresses(str(obj(source, "settings"), key)) {
				if !seen[a] {
					seen[a] = true
					addresses = append(addresses, a)
				}
			}
		}
	}
	return names, addresses
}
func parseAddresses(s string) []string {
	addresses, e := mail.ParseAddressList(s)
	if e != nil {
		if strings.Contains(s, "@") && !strings.ContainsAny(s, " <>\t\n") {
			return []string{strings.ToLower(s)}
		}
		return nil
	}
	out := []string{}
	for _, a := range addresses {
		out = append(out, strings.ToLower(a.Address))
	}
	return out
}
func normalizeName(s string) string { return strings.ReplaceAll(strings.ToLower(clean(s)), "ё", "е") }
func hasName(text, name string) bool {
	tokens := regexp.MustCompile(`[\pL\pN_-]+`).FindAllString(normalizeName(text), -1)
	needle := " " + normalizeName(name) + " "
	return strings.Contains(" "+strings.Join(tokens, " ")+" ", needle)
}
func (q *request) assignment(event M, previous ...M) M {
	names, addresses := q.identity()
	return assignmentSignals(event, names, addresses, previous)
}
func (q *request) filtered(event M) M {
	return q.filteredWithSettings(event, obj(q.settings(), "analysis_filters"))
}

func (q *request) filteredWithSettings(event, filters M) M {
	if filter := q.secretaryMailFilter(event); filter != nil {
		return filter
	}
	headers := obj(event, "raw_headers")
	subject := strings.ToLower(str(event, "subject"))
	if auto := strings.ToLower(str(headers, "Auto-Submitted")); (auto != "" && auto != "no") || str(headers, "X-Autoreply") != "" || str(headers, "X-Autorespond") != "" {
		return M{"kind": "automatic_reply", "value": "Auto-Submitted", "state": "IGNORED"}
	}
	if regexp.MustCompile(`(?i)^\s*(automatic\s+reply|auto[ -]?reply|out\s+of\s+office|ooo|автоматический\s+ответ|автоответ|нет\s+на\s+рабочем\s+месте)\s*[:\-]`).MatchString(subject) {
		return M{"kind": "automatic_reply", "value": subject, "state": "IGNORED"}
	}
	if strings.EqualFold(str(headers, "Calendar-Method"), "REPLY") {
		return M{"kind": "meeting_response", "value": subject, "state": "IGNORED"}
	}
	if regexp.MustCompile(`(?i)^\s*(accepted|declined|tentative|принято|отклонено|предварительно|под вопросом)\s*:`).MatchString(subject) {
		if !regexp.MustCompile(`(?i)(итоги|по итогам|протокол|договорил|решили|решения|follow.up|agreed|decided|action items)`).MatchString(str(event, "body")) {
			return M{"kind": "meeting_response", "value": subject, "state": "IGNORED"}
		}
	}
	for _, word := range stringsArray(filters["stop_words"]) {
		if strings.Contains(strings.ToLower(subject+"\n"+str(event, "body")), strings.ToLower(word)) {
			return M{"kind": "stop_word", "value": word, "state": "SKIPPED"}
		}
	}
	allAddresses := parseAddresses(str(event, "author"))
	data := must(json.Marshal(event["participants"]))
	var participants []M
	check(json.Unmarshal(data, &participants))
	for _, p := range participants {
		allAddresses = append(allAddresses, parseAddresses(str(p, "address"))...)
	}
	for _, excluded := range stringsArray(filters["excluded_addresses"]) {
		for _, a := range allAddresses {
			for _, b := range parseAddresses(excluded) {
				if a == b {
					return M{"kind": "address", "value": excluded, "state": "SKIPPED"}
				}
			}
		}
	}
	return nil
}
func (q *request) attachmentTexts(event M) []string {
	out := []string{}
	cfg := obj(q.settings(), "document_parser")
	for _, a := range q.rows("SELECT * FROM attachments WHERE event_id=$1", event["id"]) {
		if a["extraction_state"] == "EXTRACTED" {
			if text := str(a, "extracted_text"); text != "" {
				out = append(out, text)
			}
			continue
		}
		path := str(a, "storage_path")
		suffix := strings.ToLower(filepath.Ext(path))
		if suffix != ".pdf" && suffix != ".docx" && suffix != ".xlsx" {
			q.update("attachments", a["id"], M{"extraction_state": "UNSUPPORTED"})
			continue
		}
		data, e := os.ReadFile(path)
		if e != nil || len(data) > int(num(cfg, "max_bytes")) {
			q.update("attachments", a["id"], M{"extraction_state": "FAILED", "extraction_error": "Attachment unavailable or exceeds size limit"})
			continue
		}
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part := must(writer.CreateFormFile("file", filepath.Base(path)))
		_, e = part.Write(data)
		check(e)
		check(writer.Close())
		req := must(http.NewRequestWithContext(q.Context, "POST", strings.TrimRight(q.server.Config.ParserURL, "/")+"/extract", &body))
		req.Header.Set("Content-Type", writer.FormDataContentType())
		client := http.Client{Timeout: time.Duration(num(cfg, "timeout_seconds")) * time.Second}
		response, e := client.Do(req)
		if e != nil {
			panic(e)
		}
		var result M
		e = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result)
		response.Body.Close()
		check(e)
		if response.StatusCode != 200 {
			panic(fmt.Errorf("document parser HTTP %d", response.StatusCode))
		}
		text := bounded(str(result, "text"), int(num(cfg, "max_characters")))
		q.update("attachments", a["id"], M{"extraction_state": "EXTRACTED", "extracted_text": text, "extraction_error": nil})
		out = append(out, text)
	}
	return out
}
func (q *request) analyzeEvent(event M) {
	env := workflowEventEnvelope(event)
	for _, stage := range []string{"prepare", "analyze", "tasks", "meeting_summary", "save", "delegations", "plan"} {
		if q.workflowEventStage(stage, env) {
			return
		}
	}
}

func (q *request) taskCandidate(event, candidate, assignment M, addresses, names []string, llm M, previous ...M) M {
	if candidate["assignee"] == "other" {
		return nil
	}
	address := strings.ToLower(str(candidate, "assignee_address"))
	if address != "" {
		found := false
		for _, a := range addresses {
			found = found || a == address
		}
		if !found {
			return nil
		}
	}
	validateTask(candidate, true)
	evidence := clean(str(candidate, "evidence"))
	if event["event_type"] == "email" {
		quote := normalizedQuote(evidence)
		current := currentEmailText(event, str(event, "body"))
		if len([]rune(quote)) < 8 || !strings.Contains(strings.ToLower(clean(current)), strings.ToLower(evidence)) {
			return nil
		}
		mentions := regexp.MustCompile(`(?:^|[\s(«"'])@([\pL][\pL-]*)`)
		for _, line := range append(strings.Split(current, "\n"), evidence) {
			if line != evidence && !strings.Contains(strings.ToLower(clean(line)), strings.ToLower(evidence)) {
				continue
			}
			for _, mention := range mentions.FindAllStringSubmatch(line, -1) {
				if ownerIdentity(mention[1], names, addresses, assignmentRoster(event, previous)) != "user" {
					return nil
				}
			}
		}
	}
	assignmentEvidence := clean(str(candidate, "assignment_evidence"))
	owner := taskOwner(event, evidence, names, addresses, previous...)
	if owner == "other" || owner == "stale" {
		return nil
	}
	if event["event_type"] == "meeting_transcript" {
		owner = transcriptOwner(event, assignmentEvidence, evidence, names, addresses)
		if owner == "other" || owner == "unproven" {
			return nil
		}
	}
	for _, match := range regexp.MustCompile(`[\pL\pN._%+\-]+@[\pL\pN.\-]+`).FindAllString(assignmentEvidence, -1) {
		own := false
		for _, a := range addresses {
			own = own || strings.EqualFold(match, a)
		}
		if !own {
			return nil
		}
	}
	duplicate := q.rows("SELECT t.* FROM tasks t JOIN communication_events e ON e.id=t.source_event_id WHERE lower(coalesce(t.analysis_title,t.title))=lower($1) AND e.source_id=$2 AND (($3::text IS NOT NULL AND e.thread_external_id=$3) OR ($3::text IS NULL AND t.source_event_id=$4)) AND (t.status NOT IN ('CANCELLED','COMPLETED') OR t.source_event_id=$4) ORDER BY t.created_at,t.id LIMIT 1", candidate["title"], event["source_id"], event["thread_external_id"], event["id"])
	if len(duplicate) > 0 {
		task := duplicate[0]
		update := M{}
		if task["source_event_id"] == event["id"] {
			q.copyAnalyzedImportance(update, candidate)
		}
		if event["event_type"] == "email" && event["direction"] == "INCOMING" && task["status"] != "CANCELLED" && task["status"] != "COMPLETED" && !boolean(task, "manually_created") {
			previous := q.get("communication_events", str(task, "source_event_id"))
			incoming, old := timestamp(event["occurred_at"]), timestamp(previous["occurred_at"])
			if incoming != nil && old != nil && incoming.After(*old) {
				update = M{"source_event_id": event["id"], "evidence": candidate["evidence"], "confidence": candidate["confidence"]}
				q.copyAnalyzedImportance(update, candidate)
				if task["edited_at"] == nil && str(candidate, "description") != "" {
					update["description"] = candidate["description"]
				}
				if task["due_at"] == nil {
					update["due_at"] = q.normalizeDue(candidate["due_at"])
				}
			}
		}
		if len(update) > 0 {
			return q.updateTask(task["id"], update)
		}
		return task
	}
	if !q.initialAssignmentAllowed(event) {
		return nil
	}
	auto := owner != "uncertain" && candidate["assignee"] == "user" && !boolean(assignment, "name_ambiguous") && num(candidate, "confidence") >= num(llm, "auto_create_confidence")
	status := "NEEDS_CONFIRMATION"
	if auto {
		status = "NEW"
	}
	priority := str(candidate, "priority")
	if priority == "" {
		priority = "NORMAL"
	}
	headers := obj(event, "raw_headers")
	prioritySource := "LLM"
	if event["event_type"] == "email" && (strings.EqualFold(str(headers, "Importance"), "high") || strings.HasPrefix(str(headers, "X-Priority"), "1") || strings.EqualFold(str(headers, "Priority"), "urgent")) {
		priority = "HIGH"
		prioritySource = "SOURCE"
	}
	values := M{"title": candidate["title"], "description": candidate["description"], "status": status, "priority": priority, "priority_source": prioritySource, "due_at": q.normalizeDue(candidate["due_at"]), "source_event_id": event["id"], "evidence": candidate["evidence"], "confidence": candidate["confidence"], "manually_created": false}
	q.copyAnalyzedImportance(values, candidate)
	return q.createTask(values)
}
func (q *request) rebuildThread(event, analysis M) {
	rows := q.rows("SELECT * FROM communication_events e WHERE source_id=$1 AND thread_external_id=$2 AND "+visibleEvent+" ORDER BY occurred_at,id", event["source_id"], event["thread_external_id"])
	if len(rows) == 0 {
		q.exec("DELETE FROM conversation_threads WHERE source_id=$1 AND thread_external_id=$2", event["source_id"], event["thread_external_id"])
		return
	}
	first, last := rows[0], rows[len(rows)-1]
	// Index pending mail immediately, retaining the last available summary until
	// the new message has been analyzed. Never mark pending mail as summarized.
	var summary, summaryModel, summarizedAt any
	for i := len(rows) - 1; i >= 0; i-- {
		message := rows[i]
		text := str(message, "semantic_summary")
		if message["id"] == event["id"] && str(analysis, "thread_summary") != "" {
			text = str(analysis, "thread_summary")
		}
		if text != "" {
			summary = text
			summaryModel = message["analysis_model"]
			summarizedAt = message["analyzed_at"]
			break
		}
	}
	// A new message must not replace the structured overview with the older
	// per-event free-form summary while the topic worker catches up.
	if previous := q.rows("SELECT summary,summary_model,summarized_at,topic_summary_version FROM conversation_threads WHERE source_id=$1 AND thread_external_id=$2", event["source_id"], event["thread_external_id"]); len(previous) > 0 && str(previous[0], "topic_summary_version") != "" {
		summary, summaryModel, summarizedAt = previous[0]["summary"], previous[0]["summary_model"], previous[0]["summarized_at"]
	}
	last = copyMap(last)
	last["subject"] = subjectTitle(str(last, "subject"))
	people := []M{}
	seen := map[string]bool{}
	for _, message := range rows {
		for _, person := range roster(message) {
			key := strings.ToLower(str(person, "address") + str(person, "email") + str(person, "name"))
			if !seen[key] && len(people) < 100 {
				seen[key] = true
				people = append(people, person)
			}
		}
	}
	last["participants"] = people
	q.exec("INSERT INTO conversation_threads (id,source_id,source_type,thread_external_id,title,participants,summary,event_count,first_event_at,last_event_at,latest_event_id,summary_model,summarized_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT(source_id,thread_external_id) DO UPDATE SET title=EXCLUDED.title,participants=EXCLUDED.participants,summary=EXCLUDED.summary,event_count=EXCLUDED.event_count,first_event_at=EXCLUDED.first_event_at,last_event_at=EXCLUDED.last_event_at,latest_event_id=EXCLUDED.latest_event_id,summary_model=EXCLUDED.summary_model,summarized_at=EXCLUDED.summarized_at,updated_at=now()", newID(), event["source_id"], event["source_type"], event["thread_external_id"], last["subject"], must(json.Marshal(last["participants"])), summary, len(rows), first["occurred_at"], last["occurred_at"], last["id"], summaryModel, summarizedAt)
}
func (q *request) upsertMeeting(event M) {
	q.meetingAliases = nil
	calendar := obj(obj(event, "raw_headers"), "Calendar-Event")
	if str(calendar, "uid") == "" {
		return
	}
	visible := false
	calendar, visible = meetingForDisplay(calendar, q.ownMeetingAddresses())
	if !visible {
		q.exec("UPDATE meetings SET status='CANCELLED',updated_at=now() WHERE source_id=$1 AND external_uid=$2", event["source_id"], calendar["uid"])
		return
	}
	dateField(calendar, "starts_at", true)
	dateField(calendar, "ends_at", true)
	values := pick(calendar, "title", "starts_at", "ends_at", "all_day", "location", "organizer", "attendees", "status", "method")
	values["source_event_id"] = event["id"]
	values["last_event_at"] = event["occurred_at"]
	urls := mtsURLs(str(calendar, "location"), str(event, "body"), str(event, "source_url"))
	values["mts_link_keys"] = q.mtsReferenceKeys(urls)
	if len(urls) > 0 {
		values["mts_link_url"] = urls[0]
	}
	rows := q.rows("SELECT * FROM meetings WHERE source_id=$1 AND external_uid=$2 FOR UPDATE", event["source_id"], calendar["uid"])
	if len(rows) == 0 {
		values["source_id"] = event["source_id"]
		values["external_uid"] = calendar["uid"]
		meeting := q.insert("meetings", values)
		q.refreshResultLinks(meeting)
		q.workflowEmit("meeting.created", meeting)
	} else {
		previous := timestamp(rows[0]["last_event_at"])
		incoming := timestamp(event["occurred_at"])
		if previous == nil || incoming == nil || !incoming.Before(*previous) {
			meeting := q.update("meetings", rows[0]["id"], values)
			q.refreshResultLinks(meeting)
		}
	}
}
func (s *Server) processChat(ctx context.Context) bool {
	queued := ctx.Value(workflowQueueKey{}) == chatWorkflowQueue
	if !queued && s.processChatControls(ctx) {
		return true
	}
	var id any
	attempt := 0
	var live *chatLiveWriter
	var finalAnswer string
	var workflowID string
	worked, e := s.job(ctx, func(q *request) bool {
		rows := q.rows(`SELECT r.* FROM chat_requests r WHERE r.control_state='RUNNING' AND ((r.status='PENDING' AND (r.next_attempt_at IS NULL OR r.next_attempt_at<=now())) OR (r.status='PROCESSING' AND r.started_at<now()-interval '15 minutes'))
 AND (r.session_id IS NULL OR NOT EXISTS(SELECT 1 FROM chat_requests previous WHERE previous.session_id=r.session_id
 AND previous.status IN ('PENDING','PROCESSING') AND (previous.created_at,previous.id)<(r.created_at,r.id)))
 ORDER BY r.created_at,r.id FOR UPDATE OF r SKIP LOCKED LIMIT 1`)
		if len(rows) == 0 {
			return false
		}
		m := rows[0]
		id = m["id"]
		attempt = int(num(m, "attempts")) + 1
		live = &chatLiveWriter{server: s, ctx: ctx, id: id}
		live.publish(chatUpdate{Stage: "starting", Message: "Начинаю обработку вопроса"})
		if !validUUID(str(m, "session_id")) {
			// Older/imported queued requests still get an isolated source scope.
			session := q.insert("chat_sessions", M{"title": bounded(clean(str(m, "query")), 200), "tag_ids": m["tag_ids"], "all_projects": boolean(m, "all_projects")})
			m["session_id"] = session["id"]
			q.exec(`UPDATE chat_requests SET session_id=$2 WHERE id=$1`, m["id"], m["session_id"])
		}
		if m["session_id"] != nil {
			m["history"] = q.chatSessionHistory(m)
			m["attachments"] = q.chatFileContext(m)
		}
		q.updateChatRequest(id, M{"status": "PROCESSING", "started_at": time.Now(), "attempts": attempt, "history": m["history"]})
		workflowID = q.workflowStartBackground("chat.requested", "chat", str(m, "id"), m)

		return true
	})
	if e == nil && !worked {
		if queued {
			return false
		}
		if s.processChatCompaction(ctx) {
			return true
		}
		return s.processChatContextIndex(ctx)
	}
	if e == nil && workflowID != "" && !queued {
		s.drainWorkflow(ctx, workflowID)
	}
	if e == nil && worked && live != nil && finalAnswer != "" {
		live.publish(chatUpdate{Stage: "complete", Message: "Ответ готов", Answer: finalAnswer})
	}
	if e != nil && id != nil {
		probe := &request{Context: ctx, db: s.Pool, server: s}
		probe.historyEvent(id, "chat.processing_error", M{"attempt": attempt, "error": e.Error()})
		var failure *llmFailure
		if errors.As(e, &failure) && failure.terminal {
			if live != nil {
				live.publish(chatUpdate{Stage: "failed", Message: "Обработка завершилась ошибкой", Answer: ""})
			}
			_, updateErr := s.Pool.Exec(ctx, "UPDATE chat_requests SET status='FAILED',attempts=$2,error=$3,next_attempt_at=NULL,updated_at=now() WHERE id=$1", id, attempt, failure.Error())
			if updateErr != nil {
				slog.Error("cannot mark chat failed")
			}
			return true
		}
		if cause, ok := e.(apiError); ok && cause.Status == 422 {
			if live != nil {
				live.publish(chatUpdate{Stage: "failed", Message: "Не удалось обработать вопрос", Answer: ""})
			}
			_, _ = s.Pool.Exec(ctx, "UPDATE chat_requests SET status='FAILED',attempts=$2,error=$3,next_attempt_at=NULL,updated_at=now() WHERE id=$1", id, attempt, cause.Detail)
			return true
		}
		if live != nil {
			live.publish(chatUpdate{Stage: "retrying", Message: "Повторю запрос после ошибки модели", Answer: ""})
		}
		_, _ = s.Pool.Exec(ctx, "UPDATE chat_requests SET status='PENDING',attempts=$2,error='Ошибка LLM; будет повторено',next_attempt_at=$3,updated_at=now() WHERE id=$1", id, attempt, time.Now().Add(time.Duration(math.Min(30*math.Pow(2, float64(min(attempt-1, 7))), 3600))*time.Second))
	}
	return worked
}
func (s *Server) processContext(ctx context.Context) bool {
	var meetingID any
	var workflowID string
	worked, e := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		rows := q.rows("SELECT c.*,m.title,m.organizer,m.attendees FROM meeting_contexts c JOIN meetings m ON m.id=c.meeting_id WHERE m.ends_at>now() AND m.status<>'CANCELLED' AND NOT(m.id=ANY($1::uuid[])) AND (c.status='PENDING' OR (c.status<>'PROCESSING' AND c.requested_at IS NOT NULL AND c.next_refresh_at<=now())) ORDER BY "+processingPrioritySQL("contexts", "c.meeting_id")+" m.starts_at FOR UPDATE OF c SKIP LOCKED LIMIT 1", q.hiddenCalendarMeetingIDs())
		if len(rows) == 0 {
			return false
		}
		m := rows[0]
		meetingID = m["meeting_id"]
		if _, visible := meetingForDisplay(m, q.ownMeetingAddresses()); !visible {
			q.exec("UPDATE meeting_contexts SET status='NOT_REQUESTED',requested_at=NULL,next_refresh_at=NULL,notify_after=NULL,updated_at=now() WHERE meeting_id=$1", meetingID)
			return true
		}
		m["generation"] = newID()
		q.exec("UPDATE meeting_contexts SET status='PROCESSING',started_at=now(),generation=$2 WHERE meeting_id=$1", m["meeting_id"], m["generation"])
		q.clearProcessingPriority("contexts", meetingID)
		workflowID = q.workflowStartBackground("meeting_context.requested", "meeting_context", str(m, "meeting_id"), m)

		return true
	})
	if e == nil && workflowID != "" {
		s.drainWorkflow(ctx, workflowID)
	}
	if e != nil {
		var failure *llmFailure
		if meetingID != nil && errors.As(e, &failure) && failure.terminal {
			_, updateErr := s.Pool.Exec(ctx, "UPDATE meeting_contexts SET status='FAILED',error=$2,next_refresh_at=NULL,updated_at=now() WHERE meeting_id=$1", meetingID, failure.Error())
			if updateErr != nil {
				slog.Error("cannot mark meeting context failed")
			}
			return true
		}
		slog.Warn("meeting context retry pending")
	}
	return worked
}

// Repair archives imported by versions that indexed threads only after LLM analysis.
// Bounded batches also allow an interrupted repair to resume without changing mail cursors.
func (q *request) indexMissingThreads() {
	rows := q.rows("SELECT DISTINCT ON (e.source_id,e.thread_external_id) e.* FROM communication_events e WHERE " + visibleEvent + " AND NULLIF(e.thread_external_id,'') IS NOT NULL AND NOT EXISTS (SELECT 1 FROM conversation_threads t WHERE t.source_id=e.source_id AND t.thread_external_id=e.thread_external_id) ORDER BY e.source_id,e.thread_external_id,e.occurred_at DESC,e.id DESC LIMIT 1000")
	for _, event := range rows {
		q.rebuildThread(event, M{})
	}
}

func (s *Server) maintenance(ctx context.Context) bool {
	// Keep archive repair outside the plan lock: analysis can update threads
	// before taking that lock, so sharing a transaction would invert lock order.
	if _, err := s.job(ctx, func(q *request) bool { q.indexMissingThreads(); return false }); err != nil {
		slog.Warn("mail thread indexing will be retried")
	}
	if _, err := s.job(ctx, func(q *request) bool { q.linkUnmatchedTranscripts(); return false }); err != nil {
		slog.Warn("transcript calendar linking will be retried")
	}
	_, e := s.job(ctx, func(q *request) bool {
		q.exec("SELECT pg_advisory_xact_lock($1)", taskWriteLock)
		now := q.now()
		settings := q.settings()
		plans := q.rows("SELECT * FROM daily_plans WHERE plan_date=$1", now.Format("2006-01-02"))
		if len(plans) == 0 && now.Format("15:04") >= str(obj(settings, "calendar"), "daily_plan_time") {
			plan := q.rebuildPlan()
			if boolean(obj(settings, "notifications"), "daily_summary") {
				q.notifications = append(q.notifications, [2]string{"DAILY_PLAN_READY", str(plan, "id")})
			}
		} else if len(plans) > 0 {
			generated := timestamp(plans[0]["generated_at"])
			if generated == nil || now.Sub(*generated) >= time.Duration(num(obj(settings, "worker"), "ranking_interval_seconds"))*time.Second {
				q.rebuildPlan()
			}
		}
		ownMeetings := q.ownMeetingAddresses()
		for _, m := range q.rows("SELECT id,organizer,attendees FROM meetings WHERE starts_at<$1 AND ends_at>$2 AND status<>'CANCELLED' AND NOT(id=ANY($3::uuid[]))", time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()), now, q.hiddenCalendarMeetingIDs()) {
			if _, visible := meetingForDisplay(m, ownMeetings); !visible {
				continue
			}
			q.meetingContext(str(m, "id"), false)
			q.exec("UPDATE meeting_contexts SET status='PENDING',updated_at=now() WHERE meeting_id=$1 AND status='NOT_REQUESTED'", m["id"])
		}
		for _, r := range q.rows("SELECT r.* FROM reminders r JOIN tasks t ON t.id=r.task_id WHERE r.enabled AND r.sent_at IS NULL AND r.remind_at<=now() AND t.status NOT IN ('COMPLETED','CANCELLED') FOR UPDATE OF r SKIP LOCKED") {
			if q.notify("TASK_REMINDER", str(r, "task_id")) > 0 {
				q.update("reminders", r["id"], M{"sent_at": time.Now()})
			}
		}
		dueUntil := now.Add(time.Duration(num(obj(settings, "notifications"), "due_soon_minutes")) * time.Minute)
		for _, task := range q.rows("SELECT * FROM tasks WHERE status IN ('NEW','IN_PROGRESS') AND due_at>$1 AND due_at<=$2 AND due_reminder_sent_at IS NULL FOR UPDATE SKIP LOCKED", now, dueUntil) {
			if q.notify("TASK_DUE_SOON", str(task, "id")) > 0 {
				q.updateTask(task["id"], M{"due_reminder_sent_at": now})
			}
		}
		{
			date := now.Format("2006-01-02")
			for _, task := range q.rows("SELECT * FROM tasks WHERE status IN ('NEW','IN_PROGRESS') AND due_at<$1 AND (overdue_notification_date IS NULL OR ($3 AND overdue_notification_date<>$2)) FOR UPDATE SKIP LOCKED", now, date, boolean(obj(settings, "notifications"), "daily_summary") && now.Hour() >= int(num(obj(settings, "notifications"), "overdue_repeat_hour"))) {
				if q.notify("TASK_OVERDUE", str(task, "id")) > 0 {
					q.updateTask(task["id"], M{"overdue_notification_date": date})
				}
			}
		}
		for _, context := range q.rows("SELECT c.meeting_id,m.status,m.ends_at,m.organizer,m.attendees FROM meeting_contexts c JOIN meetings m ON m.id=c.meeting_id WHERE c.notify_after<=now() AND c.status IN ('READY','EMPTY') FOR UPDATE OF c SKIP LOCKED") {
			var next any = time.Now().Add(5 * time.Minute)
			_, visible := meetingForDisplay(context, ownMeetings)
			duplicate := q.canonicalCalendarMeetingID(str(context, "meeting_id")) != str(context, "meeting_id")
			if duplicate || !visible || context["status"] == "CANCELLED" || !timestamp(context["ends_at"]).After(time.Now()) || q.notify("MEETING_CONTEXT_READY", str(context, "meeting_id")) > 0 {
				next = nil
			}
			q.exec("UPDATE meeting_contexts SET notify_after=$2 WHERE meeting_id=$1", context["meeting_id"], next)
		}

		return false
	})
	if e != nil {
		slog.Warn("maintenance failed")
	}
	return false
}

// Maintenance records intent in the same transaction as reminder markers.
func (q *request) notify(kind, id string) int {
	q.notifications = append(q.notifications, [2]string{kind, id})
	return 1
}
