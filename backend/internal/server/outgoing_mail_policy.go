package server

func (q *request) outgoingMailDraftOnly() bool {
	return boolean(obj(q.settings(), "automation"), "outgoing_mail_to_drafts")
}

func (q *request) workflowMeetingMailDraft(run, step M) {
	if run["object_type"] == "meeting_mail" {
		q.exec(`UPDATE meeting_result_mailings SET draft_only=true WHERE id=$1`, run["object_id"])
	} else if run["definition_id"] == "builtin.result_mail" {
		q.exec(`UPDATE meeting_result_mailings SET draft_only=true WHERE id=$1`, step["id"])
	}
}
