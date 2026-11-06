package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/selfdiag"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
)

type systemDiagnosticGrant struct {
	Principal string    `json:"principal"`
	Expires   time.Time `json:"expires_at"`
}
type systemDiagnosticState struct {
	sync.Mutex
	engine *selfdiag.Engine
}

// The existing main listener is the protected single-owner application API.
// Narrower authorization integrations supply server-side hooks in API/worker;
// chat metadata and identity headers are never authority.
func (s *Server) systemDiagnosticAuthority(r *http.Request) (string, bool) {
	if r == nil || os.Getenv("SYSTEM_DIAGNOSTICS_DISABLED") == "1" {
		return "", false
	}
	if s.SystemDiagnosticAccess != nil {
		return s.SystemDiagnosticAccess(r)
	}
	return "installation_owner", true
}
func (s *Server) diagnosticGrantPath(owner string, create bool) (string, error) {
	if s.Config.DataDir == "" {
		return "", errSystemDiagnostic
	}
	directory := filepath.Join(s.Config.DataDir, "diagnostics-access")
	if create && support.SecureDirectory(directory) != nil {
		return "", errSystemDiagnostic
	}
	sum := sha256.Sum256([]byte(owner))
	return support.SafePath(directory, hex.EncodeToString(sum[:])+".json")
}
func (s *Server) readDiagnosticGrant(owner string) (systemDiagnosticGrant, error) {
	var grant systemDiagnosticGrant
	path, err := s.diagnosticGrantPath(owner, false)
	if err != nil {
		return grant, err
	}
	f, err := os.Open(path)
	if err != nil {
		return grant, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return grant, errSystemDiagnostic
	}
	if json.NewDecoder(io.LimitReader(f, 4097)).Decode(&grant) != nil || len(grant.Principal) == 0 || len(grant.Principal) > 256 {
		return grant, errSystemDiagnostic
	}
	return grant, nil
}
func (s *Server) saveDiagnosticGrant(owner string, grant systemDiagnosticGrant) error {
	path, err := s.diagnosticGrantPath(owner, true)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "grant-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = json.NewEncoder(f).Encode(grant); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
func (q *request) grantSystemDiagnostics(owner string) {
	principal, allowed := q.server.systemDiagnosticAuthority(q.r)
	if !allowed || principal == "" {
		q.server.revokeSystemDiagnostics(owner)
		return
	}
	if old, err := q.server.readDiagnosticGrant(owner); err == nil && old.Expires.After(time.Now()) {
		if old.Principal == principal {
			return
		}
		q.server.revokeSystemDiagnostics(owner)
	}
	// The protected file is shared by the API and worker processes. Only the API
	// mints it; the model cannot provide a grant in a workflow envelope.
	_ = q.server.saveDiagnosticGrant(owner, systemDiagnosticGrant{Principal: principal, Expires: time.Now().Add(20 * time.Minute)})
}
func (s *Server) systemDiagnosticAllowed(owner string) bool {
	if os.Getenv("SYSTEM_DIAGNOSTICS_DISABLED") == "1" {
		return false
	}
	grant, err := s.readDiagnosticGrant(owner)
	if err != nil || !grant.Expires.After(time.Now()) {
		return false
	}
	return s.SystemDiagnosticAllowed == nil || s.SystemDiagnosticAllowed(grant.Principal)
}
func (s *Server) revokeSystemDiagnostics(owner string) {
	if path, err := s.diagnosticGrantPath(owner, false); err == nil {
		_ = os.Remove(path)
	}
	state := &s.systemDiag
	state.Lock()
	engine := state.engine
	state.Unlock()
	if engine != nil {
		engine.Revoke(owner)
	}
}
func systemDiagnosticLimits() selfdiag.Limits {
	value := func(key string) int {
		raw := os.Getenv(key)
		if raw == "" {
			return 0
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return 1
		}
		return n
	}
	return selfdiag.Limits{Checks: value("SYSTEM_DIAGNOSTICS_MAX_CHECKS"), LogPages: value("SYSTEM_DIAGNOSTICS_MAX_LOG_PAGES"), SessionSeconds: value("SYSTEM_DIAGNOSTICS_SESSION_SECONDS"), Parallel: value("SYSTEM_DIAGNOSTICS_PARALLEL")}
}

type failedSystemDiagnosticAudit struct{}

func (failedSystemDiagnosticAudit) Append(string, any) error { return errSystemDiagnostic }
func (s *Server) systemDiagnosticEngine() *selfdiag.Engine {
	state := &s.systemDiag
	state.Lock()
	defer state.Unlock()
	if state.engine != nil {
		return state.engine
	}
	var audit selfdiag.Audit = failedSystemDiagnosticAudit{}
	if s.Config.DataDir != "" {
		if local, err := support.NewAudit(filepath.Join(s.Config.DataDir, "diagnostics-audit")); err == nil {
			audit = local
		}
	}
	state.engine = selfdiag.New(selfdiag.Options{Lease: selfdiag.FileLease(filepath.Join(s.Config.DataDir, "diagnostics-state")), Limits: systemDiagnosticLimits(), Host: func(string) selfdiag.Host { return s.newSystemDiagnosticHost() }, Allowed: s.systemDiagnosticAllowed, Audit: audit})
	return state.engine
}
func (q *request) workflowSystemDiagnose(n workflowNode, env, step, run M) any {
	if str(run, "mode") == "simulation" {
		return M{"schema_version": 1, "status": "denied", "reason_code": "simulation_denied"}
	}
	args := workflowClone(workflowNodeParameters(n))
	for key, value := range args {
		args[key] = workflowParameter(value, env)
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return M{"schema_version": 1, "status": "invalid_request", "reason_code": "invalid_arguments"}
	}
	parsed, err := selfdiag.Parse(raw)
	if err != nil {
		return M{"schema_version": 1, "status": "invalid_request", "reason_code": "invalid_arguments"}
	}
	owner := "run:" + str(run, "id")
	if str(run, "object_type") == "chat" {
		owner = "chat:" + str(run, "object_id")
	} else if run["parent_id"] != nil {
		root := q.wfOne(`WITH RECURSIVE chain AS (SELECT id,parent_id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id,r.parent_id FROM wf_runs r JOIN chain c ON c.parent_id=r.id) SELECT id FROM chain WHERE parent_id IS NULL`, run["id"])
		owner = "run:" + str(root, "id")
	}
	return q.server.systemDiagnosticEngine().Execute(q.Context, owner, str(step, "id"), parsed)
}
func (s *Server) systemDiagnosticRoutes() {
	s.route("POST /api/v1/admin/system/diagnostics", false, func(q *request) any {
		principal, allowed := s.systemDiagnosticAuthority(q.r)
		if !allowed || principal == "" {
			fail(403, "System diagnostic permission required")
		}
		args := q.body()
		raw, err := json.Marshal(args)
		if err != nil {
			fail(422, "Invalid diagnostic arguments")
		}
		parsed, err := selfdiag.Parse(raw)
		if err != nil {
			fail(422, "Invalid diagnostic arguments")
		}
		owner := "admin:" + principal
		q.grantSystemDiagnostics(owner)
		q.w.Header().Set("Cache-Control", "no-store")
		key := q.r.Header.Get("Idempotency-Key")
		if key != "" && !validUUID(key) {
			fail(422, "Invalid idempotency key")
		}
		return s.systemDiagnosticEngine().Execute(q.Context, owner, key, parsed)
	})
}

// DiagnoseLocal is the autonomous local executor used by the native CLI. It has
// no HTTP, UI, gateway or LLM dependency and does not expose an operator listener.
func (s *Server) DiagnoseLocal(ctx context.Context, key string, args selfdiag.Request) selfdiag.Reply {
	_ = s.saveDiagnosticGrant("local_executor", systemDiagnosticGrant{Principal: "local_operator", Expires: time.Now().Add(20 * time.Minute)})
	return s.systemDiagnosticEngine().Execute(ctx, "local_executor", key, args)
}
func systemDiagnosticInputSchema() M {
	text := func() M { return M{"type": "string", "format": "uuid"} }
	branches := []M{}
	add := func(action string, props M, required ...string) {
		props["action"] = M{"const": action}
		required = append([]string{"action"}, required...)
		branches = append(branches, toolObject(props, required...))
	}
	add("capabilities", M{"cursor": text()})
	add("snapshot", M{"check_ids": M{"type": "array", "minItems": 1, "maxItems": 20, "uniqueItems": true, "items": M{"type": "string", "pattern": "^[a-z_]{1,64}$"}}})
	add("check", M{"check_id": M{"type": "string", "pattern": "^[a-z_]{1,64}$"}, "target": M{"type": "integer", "minimum": 1, "maximum": 1024}, "catalog_revision": M{"type": "integer", "minimum": 1, "maximum": 1 << 53}}, "check_id")
	add("logs", M{"role": M{"type": "string", "enum": []string{"application", "api", "worker", "database", "parser", "embedding", "setup", "proxy"}}, "cursor": text()}, "role")
	add("compare", M{"baseline_id": text(), "current_id": text()}, "baseline_id")
	add("poll", M{"job_id": text()}, "job_id")
	add("cancel", M{"job_id": text()}, "job_id")
	// Enforce the addressed-check requirements in the published schema as well
	// as the executor, before a model can submit a stale or missing slot.
	check := branches[2]
	check["dependentRequired"] = M{"target": []string{"catalog_revision"}}
	check["if"] = M{"properties": M{"check_id": M{"enum": []string{"plugin_check", "llm_probe"}}}}
	check["then"] = M{"required": []string{"target", "catalog_revision"}}
	return M{"type": "object", "oneOf": branches}
}
func systemDiagnosticComponent() M {
	instructions := "Версия 1. Этот инструмент собирает диагностику текущей установки. Если обнаружен сбой локального llama.cpp/EmbeddingGemma, используй core.local_models.diagnose для подробностей (action=logs читает журнал llama.cpp, общий с вкладкой Логи) и core.local_models.restart для одной безопасной попытки восстановления, затем проверь результат. HTTP 400 без признаков сбоя движка не требует слепого рестарта. Для остальных компонентов используй только доступные специализированные инструменты ремонта; если их нет, сообщи максимум доступных очищенных данных, неизвестные сведения и конкретный следующий шаг. Не выдавай сбор диагностики или начало перезапуска за исправление. Начни с action=capabilities, затем пассивного snapshot. Длительные проверки возвращают job_id: используй poll, не запускай дубликат. Для target обязательна catalog_revision. Активные пробы вызываются только через check и могут расходовать платные ресурсы. " + selfdiag.Instructions
	return M{"id": "core.system.diagnose", "builtin": true, "icon": "/admin/assets/workflow-icons/core.review.svg", "name": "Самодиагностика системы", "description": "Проверить систему, выяснить почему не работает приложение, Confluence, источник, очередь, плагин, LLM, поиск, сеть или сертификаты; очищенные логи и сравнение состояния. Запросы: проверь систему, продиагностируй, почему не работает. Read-only system diagnostics.", "version": 1, "tool": true, "parameters_schema": systemDiagnosticInputSchema(), "output_schema": M(selfdiag.OutputSchema()), "context_schema": M{"type": "object"}, "outputs": []string{"Далее"}, "reads": []string{"context"}, "writes": []string{"context.tool_result"}, "side_effects": false, "idempotent": true, "llm_instructions": instructions}
}

func (s *Server) CloseSystemDiagnostics() {
	state := &s.systemDiag
	state.Lock()
	engine := state.engine
	state.Unlock()
	if engine != nil {
		engine.Close()
	}
}
