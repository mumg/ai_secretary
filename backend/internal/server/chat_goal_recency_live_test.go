//go:build live_llm

package server

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveChatRecentFeedbackKeepsState(t *testing.T) {
	s := livePreviewServer(t)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	root = must(filepath.Abs(root))
	check(os.MkdirAll(root, 0700))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	id := newID()
	pages := []M{}
	for index := 1; index <= 6; index++ {
		pages = append(pages, M{"id": fmt.Sprintf("card-%d", index), "title": fmt.Sprintf("Учебная карточка %d", index), "blocks": []M{}})
	}
	value := M{"filename": "neutral-cards.pptx", "theme": M{"font": "Arial"}, "slides": pages}
	policyJob(t, s, func(q *request) {
		history := chatGoalRecencyHistory()
		start := time.Now().Add(-time.Hour)
		for index := 0; index < len(history); index += 2 {
			q.insert("chat_requests", M{"session_id": session["id"], "query": history[index]["content"], "answer": history[index+1]["content"], "status": "COMPLETED", "context_valid": true, "created_at": start.Add(time.Duration(index) * time.Minute)})
		}
		q.exec("INSERT INTO chat_context_items(id,session_id,title,summary,value) VALUES($1,$2,$3,$4,$5)", id, session["id"], "Учебный макет", "Шесть нейтральных учебных карточек", workflowJSON(value))
	})
	j := &presentationJourney{t: t, s: s, session: str(session, "id"), directory: root, logical: map[string]string{}}
	after, failures := j.turn(presentationGoal{code: "C-ambiguous", intent: "ambiguous", immutable: true}, M{"message": "Вроде ничего, но пока не уверен.", "intent": "ambiguous", "target_slides": []int{}})
	presentationWrite(filepath.Join(root, "recent-feedback-result.json"), M{"request": pick(obj(after, "request"), "query", "answer", "status", "work_state"), "oracle_failures": failures})
	if len(failures) > 0 {
		t.Fatal("Uncertainty changed the draft or created an artifact", failures)
	}
	policyJob(t, s, func(q *request) {
		actual := q.chatContextRecord(id, str(session, "id"), false)
		if hash(actual["value"]) != hash(value) || num(actual, "revision") != 1 {
			t.Fatal("Uncertain feedback changed the saved content")
		}
	})
}
