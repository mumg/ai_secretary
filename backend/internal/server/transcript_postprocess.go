package server

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Port of kimi-skills/transcriber/scripts/postprocess.py. The original text
// remains immutable; every edit retains its byte and Unicode source span.
const transcriptPostprocessVersion = "postprocess-v1"

//go:embed asr/ru_words.txt
var transcriptRussianWords string

//go:embed asr/postprocess.json
var transcriptPostprocessRules []byte

type transcriptLexicon struct {
	EnglishTerms                    []string          `json:"english_terms"`
	ShortValid                      []string          `json:"short_valid"`
	RussianSuffixes                 []string          `json:"russian_suffixes"`
	MixedDirect                     map[string]string `json:"mixed_direct"`
	RussianToEnglish                map[string]string `json:"ru_to_en"`
	EnglishFixed                    map[string]string `json:"english_fixed"`
	VisualToLatin                   map[string]string `json:"visual_cyr_to_lat"`
	PhoneticToLatin                 map[string]string `json:"phonetic_cyr_to_lat"`
	LatinToRussian                  map[string]string `json:"latin_to_cyr"`
	MergedWords                     map[string]string `json:"merged_words"`
	PhoneticWords                   map[string]string `json:"phonetic_words"`
	words, english, short, suffixes map[string]bool
}

var transcriptLexiconOnce sync.Once
var transcriptLexiconData transcriptLexicon
var transcriptPostprocessFingerprint string

func asrLexicon() *transcriptLexicon {
	transcriptLexiconOnce.Do(func() {
		check(json.Unmarshal(transcriptPostprocessRules, &transcriptLexiconData))
		set := func(words []string) map[string]bool {
			out := make(map[string]bool, len(words))
			for _, word := range words {
				out[strings.ToLower(word)] = true
			}
			return out
		}
		transcriptLexiconData.words = set(strings.Fields(transcriptRussianWords))
		transcriptLexiconData.english = set(transcriptLexiconData.EnglishTerms)
		transcriptLexiconData.short = set(transcriptLexiconData.ShortValid)
		transcriptLexiconData.suffixes = set(transcriptLexiconData.RussianSuffixes)
		transcriptPostprocessFingerprint = hash([]any{transcriptPostprocessVersion, transcriptRussianWords, string(transcriptPostprocessRules)})
	})
	return &transcriptLexiconData
}

func asrTranslate(text string, replacements map[string]string) string {
	var out strings.Builder
	for _, ch := range text {
		if value, ok := replacements[string(ch)]; ok {
			out.WriteString(value)
		} else {
			out.WriteRune(ch)
		}
	}
	return out.String()
}

func asrCaseLike(original, value string) string {
	upper, lower := 0, 0
	for _, ch := range original {
		if ch >= 'A' && ch <= 'Z' {
			upper++
		}
		if ch >= 'a' && ch <= 'z' {
			lower++
		}
	}
	if upper > lower {
		return strings.ToUpper(value)
	}
	first, _ := utf8.DecodeRuneInString(original)
	if unicode.IsUpper(first) {
		v, n := utf8.DecodeRuneInString(value)
		return string(unicode.ToUpper(v)) + value[n:]
	}
	return value
}

var asrHybrid = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,6}[а-яё][а-яё'’-]*$`)
var asrLatinSuffix = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9-]*)([а-яё][а-яё'’-]*)$`)
var asrWord = regexp.MustCompile(`[\p{L}][\p{L}\p{N}'’-]*`)
var asrInlineCode = regexp.MustCompile("`[^`\n]*`")
var asrTime = `\d{1,2}:\d{2}(?::\d{2})?(?:[.:,]\d{1,3})?`
var asrBracketLabel = regexp.MustCompile(`^\s*(?:\[[^\]\n]+\]\s*)?\[` + asrTime + `\]\s*`)
var asrTimeSpeaker = regexp.MustCompile(`^\s*` + asrTime + `\s*·\s*`)
var asrSpeakerTime = regexp.MustCompile(`^\s*[^\n]{1,120}\s+` + asrTime + `:\s*$`)

func asrMixed(text string) bool {
	latin, cyrillic := false, false
	for _, ch := range strings.ToLower(text) {
		latin = latin || ch >= 'a' && ch <= 'z'
		cyrillic = cyrillic || ch >= 'а' && ch <= 'я' || ch == 'ё'
	}
	return latin && cyrillic
}

func (lex *transcriptLexicon) englishStem(text string) (string, bool) {
	phonetic := strings.ToLower(asrTranslate(text, lex.PhoneticToLatin))
	if lex.english[phonetic] {
		return asrCaseLike(text, phonetic), true
	}
	if fixed, ok := lex.EnglishFixed[phonetic]; ok {
		return fixed, true
	}
	visual := asrTranslate(text, lex.VisualToLatin)
	// Unlike a blind homoglyph conversion, an unknown word remains a proposal.
	if lex.english[strings.ToLower(visual)] {
		return asrCaseLike(text, strings.ToLower(visual)), true
	}
	return "", false
}

func (lex *transcriptLexicon) mixedWord(text string) (string, string) {
	if asrHybrid.MatchString(text) {
		return "", "legitimate"
	}
	if fixed, ok := lex.MixedDirect[strings.ToLower(text)]; ok {
		return fixed, "fixed"
	}
	russian := asrTranslate(text, lex.LatinToRussian)
	if fixed, ok := lex.RussianToEnglish[strings.ToLower(russian)]; ok {
		return fixed, "fixed"
	}
	if strings.Contains(text, "-") {
		parts := strings.Split(text, "-")
		for i, part := range parts {
			if !asrMixed(part) {
				continue
			}
			fixed, verdict := lex.mixedWord(part)
			if verdict != "fixed" {
				return "", "unresolved"
			}
			parts[i] = fixed
		}
		return strings.Join(parts, "-"), "fixed"
	}
	if parts := asrLatinSuffix.FindStringSubmatch(text); len(parts) == 3 && lex.suffixes[strings.ToLower(parts[2])] {
		if fixed, ok := lex.englishStem(parts[1]); ok {
			return fixed, "fixed"
		}
		return "", "unresolved"
	}
	cyrillic, latin := 0, 0
	for _, ch := range strings.ToLower(text) {
		if ch >= 'а' && ch <= 'я' || ch == 'ё' {
			cyrillic++
		}
		if ch >= 'a' && ch <= 'z' {
			latin++
		}
	}
	if cyrillic > latin {
		if lex.words[strings.ToLower(russian)] {
			return russian, "fixed"
		}
		return "", "unresolved"
	}
	if fixed, ok := lex.englishStem(text); ok {
		return fixed, "fixed"
	}
	return "", "unresolved"
}

// A range never includes a speaker label or a line break, so joining tokens
// cannot combine adjacent speakers, sentences or separate utterances.
func asrSpeechRanges(body string) [][2]int {
	ranges := [][2]int{}
	for offset := 0; offset < len(body); {
		end := strings.IndexByte(body[offset:], '\n')
		if end < 0 {
			end = len(body)
		} else {
			end += offset
		}
		line, start := body[offset:end], offset
		if loc := asrBracketLabel.FindStringIndex(line); loc != nil {
			start += loc[1]
		} else if loc := asrTimeSpeaker.FindStringIndex(line); loc != nil {
			// Legacy source format uses a dedicated label line. Inline sources
			// delimit the name with a colon after the time-and-dot prefix.
			if colon := strings.IndexByte(line[loc[1]:], ':'); colon >= 0 {
				start += loc[1] + colon + 1
			} else {
				start = end
			}
		} else if asrSpeakerTime.MatchString(line) {
			start = end
		}
		if start < end {
			ranges = append(ranges, [2]int{start, end})
		}
		offset = end + 1
	}
	return ranges
}

func asrProtectedToken(body string, start, end int) bool {
	// Protect the ENTIRE surrounding whitespace token, including URL schemes,
	// email domains, versions, file names, source identifiers and inline code.
	left, right := start, end
	for left > 0 {
		ch, size := utf8.DecodeLastRuneInString(body[:left])
		if unicode.IsSpace(ch) {
			break
		}
		left -= size
	}
	for right < len(body) {
		ch, size := utf8.DecodeRuneInString(body[right:])
		if unicode.IsSpace(ch) {
			break
		}
		right += size
	}
	token := strings.Trim(body[left:right], ".,!?;:\"'()[]{}«»")
	return protectedTermFragment(token) || strings.ContainsAny(token, "_`=.")
}

func applyTranscriptCorrections(body string, rules []terminologyRule) (string, []M, []M) {
	_, replacements, ambiguous := applyTermCorrections(body, rules)
	return applyTranscriptPostprocessing(body, rules, replacements, ambiguous)
}

func applyTranscriptPostprocessing(body string, rules []terminologyRule, replacements, ambiguous []M) (string, []M, []M) {
	lex := asrLexicon()
	protected := append(append([]M{}, replacements...), ambiguous...)
	for _, loc := range asrInlineCode.FindAllStringIndex(body, -1) {
		protected = append(protected, termPosition(body, loc[0], loc[1]))
	}
	// Explicit dictionary decisions and existing correct names take precedence
	// over the bundled language rules, including a blocked variant.
	for _, rule := range rules {
		values := []string{rule.Canonical}
		if rule.Policy == "BLOCK" {
			values = append(values, rule.Value)
		}
		for _, value := range values {
			if value == "" {
				continue
			}
			pattern := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(value))
			for _, loc := range pattern.FindAllStringIndex(body, -1) {
				if termBoundary(body, loc[0], loc[1]) {
					protected = append(protected, termPosition(body, loc[0], loc[1]))
				}
			}
		}
	}
	available := func(start, end int) bool {
		for _, span := range protected {
			if start < int(num(span, "byte_end")) && end > int(num(span, "byte_start")) {
				return false
			}
		}
		return true
	}
	add := func(start, end int, value, reason string) {
		entry := termPosition(body, start, end)
		entry["original"], entry["corrected"] = body[start:end], value
		entry["reason"], entry["algorithm"] = reason, transcriptPostprocessVersion
		entry["confidence"], entry["confidence_kind"] = 1.0, "rule_match_score"
		replacements = append(replacements, entry)
		protected = append(protected, entry)
	}
	propose := func(start, end int, reason string) {
		entry := termPosition(body, start, end)
		entry["original"], entry["reason"], entry["algorithm"] = body[start:end], reason, transcriptPostprocessVersion
		ambiguous = append(ambiguous, entry)
		protected = append(protected, entry)
	}
	for _, bounds := range asrSpeechRanges(body) {
		words := asrWord.FindAllStringIndex(body[bounds[0]:bounds[1]], -1)
		for i := 0; i < len(words); i++ {
			start, end := bounds[0]+words[i][0], bounds[0]+words[i][1]
			if !available(start, end) || asrProtectedToken(body, start, end) {
				continue
			}
			word := body[start:end]
			// fix_word_breaks: require a dictionary entry for each join, retain
			// valid word pairs, one-letter prepositions and sentence punctuation.
			merged, mergedEnd, lastWord := word, end, i
			for j := i + 1; j < len(words) && j <= i+10; j++ {
				nextStart, nextEnd := bounds[0]+words[j][0], bounds[0]+words[j][1]
				next := body[nextStart:nextEnd]
				separator := body[mergedEnd:nextStart]
				if strings.TrimSpace(separator) != "" || !available(start, nextEnd) || asrProtectedToken(body, nextStart, nextEnd) {
					break
				}
				leftLen, rightLen := utf8.RuneCountInString(merged), utf8.RuneCountInString(next)
				if leftLen == 1 || rightLen == 1 && leftLen <= 3 || leftLen > 1 && rightLen > 1 && lex.words[strings.ToLower(merged)] && lex.words[strings.ToLower(next)] {
					break
				}
				combined := merged + next
				if !lex.words[strings.ToLower(combined)] {
					break
				}
				first, _ := utf8.DecodeRuneInString(next)
				if unicode.IsUpper(first) {
					combined = merged + strings.ToLower(next)
				}
				merged, mergedEnd, lastWord = combined, nextEnd, j
			}
			if lastWord > i {
				add(start, mergedEnd, merged, "asr_word_break")
				i = lastWord
				continue
			}
			low := strings.ToLower(word)
			if fixed, ok := lex.MergedWords[low]; ok {
				add(start, end, asrCaseLike(word, fixed), "asr_merged_words")
			} else if fixed, ok := lex.PhoneticWords[low]; ok {
				add(start, end, asrCaseLike(word, fixed), "asr_known_phonetic")
			} else if asrMixed(word) {
				fixed, verdict := lex.mixedWord(word)
				if verdict == "fixed" && fixed != word {
					add(start, end, fixed, "asr_mixed_script")
				}
				if verdict == "unresolved" {
					propose(start, end, "unresolved_mixed_script")
				}
			}
		}
		// The source filters short unknown replies. Here they are review-only:
		// deleting an unfamiliar acronym or a brief answer can change meaning.
		text := strings.TrimSpace(body[bounds[0]:bounds[1]])
		letters, known := 0, false
		for _, loc := range words {
			word := strings.ToLower(body[bounds[0]+loc[0] : bounds[0]+loc[1]])
			letters += utf8.RuneCountInString(word)
			known = known || lex.short[word] || lex.english[word] || lex.words[word]
		}
		if text != "" && letters > 0 && letters < 6 && !known && available(bounds[0], bounds[1]) && !protectedTermFragment(text) {
			propose(bounds[0], bounds[1], "possible_asr_fragment")
		}
	}
	sort.SliceStable(replacements, func(i, j int) bool { return num(replacements[i], "byte_start") < num(replacements[j], "byte_start") })
	sort.SliceStable(ambiguous, func(i, j int) bool { return num(ambiguous[i], "byte_start") < num(ambiguous[j], "byte_start") })
	var out strings.Builder
	last := 0
	for _, entry := range replacements {
		start, end := int(num(entry, "byte_start")), int(num(entry, "byte_end"))
		out.WriteString(body[last:start])
		out.WriteString(str(entry, "corrected"))
		last = end
	}
	out.WriteString(body[last:])
	return out.String(), replacements, ambiguous
}
