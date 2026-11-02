package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"time"
)

// The embedded text is the subject plus the model-produced semantic index
// (summary, categories, keywords, people, organizations, decisions). The same
// SQL expression detects changed analysis without storing a second copy.
const eventEmbeddingText = `left(coalesce(e.subject,'')||E'\n'||coalesce(e.semantic_index,''),4000)`

func eventEmbeddingConfigured(ctx context.Context) bool {
	spec := embeddingFromContext(ctx)
	return spec.err == nil && (spec.managed || spec.endpoint != "")
}

// processEventEmbeddings indexes analysed messages in small batches, newest
// first. Unavailable embedding leaves the lexical archive search unchanged.
func (s *Server) processEventEmbeddings(ctx context.Context) bool {
	worked, err := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		acquired := false
		check(q.db.QueryRow(q.Context, `SELECT pg_try_advisory_xact_lock(hashtext('event-embeddings'))`).Scan(&acquired))
		if !acquired {
			return false
		}
		embeddingContext := withEmbeddingTrace(q.ragContext(), "event_embedding", "")
		if !eventEmbeddingConfigured(embeddingContext) {
			return false
		}
		profile, err := ragCurrentProfile(embeddingContext)
		if err != nil || profile == "" {
			return false
		}
		rows := q.rows(`SELECT e.id,`+eventEmbeddingText+` AS text,md5(`+eventEmbeddingText+`) AS version FROM communication_events e
 LEFT JOIN communication_event_embeddings x ON x.event_id=e.id
 WHERE coalesce(e.semantic_index,'')<>'' AND e.analysis_state NOT IN ('IGNORED','SKIPPED') AND NOT e.is_mailing
 AND (x.event_id IS NULL OR ((x.profile<>$1 OR x.version<>md5(`+eventEmbeddingText+`)) AND (x.retry_at IS NULL OR x.retry_at<=now())))
 ORDER BY e.occurred_at DESC NULLS LAST,e.id LIMIT 8`, profile)
		if len(rows) == 0 {
			return false
		}
		texts := make([]string, len(rows))
		for i, row := range rows {
			texts[i] = str(row, "text")
		}
		vectors, err := ragEmbedProfile(embeddingContext, texts, false, profile)
		for i, row := range rows {
			if err != nil || len(vectors) != len(rows) || len(vectors[i]) != 768 {
				q.exec(`INSERT INTO communication_event_embeddings(event_id,retry_at) VALUES($1,now()+interval '10 minutes')
 ON CONFLICT(event_id) DO UPDATE SET retry_at=excluded.retry_at,updated_at=now()`, row["id"])
				continue
			}
			q.exec(`INSERT INTO communication_event_embeddings(event_id,embedding,profile,version) VALUES($1,$2,$3,$4)
 ON CONFLICT(event_id) DO UPDATE SET embedding=excluded.embedding,profile=excluded.profile,version=excluded.version,retry_at=NULL,updated_at=now()`, row["id"], vectors[i], profile, row["version"])
		}
		return err == nil
	})
	if err != nil {
		slog.Warn("event embedding batch failed", "error_type", fmt.Sprintf("%T", err))
	}
	return worked && err == nil
}

// archiveQueryVector embeds the search question only when message vectors for
// the current profile exist, with a short interactive deadline.
func (q *request) archiveQueryVector(text string) ([]float32, string) {
	ctx, cancel := context.WithTimeout(withEmbeddingTrace(q.ragContext(), "archive_search", text), 4*time.Second)
	defer cancel()
	if !eventEmbeddingConfigured(ctx) {
		return nil, ""
	}
	profile, err := ragCurrentProfile(ctx)
	if err != nil || profile == "" {
		return nil, ""
	}
	if !boolean(q.one(`SELECT EXISTS(SELECT 1 FROM communication_event_embeddings WHERE profile=$1 AND embedding IS NOT NULL) AS ready`, profile), "ready") {
		return nil, ""
	}
	vectors, err := ragEmbedProfileTimeout(ctx, []string{text}, true, profile, 3*time.Second)
	if err != nil || len(vectors) != 1 || len(vectors[0]) != 768 {
		return nil, ""
	}
	return vectors[0], profile
}

// archiveSemanticDistance is the cosine distance; pgvector uses its index,
// standard PostgreSQL computes the same distance over arrays.
func (q *request) archiveSemanticDistance(vectorParam string, vector []float32) (string, any) {
	return cosineDistanceSQL(vectorParam, vector, ragVectorAvailable(q))
}

func cosineDistanceSQL(vectorParam string, vector []float32, accelerated bool) (string, any) {
	if accelerated {
		raw, _ := json.Marshal(vector)
		return `(x.embedding::public.vector(768) OPERATOR(public.<=>) ` + vectorParam + `::public.vector(768))`, string(raw)
	}
	return `(SELECT 1-sum(v.a::double precision*v.b::double precision)/
  nullif(sqrt(sum(v.a::double precision*v.a::double precision))*sqrt(sum(v.b::double precision*v.b::double precision)),0)
  FROM unnest(x.embedding,` + vectorParam + `::real[]) AS v(a,b))`, vector
}

// Nearest neighbours always exist; only messages close to the best match are
// candidates. The relative floor does not depend on one embedding model's scale.
func archiveSemanticRelevant(rows []M) []M {
	best := 0.0
	for _, row := range rows {
		best = max(best, 1-num(row, "semantic_distance"))
	}
	out := []M{}
	for _, row := range rows {
		similarity := 1 - num(row, "semantic_distance")
		if row["semantic_distance"] != nil && similarity > 0 && similarity >= best*0.8 {
			row["semantic_similarity"] = similarity
			delete(row, "semantic_distance")
			out = append(out, row)
		}
	}
	return out
}

// archiveFuse merges lexical and semantic candidates by reciprocal rank and
// marks how each message was found.
func archiveFuse(lexical, semantic []M, limit int) []M {
	scores, rows, order := map[string]float64{}, map[string]M{}, []string{}
	add := func(list []M, match string) {
		for i, row := range list {
			id := str(row, "id")
			if existing, ok := rows[id]; ok {
				existing["match"] = "lexical+semantic"
			} else {
				row["match"] = match
				rows[id] = row
				order = append(order, id)
			}
			scores[id] += 1 / float64(60+i+1)
		}
	}
	add(lexical, "lexical")
	add(semantic, "semantic")
	sort.SliceStable(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	out := []M{}
	for _, id := range order {
		if len(out) == limit {
			break
		}
		out = append(out, rows[id])
	}
	return out
}
