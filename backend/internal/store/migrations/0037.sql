-- A previous X.500 participant filter marked some valid calendar meetings as
-- cancelled even though their source event still says they are confirmed.
UPDATE meetings AS m
SET status = 'CONFIRMED', updated_at = now()
FROM communication_events AS e
WHERE e.id = m.source_event_id
  AND m.status = 'CANCELLED'
  AND e.raw_headers::jsonb->'Calendar-Event'->>'status' = 'CONFIRMED';
