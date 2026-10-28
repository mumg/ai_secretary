package server

import "time"

func (q *request) workerWatchdogComponent() M {
	rows := q.rows(`SELECT state,reason,state_since,started_at,heartbeat_at,workers,metrics FROM worker_watchdog_instances ORDER BY heartbeat_at DESC`)
	if len(rows) == 0 {
		return nil
	}
	metrics := M{"instances_alive": 0, "workers_active": 0, "workers_waiting": 0, "workers_idle": 0, "workers_cancelling": 0, "recoveries": 0, "wakeups": 0, "process_restarts": 0, "panics": 0}
	status, message := "OK", "Контроль обработки работает"
	now := time.Now()
	recentRestarts := 0
	workers := []M{}
	var observed any
	for _, row := range rows {
		stamp := timestamp(row["heartbeat_at"])
		if observed == nil {
			observed = row["heartbeat_at"]
		}
		m := obj(row, "metrics")
		if start := timestamp(row["started_at"]); start != nil && now.Sub(*start) < 15*time.Minute && num(m, "process_restarts") > 0 {
			recentRestarts++
		}
		if stamp != nil && now.Sub(*stamp) < 24*time.Hour {
			for k, src := range map[string]string{"recoveries": "recovered", "wakeups": "wakeups", "process_restarts": "process_restarts", "panics": "panics"} {
				metrics[k] = num(metrics, k) + num(m, src)
			}
		}
		if stamp == nil || now.Sub(*stamp) > 20*time.Second || str(row, "state") == "stopped" {
			continue
		}
		metrics["instances_alive"] = num(metrics, "instances_alive") + 1
		if str(row, "state") == "restart_required" {
			status, message = "BUSY", "Watchdog перезапускает обработчик"
			if since := timestamp(row["state_since"]); since != nil && now.Sub(*since) > 90*time.Second {
				status, message = "ERROR", "Автовосстановление обработчика не завершилось; нужна диагностика"
			}
		}
		if str(row, "state") == "database_unavailable" && status != "ERROR" {
			status, message = "BUSY", "Watchdog повторяет проверку очереди в БД"
		}
		for _, worker := range workflowRecords(row["workers"]) {
			workers = append(workers, worker)
			phase := str(worker, "phase")
			key := "workers_active"
			switch phase {
			case "idle":
				key = "workers_idle"
			case "waiting_llm", "paused":
				key = "workers_waiting"
			case "cancelling", "faulted":
				key = "workers_cancelling"
			}
			metrics[key] = num(metrics, key) + 1
		}
	}
	if num(metrics, "instances_alive") == 0 {
		status, message = "BUSY", "Ожидается восстановление обработчика"
		latest := timestamp(rows[0]["heartbeat_at"])
		if latest == nil || now.Sub(*latest) > 90*time.Second {
			status, message = "ERROR", "Обработчик недоступен после попыток восстановления; нужна диагностика"
		}
	} else if num(metrics, "workers_cancelling") > 0 && status != "ERROR" {
		status, message = "BUSY", "Watchdog восстанавливает обработку"
	}
	if recentRestarts >= 3 {
		status, message = "ERROR", "Повторные сбои обработчика; автовосстановление продолжается"
	}
	definitions := []M{}
	for _, d := range [][2]string{{"instances_alive", "Процессов обработчика доступно"}, {"workers_active", "Обработчиков выполняются"}, {"workers_waiting", "Обработчиков ожидают LLM"}, {"workers_idle", "Обработчиков свободно"}, {"workers_cancelling", "Обработчиков восстанавливаются"}, {"recoveries", "Восстановлено заданий и циклов"}, {"wakeups", "Сигналов пробуждения очереди"}, {"process_restarts", "Автоматических перезапусков"}, {"panics", "Перехвачено сбоев цикла"}} {
		definitions = append(definitions, M{"key": d[0], "label": d[1], "format": "integer", "summary": true})
	}
	return M{"id": "worker-watchdog", "label": "Контроль обработчиков и очереди", "component_type": "worker", "status": status, "message": message, "metrics": metrics, "workers": workers, "metric_definitions": definitions, "observed_at": observed, "expires_at": nil}
}
