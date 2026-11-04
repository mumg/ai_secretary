package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatWorkStateAndElapsedAnchorStreamWithoutNewProgress(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic state request"}, 202).(map[string]any))
	if row["work_state"] != "queued" {
		t.Fatal("new request has no explicit queue state", row["work_state"])
	}
	policySQL(t, s, `UPDATE chat_requests SET status='PROCESSING' WHERE id=$1`, row["id"])
	frontend := httptest.NewServer(s)
	defer frontend.Close()
	response := must((&http.Client{Timeout: 8 * time.Second}).Get(frontend.URL + "/api/v1/chat/requests/" + str(row, "id") + "/live"))
	defer response.Body.Close()
	scanner := bufio.NewScanner(response.Body)
	next := func() M {
		for scanner.Scan() {
			if !strings.HasPrefix(scanner.Text(), "data: ") {
				continue
			}
			var update M
			if err := json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update); err != nil {
				t.Fatal(err)
			}
			return update
		}
		t.Fatal("missing live state update", scanner.Err())
		return nil
	}
	initial := next()
	if initial["work_state"] != "working" || timestamp(initial["created_at"]) == nil {
		t.Fatal("live work state or elapsed anchor missing", initial)
	}
	call(t, s, "POST", "/api/v1/chat/requests/"+str(row, "id")+"/control", M{"action": "pause"}, 200)
	paused := next()
	if paused["work_state"] != "paused" || paused["control_state"] != "PAUSED" || paused["created_at"] != initial["created_at"] || timestamp(paused["updated_at"]) == nil {
		t.Fatal("pause failed to reach SSE without a progress revision", paused)
	}
	policySQL(t, s, `UPDATE chat_requests SET status='COMPLETED',answer='Synthetic result' WHERE id=$1`, row["id"])
	if final := next(); final["work_state"] != "complete" {
		t.Fatal("finished request still appears active", final)
	}
}

func TestChatWorkStateWaitsForUserInsteadOfClaimingWork(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic review request"}, 202).(map[string]any))
	policySQL(t, s, `UPDATE chat_requests SET status='PROCESSING' WHERE id=$1`, row["id"])
	g := workflowLinear([]string{"core.trigger", "core.review", "core.finish"})
	g.Nodes[1].Parameters = M{"title": "Synthetic choice", "answer_mode": "text"}
	runID := startStandaloneToolRun(t, s, g)
	policyJob(t, s, func(q *request) { q.wfExec(`UPDATE wf_runs SET object_id=$2 WHERE id=$1`, runID, row["id"]) })
	s.drainWorkflow(context.Background(), runID)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
	if result["work_state"] != "waiting_user" {
		t.Fatal("pending review is presented as active computation", result["work_state"])
	}
}

func TestChatTerminalDurationHasDurableEndTimestamp(t *testing.T) {
	s := testServer(t)
	for _, status := range []string{"COMPLETED", "FAILED"} {
		t.Run(status, func(t *testing.T) {
			row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Учебная проверка длительности"}, 202).(map[string]any))
			policySQL(t, s, `UPDATE chat_requests SET status=$2,created_at=clock_timestamp()-interval '43 seconds',completed_at=NULL WHERE id=$1`, row["id"], status)
			result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
			if result["completed_at"] == nil {
				t.Fatal("terminal request lost its stable end timestamp")
			}
			ended := str(result, "completed_at")
			policySQL(t, s, `UPDATE chat_requests SET updated_at=clock_timestamp()+interval '1 hour',debug=false WHERE id=$1`, row["id"])
			reloaded := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
			if reloaded["completed_at"] != ended {
				t.Fatal("status refresh changed duration")
			}
			frontend := httptest.NewServer(s)
			defer frontend.Close()
			response := must((&http.Client{Timeout: 5 * time.Second}).Get(frontend.URL + "/api/v1/chat/requests/" + str(row, "id") + "/live"))
			defer response.Body.Close()
			scanner := bufio.NewScanner(response.Body)
			found := false
			for scanner.Scan() {
				if !strings.HasPrefix(scanner.Text(), "data: ") {
					continue
				}
				var event M
				check(json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &event))
				if event["completed_at"] != ended {
					t.Fatal("live delivery omitted the completion timestamp")
				}
				found = true
			}
			if !found || scanner.Err() != nil {
				t.Fatal("completion event unavailable", scanner.Err())
			}
			policySQL(t, s, `UPDATE chat_requests SET status='PENDING' WHERE id=$1`, row["id"])
			reopened := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
			if reopened["completed_at"] != nil {
				t.Fatal("resumed request reused a prior completion timestamp")
			}
		})
	}
}
