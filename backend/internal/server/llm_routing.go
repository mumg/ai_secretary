package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Connections are independent credentials + model selections. The virtual
// default connection preserves existing installations and adjacent config files.
type pluginAnalysisType struct {
	ID              string         `json:"id"`
	Label           string         `json:"label"`
	Description     string         `json:"description,omitempty"`
	DefaultSettings map[string]any `json:"default_settings,omitempty"`
}

var llmSettingLimits = map[string][2]float64{
	"context_length": {4096, 131072}, "max_context_length": {4096, 131072}, "temperature": {0, 2},
	"request_timeout_seconds": {10, 1800}, "max_parallel_requests": {1, 16},
	"max_output_tokens": {0, 131072}, "top_p": {0, 1}, "top_k": {0, 1000},
	"repeat_penalty": {0, 2}, "seed": {-1, 2147483647},
}

func validateLLMOverrides(settings M) error {
	for key, value := range settings {
		if key == "context_mode" {
			mode, ok := value.(string)
			if !ok || mode != "auto" && mode != "maximum" {
				return fmt.Errorf("Invalid context mode")
			}
			continue
		}
		if key == "prompt_correction" {
			s, ok := value.(string)
			if !ok || len([]rune(s)) > 4000 || strings.ContainsRune(s, 0) {
				return fmt.Errorf("Invalid prompt correction")
			}
			continue
		}
		limit, allowed := llmSettingLimits[key]
		number, ok := value.(float64)
		if !ok {
			if v, valid := value.(int); valid {
				number, ok = float64(v), true
			}
		}
		if !allowed || !ok || math.IsNaN(number) || math.IsInf(number, 0) || number < limit[0] || number > limit[1] {
			return fmt.Errorf("Invalid LLM setting: %s", key)
		}
		if key != "temperature" && key != "top_p" && key != "repeat_penalty" && number != math.Trunc(number) {
			return fmt.Errorf("LLM setting must be an integer: %s", key)
		}
	}
	return nil
}

func llmPublicConnection(row M) M {
	return M{"id": row["id"], "label": row["label"], "provider": row["provider"],
		"base_url": row["base_url"], "model": row["model"], "settings": obj(row, "settings"),
		"enabled": row["enabled"], "api_key_configured": str(row, "api_key_encrypted") != ""}
}

// Direct settings predate the connection registry. Expose their effective
// configuration without freezing inherited file values or persisting secrets.
func llmLegacyPublicConnection(cfg M) M {
	settings := M{}
	for key := range llmSettingLimits {
		if value, ok := cfg[key]; ok {
			settings[key] = value
		}
	}
	if value, ok := cfg["prompt_correction"]; ok {
		settings["prompt_correction"] = value
	}
	return M{"id": "default", "label": bounded(str(cfg, "model"), 255), "provider": cfg["provider"],
		"base_url": cfg["base_url"], "model": cfg["model"], "settings": settings, "enabled": true,
		"api_key_configured":  !builtinLLMProvider(str(cfg, "provider")) && str(cfg, "api_key") != "",
		"is_selected_default": true}
}

func (q *request) llmDefaultConnectionID() string {
	rows := q.rows("SELECT payload FROM system_settings WHERE id=1")
	if len(rows) == 0 {
		return ""
	}
	return str(obj(rows[0], "payload"), "llm_default_connection_id")
}

func (q *request) setDefaultLLMConnection(id string) {
	q.selectDefaultLLMConnection(id, true)
}

func (q *request) selectDefaultLLMConnection(id string, preserveLegacy bool) {
	row := q.one("SELECT * FROM llm_connections WHERE id=$1 FOR SHARE", id)
	if !boolean(row, "enabled") {
		fail(409, "Сначала включите подключение модели")
	}
	q.exec("SELECT pg_advisory_xact_lock(hashtext('llm-default-selection'))")
	rows := q.rows("SELECT payload FROM system_settings WHERE id=1 FOR UPDATE")
	payload := M{}
	if len(rows) > 0 {
		payload = copyMap(obj(rows[0], "payload"))
	}
	if preserveLegacy && str(payload, "llm_default_connection_id") == "" {
		previous := q.llmConfig()
		if str(previous, "connection_error") != missingDefaultLLM {
			next, _ := q.llmConnection(id)
			keys := []string{"provider", "base_url", "model", "api_key", "prompt_correction"}
			for key := range llmSettingLimits {
				keys = append(keys, key)
			}
			before, after := pick(previous, keys...), pick(next, keys...)
			for _, identity := range []M{before, after} {
				if endpoint, err := modelListURL(str(identity, "provider"), str(identity, "base_url")); err == nil {
					identity["base_url"] = endpoint
				}
			}
			if hash(before) != hash(after) {
				// Choosing another default must not discard the earlier model.
				old := llmLegacyPublicConnection(previous)
				encrypted := ""
				if !builtinLLMProvider(str(previous, "provider")) && str(previous, "api_key") != "" {
					encrypted = must(q.server.Config.Encrypt(str(previous, "api_key")))
				}
				q.exec(`INSERT INTO llm_connections(id,label,provider,base_url,model,api_key_encrypted,settings,enabled)
				 VALUES($1,$2,$3,$4,$5,$6,$7,true)`, newID(), old["label"], old["provider"], old["base_url"], old["model"], encrypted, must(json.Marshal(old["settings"])))
			}
		}
	}
	llm := copyMap(obj(payload, "llm"))
	for _, key := range []string{"provider", "base_url", "model"} {
		llm[key] = row[key]
	}
	payload["llm"] = llm
	payload["llm_default_connection_id"] = id
	q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,$1) ON CONFLICT(id)
		DO UPDATE SET payload=EXCLUDED.payload`, must(json.Marshal(payload)))
}

func (q *request) llmConnection(id string) (M, error) {
	if id == "default" || id == "" {
		cfg := q.llmConfig()
		cfg["connection_id"] = "default"
		if message := str(cfg, "connection_error"); message != "" {
			return cfg, fmt.Errorf("%s", message)
		}
		return cfg, nil
	}
	rows := q.rows("SELECT * FROM llm_connections WHERE id=$1", id)
	if len(rows) == 0 {
		return nil, fmt.Errorf("Подключение модели недоступно")
	}
	row := rows[0]
	settings := q.settings()
	cfg := copyMap(obj(settings, "llm"))
	contextLength := sharedLLMContext(cfg)
	for k, v := range obj(row, "settings") {
		cfg[k] = v
	}
	for _, k := range []string{"provider", "base_url", "model"} {
		cfg[k] = row[k]
	}
	cfg["connection_id"] = id
	cfg["api_key"] = ""
	if key := str(row, "api_key_encrypted"); key != "" {
		cfg["api_key"] = must(q.server.Config.Decrypt(key))
	}
	cfg["prompt_corrections"] = q.connectionPromptCorrections(settings, str(cfg, "model"))
	if !boolean(row, "enabled") {
		return cfg, fmt.Errorf("Подключение модели выключено")
	}
	cfg = localLLMConfig(withSharedLLMContext(cfg, contextLength))
	if message := str(cfg, "connection_error"); message != "" {
		return cfg, fmt.Errorf("%s", message)
	}
	return cfg, nil
}

func (q *request) llmAnalysisTypes() []M {
	types := []M{}
	for id, definition := range builtinAnalysisDefinitions {
		defaults := M{}
		types = append(types, M{"id": string(id), "label": definition.Label, "owner": "system", "default_settings": defaults})
	}
	for _, row := range q.rows(`SELECT DISTINCT ON (package_id) package_id,package_manifest FROM plugin_installations
		WHERE package_bytes IS NOT NULL ORDER BY package_id,is_template DESC`) {
		if values, ok := obj(row, "package_manifest")["analysis_types"].([]any); ok {
			for _, raw := range values {
				item, valid := raw.(map[string]any)
				if !valid {
					continue
				}
				types = append(types, M{"id": "plugin:" + str(row, "package_id") + ":" + str(M(item), "id"),
					"label": str(M(item), "label"), "description": str(M(item), "description"), "owner": row["package_id"],
					"default_settings": obj(M(item), "default_settings")})
			}
		}
	}
	sort.Slice(types, func(i, j int) bool { return str(types[i], "id") < str(types[j], "id") })
	return types
}

func (q *request) llmAnalysisType(id string) M {
	for _, item := range q.llmAnalysisTypes() {
		if str(item, "id") == id {
			return item
		}
	}
	return nil
}

func llmRoutingPurpose(purpose string) string {
	if purpose == "" {
		return "freeform"
	}
	if purpose == "meeting_summary_facts" || strings.HasPrefix(purpose, "plugin:") {
		return purpose
	}
	return analysisWorkflow(purpose)
}

func (q *request) llmRoutingSignature(purpose string) string {
	// Document checkpoints may run outside an event transaction.
	reader := *q
	if reader.db == nil {
		reader.db = q.server.Pool
	}
	steps, _ := reader.llmCascade(purpose)
	return hash(llmStableCascade(steps))
}

// Defaults are merged in order: application -> connection -> declared type ->
// type overrides -> cascade step overrides. Empty steps inherit the default.
func (q *request) llmCascade(purpose string) ([]M, bool) {
	id := llmRoutingPurpose(purpose)
	declaration := q.llmAnalysisType(id)
	rows := q.rows("SELECT steps,settings FROM llm_analysis_routes WHERE id=$1", id)
	steps := []any{}
	overrides := M{}
	if len(rows) > 0 {
		steps, _ = rows[0]["steps"].([]any)
		overrides = obj(rows[0], "settings")
	}
	explicit := len(steps) > 0
	if !explicit {
		steps = []any{map[string]any{"connection_id": "default", "settings": map[string]any{}}}
	}
	result := []M{}
	for i, raw := range steps {
		step := M(raw.(map[string]any))
		cfg, err := q.llmConnection(str(step, "connection_id"))
		if err != nil {
			if cfg == nil {
				cfg = M{"connection_id": step["connection_id"]}
			}
			cfg["connection_error"] = err.Error()
		}
		for _, layer := range []M{obj(declaration, "default_settings"), overrides, obj(step, "settings")} {
			for k, v := range layer {
				if isLLMContextSetting(k) {
					continue
				}
				cfg[k] = v
			}
		}
		cfg["cascade_step"] = i + 1
		cfg["explicit_cascade"] = explicit
		result = append(result, cfg)
	}
	return result, explicit
}

func (s *Server) llmRoutingRoutes() {
	s.route("GET /api/v1/admin/llm/connections", false, func(q *request) any {
		cfg := q.llmConfig()
		selectedID := q.llmDefaultConnectionID()
		defaults := M{}
		for k := range llmSettingLimits {
			if v, ok := cfg[k]; ok {
				defaults[k] = v
			}
		}
		defaults["max_output_tokens"] = 0
		items := []M{}
		for _, row := range q.rows("SELECT * FROM llm_connections ORDER BY created_at,id") {
			item := llmPublicConnection(row)
			item["is_selected_default"] = str(row, "id") == selectedID
			items = append(items, item)
		}
		if selectedID == "" && str(cfg, "connection_error") != missingDefaultLLM {
			items = append(items, llmLegacyPublicConnection(cfg))
		}
		return M{"items": items, "default_settings": defaults}
	})
	writeConnection := func(q *request) any {
		body := q.body()
		if builtinLLMProvider(str(body, "provider")) {
			base, err := builtinLLMURL(str(body, "provider"))
			if err != nil {
				fail(422, err.Error())
			}
			body["base_url"], body["api_key"], body["clear_api_key"] = base, "", true
		}
		id := q.r.PathValue("connection")
		legacy := id == "default"
		legacyKey := ""
		var legacyDefaults M
		var old M
		if legacy {
			cfg := q.llmConfig()
			if q.llmDefaultConnectionID() != "" || str(cfg, "connection_error") == missingDefaultLLM {
				fail(409, "Измените подключение по умолчанию в общих настройках модели")
			}
			old = pick(cfg, "provider", "base_url", "model")
			legacyDefaults = cfg
			if !builtinLLMProvider(str(cfg, "provider")) {
				legacyKey = str(cfg, "api_key")
			}
			id = newID()
		} else if id != "" {
			old = q.one("SELECT * FROM llm_connections WHERE id=$1 FOR UPDATE", id)
		} else {
			id = newID()
		}
		for _, key := range []string{"label", "provider", "base_url", "model"} {
			textField(body, key, 1, 1024, true)
		}
		if len([]rune(str(body, "label"))) > 255 {
			fail(422, "Название подключения слишком длинное")
		}
		if _, err := modelListURL(str(body, "provider"), str(body, "base_url")); err != nil {
			fail(422, err.Error())
		}
		if value, exists := body["settings"]; exists {
			if _, ok := value.(map[string]any); !ok {
				fail(422, "Settings must be an object")
			}
		}
		settings := obj(body, "settings")
		if str(body, "provider") == "fastflowlm" {
			settings = copyMap(settings)
			if _, ok := settings["max_parallel_requests"]; !ok {
				settings["max_parallel_requests"] = 1
			}
		}
		if err := validateLLMOverrides(settings); err != nil {
			fail(422, err.Error())
		}
		if legacy {
			settings = copyMap(settings)
			for key, value := range settings {
				if hash(value) == hash(legacyDefaults[key]) {
					delete(settings, key) // Keep unchanged generation parameters inherited.
				}
			}
		}
		enabled := true
		if value, ok := body["enabled"]; ok {
			var valid bool
			enabled, valid = value.(bool)
			if !valid {
				fail(422, "Invalid enabled")
			}
		}
		if !enabled && (legacy || id == q.llmDefaultConnectionID()) {
			fail(409, "Сначала выберите другую модель по умолчанию")
		}
		key := strings.TrimSpace(str(body, "api_key"))
		if key != "" && boolean(body, "clear_api_key") {
			fail(422, "Нельзя одновременно заменить и удалить ключ")
		}
		if len(key) > 8192 || strings.ContainsAny(key, "\r\n") {
			fail(422, "Invalid API key")
		}
		for _, c := range key {
			if c < 33 || c > 126 {
				fail(422, "Invalid API key")
			}
		}
		encrypted := str(old, "api_key_encrypted")
		before, _ := modelListURL(str(old, "provider"), str(old, "base_url"))
		after, _ := modelListURL(str(body, "provider"), str(body, "base_url"))
		if boolean(body, "clear_api_key") || before != after || old["provider"] != body["provider"] {
			encrypted = ""
		} else if legacyKey != "" {
			encrypted = must(s.Config.Encrypt(legacyKey))
		}
		if key != "" {
			encrypted = must(s.Config.Encrypt(key))
		}
		q.exec(`INSERT INTO llm_connections(id,label,provider,base_url,model,api_key_encrypted,settings,enabled)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(id) DO UPDATE SET label=EXCLUDED.label,provider=EXCLUDED.provider,
			base_url=EXCLUDED.base_url,model=EXCLUDED.model,api_key_encrypted=EXCLUDED.api_key_encrypted,
			settings=EXCLUDED.settings,enabled=EXCLUDED.enabled,updated_at=now()`, id, body["label"], body["provider"], strings.TrimRight(str(body, "base_url"), "/"), body["model"], encrypted, must(json.Marshal(settings)), enabled)
		if legacy || id == q.llmDefaultConnectionID() {
			q.selectDefaultLLMConnection(id, !legacy)
		}
		if old == nil {
			q.status = 201
		}
		return llmPublicConnection(q.one("SELECT * FROM llm_connections WHERE id=$1", id))
	}
	s.route("POST /api/v1/admin/llm/connections", true, writeConnection)
	s.route("PUT /api/v1/admin/llm/connections/{connection}", true, writeConnection)
	s.route("POST /api/v1/admin/llm/connections/{connection}/default", true, func(q *request) any {
		id := q.r.PathValue("connection")
		if id == "default" {
			fail(422, "Выберите подключённую модель")
		}
		q.setDefaultLLMConnection(id)
		return q.settingsRead()
	})
	s.route("POST /api/v1/admin/llm/connections/{connection}/test", true, func(q *request) any {
		cfg, err := q.llmConnection(q.r.PathValue("connection"))
		if err != nil {
			fail(422, err.Error())
		}
		_, err = q.configuredLLM(AnalysisRequest{Prompt: "Ответьте одним словом: готово.", Input: M{"probe": "готово"}, Schema: "", Stream: AnalysisStream{Emit: nil, Progress: nil}, Purpose: AnalysisPurpose("freeform")}, cfg, true)
		if err != nil {
			panic(err)
		}
		return M{"status": "ok", "model": cfg["model"]}
	})
	s.route("DELETE /api/v1/admin/llm/connections/{connection}", true, func(q *request) any {
		id := q.r.PathValue("connection")
		if id == "default" {
			fail(409, "Подключение по умолчанию нельзя удалить")
		}
		if id == q.llmDefaultConnectionID() {
			fail(409, "Сначала выберите другую модель по умолчанию")
		}
		q.one("SELECT id FROM llm_connections WHERE id=$1 FOR UPDATE", id)
		if len(q.rows(`SELECT id FROM llm_analysis_routes WHERE EXISTS(SELECT 1 FROM jsonb_array_elements(steps) step WHERE step->>'connection_id'=$1)`, id)) > 0 {
			fail(409, "Модель используется в каскаде анализа. Сначала измените назначения.")
		}
		q.exec("DELETE FROM llm_connections WHERE id=$1", id)
		q.status = 204
		return nil
	})
	s.route("GET /api/v1/admin/llm/analysis-types", false, func(q *request) any {
		types := q.llmAnalysisTypes()
		routes := map[string]M{}
		for _, r := range q.rows("SELECT id,steps,settings FROM llm_analysis_routes") {
			routes[str(r, "id")] = r
		}
		for id := range routes {
			if q.llmAnalysisType(id) == nil {
				types = append(types, M{"id": id, "label": id, "owner": "unavailable", "default_settings": M{}, "available": false})
			}
		}
		for _, t := range types {
			r := routes[str(t, "id")]
			t["steps"] = []any{}
			t["settings"] = M{}
			if r != nil {
				t["steps"] = r["steps"]
				t["settings"] = obj(r, "settings")
			}
		}
		return M{"items": types}
	})
	s.route("PUT /api/v1/admin/llm/analysis-types/{kind}", true, func(q *request) any {
		id := q.r.PathValue("kind")
		known := q.llmAnalysisType(id) != nil
		body := q.body()
		steps, ok := body["steps"].([]any)
		if !ok || len(steps) > 8 {
			fail(422, "Каскад должен содержать не более 8 попыток")
		}
		if value, exists := body["settings"]; exists {
			if _, ok := value.(map[string]any); !ok {
				fail(422, "Settings must be an object")
			}
		}
		settings := obj(body, "settings")
		if !known {
			if len(steps) == 0 && len(settings) == 0 && len(q.rows("SELECT id FROM llm_analysis_routes WHERE id=$1", id)) > 0 {
				q.exec("DELETE FROM llm_analysis_routes WHERE id=$1", id)
				return M{"id": id, "steps": steps, "settings": settings}
			}
			fail(422, "Неизвестный вид анализа")
		}
		if err := validateLLMOverrides(settings); err != nil {
			fail(422, err.Error())
		}
		for _, raw := range steps {
			v, ok := raw.(map[string]any)
			if !ok {
				fail(422, "Invalid cascade step")
			}
			step := M(v)
			for key := range step {
				if key != "connection_id" && key != "settings" {
					fail(422, "Unknown cascade step field")
				}
			}
			if value, exists := step["settings"]; exists {
				if _, ok := value.(map[string]any); !ok {
					fail(422, "Settings must be an object")
				}
			}
			connection := str(step, "connection_id")
			if connection == "" {
				fail(422, "Выберите подключение модели")
			}
			if connection != "default" {
				q.one("SELECT id FROM llm_connections WHERE id=$1 FOR SHARE", connection)
			}
			if err := validateLLMOverrides(obj(step, "settings")); err != nil {
				fail(422, err.Error())
			}
		}
		q.exec(`INSERT INTO llm_analysis_routes(id,steps,settings) VALUES($1,$2,$3) ON CONFLICT(id)
			DO UPDATE SET steps=EXCLUDED.steps,settings=EXCLUDED.settings,updated_at=now()`, id, must(json.Marshal(steps)), must(json.Marshal(settings)))
		return M{"id": id, "steps": steps, "settings": settings}
	})
}

// Only digests and step numbers are persisted; input and credentials are not.
func llmCascadeRequestKey(system string, input any, schema, purpose string, cascade []M) string {
	if fields, ok := input.(map[string]any); ok {
		input = M(fields)
	}
	if fields, ok := input.(M); ok {
		stable := copyMap(fields)
		delete(stable, "current_datetime")
		input = stable
	}
	return hash([]any{system, input, schema, purpose, llmStableCascade(cascade)})
}
func (q *request) saveLLMCascadeWait(key string, step int) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(q.Context), 5*time.Second)
	defer cancel()
	_, err := q.server.Pool.Exec(ctx, `INSERT INTO llm_cascade_waits(request_hash,cascade_step) VALUES($1,$2)
 ON CONFLICT(request_hash) DO UPDATE SET cascade_step=excluded.cascade_step,updated_at=now()`, key, step)
	if err != nil {
		panic(err)
	}
	_, _ = q.server.Pool.Exec(ctx, "DELETE FROM llm_cascade_waits WHERE updated_at<now()-interval '30 days'")
}
func (q *request) clearLLMCascadeWait(key string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(q.Context), 5*time.Second)
	defer cancel()
	_, _ = q.server.Pool.Exec(ctx, "DELETE FROM llm_cascade_waits WHERE request_hash=$1", key)
}

func llmStableCascade(cascade []M) []M {
	stable := make([]M, len(cascade))
	for i, cfg := range cascade {
		stable[i] = copyMap(cfg)
		delete(stable[i], "connection_error")
	}
	return stable
}
