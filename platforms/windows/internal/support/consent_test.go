package support

import (
	"context"
	"errors"
	"testing"
)

func TestAdministratorStartupRequestsElevationAndHonorsCancellation(t *testing.T) {
	for _, elevated := range []bool{false, true} {
		calls := 0
		relaunched, err := administratorStartup(elevated, func() error { calls++; return nil })
		if err != nil || relaunched == elevated || calls != int(boolean(!elevated)) {
			t.Fatal("unexpected elevation flow")
		}
	}
	cancelled := errors.New("synthetic UAC cancellation")
	if relaunched, err := administratorStartup(false, func() error { return cancelled }); relaunched || !errors.Is(err, cancelled) {
		t.Fatal("cancelled UAC started diagnostics")
	}
}

func TestEveryMutationNeedsSeparateLocalConsentAndReplayIsNotRepeated(t *testing.T) {
	host := &fakeHost{}
	prompts := 0
	audit := &memoryAudit{}
	engine := &Engine{Host: host, Audit: audit, ConfirmRepair: func(ctx context.Context, cmd Command) bool {
		prompts++
		if _, ok := repairDescription(cmd); !ok {
			t.Fatal("unsafe operation offered")
		}
		if len(audit.records) == 0 {
			t.Fatal("confirmation without audit")
		}
		return prompts > 1
	}}
	if _, err := engine.Execute(context.Background(), command(1, "services", Arguments{Target: 5})); err != nil || prompts != 0 {
		t.Fatal("read-only probe asked for mutation permission")
	}
	if r, err := engine.Execute(context.Background(), command(2, "queue_resume", Arguments{})); err != nil || prompts != 0 || r.Result.Metrics["permission_granted"] != 0 {
		t.Fatal("plan acquired permission")
	}
	if r, err := engine.Execute(context.Background(), command(3, "queue_resume", Arguments{Apply: true})); err != nil || r.Result.Status != "denied" || host.repairs != 0 {
		t.Fatal("declined action was executed")
	}
	raw := command(4, "queue_resume", Arguments{Apply: true})
	if r, err := engine.Execute(context.Background(), raw); err != nil || r.Result.Status != "ok" || host.repairs != 1 || prompts != 2 {
		t.Fatal("approved action did not execute")
	}
	if _, err := engine.Execute(context.Background(), raw); err != nil || host.repairs != 1 || prompts != 2 {
		t.Fatal("replayed action asked again or executed again")
	}
	if _, err := engine.Execute(context.Background(), command(5, "queue_resume", Arguments{Apply: true})); err != nil || host.repairs != 2 || prompts != 3 {
		t.Fatal("permission leaked to the next action")
	}
}

func TestLateApprovalAndAuditFailureCannotAuthorizeChanges(t *testing.T) {
	host := &fakeHost{}
	ctx, cancel := context.WithCancel(context.Background())
	engine := &Engine{Host: host, Audit: &memoryAudit{}, ConfirmRepair: func(context.Context, Command) bool { cancel(); return true }}
	if r, err := engine.Execute(ctx, command(1, "service_restart", Arguments{Target: 5, Apply: true})); err != nil || r.Result.Status != "denied" || host.repairs != 0 {
		t.Fatal("late approval authorized a change")
	}
	audit := &memoryAudit{}
	engine = &Engine{Host: host, Audit: audit, ConfirmRepair: func(context.Context, Command) bool { audit.fail = true; return true }}
	if _, err := engine.Execute(context.Background(), command(1, "queue_resume", Arguments{Apply: true})); err == nil || host.repairs != 0 {
		t.Fatal("approval audit failed but change executed")
	}
}

func TestLocalConsentCatalogRejectsOperatorTextAndInvalidTargets(t *testing.T) {
	for _, cmd := range []Command{
		{Tool: "shell", Arguments: Arguments{Apply: true}},
		{Tool: "service_restart", Arguments: Arguments{Apply: true}},
		{Tool: "service_restart", Arguments: Arguments{Target: 7, Apply: true}},
		{Tool: "queue_resume", Arguments: Arguments{Target: 1, Apply: true}},
		{Tool: "queue_resume"},
	} {
		if _, ok := repairDescription(cmd); ok {
			t.Fatal("invalid confirmation plan")
		}
	}
}
