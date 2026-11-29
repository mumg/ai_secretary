package server

import (
	"regexp"
	"strconv"
	"sync"
	"time"
)

// The exact count of a prompt is known only to the server that tokenized it:
// usage.prompt_tokens of a completed response, or the count a context refusal
// names. The application's generic estimate stays the measure of size; what is
// learned is how many estimated tokens one real token of this model and
// decision type is worth. In one end-to-end run of the installed application
// the estimate was 1.6 to 3.5 times the count the server reported, and the
// planner packed to a third of the window the model had.
const (
	llmTokenRequestSamples = 4 // latest decisions of one request that count
	// One earlier decision describes the content of the next less reliably than
	// several: measured on the live model, the ratio of a check moved by 17 %
	// between its first, small prompt and its second.
	llmTokenRequestMargin  = 1.15 // three or more earlier decisions
	llmTokenRequestMargin2 = 1.20 // two
	llmTokenRequestMargin1 = 1.30 // one
	llmTokenModelSamples   = 12   // latest decisions of one type for the model
	llmTokenModelFresh     = 2 * time.Hour
	llmTokenModelMargin    = 1.35
	llmTokenModelMinSample = 3
	llmTokenRatioFloor     = 0.5 // an estimate below the server's count packs less
	llmTokenRatioCeiling   = 4.0
)

type llmTokenSample struct {
	ratio           float64 // estimated prompt tokens per real prompt token
	estimated, real int
	at              time.Time
}

type llmTokenCalibration struct {
	mu      sync.Mutex
	samples map[string][]llmTokenSample // decision type → the latest samples
	seen    time.Time
}

// llmTokenFit prices the window for one decision.
type llmTokenFit struct {
	ratio, margin float64
	samples       int
	scope         string // request, model or none
}

func (c *llmTokenCalibration) observe(decision string, sample llmTokenSample) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.samples == nil {
		c.samples = map[string][]llmTokenSample{}
	}
	last := c.samples[decision]
	// Streamed usage frames repeat one count: one decision, one sample.
	if n := len(last); n > 0 && last[n-1].real == sample.real && last[n-1].estimated == sample.estimated {
		return
	}
	if len(last) == llmTokenModelSamples {
		last = last[1:]
	}
	c.samples[decision] = append(last, sample)
	c.seen = sample.at
}

// ratio is the smallest ratio among the latest count samples: the larger token
// count it implies is the safe side of a prediction.
func (c *llmTokenCalibration) ratio(decision string, count int, fresh time.Duration, now time.Time) (float64, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	samples := c.samples[decision]
	if len(samples) > count {
		samples = samples[len(samples)-count:]
	}
	ratio, used := 0.0, 0
	for _, sample := range samples {
		if fresh > 0 && now.Sub(sample.at) > fresh {
			continue
		}
		if used == 0 || sample.ratio < ratio {
			ratio = sample.ratio
		}
		used++
	}
	return ratio, used
}

func (c *llmTokenCalibration) lastSeen() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seen
}

func llmTokenCalibrationFor(store *sync.Map, key string) *llmTokenCalibration {
	if value, ok := store.Load(key); ok {
		return value.(*llmTokenCalibration)
	}
	value, _ := store.LoadOrStore(key, &llmTokenCalibration{})
	return value.(*llmTokenCalibration)
}

// llmDecisionType names the kind of a decision for its calibration: the
// response schema, or the purpose of a request sent without one.
func llmDecisionType(purpose, schema string) string {
	if schema != "" {
		return schema
	}
	return purpose
}

// chatRequestID names the chat request a decision belongs to, if it is one.
func chatRequestID(q *request) string {
	if q.workflowRun != nil && q.workflowRun["object_type"] == "chat" {
		return str(q.workflowRun, "object_id")
	}
	return ""
}

// observeLLMPromptTokens remembers one exact count of a prompt next to the
// estimate of the same prompt: for the request that made it, and for the
// model. Requests are forgotten after the model's samples go stale.
func (s *Server) observeLLMPromptTokens(key, request, decision string, estimated, real, size int) {
	// A count of a whole prompt is at least one token per thirty-two bytes. A
	// server that reports only the uncached part of a prompt is not counted.
	if decision == "" || estimated <= 0 || real <= 0 || real > 1<<24 || size > 0 && real*32 < size {
		return
	}
	sample := llmTokenSample{ratio: float64(estimated) / float64(real), estimated: estimated, real: real, at: time.Now()}
	if sample.ratio < llmTokenRatioFloor {
		sample.ratio = llmTokenRatioFloor
	} else if sample.ratio > llmTokenRatioCeiling {
		sample.ratio = llmTokenRatioCeiling
	}
	llmTokenCalibrationFor(&s.llmTokenModels, key).observe(decision, sample)
	if request == "" {
		return
	}
	llmTokenCalibrationFor(&s.llmTokenRequests, request+"\n"+key).observe(decision, sample)
	if s.llmTokenObservations.Add(1)%256 == 0 {
		s.llmTokenRequests.Range(func(id, value any) bool {
			if time.Since(value.(*llmTokenCalibration).lastSeen()) > llmTokenModelFresh {
				s.llmTokenRequests.Delete(id)
			}
			return true
		})
	}
}

// llmTokenFit is how the window is priced for a decision: by the request's own
// latest decisions of that type, else by the model's, else not at all.
func (s *Server) llmTokenFit(key, request, decision string) llmTokenFit {
	now := time.Now()
	if request != "" {
		if value, ok := s.llmTokenRequests.Load(request + "\n" + key); ok {
			if ratio, n := value.(*llmTokenCalibration).ratio(decision, llmTokenRequestSamples, 0, now); n > 0 {
				margin := llmTokenRequestMargin
				if n == 1 {
					margin = llmTokenRequestMargin1
				} else if n == 2 {
					margin = llmTokenRequestMargin2
				}
				return llmTokenFit{ratio: ratio, margin: margin, samples: n, scope: "request"}
			}
		}
	}
	if value, ok := s.llmTokenModels.Load(key); ok {
		if ratio, n := value.(*llmTokenCalibration).ratio(decision, llmTokenModelSamples, llmTokenModelFresh, now); n >= llmTokenModelMinSample {
			return llmTokenFit{ratio: ratio, margin: llmTokenModelMargin, samples: n, scope: "model"}
		}
	}
	return llmTokenFit{ratio: 1, margin: 1, scope: "none"}
}

// Only the numbers of a context refusal are taken from its body: the window
// the server names and the count of the prompt it refused. The text may echo
// the request and stays local, as in llmProviderError.
var (
	llmRefusalWindow = regexp.MustCompile(`(?i)maximum context length (?:is|of) (\d{3,8})|context (?:length|window|size) (?:is|of) (\d{3,8})`)
	llmRefusalPrompt = regexp.MustCompile(`(?i)prompt contains (\d{3,8}) input tokens|\((\d{3,8}) in the messages?|prompt is (\d{3,8}) tokens`)
)

// llmContextRefusalCounts reads the window and the prompt count a context
// refusal names; zero when it names none.
func llmContextRefusalCounts(body []byte) (window, prompt int) {
	if len(body) == 0 || len(body) > llmProviderErrorLimit {
		return 0, 0
	}
	text := string(body)
	if match := llmRefusalWindow.FindStringSubmatch(text); match != nil {
		for _, group := range match[1:] {
			if n, _ := strconv.Atoi(group); n >= 1024 && n <= 1<<24 {
				window = n
			}
		}
	}
	if match := llmRefusalPrompt.FindStringSubmatch(text); match != nil {
		for _, group := range match[1:] {
			if n, _ := strconv.Atoi(group); n > 0 && n <= 1<<24 {
				prompt = n
			}
		}
	}
	return window, prompt
}

// exactContextRetry takes the numbers of a context refusal in place of
// halving the window. The server named its window and the exact count of the
// prompt it refused: the window is kept as the server stated it, and the
// request's own calibration now holds the exact pair, so the next pack is
// sized by it. It reports whether the refusal named a count at all.
func (q *request) exactContextRetry(cfg M, call AnalysisRequest, failure *llmFailure) bool {
	if !failure.contextLimit || failure.refusedPrompt <= 0 || failure.promptEstimate <= 0 {
		return false
	}
	key := llmBudgetKey(cfg)
	if window := failure.refusedWindow; window >= 4096 {
		q.server.llmChatBudgets.Store(key, M{"budget": window, "source": "provider_refusal", "known": true})
	}
	q.server.observeLLMPromptTokens(key, chatRequestID(q), llmDecisionType(string(call.Purpose), call.Schema), failure.promptEstimate, failure.refusedPrompt, failure.promptBytes)
	return true
}
