package server

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

type pluginDiagnostics struct {
	Version   int                          `json:"version"`
	Functions []pluginDiagnosticDefinition `json:"functions"`
}
type pluginDiagnosticDefinition struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Operation       string `json:"operation"`
	LLMInstructions string `json:"llm_instructions"`
}
type supportDiagnosticFunction struct {
	Slot            int      `json:"slot"`
	SourceSlot      int      `json:"source_slot"`
	PackageID       string   `json:"package_id"`
	PackageVersion  string   `json:"package_version"`
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	LLMInstructions string   `json:"llm_instructions"`
	Metrics         []string `json:"metrics"`
}
type supportDiagnosticBinding struct {
	Public    supportDiagnosticFunction
	Plugin    M
	Operation string
}
type supportDiagnosticCatalogState struct {
	sync.Mutex
	signature string
	revision  uint64
}
type supportDiagnosticResult struct {
	Status  string           `json:"status"`
	Metrics map[string]int64 `json:"metrics,omitempty"`
}

var diagnosticID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var diagnosticOperations = map[string][]string{
	"source_status":        {"enabled", "plugin_enabled", "configured", "running", "runtime_error", "source_error"},
	"source_configuration": {"settings_readable", "required_fields", "missing_required", "auth_required", "auth_configured", "configuration_ready"},
	"source_queues":        {"events", "pending", "processing", "failed", "completed", "threads"},
	"source_index":         {"documents", "pending", "processing", "ready", "failed", "chunks", "embedded_chunks"},
	"source_connection":    {"authorized", "auth_required", "elapsed_ms"},
	"source_workflows":     {"pending", "running", "failed", "completed", "stale"},
	"mts_link_chats":       mtsCoreDiagnosticMetrics,
	"mts_link_groups":      mtsCoreDiagnosticMetrics,
}

func validPluginDiagnostics(d *pluginDiagnostics, packageID string) bool {
	if d == nil {
		return true
	}
	if d.Version != 1 || len(d.Functions) > 16 {
		return false
	}
	seen := map[string]bool{}
	for _, function := range d.Functions {
		_, known := diagnosticOperations[function.Operation]
		if !known || !diagnosticID.MatchString(function.ID) || seen[function.ID] || len(function.Name) == 0 || len(function.Name) > 200 || len(function.LLMInstructions) == 0 || len(function.LLMInstructions) > 1024 || strings.HasPrefix(function.Operation, "mts_link_") && packageID != "mts_link_meetings" {
			return false
		}
		for _, text := range []string{function.Name, function.LLMInstructions} {
			for _, r := range text {
				if unicode.IsControl(r) {
					return false
				}
			}
		}
		seen[function.ID] = true
	}
	return true
}

func defaultPluginDiagnostics() *pluginDiagnostics {
	return &pluginDiagnostics{Version: 1, Functions: []pluginDiagnosticDefinition{
		{ID: "status", Name: "Состояние источника", Operation: "source_status", LLMInstructions: "Начните с этой проверки. Отключённый источник не импортирует новые данные. Ошибки представлены флагами; не запрашивайте их исходный текст."},
		{ID: "configuration", Name: "Конфигурация и сохранённый вход", Operation: "source_configuration", LLMInstructions: "Проверьте обязательные поля и наличие входа. Отсутствие сохранённых учётных данных отличается от отказа внешнего сервиса. Не запрашивайте значения настроек и токены."},
		{ID: "queues", Name: "Импорт и обработка", Operation: "source_queues", LLMInstructions: "Сначала проверьте наличие импортированных событий. При пустом импорте повтор анализа не поможет. При наличии очереди проверьте общую паузу и LLM."},
		{ID: "index", Name: "Поисковый индекс", Operation: "source_index", LLMInstructions: "Сравните наличие документов, завершённую индексацию и эмбеддинги. Не удаляйте индекс или документы на основании одних счётчиков."},
		{ID: "connection", Name: "Проверка авторизации", Operation: "source_connection", LLMInstructions: "Используйте для проверки внешней авторизации после конфигурации. Проверка не импортирует материалы. unsupported означает отсутствие обработчика, а не успешный вход."},
	}}
}

func (q *request) supportDiagnosticCatalog() ([]supportDiagnosticBinding, uint64, bool) {
	plugins := q.rows(`SELECT p.id,p.source_id,p.package_id,p.package_version,p.package_sha256,p.package_manifest
 FROM plugin_installations p WHERE NOT p.is_template AND NOT p.is_adapter ORDER BY p.id LIMIT 65`)
	truncated := len(plugins) > 64
	if truncated {
		plugins = plugins[:64]
	}
	bindings := []supportDiagnosticBinding{}
	signatures := []any{}
	for index, plugin := range plugins {
		definitions := defaultPluginDiagnostics()
		if str(obj(plugin, "package_manifest"), "kind") == "workflow" {
			definitions.Functions = append(definitions.Functions, pluginDiagnosticDefinition{ID: "workflows", Name: "Процессы плагина", Operation: "source_workflows", LLMInstructions: "Проверьте состояния обработанных объектов отдельно от доступности плагина. Ошибки выполнения не означают сбой авторизации. Не перезапускайте все процессы отправки или публикации."})
		}
		if value := obj(plugin, "package_manifest")["diagnostics"]; value != nil {
			var declared pluginDiagnostics
			if json.Unmarshal(must(json.Marshal(value)), &declared) != nil || !validPluginDiagnostics(&declared, str(plugin, "package_id")) {
				fail(503, "Invalid diagnostic declarations")
			}
			definitions = &declared
		}
		signatures = append(signatures, []any{plugin["id"], plugin["source_id"], plugin["package_id"], plugin["package_version"], plugin["package_sha256"], definitions})
		for _, function := range definitions.Functions {
			packageID, packageVersion := str(plugin, "package_id"), str(plugin, "package_version")
			// Manually provisioned legacy identities have no package: their
			// package_id equals a private installation ID, not public metadata.
			if str(plugin, "package_sha256") == "" || str(obj(plugin, "package_manifest"), "id") == "" {
				packageID = "legacy_plugin"
				packageVersion = ""
			}
			bindings = append(bindings, supportDiagnosticBinding{Public: supportDiagnosticFunction{Slot: len(bindings) + 1, SourceSlot: index + 1, PackageID: packageID, PackageVersion: packageVersion, ID: function.ID, Name: function.Name, LLMInstructions: function.LLMInstructions, Metrics: diagnosticOperations[function.Operation]}, Plugin: plugin, Operation: function.Operation})
		}
	}
	state := &q.server.supportDiag
	state.Lock()
	defer state.Unlock()
	signature := hash(signatures)
	if state.signature != signature {
		state.signature = signature
		if state.revision == 0 || state.revision >= 1<<53 {
			var epoch [8]byte
			_, err := rand.Read(epoch[:])
			check(err)
			state.revision = (binary.BigEndian.Uint64(epoch[:]) & ((1 << 48) - 1)) + 1
		} else {
			state.revision++
		}
	}
	return bindings, state.revision, truncated
}

func (q *request) projectSupportDiagnostic(operation, status string, values M) supportDiagnosticResult {
	allowed, ok := diagnosticOperations[operation]
	if !ok {
		return supportDiagnosticResult{Status: "unsupported"}
	}
	m := map[string]int64{}
	for key, value := range values {
		known := false
		for _, name := range allowed {
			if name == key {
				known = true
				break
			}
		}
		var number float64
		switch v := value.(type) {
		case int:
			number = float64(v)
		case int64:
			number = float64(v)
		case float64:
			number = v
		default:
			return supportDiagnosticResult{Status: "failed"}
		}
		if !known || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number > 1<<53 || math.Trunc(number) != number {
			return supportDiagnosticResult{Status: "failed"}
		}
		m[key] = int64(number)
	}
	return supportDiagnosticResult{Status: status, Metrics: m}
}

func (q *request) runSupportDiagnostic(binding supportDiagnosticBinding) supportDiagnosticResult {
	id, source := binding.Plugin["id"], binding.Plugin["source_id"]
	m, status := M{}, "ok"
	switch binding.Operation {
	case "source_status":
		row := q.one(`SELECT CASE WHEN s.enabled THEN 1 ELSE 0 END AS enabled,CASE WHEN p.enabled THEN 1 ELSE 0 END AS plugin_enabled,
 CASE WHEN p.configuration_completed_at IS NOT NULL THEN 1 ELSE 0 END AS configured,CASE WHEN p.runtime_state='RUNNING' THEN 1 ELSE 0 END AS running,
 CASE WHEN coalesce(p.runtime_error,'')<>'' THEN 1 ELSE 0 END AS runtime_error,CASE WHEN coalesce(s.last_error,'')<>'' THEN 1 ELSE 0 END AS source_error
 FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1`, id)
		m = row
	case "source_configuration":
		raw, err := q.server.runtimePluginConfig(q.Context, q.db, str(binding.Plugin, "id"))
		settings := map[string]string{}
		if err == nil {
			err = json.Unmarshal(raw, &settings)
		}
		if err != nil {
			return supportDiagnosticResult{Status: "unavailable"}
		}
		m = M{"settings_readable": 1, "required_fields": 0, "missing_required": 0, "auth_required": 0, "auth_configured": 0, "configuration_ready": 0}
		manifest := obj(binding.Plugin, "package_manifest")
		secretFields, missingSecrets := 0, 0
		for _, raw := range array(manifest["settings_fields"]) {
			field := M(raw.(map[string]any))
			if boolean(field, "secret") && pluginSettingApplies(field, settings) {
				secretFields++
				if strings.TrimSpace(settings[str(field, "id")]) == "" {
					missingSecrets++
				}
			}
			if boolean(field, "required") && pluginSettingApplies(field, settings) {
				m["required_fields"] = num(m, "required_fields") + 1
				if strings.TrimSpace(settings[str(field, "id")]) == "" {
					m["missing_required"] = num(m, "missing_required") + 1
				}
			}
		}
		flows := []any{}
		for _, raw := range array(manifest["auth_flows"]) {
			if pluginSettingApplies(M(raw.(map[string]any)), settings) {
				flows = append(flows, raw)
			}
		}
		if secretFields > 0 || len(flows) > 0 {
			m["auth_required"] = 1
		}
		if len(flows) > 0 && q.server.pluginAuthConfigured(str(binding.Plugin, "id"), flows) || len(flows) == 0 && secretFields > 0 && missingSecrets == 0 {
			m["auth_configured"] = 1
		}
		if q.server.pluginConfigurationReady(str(binding.Plugin, "id"), manifest) {
			m["configuration_ready"] = 1
		}
	case "source_queues":
		m = q.one(`SELECT count(*) AS events,count(*) FILTER(WHERE analysis_state='PENDING') AS pending,
 count(*) FILTER(WHERE analysis_state='PROCESSING') AS processing,count(*) FILTER(WHERE analysis_state='FAILED') AS failed,
 count(*) FILTER(WHERE analysis_state='COMPLETED') AS completed,(SELECT count(*) FROM conversation_threads WHERE source_id=$1) AS threads FROM communication_events WHERE source_id=$1`, source)
	case "source_index":
		m = q.one(`SELECT count(*) AS documents,count(*) FILTER(WHERE state='PENDING') AS pending,count(*) FILTER(WHERE state='PROCESSING') AS processing,
 count(*) FILTER(WHERE state='READY') AS ready,count(*) FILTER(WHERE state='FAILED') AS failed,
 (SELECT count(*) FROM rag_chunks c JOIN rag_documents d ON d.id=c.document_id WHERE d.source_id=$1) AS chunks,
 (SELECT count(*) FROM rag_chunks c JOIN rag_documents d ON d.id=c.document_id WHERE d.source_id=$1 AND c.embedding IS NOT NULL) AS embedded_chunks FROM rag_documents WHERE source_id=$1`, source)
	case "source_connection":
		plugin := q.one("SELECT * FROM plugin_installations WHERE id=$1", id)
		started := time.Now()
		authorization := q.pluginAuthorization(plugin)
		m = M{"authorized": 0, "auth_required": 0, "elapsed_ms": time.Since(started).Milliseconds()}
		switch authorization {
		case "authorized":
			m["authorized"] = 1
		case "auth_required":
			m["auth_required"] = 1
			status = "warning"
		case "unsupported":
			status = "unsupported"
		default:
			status = "unavailable"
		}
	case "source_workflows":
		m = q.one(`SELECT count(*) FILTER(WHERE state='PENDING') AS pending,count(*) FILTER(WHERE state='RUNNING') AS running,
 count(*) FILTER(WHERE state='FAILED') AS failed,count(*) FILTER(WHERE state='COMPLETED') AS completed,count(*) FILTER(WHERE state='STALE') AS stale
 FROM workflow_runs WHERE workflow_plugin_id=$1 OR source_plugin_id=$1`, id)
	case "mts_link_chats", "mts_link_groups":
		target := 0
		if binding.Operation == "mts_link_groups" {
			target = 1
		}
		m = q.one(mtsCoreDiagnosticSQL, target, source)
	default:
		return supportDiagnosticResult{Status: "unsupported"}
	}
	return q.projectSupportDiagnostic(binding.Operation, status, m)
}

func (s *Server) supportDiagnosticRoutes() {
	s.route("GET /api/v1/admin/support/functions", false, func(q *request) any {
		bindings, revision, truncated := q.supportDiagnosticCatalog()
		functions := []supportDiagnosticFunction{}
		for _, binding := range bindings {
			functions = append(functions, binding.Public)
		}
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"version": 1, "revision": revision, "truncated": truncated, "functions": functions}
	})
	s.route("POST /api/v1/admin/support/check", true, func(q *request) any {
		body := q.body()
		if len(body) != 2 || num(body, "slot") < 1 || num(body, "slot") > 1024 || math.Trunc(num(body, "slot")) != num(body, "slot") || num(body, "revision") < 1 || math.Trunc(num(body, "revision")) != num(body, "revision") {
			fail(422, "Invalid diagnostic selection")
		}
		bindings, revision, _ := q.supportDiagnosticCatalog()
		if num(body, "revision") != float64(revision) {
			fail(409, "Diagnostic catalog changed; reload it")
		}
		slot := int(num(body, "slot"))
		if slot > len(bindings) {
			fail(404, "Diagnostic function not found")
		}
		q.w.Header().Set("Cache-Control", "no-store")
		return q.runSupportDiagnostic(bindings[slot-1])
	})
}
