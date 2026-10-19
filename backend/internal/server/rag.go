package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Embeddings use a dedicated endpoint and never acquire a generative LLM slot.
const ragDimensions = 768

func (q *request) ragReturning(sql string, args ...any) M {
	sql = strings.Replace(sql, "SELECT * FROM changed", "SELECT row_to_json(changed) FROM changed", 1)
	var raw []byte
	check(q.db.QueryRow(q.Context, sql, args...).Scan(&raw))
	var row M
	check(json.Unmarshal(raw, &row))
	return row
}

func ragProfile() string {
	spec := embeddingFromContext(context.Background())
	return "external:" + ragDigest(spec.endpoint+"\n"+spec.model+"\n"+spec.revision) + ":768:search-v1:chunk-1800-200"
}

func ragVectorAvailable(q *request) bool {
	return boolean(q.one("SELECT EXISTS(SELECT 1 FROM pg_extension WHERE extname='vector') AS available"), "available")
}

func ragDigest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

type ragChunk struct {
	Text       string
	Start, End int
}

func ragSplit(text string) []ragChunk {
	runes := []rune(text)
	chunks := []ragChunk{}
	for start := 0; start < len(runes); {
		end := min(start+1800, len(runes))
		if end < len(runes) {
			for n := end; n > start+900; n-- {
				if runes[n-1] == '\n' {
					end = n
					break
				}
			}
		}
		if strings.TrimSpace(string(runes[start:end])) != "" {
			chunks = append(chunks, ragChunk{string(runes[start:end]), start, end})
		}
		if end == len(runes) {
			break
		}
		start = max(start+1, end-200)
	}
	return chunks
}

func ragEmbed(ctx context.Context, texts []string, query bool) ([][]float32, error) {
	profile, err := ragCurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	return ragEmbedProfile(ctx, texts, query, profile)
}

func ragEmbedProfile(ctx context.Context, texts []string, query bool, profile string) ([][]float32, error) {
	return ragEmbedProfileTimeout(ctx, texts, query, profile, 60*time.Second)
}

func ragEmbedProfileTimeout(ctx context.Context, texts []string, query bool, profile string, timeout time.Duration) ([][]float32, error) {
	if !embeddingFromContext(ctx).managed || len(texts) <= 1 {
		return ragEmbedBatch(ctx, texts, query, profile, timeout)
	}
	// The bundled CPU encoder runs sequences one at a time. Give each input
	// its own deadline and let interactive queries run between index chunks.
	vectors := make([][]float32, 0, len(texts))
	for _, text := range texts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch, err := ragEmbedBatch(ctx, []string{text}, query, profile, timeout)
		if err != nil {
			return nil, err
		}
		vectors = append(vectors, batch...)
	}
	return vectors, nil
}

func ragEmbedBatch(ctx context.Context, texts []string, query bool, profile string, timeout time.Duration) (vectors [][]float32, err error) {
	spec := embeddingFromContext(ctx)
	if spec.err != nil {
		return nil, spec.err
	}
	endpoint := spec.endpoint
	if endpoint == "" {
		return nil, fmt.Errorf("embedding endpoint not configured")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("invalid embedding endpoint")
	}
	var measurement llmMeasurement
	var recentID int64
	var telemetry *Server
	outcome := "success"
	if trace, ok := ctx.Value(embeddingTraceKey{}).(embeddingTrace); ok && trace.server != nil {
		telemetry = trace.server
		requestType := trace.requestType
		if requestType == "" {
			requestType = "embedding_index"
			if query {
				requestType = "embedding_search"
			}
		}
		cfg := M{"provider": "llama.cpp", "model": spec.model, "connection_id": "embedding"}
		if !spec.managed {
			cfg["provider"] = "external"
		}
		recentID = telemetry.startLLMRecent(requestType, "", M{"subject": trace.subject}, "", nil)
		telemetry.annotateLLMRecent(recentID, cfg)
		telemetry.setLLMRecentRunning(recentID, 0)
		measurement.started = time.Now()
		defer func() {
			if err != nil && outcome == "success" {
				outcome = "invalid_response"
			}
			telemetry.finishLLMRecent(recentID, measurement, outcome)
			telemetry.recordLLMMetric(cfg, requestType, measurement, outcome)
		}()
	}
	inputs := make([]string, len(texts))
	for i, t := range texts {
		if query {
			inputs[i] = "task: search result | query: " + t
		} else {
			inputs[i] = "title: none | text: " + t
		}
	}
	payload := M{"model": spec.model, "input": inputs, "encoding_format": "float", "dimensions": ragDimensions}
	if spec.managed {
		payload["priority"] = "background"
		if query {
			payload["priority"] = "interactive"
		}
	}
	body, _ := json.Marshal(payload)
	measurement.inputBytes = len(body)
	if telemetry != nil {
		telemetry.setLLMRecentInputBytes(recentID, measurement.inputBytes)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if spec.key != "" {
		req.Header.Set("Authorization", "Bearer "+spec.key)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	measurement.httpRequests = 1
	response, err := client.Do(req)
	if err != nil {
		outcome = "connection_error"
		if ctx.Err() == context.DeadlineExceeded {
			outcome = "timeout"
		} else if ctx.Err() == context.Canceled {
			outcome = "cancelled"
		}
		return nil, fmt.Errorf("embedding service unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		outcome = "http_error"
		return nil, fmt.Errorf("embedding service returned %d", response.StatusCode)
	}
	inputTokens := int64(0)
	for _, text := range inputs {
		inputTokens += int64(genericTokenCount(text))
	}
	outputTokens := int64(0)
	measurement.inputTokens = &inputTokens
	measurement.outputTokens = &outputTokens
	measurement.inputTokensEstimated = true
	var result struct {
		Usage   M      `json:"usage"`
		Profile string `json:"profile"`
		Data    []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	var outputBytes byteCounter
	decodeErr := json.NewDecoder(io.TeeReader(io.LimitReader(response.Body, 4<<20), &outputBytes)).Decode(&result)
	measurement.outputBytes = int(outputBytes)
	measurement.observe(M{"usage": result.Usage})
	if decodeErr != nil || len(result.Data) != len(texts) {
		return nil, fmt.Errorf("invalid embedding response")
	}
	if spec.managed && (result.Profile == "" || result.Profile+":search-v1:chunk-1800-200" != profile) {
		return nil, fmt.Errorf("embedding model changed; retry required")
	}
	vectors = make([][]float32, len(texts))
	for _, row := range result.Data {
		if row.Index < 0 || row.Index >= len(texts) || vectors[row.Index] != nil || len(row.Embedding) != ragDimensions {
			return nil, fmt.Errorf("invalid embedding dimensions or index")
		}
		var norm float64
		for _, v := range row.Embedding {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return nil, fmt.Errorf("non-finite embedding")
			}
			norm += float64(v) * float64(v)
		}
		if norm == 0 {
			return nil, fmt.Errorf("zero embedding")
		}
		norm = math.Sqrt(norm)
		for i := range row.Embedding {
			row.Embedding[i] = float32(float64(row.Embedding[i]) / norm)
		}
		vectors[row.Index] = row.Embedding
	}
	return vectors, nil
}

type byteCounter int

func (counter *byteCounter) Write(data []byte) (int, error) {
	*counter += byteCounter(len(data))
	return len(data), nil
}

func (q *request) ragReconcile() {
	q.exec(`WITH stale AS (SELECT m.* FROM memory_entries m JOIN rag_documents d ON d.id=m.origin_document_id
        WHERE m.origin_version<>d.version AND m.status='ACTIVE' FOR UPDATE OF m),
      history AS (INSERT INTO memory_history(entry_id,revision,snapshot) SELECT id,revision,to_jsonb(stale) FROM stale)
      UPDATE memory_entries m SET status='REVIEW',revision=m.revision+1,updated_at=now() FROM stale WHERE m.id=stale.id`)
	q.exec(`DELETE FROM rag_documents d WHERE d.kind='memory' AND NOT EXISTS
      (SELECT 1 FROM memory_entries m WHERE m.id::text=d.origin_id)`)
}

func (q *request) ragPutDocument(kind, id, source, folder, title, content string, metadata M) M {
	var sourceID, folderID any
	if source != "" {
		sourceID = source
	}
	if folder != "" {
		folderID = folder
	}
	return q.ragReturning(`WITH changed AS (INSERT INTO rag_documents(kind,origin_id,source_id,folder_id,title,content,version,metadata)
      VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(kind,origin_id) DO UPDATE SET
      title=excluded.title,content=excluded.content,version=excluded.version,metadata=excluded.metadata,
      state=CASE WHEN rag_documents.version<>excluded.version THEN 'PENDING' ELSE rag_documents.state END,
      attempts=CASE WHEN rag_documents.version<>excluded.version THEN 0 ELSE rag_documents.attempts END,
      retry_at=CASE WHEN rag_documents.version<>excluded.version THEN NULL ELSE rag_documents.retry_at END,
      updated_at=CASE WHEN rag_documents.version<>excluded.version THEN now() ELSE rag_documents.updated_at END
      RETURNING *) SELECT * FROM changed`, kind, id, sourceID, folderID, title, content, ragDigest(title+"\n"+content), must(json.Marshal(metadata)))
}

func (s *Server) processRAG(ctx context.Context) bool {
	worked, err := s.job(ctx, func(q *request) bool {
		embeddingContext := q.ragContext()
		profile, profileErr := ragCurrentProfile(embeddingContext)
		q.ragReconcile()
		rows := q.rows(`SELECT * FROM rag_documents WHERE
          (state='PENDING' OR (state='FAILED' AND retry_at<=now()) OR (state='READY' AND $1<>'' AND profile<>$1))
          AND (source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=source_id AND s.enabled))
          AND (folder_id IS NULL OR EXISTS(SELECT 1 FROM rag_folders f WHERE f.id=folder_id AND f.enabled))
          ORDER BY updated_at LIMIT 1 FOR UPDATE SKIP LOCKED`, profile)
		if len(rows) == 0 {
			return false
		}
		doc := rows[0]
		embeddingContext = withEmbeddingTrace(embeddingContext, "embedding_index", str(doc, "title"))
		chunks := ragSplit(str(doc, "content"))
		// Build the lexical representation even when the embedding service is down.
		q.exec("DELETE FROM rag_chunks WHERE document_id=$1", doc["id"])
		for i, c := range chunks {
			q.exec(`INSERT INTO rag_chunks(document_id,ordinal,start_offset,end_offset,content,version)
          VALUES($1,$2,$3,$4,$5,$6)`, doc["id"], i, c.Start, c.End, c.Text, doc["version"])
		}
		embeddingErr := profileErr
		for begin := 0; embeddingErr == nil && begin < len(chunks); begin += 16 {
			end := min(begin+16, len(chunks))
			texts := []string{}
			for _, c := range chunks[begin:end] {
				texts = append(texts, str(doc, "title")+"\n"+c.Text)
			}
			vectors, err := ragEmbedProfile(embeddingContext, texts, false, profile)
			if err != nil {
				embeddingErr = err
				break
			}
			for i, v := range vectors {
				q.exec("UPDATE rag_chunks SET embedding=$3,profile=$4 WHERE document_id=$1 AND ordinal=$2", doc["id"], begin+i, v, profile)
			}
		}
		if embeddingErr != nil {
			// Do not log texts, server response bodies, file paths or credentials.
			q.exec(`UPDATE rag_documents SET state='FAILED',error=$2,attempts=attempts+1,
                retry_at=now()+least(3600,30*power(2,least(attempts,7))) * interval '1 second' WHERE id=$1`, doc["id"], embeddingErr.Error())
		} else {
			q.exec("UPDATE rag_documents SET state='READY',profile=$2,error=NULL,retry_at=NULL,attempts=0 WHERE id=$1", doc["id"], profile)
		}
		q.ragRememberAnalysis(doc)
		return true
	})
	if err != nil {
		slog.Warn("RAG indexing transaction failed", "error_type", fmt.Sprintf("%T", err))
	}
	return worked
}

// SQL scope predicates are evaluated before returning any candidate. Unknown
// projects are rejected; an empty selection is the common space, not all projects.
func (q *request) ragScope(projects []string, all bool) (string, []any) {
	projects = q.projectSubtree(projects)
	predicate := `NOT EXISTS(SELECT 1 FROM plugin_installations p JOIN plugin_installations a ON a.id=p.adapter_id WHERE p.source_id=d.source_id AND (NOT a.enabled OR a.configuration_completed_at IS NULL))
      AND (d.source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=d.source_id AND s.enabled))
      AND (d.folder_id IS NULL OR EXISTS(SELECT 1 FROM rag_folders f WHERE f.id=d.folder_id AND f.enabled))
      AND (d.kind<>'memory' OR EXISTS(SELECT 1 FROM memory_entries m WHERE m.id::text=d.origin_id
        AND ` + q.memoryReadable() + ` AND m.status='ACTIVE' AND (m.expires_at IS NULL OR m.expires_at>now())
        AND (m.origin_document_id IS NULL OR EXISTS(SELECT 1 FROM rag_documents od WHERE od.id=m.origin_document_id
          AND od.version=m.origin_version AND (od.source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources os WHERE os.id=od.source_id AND os.enabled))))))`
	scope := `CASE WHEN d.source_id IS NOT NULL THEN rag_source_projects(d.kind,d.origin_id,d.source_id)
      WHEN d.folder_id IS NOT NULL THEN ARRAY(SELECT f.project_id::text FROM rag_folders f WHERE f.id=d.folder_id AND f.project_id IS NOT NULL)
      WHEN d.kind='memory' THEN ARRAY(SELECT m.project_id::text FROM memory_entries m WHERE m.id::text=d.origin_id AND m.project_id IS NOT NULL)
      ELSE ARRAY[]::text[] END`
	if !all {
		predicate += " AND (cardinality(" + scope + ")=0 OR " + scope + " && $1::text[])"
	}
	return predicate, []any{projects}
}

// The array implementation works with standard PostgreSQL (including Windows).
// pgvector adds indexed nearest-neighbour search without changing the contract.
func (q *request) ragSemanticCandidates(fields, from string, args []any, vector []float32, profile string, accelerated bool) []M {
	var encoded any = vector
	order := `(SELECT 1-sum(v.a::double precision*v.b::double precision)/
  nullif(sqrt(sum(v.a::double precision*v.a::double precision))*sqrt(sum(v.b::double precision*v.b::double precision)),0)
  FROM unnest(c.embedding,$4::real[]) AS v(a,b)) ASC NULLS LAST,c.id`
	if accelerated {
		if _, ok := q.db.(interface{ Commit(context.Context) error }); ok {
			q.exec("SET LOCAL hnsw.iterative_scan = strict_order")
		}
		raw, _ := json.Marshal(vector)
		encoded = string(raw)
		order = `c.embedding::public.vector(768) OPERATOR(public.<=>) $4::public.vector(768)`
	}
	parameters := append(append([]any{}, args...), encoded, profile)
	return q.rows("SELECT "+fields+from+` AND c.embedding IS NOT NULL AND cardinality(c.embedding)=768 AND c.profile=$5
  AND length($2)>=0 ORDER BY `+order+" LIMIT 60", parameters...)
}

func (q *request) ragSearch(query string, projects []string, all bool, limit int, filters ...M) M {
	if strings.TrimSpace(query) == "" || utf8.RuneCountInString(query) > 8000 {
		fail(422, "Invalid search query")
	}
	q.ragReconcile()
	where, args := q.ragScope(projects, all)
	// Keep parameter numbering stable even in all-project mode.
	where += " AND cardinality($1::text[])>=0"
	filter := M{}
	if len(filters) > 0 {
		filter = filters[0]
	}
	args = append(args, query, must(json.Marshal(filter)))
	where += ` AND (coalesce($3::jsonb->>'source_id','')='' OR d.source_id=$3::jsonb->>'source_id')
      AND (coalesce($3::jsonb->>'folder_id','')='' OR d.folder_id::text=$3::jsonb->>'folder_id')
      AND (coalesce($3::jsonb->>'kind','')='' OR d.kind=$3::jsonb->>'kind')
      AND (coalesce($3::jsonb->>'from','')='' OR d.updated_at>=($3::jsonb->>'from')::timestamptz)
      AND (coalesce($3::jsonb->>'to','')='' OR d.updated_at<=($3::jsonb->>'to')::timestamptz)`
	selectFields := `c.id AS chunk_id,d.id,d.kind,d.origin_id,d.title,d.version,d.metadata,d.updated_at,
	        c.content,c.start_offset,c.end_offset,d.state,d.error,d.source_id,d.folder_id`
	from := ` FROM rag_chunks c JOIN rag_documents d ON d.id=c.document_id WHERE c.version=d.version AND ` + where
	lexical := q.rows("SELECT "+selectFields+from+` AND (c.search_vector @@ (plainto_tsquery('russian',$2)||plainto_tsquery('simple',$2))
      OR c.content ILIKE '%'||$2||'%') ORDER BY ts_rank(c.search_vector,plainto_tsquery('russian',$2)) DESC,c.id LIMIT 60`, args...)
	mode := "lexical"
	reason := ""
	semantic := []M{}
	embeddingContext := withEmbeddingTrace(q.ragContext(), "embedding_search", query)
	profile, err := ragCurrentProfile(embeddingContext)
	var vectors [][]float32
	if err == nil {
		vectors, err = ragEmbedProfile(embeddingContext, []string{query}, true, profile)
	}
	if err == nil {
		semantic = q.ragSemanticCandidates(selectFields, from, args, vectors[0], profile, ragVectorAvailable(q))
		mode = "hybrid"
	} else {
		reason = err.Error()
	}

	scores := map[string]float64{}
	found := map[string]M{}
	for _, list := range [][]M{lexical, semantic} {
		for i, row := range list {
			id := str(row, "chunk_id")
			scores[id] += 1 / float64(60+i+1)
			found[id] = row
		}
	}
	rows := []M{}
	for id, row := range found {
		row["project_ids"] = q.ragDocumentProjects(row)
		if row["folder_id"] != nil {
			folder := q.one("SELECT error,scanned_at FROM rag_folders WHERE id=$1", row["folder_id"])
			row["source_warning"] = folder["error"]
			row["synced_at"] = folder["scanned_at"]
		}
		row["score"] = scores[id]
		row["source_kind"] = obj(row, "metadata")["kind"]
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if num(rows[i], "score") == num(rows[j], "score") {
			return str(rows[i], "chunk_id") < str(rows[j], "chunk_id")
		}
		return num(rows[i], "score") > num(rows[j], "score")
	})
	// Diversify: repeated overlapping chunks must not consume the entire budget.
	counts := map[string]int{}
	out := []M{}
	for _, row := range rows {
		if counts[str(row, "id")] >= 3 {
			continue
		}
		counts[str(row, "id")]++
		out = append(out, row)
		if len(out) == limit {
			break
		}
	}
	return M{"items": out, "mode": mode, "degraded_reason": reason, "project_ids": projects, "all_projects": all}
}

func (s *Server) ragRoutes() {
	s.ragEmbeddingRoutes()
	s.route("POST /api/v1/rag/projects/suggest", true, func(q *request) any {
		m := q.body()
		result := q.ragSearch(str(m, "query"), nil, true, 30)
		groups := map[string]M{}
		paths := q.projectPaths()
		for _, row := range result["items"].([]M) {
			for _, id := range stringsArray(row["project_ids"]) {
				if groups[id] == nil {
					groups[id] = M{"project_id": id, "name": paths[id], "score": 0.0, "evidence": []M{}}
				}
				g := groups[id]
				g["score"] = num(g, "score") + num(row, "score")
				g["evidence"] = append(g["evidence"].([]M), pick(row, "id", "title", "content", "version"))
			}
		}
		items := []M{}
		for _, g := range groups {
			items = append(items, g)
		}
		sort.Slice(items, func(i, j int) bool { return num(items[i], "score") > num(items[j], "score") })
		if len(items) > 3 {
			items = items[:3]
		}
		return M{"items": items, "confirmed": false, "mode": result["mode"], "degraded_reason": result["degraded_reason"]}
	})
	s.route("GET /api/v1/rag/status", false, func(q *request) any {
		embeddingContext := q.ragContext()
		profile, _ := ragCurrentProfile(embeddingContext)
		return M{"vector_available": ragVectorAvailable(q), "embedding_configured": embeddingFromContext(embeddingContext).endpoint != "", "profile": profile,
			"documents": q.rows("SELECT state,count(*) AS count FROM rag_documents GROUP BY state ORDER BY state"),
			"errors":    q.rows("SELECT id,title,state,error FROM rag_documents WHERE error IS NOT NULL ORDER BY updated_at DESC LIMIT 10")}
	})
	s.route("POST /api/v1/rag/search", true, func(q *request) any {
		m := q.body()
		filter := obj(m, "filters")
		dateField(filter, "from", false)
		dateField(filter, "to", false)
		return q.ragSearch(str(m, "query"), stringsArray(m["project_ids"]), boolean(m, "all_projects"), 10, filter)
	})
	s.route("GET /api/v1/rag/documents/{id}", false, func(q *request) any {
		ids := []string{}
		if raw := q.r.URL.Query().Get("project_ids"); raw != "" {
			ids = strings.Split(raw, ",")
		}
		where, args := q.ragScope(ids, q.r.URL.Query().Get("all_projects") == "true")
		args = append(args, q.id("id"))
		doc := q.one("SELECT d.* FROM rag_documents d WHERE cardinality($1::text[])>=0 AND d.id=$2 AND "+where, args...)
		offset := q.paramInt("offset", 0, 0, 10000000)
		limit := q.paramInt("limit", 8000, 1, 50000)
		runes := []rune(str(doc, "content"))
		offset = min(offset, len(runes))
		end := min(offset+limit, len(runes))
		doc["content"] = string(runes[offset:end])
		doc["has_more"] = end < len(runes)
		doc["next_offset"] = end
		return doc
	})
	s.memoryRoutes()
	s.ragFolderRoutes()
}

func (q *request) ragDocumentProjects(doc M) []string {
	rows := []M{}
	if doc["source_id"] != nil {
		rows = q.rows("SELECT unnest(rag_source_projects($1,$2,$3)) AS id", doc["kind"], doc["origin_id"], doc["source_id"])
	} else if doc["folder_id"] != nil {
		rows = q.rows("SELECT project_id::text AS id FROM rag_folders WHERE id=$1 AND project_id IS NOT NULL", doc["folder_id"])
	} else if doc["kind"] == "memory" {
		rows = q.rows("SELECT project_id::text AS id FROM memory_entries WHERE id::text=$1 AND project_id IS NOT NULL", doc["origin_id"])
	}
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, str(row, "id"))
	}
	return ids
}
