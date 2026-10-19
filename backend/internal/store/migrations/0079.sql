CREATE INDEX wf_steps_mail_queue ON wf_steps(created_at) WHERE state='WAITING_MAIL' AND operation->>'kind'='send_mail';
