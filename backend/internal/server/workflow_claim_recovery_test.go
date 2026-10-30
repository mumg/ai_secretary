package server

import (
	"context"
	"testing"
	"time"
)

func workflowClaimTestRun(t *testing.T, s *Server) (string, string) {
	t.Helper()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_claim_mail", "label": "Synthetic recovery source", "source_type": "imap", "enabled": false}, 201)
	var event M
	policyJob(t, s, func(q *request) {
		for i, external := range []string{"synthetic-oldest-mail", "synthetic-following-mail"} {
			e := q.createEvent(M{"source_id": "synthetic_claim_mail", "source_type": "imap", "event_type": "email", "external_id": external, "thread_external_id": external, "subject": "Synthetic recovery mail", "body": "Synthetic already analyzed material.", "occurred_at": time.Now().Add(time.Duration(i-2) * time.Hour), "content_hash": external})
			if i == 0 {
				event = e
			}
		}
		q.prepareSourceMailQueue("synthetic_claim_mail")
	})
	g := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "email"}
	g.Nodes[1].Parameters = M{"values": M{"context.saved": "Synthetic previously analyzed result"}}
	definition := workflowPublishObjectTest(t, s, g)
	var run string
	policyJob(t, s, func(q *request) {
		run = str(q.workflowStart(q.workflowDefinition(definition), g, "step-0", q.workflowInput("event", str(event, "id")), newID(), "live", "event", str(event, "id"), "", nil), "id")
		q.exec("UPDATE communication_events SET analysis_state='PROCESSING',wf_run_id=$2 WHERE id=$1", event["id"], run)
	})
	for i := 0; i < 2; i++ {
		if !s.processWorkflowStep(t.Context(), run) {
			t.Fatal("predecessor did not execute", i)
		}
	}
	var step string
	check(s.Pool.QueryRow(t.Context(), "SELECT id FROM wf_steps WHERE run_id=$1 AND node_id='step-2'", run).Scan(&step))
	return run, step
}

func TestWorkflowAbandonedClaimRecoversWithoutRepeatingCompletedSteps(t *testing.T) {
	for _, missing := range []bool{false, true} {
		name := "legacy-long-lease"
		if missing {
			name = "missing-lease"
		}
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			run, step := workflowClaimTestRun(t, s)
			policyJob(t, s, func(q *request) {
				if len(q.rows(eventClaimSQL(), false)) != 0 {
					t.Fatal("later mail overtook unfinished event")
				}
			})
			lease := "now()+interval '30 minutes'"
			if missing {
				lease = "NULL"
			}
			policySQL(t, s, "UPDATE wf_steps SET state='RUNNING',attempts=1,lease_token=$2,lease_until="+lease+" WHERE id=$1", step, newID())
			if New(s.Pool, s.Config, s.Version).processWorkflowStep(t.Context(), run) {
				t.Fatal("legacy claim skipped its bounded grace period")
			}
			var remaining float64
			check(s.Pool.QueryRow(t.Context(), "SELECT extract(epoch FROM lease_until-now())::float8 FROM wf_steps WHERE id=$1", step).Scan(&remaining))
			if remaining <= 0 || remaining > 31 {
				t.Fatal("abandoned claim retains a long or missing lease", remaining)
			}
			// Advance the bounded interval without making the test sleep for it.
			policySQL(t, s, "UPDATE wf_steps SET lease_until=now()-interval '1 second' WHERE id=$1", step)
			if !New(s.Pool, s.Config, s.Version).processWorkflowStep(t.Context(), run) {
				t.Fatal("restarted executor did not recover finalization")
			}
			policyJob(t, s, func(q *request) {
				r := q.wfOne("SELECT state,output FROM wf_runs WHERE id=$1", run)
				if r["state"] != "COMPLETED" || str(obj(obj(r, "output"), "context"), "saved") != "Synthetic previously analyzed result" {
					t.Fatal("saved result lost", r["state"])
				}
				if num(q.wfOne("SELECT count(*) AS n FROM wf_history WHERE run_id=$1 AND node_id='step-1' AND kind='running'", run), "n") != 1 {
					t.Fatal("completed predecessor repeated")
				}
				ready := q.rows(eventClaimSQL(), false)
				if len(ready) != 1 || str(ready[0], "external_id") != "synthetic-following-mail" {
					t.Fatal("mail queue did not unblock after finalization")
				}
				if num(q.one("SELECT count(*) AS n FROM llm_recent_requests"), "n") != 0 {
					t.Fatal("finalization invoked LLM again")
				}
			})
		})
	}
}

func TestWorkflowActiveTransactionPreventsLeaseRecovery(t *testing.T) {
	s := testServer(t)
	run, step := workflowClaimTestRun(t, s)
	token := newID()
	policySQL(t, s, "UPDATE wf_steps SET state='RUNNING',attempts=1,lease_token=$2,lease_until=now()-interval '1 second' WHERE id=$1", step, token)
	tx := must(s.Pool.Begin(t.Context()))
	defer tx.Rollback(context.Background())
	_, err := tx.Exec(t.Context(), "SELECT id FROM wf_runs WHERE id=$1 FOR UPDATE", run)
	check(err)
	_, err = tx.Exec(t.Context(), "SELECT id FROM wf_steps WHERE id=$1 FOR UPDATE", step)
	check(err)
	if New(s.Pool, s.Config, s.Version).processWorkflowStep(t.Context(), run) {
		t.Fatal("active transaction was reclaimed despite its row lock")
	}
	var actual string
	check(s.Pool.QueryRow(t.Context(), "SELECT lease_token FROM wf_steps WHERE id=$1", step).Scan(&actual))
	if actual != token {
		t.Fatal("active executor fenced out")
	}
	check(tx.Rollback(context.Background()))
	if !New(s.Pool, s.Config, s.Version).processWorkflowStep(t.Context(), run) {
		t.Fatal("abandoned row did not recover after its owner released it")
	}
}

func TestWorkflowFreshClaimBoundedAndFormerOwnerCannotRecordFailure(t *testing.T) {
	s := testServer(t)
	run, step := workflowClaimTestRun(t, s)
	// Model ownership changing after the claim is written but before its former
	// owner enters the execution transaction. Capture the actual issued lease.
	policySQL(t, s, `CREATE TABLE synthetic_claim_observation(seconds double precision,token uuid);
 CREATE FUNCTION synthetic_replace_claim() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
  IF OLD.state='PENDING' AND NEW.state='RUNNING' AND NEW.node_id='step-2' THEN
   NEW.lease_token=gen_random_uuid();
   INSERT INTO synthetic_claim_observation VALUES(extract(epoch FROM NEW.lease_until-now()),NEW.lease_token);
  END IF;
  RETURN NEW;
 END $$;
 CREATE TRIGGER synthetic_claim_transfer BEFORE UPDATE ON wf_steps FOR EACH ROW EXECUTE FUNCTION synthetic_replace_claim()`)
	if !s.processWorkflowStep(t.Context(), run) {
		t.Fatal("step not claimed")
	}
	policyJob(t, s, func(q *request) {
		observation := q.one("SELECT * FROM synthetic_claim_observation")
		if num(observation, "seconds") <= 0 || num(observation, "seconds") > 31 {
			t.Fatal("new claim still reserves half an hour", observation["seconds"])
		}
		current := q.wfOne("SELECT state,lease_token FROM wf_steps WHERE id=$1", step)
		if current["state"] != "RUNNING" || str(current, "lease_token") != str(observation, "token") {
			t.Fatal("former owner changed new ownership")
		}
		if str(q.one("SELECT analysis_state FROM communication_events WHERE wf_run_id=$1", run), "analysis_state") != "PROCESSING" {
			t.Fatal("former owner failed source event")
		}
		if num(q.wfOne("SELECT count(*) AS n FROM wf_history WHERE step_id=$1 AND kind='error'", step), "n") != 0 {
			t.Fatal("former owner recorded an error against the new execution")
		}
	})
}
