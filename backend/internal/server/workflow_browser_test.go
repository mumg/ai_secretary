package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

func TestWorkflowBrowserJourney(t *testing.T) {
	if os.Getenv("WORKFLOW_BROWSER_TEST") == "" {
		t.Skip("set WORKFLOW_BROWSER_TEST=1 for the real-browser workflow journey")
	}
	s := testServer(t)
	title := "Synthetic browser input"
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "workflow_browser_mail", "label": "Synthetic browser source", "source_type": "imap", "enabled": false}, 201)
	call(t, s, "POST", "/api/v1/events", M{"source_id": "workflow_browser_mail", "source_type": "imap", "external_id": "synthetic-browser-mail", "event_type": "email", "subject": title, "body": "Synthetic content", "occurred_at": time.Now().UTC().Format(time.RFC3339)}, 202)
	g := workflowLinear([]string{"core.trigger", "core.set", "core.review", "core.create_task", "core.finish"})
	g.Nodes[1].Parameters = M{"values": M{"context.name": "Synthetic browser draft"}}
	g.Nodes[2].Parameters = M{"title": "Synthetic browser approval"}
	g.Nodes[3].Parameters = M{"title": "=context.name"}
	id := workflowTestDefinition(t, s, g)
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic browser workflow", "revision": 2, "graph": g}, 200)
	policyJob(t, s, func(q *request) {
		mergeGraph := workflowLinear([]string{"core.trigger", "core.finish"})
		q.workflowSyncDefinition("synthetic.browser.merge", "Synthetic merge original", "", mergeGraph, "1", "", true, false)
		q.wfExec(`UPDATE wf_definitions SET name='Synthetic merge local' WHERE id='synthetic.browser.merge'`)
		q.workflowSyncDefinition("synthetic.browser.merge", "Synthetic merge incoming", "", mergeGraph, "2", "", true, false)
	})
	workflowStructuralUpdateFixture(t, s, "synthetic.browser.structural")
	caddy := must(os.ReadFile("../../../infra/caddy/Caddyfile"))
	policy := strings.Split(strings.Split(string(caddy), "Content-Security-Policy \"")[1], "\"")[0]
	policy = strings.ReplaceAll(policy, "{$PUBLIC_HOST:localhost}", "localhost")
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		s.ServeHTTP(w, r)
	}))
	defer host.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			if !s.processWorkflowStep(ctx, "") {
				select {
				case <-ctx.Done():
					return
				case <-time.After(50 * time.Millisecond):
				}
			}
		}
	}()
	defer func() {
		cancel()
		<-done
		rows := must(store.Rows(context.Background(), s.Pool, "SELECT DISTINCT sandbox_schema FROM wf_runs WHERE sandbox_schema<>''"))
		for _, row := range rows {
			s.Pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+store.Quote(str(row, "sandbox_schema"))+" CASCADE")
		}
	}()
	script := must(filepath.Abs("../../../platforms/web/tests/workflow-browser.cjs"))
	browserCtx, stopBrowser := context.WithTimeout(ctx, 90*time.Second)
	defer stopBrowser()
	command := exec.CommandContext(browserCtx, "node", script, host.URL, id, title)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("browser journey: %v\n%s", err, output)
	}
	t.Log(string(output))
	var tasks, notifications int
	check(s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM tasks").Scan(&tasks))
	check(s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM notification_queue").Scan(&notifications))
	if tasks != 0 || notifications != 0 {
		t.Fatal("simulation escaped into live domain", tasks, notifications)
	}
}
