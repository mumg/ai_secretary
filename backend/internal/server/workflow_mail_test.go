package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func workflowMailTestSetup(t *testing.T, signature string, images []any, handler http.HandlerFunc) (*Server, M, workflowGraph) {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"mail_signature": M{"text": signature, "images": images}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		q.insert("communication_sources", M{"id": "synthetic_mail", "label": "Synthetic mail", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": upstream.URL, "auth_type": "noauth", "primary_smtp_address": "sender@example.test"}})
		return true
	})
	check(err)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic outgoing message"}, 201).(map[string]any)
	graph := workflowLinear([]string{"core.trigger", "core.set", "core.send_mail", "core.finish"})
	graph.Nodes[1].Parameters = M{"values": M{"context.body": "Synthetic **message**", "context.to": []string{"recipient@example.test"}, "context.cc": "copy@example.test", "context.bcc": "hidden@example.test"}}
	graph.Nodes[2].Parameters = M{"source_id": "synthetic_mail"}
	graph.Actions = []M{{"id": "send", "label": "Synthetic send", "object_types": []string{"task"}, "node": "step-0"}}
	return s, task, graph
}
func workflowStartMailTestRun(t *testing.T, s *Server, task M, graph workflowGraph) string {
	t.Helper()
	id := workflowTestDefinition(t, s, graph)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	actions := call(t, s, "GET", "/api/v1/workflow-actions?object_type=task&object_id="+str(task, "id"), nil, 200).(map[string]any)
	run := call(t, s, "POST", "/api/v1/workflow-actions/"+id+"/send", M{"object_type": "task", "object_id": task["id"], "revision": actions["revision"], "request_id": newID()}, 202).(map[string]any)
	return str(run, "id")
}
func workflowMailSOAP(w http.ResponseWriter, request string) {
	body := `<m:SendItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode></m:SendItemResponseMessage>`
	if strings.Contains(request, "<m:CreateItem ") {
		body = `<m:CreateItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:Message><t:ItemId Id="synthetic-draft" ChangeKey="key-1"/></t:Message></m:Items></m:CreateItemResponseMessage>`
	}
	if strings.Contains(request, "<m:CreateAttachment>") {
		body = `<m:CreateAttachmentResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Attachments><t:FileAttachment><t:AttachmentId Id="synthetic-image" RootItemChangeKey="key-2"/></t:FileAttachment></m:Attachments></m:CreateAttachmentResponseMessage>`
	}
	w.Header().Set("Content-Type", "text/xml")
	w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages" xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"><s:Body>` + body + `</s:Body></s:Envelope>`))
}
func TestWorkflowSendMailSignatureImagesAndDurableReceipt(t *testing.T) {
	var mu sync.Mutex
	requests := []string{}
	image := M{"id": "synthetic_logo", "name": "synthetic.png", "content_type": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg=="}
	s, task, g := workflowMailTestSetup(t, "Synthetic signature\n[[image:synthetic_logo]]", []any{image}, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		requests = append(requests, string(data))
		mu.Unlock()
		workflowMailSOAP(w, string(data))
	})
	id := workflowStartMailTestRun(t, s, task, g)
	s.drainWorkflow(context.Background(), id)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
	if run["state"] != "WAITING" {
		t.Fatal("mail did not suspend durably", run["state"])
	}
	// A changed setting must not silently replace the signature of a queued message.
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"mail_signature": M{"text": "Synthetic later signature"}}}, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	if !restarted.dispatchWorkflowMail(context.Background()) {
		t.Fatal("mail not dispatched")
	}
	restarted.drainWorkflow(context.Background(), id)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || obj(obj(obj(run, "output"), "context"), "mail_delivery")["status"] != "SENT" {
		t.Fatal("delivery not recorded", run["state"])
	}
	if restarted.dispatchWorkflowMail(context.Background()) {
		t.Fatal("completed mail claimed twice")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatal("expected create draft, attach signature image, send", len(requests))
	}
	for _, want := range []string{"Synthetic signature", "Synthetic outgoing message", "recipient@example.test", "<t:CcRecipients>", "copy@example.test", "<t:BccRecipients>", "hidden@example.test", "signature-synthetic_logo@ai-secretary", "&lt;strong&gt;message&lt;/strong&gt;"} {
		if !strings.Contains(requests[0], want) {
			t.Fatal("mail content missing", want)
		}
	}
	if strings.Contains(requests[0], "Synthetic later signature") || !strings.Contains(requests[1], "<t:IsInline>true</t:IsInline>") || !strings.Contains(requests[2], "<m:SendItem ") {
		t.Fatal("signature image or frozen content lost")
	}
}
func TestWorkflowSendMailSimulationDoesNotDispatch(t *testing.T) {
	requests := 0
	s, task, g := workflowMailTestSetup(t, "Synthetic simulation signature", []any{}, func(w http.ResponseWriter, r *http.Request) { requests++; workflowMailSOAP(w, "") })
	id := workflowTestDefinition(t, s, g)
	result := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(result, "id"))
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(result, "id"), nil, 200).(map[string]any)
	preview := obj(obj(obj(run, "output"), "context"), "simulated_action")
	if run["state"] != "COMPLETED" || preview["performed"] != false || !strings.Contains(str(preview, "body_with_signature"), "Synthetic simulation signature") {
		t.Fatal("mail simulation incomplete", run["state"], preview)
	}
	if s.dispatchWorkflowMail(context.Background()) || requests != 0 {
		t.Fatal("simulation sent mail")
	}
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+str(result, "id")+"/discard-sandbox", M{"include_children": true}, 200)
}
func TestWorkflowSendMailReviewEditsEffectiveMessage(t *testing.T) {
	request := ""
	s, task, g := workflowMailTestSetup(t, "Synthetic approved signature", []any{}, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		request = string(data)
		workflowMailSOAP(w, request)
	})
	g.Nodes[2].Settings = M{"require_review": true}
	id := workflowStartMailTestRun(t, s, task, g)
	s.drainWorkflow(context.Background(), id)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
	if run["state"] != "WAITING_REVIEW" {
		t.Fatal(run["state"])
	}
	review := run["reviews"].([]any)[0].(map[string]any)
	c := obj(obj(review, "envelope"), "context")
	obj(c, "mail")["body"] = "Synthetic edited message"
	obj(c, "mail")["to"] = []string{"edited@example.test"}
	saved := call(t, s, "PUT", "/api/v1/review/"+str(review, "id")+"/context", M{"revision": review["revision"], "context": c}, 200).(map[string]any)
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"revision": saved["revision"], "status": "APPROVED"}, 200)
	s.drainWorkflow(context.Background(), id)
	if !s.dispatchWorkflowMail(context.Background()) || !strings.Contains(request, "Synthetic edited message") || !strings.Contains(request, "edited@example.test") || !strings.Contains(request, "Synthetic approved signature") {
		t.Fatal("approved message not sent", request)
	}
}
func TestWorkflowSendMailUnknownOutcomeRequiresReconciliation(t *testing.T) {
	var requests atomic.Int64
	s, task, g := workflowMailTestSetup(t, "Synthetic signature", []any{}, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		connection, _, _ := w.(http.Hijacker).Hijack()
		connection.Close()
	})
	id := workflowStartMailTestRun(t, s, task, g)
	s.drainWorkflow(context.Background(), id)
	s.dispatchWorkflowMail(context.Background())
	s.dispatchWorkflowMail(context.Background())
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
	var step M
	for _, raw := range run["steps"].([]any) {
		m := raw.(map[string]any)
		if m["node_id"] == "step-2" {
			step = m
		}
	}
	if step["state"] != "WAITING_EFFECT" || requests.Load() != 1 {
		t.Fatal("uncertain message retried", step["state"], requests.Load())
	}
	call(t, s, "POST", "/api/v1/admin/workflow-steps/"+str(step, "id")+"/resolve", M{"resolution": "performed"}, 200)
	s.drainWorkflow(context.Background(), id)
	completed := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
	if completed["state"] != "COMPLETED" || requests.Load() != 1 {
		t.Fatal("receipt reconciliation repeated mail")
	}
}
func TestWorkflowSendMailCancelledQueueDoesNotSend(t *testing.T) {
	requests := 0
	s, task, g := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) { requests++; workflowMailSOAP(w, "") })
	id := workflowStartMailTestRun(t, s, task, g)
	s.drainWorkflow(context.Background(), id)
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+id+"/cancel", M{}, 200)
	if s.dispatchWorkflowMail(context.Background()) || requests != 0 {
		t.Fatal("cancelled mail was sent")
	}
}
func TestWorkflowPaletteBuiltinIcons(t *testing.T) {
	s := testServer(t)
	for _, component := range workflowBuiltinComponents() {
		icon := str(component, "icon")
		request := httptest.NewRequest("GET", icon, nil)
		response := httptest.NewRecorder()
		s.ServeHTTP(response, request)
		if response.Code != 200 || !strings.Contains(response.Header().Get("Content-Type"), "image/svg+xml") || !strings.Contains(response.Body.String(), "<svg") {
			t.Fatalf("missing palette icon %s: %s (%d)", component["id"], icon, response.Code)
		}
	}
}

func TestWorkflowMeetingMailUsesGenericSendAndJavaScript(t *testing.T) {
	var graph workflowGraph
	for _, d := range workflowBackgroundDefaults() {
		if d["id"] == "builtin.meeting_mail" {
			graph = d["graph"].(workflowGraph)
		}
	}
	if len(graph.Nodes) != 5 || graph.Nodes[2].Type != "core.javascript" || graph.Nodes[3].Type != "core.send_mail" {
		t.Fatal("meeting mail must use generic components")
	}
	for _, c := range workflowBuiltinComponents() {
		if c["id"] == "builtin.meeting_mail.send" {
			t.Fatal("duplicate mail component in palette")
		}
	}
	env := M{"context": M{}, "original": M{"source_id": "synthetic_mail", "recipients": []string{"guest@example.test"}, "subject": "Synthetic meeting summary", "body": "Synthetic result", "draft_only": true, "inline_images": []any{}}}
	env["context"] = workflowJavaScript(context.Background(), graph.Nodes[2], env)
	if workflowParameter(graph.Nodes[3].Parameters["body"], env) != "Synthetic result" || workflowParameter(graph.Nodes[3].Parameters["draft_only"], env) != true {
		t.Fatal("JS mapping lost meeting parameters")
	}
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool { q.validateWorkflow(graph); return true })
	if err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowGenericMailDraftDoesNotSendOrDuplicateSignature(t *testing.T) {
	requests := []string{}
	s, task, g := workflowMailTestSetup(t, "Shared signature", []any{}, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		requests = append(requests, string(data))
		workflowMailSOAP(w, string(data))
	})
	g.Nodes[2].Parameters["draft_only"] = true
	g.Nodes[2].Parameters["append_signature"] = false
	g.Nodes[2].Parameters["body"] = "Prepared result\n\nShared signature"
	id := workflowStartMailTestRun(t, s, task, g)
	s.drainWorkflow(context.Background(), id)
	s.dispatchWorkflowMail(context.Background())
	s.drainWorkflow(context.Background(), id)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
	if len(requests) != 1 || !strings.Contains(requests[0], `MessageDisposition="SaveOnly"`) || strings.Count(requests[0], "Shared signature") != 1 {
		t.Fatal("draft must be saved once with one signature", requests)
	}
	if run["state"] != "COMPLETED" || obj(obj(obj(run, "output"), "context"), "mail_delivery")["status"] != "DRAFT" {
		t.Fatal("draft receipt missing", run["state"])
	}
}

func TestWorkflowMeetingMailUpgradePreservesEditedGraph(t *testing.T) {
	g := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	g.Nodes[1].Type = "builtin.meeting_mail.send"
	g.Nodes[1].Settings = M{"require_review": true}
	g, changed := workflowUpgradeMeetingMail(g)
	if !changed || len(g.Nodes) != 4 || g.Nodes[1].Type != "core.javascript" || g.Nodes[3].Type != "core.send_mail" || !boolean(g.Nodes[3].Settings, "require_review") {
		t.Fatal("legacy graph was not upgraded safely")
	}
	if g.ports("step-1")[0][0].Node != g.Nodes[3].ID || g.ports(g.Nodes[3].ID)[0][0].Node != "step-2" {
		t.Fatal("custom connections lost")
	}
	if _, changed := workflowUpgradeMeetingMail(g); changed {
		t.Fatal("migration is not idempotent")
	}
}
