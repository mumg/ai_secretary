package server

func (q *request) workflowRAGLexical(env M) {
	doc, c := obj(env, "original"), obj(env, "context")
	current := q.one("SELECT * FROM rag_documents WHERE id=$1", doc["id"])
	if current["version"] != doc["version"] {
		fail(409, "Document changed before indexing")
	}
	metadata := obj(current, "metadata")
	// A file queued again only for knowledge analysis keeps its chunks and
	// their embeddings.
	if obj(metadata, "knowledge_refresh")["pending"] == true || obj(metadata, "knowledge_deferred")["released"] == true {
		existing := q.one("SELECT count(*) FILTER (WHERE version=$2) AS current,count(*) AS total FROM rag_chunks WHERE document_id=$1", doc["id"], doc["version"])
		if num(existing, "current") > 0 && num(existing, "current") == num(existing, "total") {
			c["index"] = M{"chunks": int(num(existing, "current")), "lexical_ready": true, "version": doc["version"]}
			return
		}
	}
	chunks := ragSplit(str(doc, "content"))
	q.exec("DELETE FROM rag_chunks WHERE document_id=$1", doc["id"])
	for i, chunk := range chunks {
		q.exec(`INSERT INTO rag_chunks(document_id,ordinal,start_offset,end_offset,content,version) VALUES($1,$2,$3,$4,$5,$6)`, doc["id"], i, chunk.Start, chunk.End, chunk.Text, doc["version"])
	}
	c["index"] = M{"chunks": len(chunks), "lexical_ready": true, "version": doc["version"]}
	q.ragRememberAnalysis(doc)
}
func (q *request) workflowRAGEmbedding(env M) {
	doc, c := obj(env, "original"), obj(env, "context")
	current := q.one("SELECT * FROM rag_documents WHERE id=$1", doc["id"])
	if current["version"] != doc["version"] {
		fail(409, "Document changed before embedding")
	}
	ctx := withEmbeddingTrace(q.ragContext(), "embedding_index", str(doc, "title"))
	profile, err := ragCurrentProfile(ctx)
	if err != nil {
		fail(503, "Embedding service unavailable")
	}
	chunks := q.rows(`SELECT ordinal,content FROM rag_chunks WHERE document_id=$1 AND version=$2 AND (embedding IS NULL OR profile<>$3) ORDER BY ordinal`, doc["id"], doc["version"], profile)
	// A completed batch is committed by its own graph step on the next activation.
	// Only the unfinished batches are selected again after a retry.
	for begin := 0; begin < len(chunks); begin += 16 {
		end := min(begin+16, len(chunks))
		texts := []string{}
		for _, chunk := range chunks[begin:end] {
			texts = append(texts, str(doc, "title")+"\n"+str(chunk, "content"))
		}
		vectors, e := ragEmbedProfile(ctx, texts, false, profile)
		if e != nil {
			fail(503, "Embedding service unavailable")
		}
		for i, v := range vectors {
			q.exec("UPDATE rag_chunks SET embedding=$3,profile=$4 WHERE document_id=$1 AND ordinal=$2", doc["id"], chunks[begin+i]["ordinal"], v, profile)
		}
	}
	q.exec("UPDATE rag_documents SET state='READY',profile=$2,error=NULL,retry_at=NULL,attempts=0 WHERE id=$1 AND version=$3", doc["id"], profile, doc["version"])
	obj(c, "index")["profile"] = profile
	obj(c, "index")["embedding_ready"] = true
}
