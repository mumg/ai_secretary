package server

import "github.com/mumg/ai_secretary/backend/internal/exchangeclient"

func (q *request) calendarDeliveryArgs(input M) M {
	args := workflowClone(input)
	if args == nil {
		args = M{}
	}
	if q.outgoingMailDraftOnly() || boolean(args, "draft_only") {
		args["draft_only"], args["send_invitations"] = true, false
	}
	args["timezone"] = q.now().Location().String()
	zone, ok := exchangeclient.WindowsTimeZone(str(args, "timezone"))
	if ok {
		args["exchange_timezone"] = zone
	} else {
		delete(args, "exchange_timezone")
	}
	return args
}
