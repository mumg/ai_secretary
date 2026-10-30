package server

// Retain existing runtime IDs: file ownership, grants and saved tool calls use
// them. The legacy package row remains an inert package container, not a source.
func (q *request) upgradeToolPackage(manifest pluginManifest, raw []byte, digest string) M {
	rows := q.rows("SELECT id,source_id,is_template,is_adapter,enabled,permissions,package_manifest FROM plugin_installations WHERE package_id=$1 OR id=$1 ORDER BY id FOR UPDATE", manifest.ID)
	runtimes := 0
	for _, row := range rows {
		if boolean(row, "is_adapter") {
			fail(409, "An adapter cannot become a tool package")
		}
		for _, permission := range stringsArray(row["permissions"]) {
			if permission != pluginWorkflowExecute && permission != pluginFilesRead && permission != pluginFilesWrite {
				fail(409, "A data source cannot become a tool package")
			}
		}
		if !boolean(row, "is_template") {
			runtimes++
		}
	}
	for _, row := range rows {
		template := boolean(row, "is_template") && runtimes > 0
		enabled := !template && boolean(row, "enabled") && pluginPermissionsSubset(manifest.Permissions, stringsArray(row["permissions"]))
		q.exec(`UPDATE plugin_installations SET source_id=NULL,capability_id=NULL,is_template=$2,enabled=$3,
   package_manifest=$4,permissions=$5,package_version=$6,package_sha256=$7,package_bytes=$8,
   configuration_completed_at=NULL,runtime_state='STOPPED',runtime_error='',updated_at=now() WHERE id=$1`,
			row["id"], template, enabled, workflowJSON(manifest), workflowJSON(manifest.Permissions), manifest.Version, digest, raw)
		if row["source_id"] != nil {
			q.exec("UPDATE communication_sources SET enabled=false,configuration_deleted=true,updated_at=now() WHERE id=$1", row["source_id"])
		}
	}
	q.status = 200
	return M{"id": manifest.ID, "package_version": manifest.Version, "package_sha256": digest, "reconfigure_ids": []string{}}
}

func pluginPermissionsSubset(next, previous []string) bool {
	for _, permission := range next {
		found := false
		for _, old := range previous {
			found = found || old == permission
		}
		if !found {
			return false
		}
	}
	return true
}
