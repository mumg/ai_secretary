package server

const taskWriteLock = 726941831

// Task mutations own their serialization and notifications. Generic database
// writes do not infer domain behavior from a table name.
func (q *request) createTask(values M) M {
	q.exec("SELECT pg_advisory_xact_lock($1)", taskWriteLock)
	row := q.insert("tasks", values)
	if row["status"] != "COMPLETED" && row["status"] != "CANCELLED" {
		kind := "NEW_TASK"
		if row["status"] == "NEEDS_CONFIRMATION" {
			kind = "TASK_CONFIRMATION_REQUIRED"
		} else if row["priority"] == "CRITICAL" {
			kind = "CRITICAL_TASK"
		}
		if !boolean(row, "manually_created") || row["priority"] == "CRITICAL" {
			q.notifications = append(q.notifications, [2]string{kind, str(row, "id")})
		}
	}
	q.workflowEmit("task.created", row)
	return row
}

func (q *request) updateTask(id any, values M) M {
	q.exec("SELECT pg_advisory_xact_lock($1)", taskWriteLock)
	// A local merge is final for the absorbed record; importers must not reopen it.
	if previous := q.get("tasks", id); str(previous, "merged_into_id") != "" {
		return previous
	}
	row := q.update("tasks", id, values)
	if values["status"] == "POSSIBLY_COMPLETED" {
		q.notifications = append(q.notifications, [2]string{"TASK_POSSIBLY_COMPLETED", str(row, "id")})
	}
	return row
}
