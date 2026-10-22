package server

import (
	"context"
	"regexp"
	"strings"
	"unicode"
)

// These expressions use alias e. Generated meeting material is not original
// correspondence, even when reimported through an email/message source.
const terminologyMessageTrustedSQL = `e.event_type IN ('email','message')
 AND e.analysis_state NOT IN ('SKIPPED','IGNORED') AND NOT e.is_mailing
 AND coalesce(e.analysis_result::jsonb->>'generated_meeting_summary','false')<>'true'
 AND coalesce(e.raw_headers::jsonb->>'X-AI-Secretary-Mail-ID','')=''
 AND upper(coalesce(e.raw_headers::jsonb->>'Calendar-Method','')) NOT IN ('REQUEST','REPLY','CANCEL')
 AND coalesce(e.raw_headers::jsonb->>'source_kind','') NOT IN ('result','meeting_transcript','transcript','summary')
 AND EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=e.source_id AND s.enabled AND NOT s.configuration_deleted)`

const terminologyMessageFingerprintSQL = `('correspondence-v1:'||md5(jsonb_build_array(e.content_hash,e.subject,e.author,e.participants,
 e.raw_headers::jsonb->>'source_kind',e.raw_headers::jsonb->>'X-AI-Secretary-Mail-ID',e.raw_headers::jsonb->>'Calendar-Method',
 e.event_type,e.is_mailing,e.analysis_state IN ('SKIPPED','IGNORED'),e.analysis_result::jsonb->>'generated_meeting_summary',
 ARRAY(SELECT project FROM unnest(communication_projects(e.source_id,e.thread_external_id)) project ORDER BY project),(` + terminologyMessageTrustedSQL + `))::text))`

var terminologyMessageProtected = regexp.MustCompile("(?i)https?://[^\\s<>]+|[a-z0-9._%+/-]+@[a-z0-9.-]+\\.[a-z]{2,}|`[^`]*`")
var terminologyKnownIdentifiers = setOf([]string{"postgresql", "postgres", "kubernetes", "docker", "redis", "nginx", "kafka", "mysql", "mongodb", "clickhouse", "confluence", "jira", "gitlab", "github", "llama.cpp", "grpc"})

var terminologyMessageCyrillic = regexp.MustCompile(`[А-Яа-яЁё]`)

var terminologyMessageToken = regexp.MustCompile(`[\pL][\pL\pN]*(?:[.+/-][\pL\pN]+)*`)

// Written technical names are learned directly, without inventing spellings or
// treating ordinary capitalized English greetings and personal names as terms.
func terminologyMessageCandidates(subject, body string) map[string]string {
	result := map[string]string{}
	fenced := false
	for _, line := range strings.Split(replyPrefix.ReplaceAllString(subject, "")+"\n"+cleanEmail(body), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		normalized := terminologyMessageProtected.ReplaceAllString(line, " ")
		for _, name := range terminologyMessageToken.FindAllString(normalized, -1) {
			upper, lower, digit, latin := 0, 0, 0, false
			for _, r := range name {
				if unicode.IsUpper(r) {
					upper++
				}
				if unicode.IsLower(r) {
					lower++
				}
				if unicode.IsDigit(r) {
					digit++
				}
				latin = latin || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
			}
			technical := upper >= 2 || latin && digit > 0 && upper+lower >= 2 || latin && upper > 0 && lower > 1 && terminologyMessageCyrillic.MatchString(normalized)
			// Stable lowercase product/technology identifiers commonly used in correspondence.

			if !technical && !terminologyKnownIdentifiers[strings.ToLower(name)] {
				continue
			}
			if len([]rune(name)) < 2 || len([]rune(name)) > 160 || len(result) >= 200 {
				continue
			}
			result[name] = bounded(clean(line), 300)
		}
	}
	return result
}

// Retired entry point: imported messages never populate the manual dictionary.
func (s *Server) processTerminologyMessages(ctx context.Context) bool { return false }
