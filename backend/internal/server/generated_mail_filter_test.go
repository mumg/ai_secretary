package server

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func syntheticGeneratedMail(id, marker, author string) parsedMail {
	headers := M{"Message-ID": "<" + id + "@example.invalid>"}
	if marker != "" {
		headers[secretaryMailHeader] = marker
	}
	return parsedMail{Event: M{"external_id": id, "event_type": "email", "subject": "Учебное обсуждение", "body": "Учебный текст письма", "author": author, "occurred_at": time.Now().UTC(), "thread_external_id": "synthetic-correspondence", "participants": []M{{"address": author, "role": "from"}}, "raw_headers": headers}}
}

func TestSecretaryMailExclusionSurvivesMissingReceiptsAndReconciliation(t *testing.T) {
	s := testServer(t)
	var own, ordinary, reply, legacy M
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "generated-mail", "label": "Учебная почта", "source_type": "imap", "enabled": false})
		// The historical delivery receipt may have been removed or reset.
		for _, item := range []struct{ id, direction, marker string }{{"own", "OUTGOING", newID()}, {"ordinary", "OUTGOING", ""}, {"reply", "INCOMING", ""}} {
			parsed := syntheticGeneratedMail(item.id, item.marker, "owner@example.invalid")
			q.persistMail(source, item.direction, parsed)
		}
		own = q.one(`SELECT * FROM communication_events WHERE external_id='own'`)
		ordinary = q.one(`SELECT * FROM communication_events WHERE external_id='ordinary'`)
		reply = q.one(`SELECT * FROM communication_events WHERE external_id='reply'`)
		if own["analysis_state"] != "SKIPPED" || ordinary["analysis_state"] != "PENDING" || reply["analysis_state"] != "PENDING" {
			t.Fatal("generated copy was analyzed or ordinary correspondence was suppressed")
		}
		copy := syntheticGeneratedMail("own", secretaryMailID(obj(own, "raw_headers")), "owner@example.invalid").Event
		copy["direction"] = "INCOMING"
		if q.secretaryMailFilter(copy) == nil {
			t.Fatal("exact incoming copy was not matched to its sent counterpart")
		}
		obj(copy, "raw_headers")["Message-ID"] = "<independent-reply@example.invalid>"
		if q.secretaryMailFilter(copy) != nil {
			t.Fatal("reply with a different message identity was hidden")
		}
		q.reconcileFilters([]M{own}, M{})
		if q.get("communication_events", own["id"])["analysis_state"] != "SKIPPED" {
			t.Fatal("filter reconciliation requeued an application-generated message")
		}
		oldResult := obj(own, "analysis_result")
		oldResult["historical_summary"] = "Учебный сохранённый результат"
		q.update("communication_events", own["id"], M{"analysis_result": oldResult})
		resynced := syntheticGeneratedMail("own", "", "owner@example.invalid")
		obj(resynced.Event, "raw_headers")["Importance"] = "high"
		q.persistMail(source, "OUTGOING", resynced)
		updated := q.get("communication_events", own["id"])
		if updated["analysis_state"] != "SKIPPED" || q.secretaryMailFilter(updated) == nil || obj(updated, "analysis_result")["historical_summary"] != "Учебный сохранённый результат" {
			t.Fatal("a resync without the header lost the durable origin")
		}
		obj(copy, "raw_headers")["Message-ID"] = str(obj(own, "raw_headers"), "Message-ID")
		if q.secretaryMailFilter(copy) == nil {
			t.Fatal("incoming mirror lost provenance when the sent header disappeared")
		}
		q.update("communication_events", own["id"], M{"analysis_state": "COMPLETED", "analysis_result": M{}})
		// Historical data predates the durable classification but still has a marker.
		q.update("communication_events", own["id"], M{"raw_headers": own["raw_headers"]})
		legacy = q.createEvent(M{"source_id": source["id"], "source_type": "imap", "external_id": "legacy-summary", "event_type": "email", "direction": "OUTGOING", "subject": "Учебные итоги", "body": "Учебные итоги", "occurred_at": time.Now(), "content_hash": "legacy-summary", "analysis_state": "SKIPPED", "analysis_result": M{"generated_meeting_summary": true, "meeting_result_id": newID()}})
		// Apply the upgrade's backfill to existing data without model calls.
		q.exec(string(must(os.ReadFile("../store/migrations/0119.sql"))))
	})
	for i := 0; i < 5 && s.processFilterReconciliation(t.Context()); i++ {
	}
	policyJob(t, s, func(q *request) {
		if q.get("communication_events", own["id"])["analysis_state"] != "SKIPPED" {
			t.Fatal("upgrade did not exclude an already processed generated copy")
		}
		if q.get("communication_events", ordinary["id"])["analysis_state"] != "PENDING" || q.get("communication_events", reply["id"])["analysis_state"] != "PENDING" {
			t.Fatal("backfill changed ordinary outgoing mail or a reply")
		}
		summary := q.get("communication_events", legacy["id"])
		if summary["analysis_state"] != "SKIPPED" || !boolean(obj(summary, "analysis_result"), "generated_meeting_summary") {
			t.Fatal("reconciliation lost meeting-summary provenance")
		}
	})
}

func TestSecretaryMailStopsResumedAnalysisBeforeEveryStage(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "generated-checkpoint", "label": "Учебная почта", "source_type": "imap", "enabled": false})
		q.persistMail(source, "OUTGOING", syntheticGeneratedMail("resumed-generated", newID(), "owner@example.invalid"))
		event := q.one(`SELECT * FROM communication_events WHERE external_id='resumed-generated'`)
		stale := workflowClone(event)
		stale["raw_headers"] = M{}
		for _, stage := range []string{"prepare", "analyze", "tasks", "meeting_summary", "save", "delegations", "plan"} {
			q.update("communication_events", event["id"], M{"analysis_state": "PROCESSING"})
			env := workflowEventEnvelope(stale)
			q.workflowRun = M{"id": newID(), "mode": "live", "object_type": "event", "input": env}
			if !q.workflowEventStage(stage, env) {
				t.Fatalf("resumed %s stage did not stop before analysis or writes", stage)
			}
			if q.get("communication_events", event["id"])["analysis_state"] != "SKIPPED" {
				t.Fatal("resumed stage restored a generated copy to processing")
			}
		}
		q.workflowRun = nil
		for _, table := range []string{"tasks", "delegations", "llm_recent_requests"} {
			if num(q.one("SELECT count(*) AS n FROM "+table), "n") != 0 {
				t.Fatalf("generated mail produced %s", table)
			}
		}
	})
}

func TestIncomingSecretaryCopyRequiresKnownDeliveryAndSender(t *testing.T) {
	s, task, graph := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		workflowMailSOAP(w, string(must(io.ReadAll(r.Body))))
	})
	runID := workflowStartMailTestRun(t, s, task, graph)
	s.drainWorkflow(t.Context(), runID)
	if !s.dispatchWorkflowMail(t.Context()) {
		t.Fatal("synthetic mail was not dispatched")
	}
	policyJob(t, s, func(q *request) {
		step := q.wfOne(`SELECT id FROM wf_steps WHERE run_id=$1 AND operation->>'kind'='send_mail'`, runID)
		for _, tc := range []struct {
			author, marker string
			skipped        bool
		}{
			{"sender@example.test", str(step, "id"), true},
			{"recipient@example.test", str(step, "id"), false},
			{"sender@example.test", newID(), false},
			{"recipient@example.test", "", false},
		} {
			event := syntheticGeneratedMail("incoming", tc.marker, tc.author).Event
			event["direction"] = "INCOMING"
			if (q.secretaryMailFilter(event) != nil) != tc.skipped {
				t.Fatal("incoming copy or independent reply was misclassified")
			}
		}
	})
}

func TestExchangeReadsSecretaryMarkerOutsideMime(t *testing.T) {
	marker := newID()
	var requestedMarker atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		w.Header().Set("Content-Type", "text/xml")
		switch {
		case strings.Contains(body, "<m:GetFolder>"):
			writeExchangeTestFolders(w)
		case strings.Contains(body, "<m:FindFolder "):
			writeExchangeTestFolderHierarchy(w, "")
		case strings.Contains(body, "<m:FindItem "):
			items := ""
			if strings.Contains(body, `Id="sentitems"`) || strings.Contains(body, `Id="sent-id"`) {
				items = `<t:Message><t:ItemId Id="generated-item"/></t:Message>`
			}
			fmt.Fprintf(w, `<s:Envelope><s:Body><m:FindItemResponse><m:ResponseMessages><m:FindItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Items>%s</t:Items></m:RootFolder></m:FindItemResponseMessage></m:ResponseMessages></m:FindItemResponse></s:Body></s:Envelope>`, items)
		case strings.Contains(body, "<m:GetItem>"):
			requestedMarker.Store(strings.Contains(body, `PropertyName="X-AI-Secretary-Mail-ID"`))
			mime := base64.StdEncoding.EncodeToString([]byte("From: sender@example.test\r\nTo: recipient@example.test\r\nMessage-ID: <generated-item@example.invalid>\r\nSubject: Synthetic outgoing mail\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nSynthetic body"))
			fmt.Fprintf(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:Message><t:ItemId Id="generated-item"/><t:MimeContent>%s</t:MimeContent><t:ExtendedProperty><t:ExtendedFieldURI DistinguishedPropertySetId="InternetHeaders" PropertyName="X-AI-Secretary-Mail-ID" PropertyType="String"/><t:Value>%s</t:Value></t:ExtendedProperty></t:Message></m:Items></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`, mime, marker)
		default:
			t.Error("unexpected synthetic Exchange operation")
		}
	}))
	t.Cleanup(upstream.Close)
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "generated-exchange", "label": "Учебная почта", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": upstream.URL, "auth_type": "noauth", "primary_smtp_address": "sender@example.test"}})
		q.exchangeSync(source, false)
		event := q.one(`SELECT * FROM communication_events WHERE external_id='<generated-item@example.invalid>'`)
		if event["analysis_state"] != "SKIPPED" || secretaryMailID(obj(event, "raw_headers")) != marker || !requestedMarker.Load() {
			t.Fatal("Exchange lost the marker omitted from MIME or analyzed its own sent copy")
		}
	})
}

func TestExchangeMailOriginPropertySets(t *testing.T) {
	for _, tc := range []struct {
		field string
		found bool
	}{
		{`DistinguishedPropertySetId="InternetHeaders"`, true},
		{`PropertySetId="{00020386-0000-0000-C000-000000000046}"`, true},
		{`DistinguishedPropertySetId="PublicStrings"`, false},
	} {
		event := M{"raw_headers": M{}}
		item := must(parseXML([]byte(`<Message><ExtendedProperty><ExtendedFieldURI ` + tc.field + ` PropertyName="X-AI-Secretary-Mail-ID" PropertyType="String"/><Value>synthetic-origin</Value></ExtendedProperty></Message>`)))
		copyExchangeMailMarker(event, item)
		if (secretaryMailID(obj(event, "raw_headers")) != "") != tc.found {
			t.Fatal("wrong Exchange property set matched", tc.field)
		}
	}
}
