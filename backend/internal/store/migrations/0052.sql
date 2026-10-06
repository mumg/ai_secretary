-- Topic extraction rules did not change between these releases. Preserve
-- already computed summaries when switching to an explicit algorithm revision.
UPDATE conversation_threads
SET topic_summary_target_version = 'thread-topics-v1'
WHERE topic_summary_target_version IN ('0.7.131', '0.7.132');

UPDATE conversation_threads
SET topic_summary_version = 'thread-topics-v1'
WHERE topic_summary_version IN ('0.7.131', '0.7.132');
