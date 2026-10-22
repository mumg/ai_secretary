-- Debugging is now live-only; remove recordings made by the old debugger.
UPDATE chat_request_live SET debug_responses='[]'::jsonb WHERE debug_responses<>'[]'::jsonb;
UPDATE chat_requests SET debug=false WHERE debug;
