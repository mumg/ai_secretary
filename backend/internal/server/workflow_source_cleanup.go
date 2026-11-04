package server

// Imported MR reviews contain source material in immutable envelopes and step
// checkpoints. Removing an imported object must erase those owned live runs,
// including derived children, as well as its communication event. Independent
// sources and simulation journals have separate retention contracts.
func (q *request) workflowDeleteSourceMRRuns(pluginID string, externalIDs []string) {
	q.wfExec(`WITH RECURSIVE owned AS (
 SELECT id FROM wf_runs WHERE mode='live' AND object_type='merge_request'
 AND input->'source'->>'id'=$1 AND ($2::text[] IS NULL OR object_id=ANY($2::text[]))
 UNION SELECT child.id FROM wf_runs child JOIN owned parent ON child.parent_id=parent.id
 ) DELETE FROM wf_runs WHERE id IN (SELECT id FROM owned)`, pluginID, externalIDs)
}
