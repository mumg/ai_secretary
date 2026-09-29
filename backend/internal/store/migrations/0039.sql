ALTER TABLE meeting_result_mailings DROP CONSTRAINT meeting_result_mailings_status_check;
ALTER TABLE meeting_result_mailings ADD CONSTRAINT meeting_result_mailings_status_check
    CHECK (status IN ('PENDING','SENDING','DRAFT','SENT','FAILED','UNKNOWN','CANCELLED'));
ALTER TABLE meeting_result_mailings ADD COLUMN draft_only BOOLEAN NOT NULL DEFAULT TRUE;
