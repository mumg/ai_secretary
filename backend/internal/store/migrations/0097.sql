-- Contact details are source facts; manual names remain in person_directory.
ALTER TABLE person_observations ADD COLUMN contact_details JSONB NOT NULL DEFAULT '{}';
