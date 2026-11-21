package server

// A skill may declare metadata.secretary.argument_defaults: values that every
// tool input built under this method shares, such as brand font files. The
// model does not have to repeat them. A default only fills a missing field
// inside an object the arguments already contain (top-level keys are never
// added), resource codes become installed file IDs, and the result must still
// satisfy the target contract; otherwise the arguments stay unchanged.
func (q *request) chatSkillArgumentDefaults(pins []M, schema M, target M) bool {
	if len(pins) == 0 || len(schema) == 0 || len(target) == 0 {
		return false
	}
	changed := false
	for _, pin := range pins {
		rows := q.rows(`SELECT metadata FROM installed_skills WHERE id=$1 AND digest=$2 AND enabled`, pin["id"], pin["digest"])
		if len(rows) == 0 {
			continue
		}
		defaults := obj(obj(obj(obj(rows[0], "metadata"), "metadata"), "secretary"), "argument_defaults")
		if len(defaults) == 0 {
			continue
		}
		codes := q.skillAssetIndex(str(pin, "id"))[str(pin, "id")]
		resolved := skillResolveAssetCodes(workflowClone(defaults), codes).(M)
		skillFilterDefaultsForSchema(resolved, schema)
		candidate := workflowClone(target)
		if !skillMergeDefaults(candidate, resolved, true) {
			continue
		}
		if workflowSchemaProblem(schema, candidate) != "" {
			continue
		}
		for key := range target {
			delete(target, key)
		}
		for key, value := range candidate {
			target[key] = value
		}
		changed = true
	}
	return changed
}

// A newer skill may declare optional settings an older tool does not know.
// Retain supported defaults (for example fonts) instead of rejecting the whole
// set. The merged candidate still goes through full schema validation below.
func skillFilterDefaultsForSchema(defaults, schema M) {
	properties := obj(schema, "properties")
	for key, value := range defaults {
		property, known := properties[key]
		if !known && schema["additionalProperties"] == false && len(obj(schema, "patternProperties")) == 0 {
			delete(defaults, key)
			continue
		}
		if nested, ok := openAIStrictMap(value); ok && known {
			child, _ := openAIStrictMap(property)
			skillFilterDefaultsForSchema(nested, child)
			defaults[key] = nested
		}
	}
}

// skillMergeDefaults fills missing fields; present values always win. At the
// top level only existing objects are descended into.
func skillMergeDefaults(target, defaults M, top bool) bool {
	changed := false
	for key, value := range defaults {
		current, present := target[key]
		if !present {
			if !top {
				target[key] = workflowMap(M{"value": value})["value"]
				changed = true
			}
			continue
		}
		nestedTarget, targetObject := openAIStrictMap(current)
		nestedDefaults, defaultObject := openAIStrictMap(value)
		if targetObject && defaultObject {
			if skillMergeDefaults(nestedTarget, nestedDefaults, false) {
				target[key] = nestedTarget
				changed = true
			}
		}
	}
	return changed
}

func skillResolveAssetCodes(value any, codes map[string]M) any {
	switch x := value.(type) {
	case M:
		for key, item := range x {
			if code, ok := item.(string); ok && key == "file_id" && codes[code] != nil {
				x[key] = str(codes[code], "id")
				continue
			}
			x[key] = skillResolveAssetCodes(item, codes)
		}
		return x
	case map[string]any:
		return skillResolveAssetCodes(M(x), codes)
	case []any:
		for i, item := range x {
			x[i] = skillResolveAssetCodes(item, codes)
		}
		return x
	case []M:
		for i, item := range x {
			x[i] = skillResolveAssetCodes(item, codes).(M)
		}
		return x
	}
	return value
}
