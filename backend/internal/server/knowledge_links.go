package server

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Indexing is the same for every format. The model (guided by the selected
// skill) names the objects a file describes and their links; the server only
// checks the links against the file's lines, resolves them by exact ID among
// documents of the same space and keeps the results consistent when files
// arrive in any order or change later. It never interprets format fields.
const (
	knowledgePartOf          = "part_of"
	knowledgeRelated         = "related"
	knowledgeChainLimit      = 12
	knowledgeRelatedPerLine  = 20
	knowledgeRefreshesPerRev = 3
)

// The SQL depth of a folder document: the number of directories in its path.
const knowledgeDepthSQL = `(length(coalesce(d.metadata->>'path',''))-length(replace(coalesce(d.metadata->>'path',''),'/','')))`

// Documents of one space are those of folders bound to the same project.
const knowledgeSpaceSQL = `EXISTS(SELECT 1 FROM rag_folders f WHERE f.id=d.folder_id AND f.project_id IS NOT DISTINCT FROM $1::uuid)`

func knowledgeDepth(path string) int {
	return strings.Count(path, "/")
}

// knowledgeLinks keeps the objects and references whose IDs occur in the
// cited lines of the current document. A part_of reference to another object
// of the same document (nesting) needs no lines of its own.
func knowledgeLinks(result M, content string) ([]M, []M, []string) {
	lines := strings.Split(content, "\n")
	cited := func(item M, id string) bool {
		start, end := int(num(item, "start_line")), int(num(item, "end_line"))
		if id == "" || start < 1 || end < start || end > len(lines) {
			return false
		}
		return strings.Contains(knowledgeExtractNormalized(strings.Join(lines[start-1:end], "\n")), knowledgeExtractNormalized(id))
	}
	objects, known, rejected := []M{}, stringSet{}, []string{}
	spans := map[string][2]int{}
	for _, item := range workflowRecords(result["objects"]) {
		id := strings.TrimSpace(str(item, "id"))
		if known[id] {
			continue
		}
		if !cited(item, id) {
			rejected = append(rejected, fmt.Sprintf("объект %q: ID не найден в строках %d–%d", id, int(num(item, "start_line")), int(num(item, "end_line"))))
			continue
		}
		known[id] = true
		spans[id] = [2]int{int(num(item, "start_line")), int(num(item, "end_line"))}
		objects = append(objects, M{"id": id, "name": strings.TrimSpace(str(item, "name")), "level": strings.TrimSpace(str(item, "level")),
			"lines": fmt.Sprintf("%d-%d", int(num(item, "start_line")), int(num(item, "end_line")))})
	}
	references, seen := []M{}, stringSet{}
	for _, item := range workflowRecords(result["references"]) {
		from, to, relation := strings.TrimSpace(str(item, "from")), strings.TrimSpace(str(item, "to")), str(item, "relation")
		if relation != knowledgePartOf && relation != knowledgeRelated {
			relation = knowledgeRelated
		}
		key := from + "\x00" + to + "\x00" + relation
		if seen[key] || from == to {
			continue
		}
		if !known[from] {
			rejected = append(rejected, fmt.Sprintf("ссылка %s → %s: источник не входит в объекты документа", from, to))
			continue
		}
		if !known[to] && !cited(item, to) {
			rejected = append(rejected, fmt.Sprintf("ссылка %s → %s: ID цели не найден в строках %d–%d", from, to, int(num(item, "start_line")), int(num(item, "end_line"))))
			continue
		}
		seen[key] = true
		reference := M{"from": from, "to": to, "relation": relation}
		if kind := strings.TrimSpace(str(item, "kind")); kind != "" {
			reference["kind"] = bounded(kind, 100)
		}
		if !known[to] {
			reference["lines"] = fmt.Sprintf("%d-%d", int(num(item, "start_line")), int(num(item, "end_line")))
		}
		references = append(references, reference)
	}
	// An object written inside another object's lines belongs to it, whatever
	// the format: the model did not always name nesting as a part_of link
	// (interfaces and databases inside a container stayed without owners).
	owned := stringSet{}
	for _, reference := range references {
		if reference["relation"] == knowledgePartOf {
			owned[str(reference, "from")] = true
		}
	}
	for _, object := range objects {
		id := str(object, "id")
		if owned[id] {
			continue
		}
		span, parent, size := spans[id], "", len(lines)+1
		for _, other := range objects {
			candidate := spans[str(other, "id")]
			if other["id"] == id || candidate[0] > span[0] || span[1] > candidate[1] || candidate == span || candidate[1]-candidate[0] >= size {
				continue
			}
			parent, size = str(other, "id"), candidate[1]-candidate[0]
		}
		if parent != "" {
			references = append(references, M{"from": id, "to": parent, "relation": knowledgePartOf, "kind": "nesting", "derived": "line_range"})
		}
	}
	return objects, references, rejected
}

// knowledgeSkillLevels is the level vocabulary a skill declares
// (metadata.secretary.knowledge_levels: id and title). Object levels are
// stored by title so that listing by level does not depend on the language
// or spelling the model chose for one file.
func knowledgeSkillLevels(skill M) []M {
	levels := []M{}
	for _, item := range workflowRecords(obj(obj(obj(skill, "metadata"), "metadata"), "secretary")["knowledge_levels"]) {
		id, title := strings.TrimSpace(str(item, "id")), strings.TrimSpace(str(item, "title"))
		if id == "" || len(id) > 64 || len(levels) >= knowledgeAspectLimit {
			continue
		}
		if title == "" {
			title = id
		}
		levels = append(levels, M{"id": id, "title": bounded(title, 100)})
	}
	return levels
}

func knowledgeNormalizeLevels(objects, levels []M) {
	for _, object := range objects {
		level := strings.ToLower(strings.TrimSpace(str(object, "level")))
		for _, known := range levels {
			if level == strings.ToLower(str(known, "id")) || level == strings.ToLower(str(known, "title")) {
				object["level"] = known["title"]
				break
			}
		}
	}
}

// knowledgeSpaceObjects finds objects by exact ID in the current analyses of
// other documents of the space.
func (q *request) knowledgeSpaceObjects(project any, exclude any, ids []string) map[string]M {
	found := map[string]M{}
	if len(ids) == 0 {
		return found
	}
	lowered := []string{}
	for _, id := range ids {
		lowered = append(lowered, strings.ToLower(id))
	}
	exact, folded := map[string]M{}, map[string][]M{}
	for _, row := range q.rows(`SELECT d.id AS document_id,d.title,o AS object FROM rag_documents d
 CROSS JOIN LATERAL jsonb_array_elements(coalesce(d.metadata->'knowledge_analysis'->'objects','[]'::jsonb)) o
 WHERE `+knowledgeSpaceSQL+` AND d.id<>$2 AND d.metadata->'knowledge_analysis'->>'version'=d.version
 AND d.metadata->>'stale' IS DISTINCT FROM 'true' AND lower(o->>'id')=ANY($3::text[]) ORDER BY d.metadata->>'path',d.id`, project, exclude, lowered) {
		object := obj(row, "object")
		id := str(object, "id")
		entry := M{"document_id": row["document_id"], "document": row["title"], "object": object}
		if exact[id] == nil {
			exact[id] = entry
			folded[strings.ToLower(id)] = append(folded[strings.ToLower(id)], entry)
		}
	}
	for _, id := range ids {
		if entry := exact[id]; entry != nil {
			found[id] = entry
		} else if candidates := folded[strings.ToLower(id)]; len(candidates) == 1 {
			// Source files sometimes spell an owner's ID in another case
			// (systemId: demo for system Demo); a unique match is that owner.
			entry := M{}
			for key, value := range candidates[0] {
				entry[key] = value
			}
			entry["case_mismatch"] = true
			found[id] = entry
		}
	}
	return found
}

func knowledgeParent(references []M, id string) string {
	for _, reference := range references {
		if reference["from"] == id && reference["relation"] == knowledgePartOf {
			return str(reference, "to")
		}
	}
	return ""
}

// knowledgeChains resolves each object's owners up to the top level: inside
// the document by its own part_of references, outside by the chain already
// stored for the found object. Unresolved owners stay named as unresolved.
func knowledgeChains(objects, references []M, external map[string]M) {
	local := map[string]M{}
	for _, object := range objects {
		local[str(object, "id")] = object
	}
	for _, object := range objects {
		chain, visited := []M{}, stringSet{str(object, "id"): true}
		parent := knowledgeParent(references, str(object, "id"))
		for parent != "" && !visited[parent] && len(chain) < knowledgeChainLimit {
			visited[parent] = true
			if owner := local[parent]; owner != nil {
				chain = append(chain, pick(owner, "id", "name", "level"))
				parent = knowledgeParent(references, parent)
				continue
			}
			found := external[parent]
			if found == nil {
				chain = append(chain, M{"id": parent, "resolved": false})
				break
			}
			owner := obj(found, "object")
			link := M{"id": owner["id"], "name": owner["name"], "level": owner["level"], "document": found["document"]}
			if boolean(found, "case_mismatch") {
				link["referenced_as"] = parent
			}
			chain = append(chain, link)
			for _, link := range workflowRecords(owner["chain"]) {
				if visited[str(link, "id")] || len(chain) >= knowledgeChainLimit {
					break
				}
				visited[str(link, "id")] = true
				chain = append(chain, link)
			}
			break
		}
		if len(chain) > 0 {
			object["chain"] = chain
		}
	}
}

// knowledgeObjectDigest identifies what a dependent document used as context.
func knowledgeObjectDigest(object M) string {
	ids := []string{}
	for _, link := range workflowRecords(object["chain"]) {
		ids = append(ids, str(link, "id"))
	}
	return hash(M{"id": object["id"], "name": object["name"], "level": object["level"], "chain": ids})
}

func knowledgeObjectLabel(object M) string {
	label := str(object, "id")
	if name := str(object, "name"); name != "" && name != label {
		label += " «" + name + "»"
	}
	if level := str(object, "level"); level != "" {
		label += " (" + level + ")"
	}
	return label
}

// knowledgeLinksBlock is the server-rendered part of the memory record that
// lets search by the ID of any owner find the object.
func knowledgeLinksBlock(objects, references []M, related bool) string {
	if len(objects) == 0 {
		return ""
	}
	var text strings.Builder
	text.WriteString("Объекты документа и связи:\n")
	for _, object := range objects {
		text.WriteString("- " + knowledgeObjectLabel(object))
		if chain := workflowRecords(object["chain"]); len(chain) > 0 {
			parts := []string{}
			for _, link := range chain {
				part := knowledgeObjectLabel(link)
				if link["resolved"] == false {
					part += " — не найден в проиндексированных документах пространства"
				}
				parts = append(parts, part)
			}
			text.WriteString("; входит в: " + strings.Join(parts, " → "))
		}
		if related {
			targets := []string{}
			for _, reference := range references {
				if reference["from"] == object["id"] && reference["relation"] == knowledgeRelated && len(targets) < knowledgeRelatedPerLine {
					targets = append(targets, str(reference, "to"))
				}
			}
			if len(targets) > 0 {
				text.WriteString("; связан с: " + strings.Join(targets, ", "))
			}
		}
		text.WriteString("\n")
	}
	return text.String()
}

// knowledgeUnresolvedOwners lists part_of targets neither in the document
// nor among indexed objects of the space.
func knowledgeUnresolvedOwners(objects, references []M, external map[string]M) []string {
	local := stringSet{}
	for _, object := range objects {
		local[str(object, "id")] = true
	}
	missing := []string{}
	for _, reference := range references {
		to := str(reference, "to")
		if reference["relation"] == knowledgePartOf && !local[to] && external[to] == nil && !slices.Contains(missing, to) {
			missing = append(missing, to)
		}
	}
	return missing
}

func knowledgeExternalTargets(objects, references []M) []string {
	local := stringSet{}
	for _, object := range objects {
		local[str(object, "id")] = true
	}
	targets := []string{}
	for _, reference := range references {
		if to := str(reference, "to"); !local[to] && !slices.Contains(targets, to) {
			targets = append(targets, to)
		}
	}
	return targets
}

// knowledgeLevelPending reports other documents of the space at the same or
// a shallower level that are still waiting for analysis: only they can
// still provide an owner the current file refers to.
func (q *request) knowledgeLevelPending(project, document any, depth int) bool {
	return boolean(q.one(`SELECT EXISTS(SELECT 1 FROM rag_documents d WHERE `+knowledgeSpaceSQL+` AND d.id<>$2
 AND (d.state='PENDING' OR (d.state='FAILED' AND d.retry_at IS NOT NULL)) AND d.metadata->>'stale' IS DISTINCT FROM 'true'
 AND `+knowledgeDepthSQL+`<=$3 AND d.metadata->'knowledge_deferred'->>'version' IS DISTINCT FROM d.version) AS pending`, project, document, depth), "pending")
}

// knowledgeReleaseDeferred queues a deferred document again once nothing
// else of its level and space is waiting; the second analysis never defers.
func (q *request) knowledgeReleaseDeferred() {
	q.exec(`UPDATE rag_documents d SET state='PENDING',error=NULL,retry_at=NULL,attempts=0,
 metadata=jsonb_set(d.metadata,'{knowledge_deferred,released}','true'::jsonb)
 WHERE d.folder_id IS NOT NULL AND d.state='READY' AND d.metadata->'knowledge_deferred'->>'version'=d.version
 AND d.metadata->'knowledge_deferred'->>'released' IS NULL AND d.metadata->>'stale' IS DISTINCT FROM 'true'
 AND NOT EXISTS(SELECT 1 FROM rag_documents o JOIN rag_folders fo ON fo.id=o.folder_id JOIN rag_folders fd ON fd.id=d.folder_id
  WHERE fo.project_id IS NOT DISTINCT FROM fd.project_id AND o.id<>d.id
  AND (o.state='PENDING' OR (o.state='FAILED' AND o.retry_at IS NOT NULL)) AND o.metadata->>'stale' IS DISTINCT FROM 'true'
  AND (length(coalesce(o.metadata->>'path',''))-length(replace(coalesce(o.metadata->>'path',''),'/','')))<=` + knowledgeDepthSQL + `
  AND o.metadata->'knowledge_deferred'->>'version' IS DISTINCT FROM o.version)`)
}

// knowledgeRefreshDependents queues documents whose links point to the given
// objects and whose recorded context no longer matches them: an owner that
// appeared, changed its own chain or disappeared. Other files keep their
// analysis.
func (q *request) knowledgeRefreshDependents(project, source any, objects []M, removed []string) {
	current := map[string]string{}
	ids := []string{}
	for _, id := range removed {
		ids = append(ids, strings.ToLower(id))
	}
	for _, object := range objects {
		current[strings.ToLower(str(object, "id"))] = knowledgeObjectDigest(object)
		ids = append(ids, strings.ToLower(str(object, "id")))
	}
	if len(ids) == 0 {
		return
	}
	queued := []string{}
	for _, row := range q.rows(`SELECT d.id,d.version,d.metadata->'knowledge_analysis' AS analysis,d.metadata->'knowledge_refresh' AS refresh FROM rag_documents d
 WHERE `+knowledgeSpaceSQL+` AND d.id IS DISTINCT FROM $2::uuid AND d.metadata->'knowledge_analysis'->>'version'=d.version
 AND d.metadata->>'stale' IS DISTINCT FROM 'true'
 AND EXISTS(SELECT 1 FROM jsonb_array_elements(coalesce(d.metadata->'knowledge_analysis'->'references','[]'::jsonb)) r WHERE r->>'relation'='part_of' AND lower(r->>'to')=ANY($3::text[]))`, project, source, ids) {
		analysis := obj(row, "analysis")
		used := M{}
		for _, item := range workflowRecords(analysis["parent_context"]) {
			used[strings.ToLower(str(item, "id"))] = item["digest"]
		}
		stale := false
		for _, reference := range workflowRecords(analysis["references"]) {
			to := strings.ToLower(str(reference, "to"))
			if reference["relation"] != knowledgePartOf || !slices.Contains(ids, to) {
				continue
			}
			if digest, ok := current[to]; (ok && used[to] != digest) || (!ok && used[to] != nil) {
				stale = true
			}
		}
		refresh := obj(row, "refresh")
		if stale && (refresh["version"] != row["version"] || num(refresh, "count") < knowledgeRefreshesPerRev) {
			queued = append(queued, str(row, "id"))
		}
	}
	if len(queued) == 0 {
		return
	}
	q.exec(`UPDATE rag_documents SET state=CASE WHEN state IN ('READY','FAILED') THEN 'PENDING' ELSE state END,error=NULL,retry_at=NULL,attempts=0,
 metadata=metadata||jsonb_build_object('knowledge_refresh',jsonb_build_object('pending',true,'version',version,'at',$2::text,
  'count',CASE WHEN metadata->'knowledge_refresh'->>'version'=version THEN coalesce((metadata->'knowledge_refresh'->>'count')::int,0)+1 ELSE 1 END))
 WHERE id::text=ANY($1::text[])`, queued, time.Now().UTC().Format(time.RFC3339))
}

// knowledgeObjectIDs lists objects of current analyses of the given documents.
func knowledgeObjectIDs(rows []M) []string {
	ids := []string{}
	for _, row := range rows {
		for _, object := range workflowRecords(obj(obj(row, "metadata"), "knowledge_analysis")["objects"]) {
			ids = append(ids, str(object, "id"))
		}
	}
	return ids
}

// A skill declares the interpretations (aspects) of its domain in SKILL.md:
// metadata.secretary.knowledge_aspects. The server keeps the ids it finds
// there and nothing else about their meaning.
const knowledgeAspectLimit = 24

func knowledgeSkillAspects(skill M) []M {
	aspects := []M{}
	for _, item := range workflowRecords(obj(obj(obj(skill, "metadata"), "metadata"), "secretary")["knowledge_aspects"]) {
		id := strings.TrimSpace(str(item, "id"))
		if id == "" || len(id) > 64 || len(aspects) >= knowledgeAspectLimit {
			continue
		}
		aspects = append(aspects, M{"id": id, "title": bounded(strings.TrimSpace(str(item, "title")), 100), "description": bounded(strings.TrimSpace(str(item, "description")), 500)})
	}
	return aspects
}

func knowledgeAspectTitles(aspects []M) M {
	titles := M{}
	for _, aspect := range aspects {
		title := str(aspect, "title")
		if title == "" {
			title = str(aspect, "id")
		}
		titles[str(aspect, "id")] = title
	}
	return titles
}

// knowledgeCardInterpretation keeps the object and aspects of each card only
// when they belong to this document and to the skills' dictionaries.
func knowledgeCardInterpretation(notes, objects, aspects []M) ([]M, []string) {
	known, dictionary := stringSet{}, stringSet{}
	for _, object := range objects {
		known[str(object, "id")] = true
	}
	for _, aspect := range aspects {
		dictionary[str(aspect, "id")] = true
	}
	cards, rejected := []M{}, []string{}
	for _, note := range notes {
		object := strings.TrimSpace(str(note, "object_id"))
		if object != "" && !known[object] {
			rejected = append(rejected, fmt.Sprintf("карточка %s: объект %q не входит в объекты документа", str(note, "key"), object))
			object = ""
		}
		kept := []string{}
		for _, aspect := range stringsArray(note["aspects"]) {
			aspect = strings.TrimSpace(aspect)
			if !dictionary[aspect] {
				rejected = append(rejected, fmt.Sprintf("карточка %s: аспект %q не задан методикой", str(note, "key"), aspect))
				continue
			}
			if !slices.Contains(kept, aspect) {
				kept = append(kept, aspect)
			}
		}
		note["object_id"], note["aspects"] = object, kept
		card := M{"key": note["key"], "title": note["title"], "aspects": kept}
		if object != "" {
			card["object_id"] = object
		}
		cards = append(cards, card)
	}
	return cards, rejected
}

// knowledgeCardHeader is the first line of a card in the memory record: its
// interpretation and object, so search finds the card by them rather than by
// the model's wording.
func knowledgeCardHeader(note M, objects []M, status M) string {
	titles := obj(status, "aspect_titles")
	parts := []string{}
	names := []string{}
	for _, aspect := range stringsArray(note["aspects"]) {
		if title := str(titles, aspect); title != "" {
			names = append(names, title)
		} else {
			names = append(names, aspect)
		}
	}
	if len(names) > 0 {
		parts = append(parts, "Аспект: "+strings.Join(names, ", "))
	}
	if id := str(note, "object_id"); id != "" {
		label := id
		for _, object := range objects {
			if object["id"] == id {
				label = knowledgeObjectLabel(pick(object, "id", "level"))
				if chain := workflowRecords(object["chain"]); len(chain) > 0 {
					owners := []string{}
					for _, link := range chain {
						owners = append(owners, str(link, "id"))
					}
					label += ", входит в " + strings.Join(owners, " → ")
				}
			}
		}
		parts = append(parts, "объект: "+label)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + "\n"
}

// knowledgeCardText returns one card of a memory record: its title line,
// interpretation header and content, without the evidence block.
func knowledgeCardText(content string, card M) string {
	head := str(card, "title") + " [" + str(card, "key") + "]\n"
	start := strings.Index(content, head)
	if start < 0 {
		return ""
	}
	text := content[start:]
	if end := strings.Index(text, "\nОснования:"); end >= 0 {
		text = text[:end]
	}
	return strings.TrimSpace(text)
}

// knowledgeSubtree lists objects of a document that are the given object or
// belong to it by their ownership chain.
func knowledgeSubtree(objects []M, within string) stringSet {
	ids := stringSet{}
	for _, object := range objects {
		if object["id"] == within {
			ids[within] = true
			continue
		}
		for _, link := range workflowRecords(object["chain"]) {
			if link["id"] == within {
				ids[str(object, "id")] = true
			}
		}
	}
	return ids
}

// knowledgeMatchingCards selects cards by aspect and by object subtree and
// returns their text within a character budget.
func knowledgeMatchingCards(content string, cards, objects []M, aspect, within string, budget int) []M {
	subtree := stringSet{}
	if within != "" {
		subtree = knowledgeSubtree(objects, within)
	}
	out, used := []M{}, 0
	for _, card := range cards {
		if aspect != "" && !slices.Contains(stringsArray(card["aspects"]), aspect) {
			continue
		}
		if within != "" && !subtree[str(card, "object_id")] {
			continue
		}
		text := knowledgeCardText(content, card)
		if text == "" {
			continue
		}
		if used+len([]rune(text)) > budget {
			out = append(out, M{"key": card["key"], "object_id": card["object_id"], "aspects": card["aspects"], "truncated": true, "offset": 0, "next_offset": 0, "total_chars": len([]rune(text))})
			continue
		}
		used += len([]rune(text))
		out = append(out, M{"key": card["key"], "object_id": card["object_id"], "aspects": card["aspects"], "text": text, "truncated": false, "offset": 0, "next_offset": nil, "total_chars": len([]rune(text))})
	}
	return out
}

const knowledgeResourceLimit = 8

// knowledgeSkillResources are the skill files a skill declares as needed for
// every indexed document (metadata.secretary.knowledge_resources). They are
// read before the first answer; the model may still request other files.
func knowledgeSkillResources(skill M) []string {
	paths := []string{}
	for _, item := range stringsArray(obj(obj(obj(skill, "metadata"), "metadata"), "secretary")["knowledge_resources"]) {
		item = strings.TrimSpace(item)
		if item != "" && skillPackagePath(item) && !slices.Contains(paths, item) && len(paths) < knowledgeResourceLimit {
			paths = append(paths, item)
		}
	}
	return paths
}
