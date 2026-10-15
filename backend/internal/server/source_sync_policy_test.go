package server

import "testing"

func TestSourceSyncFailurePolicyMatchesBuiltinsAndPlugins(t *testing.T) {
	success := sourceSyncHealthAfter(M{"sync_failure_count": 3}, "OK", "Synthetic synchronization complete")
	if success.Message != "Synthetic synchronization complete" || success.Error != nil || success.Failures != 0 {
		t.Fatal("success message must remain visible while source error is cleared")
	}
	for _, previous := range []bool{false, true} {
		for _, severity := range []string{"ERROR", "DEGRADED"} {
			source := M{}
			if previous {
				source["last_sync_at"] = "synthetic previous sync"
			}
			for attempt := 1; attempt <= 3; attempt++ {
				result := sourceSyncHealthAfter(source, severity, "synthetic connection failure")
				if result.Failures != attempt {
					t.Fatal("failure count drifted")
				}
				if attempt < 3 {
					want := "UNKNOWN"
					if previous {
						want = "OK"
					}
					if result.Status != want || result.Message != nil {
						t.Fatal("transient failure became visible")
					}
				} else if result.Status != severity || result.Message == nil {
					t.Fatal("persistent failure was hidden")
				}
				source["sync_failure_count"] = result.Failures
			}
			recovered := sourceSyncHealthAfter(source, "OK", nil)
			if recovered.Failures != 0 || recovered.Message != nil || recovered.Status != "OK" {
				t.Fatal("success did not reset failures")
			}
		}
	}
}
