package server

import "testing"

func TestWorkflowSetEnvelopeFields(t *testing.T) {
	env := workflowEventEnvelope(M{"subject": "Synthetic meeting", "event_type": "meeting_result"})
	before := workflowClone(env)
	workflowSet(env, "context.page_title", "2026-10-20")
	workflowSet(env, "title", workflowParameter("=context.page_title", env))
	workflowSet(env, "source.kind", "synthetic_transform")
	workflowSet(env, "original.summary", "Synthetic publication body")
	workflowSet(env, "participants", []any{M{"name": "Synthetic participant"}})
	workflowSet(env, "custom.nested.value", true)
	validateWorkflowEnvelope(env)
	if env["title"] != "2026-10-20" || workflowPath(env, "source.kind") != "synthetic_transform" || workflowPath(env, "original.summary") != "Synthetic publication body" || workflowPath(env, "custom.nested.value") != true {
		t.Fatal("envelope field changes were lost")
	}
	if before["title"] != "Synthetic meeting" || workflowPath(before, "original.summary") != nil {
		t.Fatal("input snapshot was mutated")
	}
	for _, path := range []string{"", ".title", "context..body", "title."} {
		t.Run(path, func(t *testing.T) {
			defer func() {
				if err, ok := recover().(apiError); !ok || err.Status != 422 {
					t.Fatal("invalid field path must be rejected")
				}
			}()
			workflowSet(env, path, "Synthetic value")
		})
	}
	t.Run("invalid envelope", func(t *testing.T) {
		defer func() {
			if err, ok := recover().(apiError); !ok || err.Status != 422 {
				t.Fatal("changed envelope must still satisfy its schema")
			}
		}()
		workflowSet(env, "title", 42)
		validateWorkflowEnvelope(env)
	})
}
