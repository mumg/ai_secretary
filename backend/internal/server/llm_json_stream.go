package server

// This is a boundary check, not a replacement for the JSON/schema decoder.
// Keep reading until the provider finishes; a complete prefix must never execute
// if the model follows it with another decision, imagined tool result or prose.
// State is constant-size and survives arbitrary byte/chunk boundaries.
type llmJSONStream struct {
	started, quoted, escaped, complete, wrapped bool
	depth                                       int
}

func (s *llmJSONStream) feed(chunk string) bool {
	if s.wrapped {
		return true
	}
	for i := 0; i < len(chunk); i++ {
		b := chunk[i]
		space := b == ' ' || b == '\t' || b == '\r' || b == '\n'
		if s.complete {
			if !space {
				return false
			}
			continue
		}
		if !s.started {
			if space {
				continue
			}
			if b != '{' && b != '[' {
				// Legacy wrappers (Markdown, think blocks, short prefaces) are
				// still decoded by the existing single-object parser at the end.
				s.wrapped = true
				return true
			}
			s.started = true
			s.depth = 1
			continue
		}
		if s.quoted {
			if s.escaped {
				s.escaped = false
			} else if b == '\\' {
				s.escaped = true
			} else if b == '"' {
				s.quoted = false
			}
			continue
		}
		switch b {
		case '"':
			s.quoted = true
		case '{', '[':
			s.depth++
		case '}', ']':
			s.depth--
			if s.depth == 0 {
				s.complete = true
			}
		}
	}
	return true
}

func llmDecisionStreamFailure(schema, content string) *llmFailure {
	failure := &llmFailure{message: "Модель нарушила формат решения: требуется ровно один завершённый JSON-объект без дополнительного текста", terminal: true, invalidDecisionStream: true}
	if chatStepResponseSchema(schema) {
		failure.invalidDecision = M{"unparsed_response": content, "generation_error": "invalid_decision_stream"}
	}
	return failure
}
