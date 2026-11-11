package server

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// A skill may describe its static resources in assets/catalog.json: any
// top-level array of records with a stable "id" code and a package "path".
// The model then passes the short code (for example "icon.cloud") as file_id
// and the server substitutes the installed file. The full path-to-ID inventory
// of those resources is never sent to the model.
const skillAssetCatalogPath = "assets/catalog.json"

var skillAssetCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*(?:\.[a-z0-9][a-z0-9_-]*)+$`)

// skillAssetCodes maps a resource code to its installed file ID and path.
func skillAssetCodes(catalog []byte, files map[string]string) map[string]M {
	var document map[string]any
	if json.Unmarshal(catalog, &document) != nil {
		return nil
	}
	codes := map[string]M{}
	for _, section := range document {
		items, ok := section.([]any)
		if !ok {
			continue
		}
		for _, item := range items {
			record, ok := item.(map[string]any)
			if !ok {
				continue
			}
			code, _ := record["id"].(string)
			path, _ := record["path"].(string)
			id := files[path]
			if id == "" || !skillAssetCodePattern.MatchString(code) || codes[code] != nil {
				continue
			}
			codes[code] = M{"id": id, "path": path}
		}
	}
	return codes
}

// Asset codes of the enabled skills, keyed by skill ID. A code used by two
// enabled skills is ambiguous and stays addressable only by its direct link.
func (q *request) skillAssetIndex(skillIDs ...string) map[string]map[string]M {
	query := `SELECT f.skill_id,f.path,f.id,CASE WHEN f.path=$1 THEN convert_from(f.content,'UTF8') END AS catalog
 FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE s.enabled`
	args := []any{skillAssetCatalogPath}
	if len(skillIDs) > 0 {
		query += ` AND f.skill_id=ANY($2::text[])`
		args = append(args, skillIDs)
	}
	files, catalogs := map[string]map[string]string{}, map[string]string{}
	for _, row := range q.rows(query, args...) {
		skill := str(row, "skill_id")
		if files[skill] == nil {
			files[skill] = map[string]string{}
		}
		files[skill][str(row, "path")] = str(row, "id")
		if text := str(row, "catalog"); text != "" {
			catalogs[skill] = text
		}
	}
	index := map[string]map[string]M{}
	for skill, text := range catalogs {
		if codes := skillAssetCodes([]byte(text), files[skill]); len(codes) > 0 {
			index[skill] = codes
		}
	}
	return index
}

// skillModelFiles keeps readable files addressable by link and replaces the
// catalogued assets with their sorted codes.
func skillModelFiles(files []M, codes map[string]M) ([]M, []string) {
	catalogued := map[string]bool{}
	names := make([]string, 0, len(codes))
	for code, asset := range codes {
		catalogued[str(asset, "path")] = true
		names = append(names, code)
	}
	sort.Strings(names)
	visible := []M{}
	for _, file := range files {
		if !catalogued[str(file, "path")] {
			visible = append(visible, pick(file, "id", "path"))
		}
	}
	return visible, names
}

// chatSkillModelView compacts one skill record for the model in place.
func chatSkillModelView(skill M, index map[string]map[string]M) M {
	if _, present := skill["files"]; !present {
		return skill
	}
	files, codes := skillModelFiles(workflowRecords(skill["files"]), index[str(skill, "id")])
	skill["files"] = files
	if len(codes) > 0 {
		skill["asset_codes"] = codes
	}
	return skill
}

// The model cannot see the substituted UUID; a mistyped code gets an
// explanation instead of a generic UUID schema violation.
func chatLooksLikeAssetCode(key, value string) bool {
	return key == "file_id" && !strings.HasPrefix(value, "ref_") && skillAssetCodePattern.MatchString(value)
}
