package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/safelog"
)

var pluginAuthChoiceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,255}$`)

// Interactive authentication is run from the verified source package. The host
// only binds the short-lived authorization ticket and stores declared secrets.
func (q *request) pluginAuthSource(id, flowID string) (M, M, map[string]string) {
	if !sourceID.MatchString(id) || !sourceID.MatchString(flowID) {
		fail(404, "Plugin auth flow not found")
	}
	row := q.one(`SELECT p.source_id,p.package_id,p.package_sha256,p.package_manifest,p.is_template,p.adapter_id,
		s.enabled FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1 FOR UPDATE OF p`, id)
	if boolean(row, "is_template") || str(row, "adapter_id") != "" || str(row, "source_id") == "" {
		fail(404, "Plugin source not found")
	}
	var flow M
	flows, _ := obj(row, "package_manifest")["auth_flows"].([]any)
	for _, raw := range flows {
		item := M(raw.(map[string]any))
		if str(item, "id") == flowID && str(item, "handler") != "" {
			flow = item
			break
		}
	}
	if flow == nil {
		fail(404, "Plugin auth flow not found")
	}
	settings := map[string]string{}
	if saved, err := os.ReadFile(q.server.pluginSettingsPath(id)); err == nil {
		if json.Unmarshal(saved, &settings) != nil {
			fail(409, "Stored plugin settings are invalid")
		}
	} else if !os.IsNotExist(err) {
		fail(500, "Cannot read plugin settings")
	}
	return row, flow, settings
}

func pluginAuthFingerprint(row M, settings map[string]string) string {
	return hash([]any{row["source_id"], row["package_sha256"], settings})
}

func validPreparedPluginAuthURL(raw string, flow M) bool {
	actual, err := url.Parse(raw)
	if err != nil || actual.Scheme != "https" || actual.User != nil || actual.Fragment != "" || len(raw) > 4096 {
		return false
	}
	base, err := url.Parse(str(flow, "start_url"))
	if err != nil || actual.Host != base.Host || !strings.HasPrefix(actual.Path, base.Path) {
		return false
	}
	parameter := str(flow, "start_url_callback_param")
	values := actual.Query()[parameter]
	return len(values) == 1 && values[0] == str(obj(flow, "capture"), "callback_url")
}

func (q *request) runPluginAuth(id string, row, flow M, settings map[string]string, input M) M {
	timeout, maxOutput := 50*time.Second, 1<<20
	if str(input, "action") == "channels" || str(input, "action") == "catalog" || str(input, "action") == "repository_tool" {
		timeout, maxOutput = 90*time.Second, 4<<20
	}
	ctx, cancel := context.WithTimeout(q.Context, timeout)
	defer cancel()
	var packageBytes []byte
	if err := q.db.QueryRow(ctx, "SELECT package_bytes FROM plugin_installations WHERE id=$1", id).Scan(&packageBytes); err != nil {
		fail(500, "Plugin package unavailable")
	}
	directory, _, err := extractPluginPackage(filepath.Join(q.server.Config.DataDir, "plugins"),
		id, str(row, "package_id"), str(row, "package_sha256"), packageBytes)
	if err != nil {
		fail(500, "Invalid plugin package")
	}
	defer os.RemoveAll(directory)
	node := pluginNodeBinary()
	if info, err := os.Stat(node); err != nil || info.IsDir() {
		fail(503, "Node.js runtime unavailable")
	}
	command := exec.CommandContext(ctx, node, pluginNodeArgs(node, directory, str(flow, "handler"), directory, nil)...)
	command.Dir = directory
	command.Env = []string{"HOME=" + directory, "TMPDIR=" + directory}
	if str(input, "action") == "repository_tool" {
		proxy := str(input, "http_proxy")
		command.Env = append(command.Env, "HTTP_PROXY="+proxy, "HTTPS_PROXY="+proxy, "NO_PROXY=", "NODE_USE_ENV_PROXY=1")
		delete(input, "http_proxy")
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"SystemRoot", "WINDIR"} {
			if value := os.Getenv(name); value != "" {
				command.Env = append(command.Env, name+"="+value)
			}
		}
	}
	input["settings"] = settings
	request, _ := json.Marshal(input)
	command.Stdin = strings.NewReader(string(request))
	// Authorization runs outside the supervised plugin process, so without this
	// writer its diagnostics would never reach the application log at all.
	stderr := safelog.NewPluginWriter(str(row, "package_id"))
	command.Stderr = stderr
	output, err := command.Output()
	stderr.Flush()
	logFailure := func(event, detail string) {
		slog.Warn(event, "_plugin_event", true, "_plugin_kind", safelog.PluginKind(str(row, "package_id")),
			"plugin_id", id, "action", str(input, "action"), "detail", bounded(detail, 300))
	}
	if err != nil || len(output) > maxOutput {
		reason := "output limit exceeded"
		if err != nil {
			reason = fmt.Sprintf("%v", err)
		}
		logFailure("plugin authorization subprocess failed", reason)
		fail(502, "Plugin authorization failed")
	}
	var result M
	if json.Unmarshal(output, &result) != nil || result == nil {
		// A malformed response can contain partially written credentials.
		logFailure("plugin authorization response invalid", fmt.Sprintf("invalid JSON response (%d bytes)", len(output)))
		fail(502, "Invalid plugin authorization response")
	}
	if message := str(result, "error"); message != "" {
		logFailure("plugin authorization failed", message)
		fail(502, bounded(message, 500))
	}
	return result
}

func (s *Server) pluginAuthRoutes() {
	s.route("POST /api/v1/admin/plugin-auth/{plugin}/{flow}/discover", true, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		id, flowID := q.r.PathValue("plugin"), q.r.PathValue("flow")
		row, flow, settings := q.pluginAuthSource(id, flowID)
		body := q.body()
		textField(body, "identity", 3, 320, true)
		result := q.runPluginAuth(id, row, flow, settings, M{"action": "discover", "identity": body["identity"]})
		choices, ok := result["choices"].([]any)
		if !ok || len(choices) > 100 {
			fail(502, "Invalid plugin authorization choices")
		}
		cleanChoices := make([]M, 0, len(choices))
		seen := map[string]bool{}
		for _, raw := range choices {
			choice, valid := raw.(map[string]any)
			if !valid || !pluginAuthChoiceID.MatchString(str(choice, "id")) || seen[str(choice, "id")] ||
				clean(str(choice, "label")) == "" || len([]rune(str(choice, "label"))) > 200 {
				fail(502, "Invalid plugin authorization choices")
			}
			seen[str(choice, "id")] = true
			cleanChoices = append(cleanChoices, M{"id": choice["id"], "label": clean(str(choice, "label"))})
		}
		return M{"choices": cleanChoices}
	})
	s.route("POST /api/v1/admin/plugin-auth/{plugin}/{flow}/prepare", true, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		id, flowID := q.r.PathValue("plugin"), q.r.PathValue("flow")
		row, flow, settings := q.pluginAuthSource(id, flowID)
		body := q.body()
		textField(body, "identity", 3, 320, true)
		textField(body, "choice", 1, 256, true)
		result := q.runPluginAuth(id, row, flow, settings, M{"action": "prepare", "identity": body["identity"], "choice": body["choice"]})
		start := str(result, "authorization_url")
		if !validPreparedPluginAuthURL(start, flow) {
			fail(502, "Invalid plugin authorization URL")
		}
		payload := M{"purpose": "plugin-auth", "plugin_id": id, "flow_id": flowID,
			"fingerprint":            pluginAuthFingerprint(row, settings),
			"authorization_url_hash": hash([]any{start}), "expires": time.Now().Add(15 * time.Minute).Unix()}
		ticket := must(s.Config.Encrypt(string(must(json.Marshal(payload)))))
		return M{"ticket": ticket, "authorization_url": start}
	})
	s.route("POST /api/v1/admin/plugin-auth/{plugin}/exchange", true, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		id := q.r.PathValue("plugin")
		body := q.body()
		plain, err := s.Config.Decrypt(str(body, "ticket"))
		var ticket M
		if err != nil || json.Unmarshal([]byte(plain), &ticket) != nil ||
			ticket["purpose"] != "plugin-auth" || ticket["plugin_id"] != id ||
			num(ticket, "expires") <= float64(time.Now().Unix()) {
			fail(409, "Authorization expired")
		}
		textField(body, "auth_code", 1, 16384, true)
		textField(body, "authorization_url", 1, 4096, true)
		if ticket["authorization_url_hash"] != hash([]any{body["authorization_url"]}) {
			fail(409, "Authorization URL changed")
		}
		row, flow, settings := q.pluginAuthSource(id, str(ticket, "flow_id"))
		if ticket["fingerprint"] != pluginAuthFingerprint(row, settings) {
			fail(409, "Plugin source changed during authorization")
		}
		result := q.runPluginAuth(id, row, flow, settings, M{"action": "exchange", "auth_code": body["auth_code"]})
		credentials := obj(result, "credentials")
		allowed := map[string]bool{str(flow, "credential_field"): true}
		if extras, ok := flow["extra_credential_fields"].([]any); ok {
			for _, raw := range extras {
				allowed[raw.(string)] = true
			}
		}
		if len(credentials) != len(allowed) {
			fail(502, "Invalid plugin credentials")
		}
		for key, value := range credentials {
			secret, ok := value.(string)
			if !allowed[key] || !ok || len(secret) < 8 || len(secret) > 32768 ||
				strings.ContainsAny(secret, "\r\n") {
				fail(502, "Invalid plugin credentials")
			}
			settings[key] = secret
		}
		path := s.pluginSettingsPath(id)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		temp, err := os.CreateTemp(filepath.Dir(path), id+"-*.json")
		if err != nil {
			fail(500, "Cannot save plugin settings")
		}
		defer os.Remove(temp.Name())
		defer temp.Close()
		_ = temp.Chmod(0600)
		if _, err = temp.Write(must(json.Marshal(settings))); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		if err = temp.Close(); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		if err = os.Rename(temp.Name(), path); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		return M{"saved": true}
	})
}
