ALTER TABLE delegation_history ADD COLUMN old_assignee_name TEXT;
ALTER TABLE delegation_history ADD COLUMN old_assignee_email TEXT;
ALTER TABLE delegation_history ADD COLUMN new_assignee_name TEXT;
ALTER TABLE delegation_history ADD COLUMN new_assignee_email TEXT;
