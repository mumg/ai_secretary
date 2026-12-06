package server

import (
	"errors"
	"fmt"
	"time"
)

// An unavailable model is an outage, not a defect of the chat task. The live
// step keeps its agent state and waits with a growing delay instead of
// exhausting the ordinary three attempts. After the bounded window the task is
// paused, so an explicit resume continues the same plan and ledger.
const (
	chatModelWaitFirst  = 30 * time.Second
	chatModelWaitMax    = 15 * time.Minute
	chatModelWaitWindow = 2 * time.Hour
)

func chatModelUnavailable(run M, err error) bool {
	if run["object_type"] != "chat" || run["mode"] != "live" || run["parent_id"] != nil {
		return false
	}
	var failure *llmFailure
	// A timeout may be caused by this very input, so it keeps the ordinary
	// attempt budget instead of waiting for hours on a deterministic failure.
	return errors.As(err, &failure) && failure.unavailable && !failure.terminal && llmOutcome(err) != "timeout"
}

// chatModelWaitNext continues the wait only for consecutive attempts; any
// successful turn or a different failure in between starts a new window.
func chatModelWaitNext(operation M, attempt int, now time.Time) (M, time.Duration, bool) {
	previous := obj(operation, "model_wait")
	count, since := 1, now
	if int(num(previous, "attempt")) == attempt-1 {
		if started, err := time.Parse(time.RFC3339Nano, str(previous, "since")); err == nil {
			count, since = int(num(previous, "count"))+1, started
		}
	}
	delay := chatModelWaitFirst
	for i := 1; i < count && delay < chatModelWaitMax; i++ {
		delay *= 2
	}
	delay = min(delay, chatModelWaitMax)
	wait := M{"count": count, "since": since.UTC().Format(time.RFC3339Nano), "attempt": attempt, "delay_seconds": int(delay / time.Second)}
	return wait, delay, now.Sub(since) >= chatModelWaitWindow
}

func (q *request) chatModelWaitNotice(run M, detail string, delay time.Duration, expired bool) {
	id := run["object_id"]
	q.historyEvent(id, "llm.wait", M{"error": detail, "delay_seconds": delay.Seconds(), "expired": expired})
	live := &chatLiveWriter{server: q.server, ctx: q.Context, id: id}
	if expired {
		q.exec(`UPDATE chat_requests SET status='PENDING',control_state='PAUSED',error=$2,next_attempt_at=NULL,updated_at=now() WHERE id=$1 AND control_state<>'CANCELLED'`, id, detail)
		message := q.contactText("Выполнение приостановлено: модель недоступна дольше двух часов. План и выполненные действия сохранены; попросите продолжить, когда модель снова заработает.", "Execution paused: the model has been unavailable for more than two hours. The plan and completed actions are retained; ask to continue once the model works again.", "执行已暂停：模型已超过两小时不可用。计划和已完成的操作已保留；模型恢复后请要求继续。")
		message += "\n\n" + q.contactText("Причина: ", "Reason: ", "原因：") + bounded(detail, 500)
		q.chatActivity(id, newID(), "assistant", message, M{"reason": detail})
		live.publish(chatUpdate{Stage: "tools", Message: message})
		live.flush()
		return
	}
	q.exec(`UPDATE chat_requests SET status='PENDING',error=$2,next_attempt_at=now()+$3::int*interval '1 second',updated_at=now() WHERE id=$1 AND control_state<>'CANCELLED'`, id, detail, int(delay/time.Second))
	minutes := max(1, int((delay+time.Minute-1)/time.Minute))
	live.publish(chatUpdate{Stage: "retrying", Message: q.contactText(fmt.Sprintf("Модель недоступна, повторю через %d мин. Прогресс поручения сохранён.", minutes), fmt.Sprintf("The model is unavailable; retrying in %d min. Task progress is retained.", minutes), fmt.Sprintf("模型不可用，%d 分钟后重试。任务进度已保留。", minutes))})
}
