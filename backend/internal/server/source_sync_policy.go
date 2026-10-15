package server

type sourceSyncHealth struct {
	Status   string
	Message  any
	Error    any
	Failures int
}

// Built-in connectors and signed plugins use the same consecutive-failure
// policy. Successful synchronization resets it; a transient failure preserves
// the last known health until three consecutive failures have been reported.
func sourceSyncHealthAfter(source M, status string, message any) sourceSyncHealth {
	result := sourceSyncHealth{Status: status, Message: message, Failures: int(num(source, "sync_failure_count"))}
	if status == "OK" {
		result.Failures = 0
	} else if status == "ERROR" || status == "DEGRADED" {
		result.Failures++
		if result.Failures < 3 {
			result.Status, result.Message = "UNKNOWN", nil
			if source["last_sync_at"] != nil {
				result.Status = "OK"
			}
		}
		result.Error = result.Message
	}
	return result
}
