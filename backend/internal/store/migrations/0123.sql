-- Generic plugin notifications reuse chat read receipts and desktop delivery.
CREATE TABLE plugin_notification_streams (
 plugin_id VARCHAR(110) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
 stream_key TEXT NOT NULL,
 session_id UUID REFERENCES chat_sessions(id) ON DELETE SET NULL,
 PRIMARY KEY(plugin_id,stream_key)
);
CREATE TABLE plugin_notification_receipts (
 plugin_id VARCHAR(110) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
 external_id TEXT NOT NULL,
 fingerprint TEXT NOT NULL,
 request_id UUID REFERENCES chat_requests(id) ON DELETE SET NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(plugin_id,external_id)
);
