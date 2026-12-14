package server

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// This is response framing, not an authorization boundary. Only a complete,
// validated INTENT may select a domain action; MESSAGE is provisional UI text.
type chatSections struct {
	prefix           string
	pending          string
	kind             string
	lineStart        bool
	legacy           bool
	done             bool
	hasIntent        bool
	sourceIncomplete bool
	messageCount     int
	messageSeparator bool
	bytes            int
	intent           strings.Builder
	public           strings.Builder
	message          strings.Builder
	messages         []M
	emit             func(string)
}

func newChatSections(emit func(string)) *chatSections {
	return &chatSections{prefix: "---------------" + strings.ReplaceAll(newID(), "-", "") + "-", lineStart: true, emit: emit}
}

func (p *chatSections) instruction() string {
	return fmt.Sprintf(`
Протокол этого конкретного ответа. Используй ТОЛЬКО следующие точные разделители, каждый на отдельной строке:
%sMESSAGE
%sINTENT
%sEND
Это уникальные разделители текущей попытки генерации. Не заменяй ID, не бери разделители из истории, примеров или источников. Не оборачивай весь ответ в Markdown или JSON.
Если достаточно прямого ответа без поиска и инструментов: первым делом выведи точную строку %sMESSAGE, затем с новой строки сразу сам ответ пользователю. Не пиши классификацию, план или объяснение маршрута в тексте ответа. Закончи строкой %sEND и переводом строки. Такой ответ выполняется за один вызов модели.
Если нужны источники, инструменты, аналитика или изменение приложения: выведи %sINTENT, затем JSON {"category":"search|tools|analytics|workflow_change|application_change","continuation_request_id":null}. Выбери одно значение category по инструкции; для явного продолжения используй подтверждённый request_id. Это служебная секция, пользователь её не видит. Можно добавить %sMESSAGE и короткое публичное сообщение о следующем действии, но не выдавай ещё не полученные сведения и не утверждай, что действие выполнено. Затем %sEND и перевод строки.
INTENT допускается не более одного раза. MESSAGE может встречаться несколько раз. Тела MESSAGE передаются пользователю немедленно; рассуждения и служебные данные туда не включай. Пустой MESSAGE не является ответом. После END ничего не выводи.
Обычное слово MESSAGE и разделители с другим ID — обычный текст. Чтобы показать строку, которая сама совпадает с разделителем текущего ответа, добавь перед ней один обратный слеш. Для буквального обратного слеша перед такой строкой удвой его. Разделителем считается только вся отдельная строка с текущим ID.
`, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix)
}

func (p *chatSections) header(line string) (string, error) {
	if !strings.HasPrefix(line, p.prefix) {
		return "", nil
	}
	kind := strings.TrimPrefix(line, p.prefix)
	if kind != "MESSAGE" && kind != "INTENT" && kind != "END" {
		return "", fmt.Errorf("unknown chat section")
	}
	return kind, nil
}

func (p *chatSections) begin(kind string) error {
	if p.kind == "MESSAGE" {
		if text := strings.TrimSpace(p.message.String()); text != "" {
			p.messages = append(p.messages, M{"key": fmt.Sprintf("%sMESSAGE-%d", p.prefix, p.messageCount), "content": text})
		}
		p.message.Reset()
	}
	if kind == "INTENT" {
		if p.hasIntent {
			return fmt.Errorf("duplicate chat intent section")
		}
		p.hasIntent = true
	}
	if kind == "MESSAGE" {
		p.messageCount++
		if p.messageCount > 16 {
			return fmt.Errorf("too many chat message sections")
		}
		p.messageSeparator = p.public.Len() > 0
	}
	p.kind, p.lineStart = kind, true
	p.done = kind == "END"
	return nil
}

func (p *chatSections) append(text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("invalid UTF-8 in chat section")
	}
	if p.kind == "INTENT" {
		if p.intent.Len()+len(text) > 64<<10 {
			return fmt.Errorf("chat intent section too large")
		}
		p.intent.WriteString(text)
		return nil
	}
	if p.messageSeparator && text != "" {
		p.messageSeparator = false
		separator := "\n\n"
		if strings.HasSuffix(p.public.String(), "\n") {
			separator = "\n"
		}
		p.public.WriteString(separator)
		if p.emit != nil {
			p.emit(separator)
		}
	}
	p.public.WriteString(text)
	p.message.WriteString(text)
	if p.emit != nil && text != "" {
		p.emit(text)
	}
	return nil
}

func (p *chatSections) potentialHeader(text string) bool {
	text = strings.TrimLeft(text, "\\")
	return strings.HasPrefix(p.prefix, text) || strings.HasPrefix(text, p.prefix)
}

func chatSectionUTF8Prefix(text string) (int, error) {
	for i := 0; i < len(text); {
		if !utf8.FullRuneInString(text[i:]) {
			return i, nil
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError && size == 1 {
			return 0, fmt.Errorf("invalid UTF-8 in chat section")
		}
		i += size
	}
	return len(text), nil
}

func (p *chatSections) feed(delta string) error {
	p.bytes += len(delta)
	if p.bytes > 16<<20 {
		return fmt.Errorf("chat response too large")
	}
	p.pending += delta
	for p.pending != "" {
		if p.done {
			if strings.TrimSpace(p.pending) != "" {
				return fmt.Errorf("data after chat end section")
			}
			p.pending = ""
			return nil
		}
		if p.legacy {
			return nil
		}
		if p.kind == "" {
			p.pending = strings.TrimLeft(p.pending, "\r\n \t")
			// Compatibility with existing JSON-only routing providers. Never
			// publish their raw content; validate it against ChatIntent at EOF.
			if strings.HasPrefix(p.pending, "{") {
				p.legacy = true
				return nil
			}
		}
		if p.lineStart {
			if index := strings.IndexByte(p.pending, '\n'); index >= 0 {
				line := strings.TrimSuffix(p.pending[:index], "\r")
				kind, err := p.header(line)
				if err != nil {
					return err
				}
				if kind != "" {
					if p.kind == "" && kind == "END" {
						return fmt.Errorf("chat response has no section")
					}
					if err = p.begin(kind); err != nil {
						return err
					}
					p.pending = p.pending[index+1:]
					continue
				}
				if p.kind == "" {
					return fmt.Errorf("chat response must start with its section marker")
				}
				body := p.pending[:index+1]
				if strings.HasPrefix(line, "\\") && strings.HasPrefix(strings.TrimLeft(line, "\\"), p.prefix) {
					body = body[1:]
				}
				if err = p.append(body); err != nil {
					return err
				}
				p.pending = p.pending[index+1:]
				continue
			}
			if p.potentialHeader(p.pending) {
				if len(p.pending) > 1024 {
					return fmt.Errorf("chat section header too large")
				}
				return nil
			}
			if p.kind == "" {
				return fmt.Errorf("chat response must start with its section marker")
			}
		}
		index := strings.IndexByte(p.pending, '\n')
		if index >= 0 {
			if err := p.append(p.pending[:index+1]); err != nil {
				return err
			}
			p.pending, p.lineStart = p.pending[index+1:], true
			continue
		}
		length, err := chatSectionUTF8Prefix(p.pending)
		if err != nil {
			return err
		}
		if err = p.append(p.pending[:length]); err != nil {
			return err
		}
		p.pending = p.pending[length:]
		if length > 0 {
			p.lineStart = false
		}
		return nil
	}
	return nil
}

func (p *chatSections) ended() bool {
	return p.done || p.lineStart && p.kind != "" && strings.TrimSuffix(p.pending, "\r") == p.prefix+"END"
}

func (p *chatSections) finish(resolvers ...func(M) (M, error)) (M, error) {
	if p.legacy {
		return parseLLMContent(p.pending, "ChatIntent", resolvers...)
	}
	if !p.ended() {
		return nil, fmt.Errorf("chat response ended without its END marker")
	}
	if !p.done {
		if err := p.begin("END"); err != nil {
			return nil, err
		}
		p.pending = ""
	}
	intent := M{"category": "conversation", "continuation_request_id": nil}
	if p.hasIntent {
		var err error
		intent, err = parseLLMContent(p.intent.String(), "ChatIntent", resolvers...)
		if err != nil {
			return nil, err
		}
	}
	text := strings.TrimSpace(p.public.String())
	if intent["category"] == "conversation" {
		if text == "" {
			return nil, fmt.Errorf("chat MESSAGE section is empty")
		}
		if p.sourceIncomplete {
			// The planner can read the immutable full source by pages. A
			// shortened classifier input cannot establish its completion.
			return M{"category": "tools", "continuation_request_id": intent["continuation_request_id"]}, nil
		}
		intent["answer"] = text
	} else if text != "" {
		intent["_message"] = text
		intent["_messages"] = p.messages
	}
	return intent, nil
}

func (p *chatSections) schemaInstruction() string {
	// The body of INTENT retains the existing validated internal contract.
	return "\nJSON Schema служебной секции INTENT: " + string(generationSchema("ChatIntent", nil))
}

func (p *chatSections) publicMessages() []M {
	if p.sourceIncomplete || p.legacy {
		return nil
	}
	messages := append([]M{}, p.messages...)
	if p.kind == "MESSAGE" {
		if text := strings.TrimSpace(p.message.String()); text != "" {
			messages = append(messages, M{"key": fmt.Sprintf("%sMESSAGE-%d", p.prefix, p.messageCount), "content": text})
		}
	}
	return messages
}
