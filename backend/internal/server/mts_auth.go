package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const gateway = "https://gw.mts-link.ru"
const tokenPrefix = "mts-link-tokens:v1:"

func requestJSON(ctx context.Context, method, endpoint string, body any, headers map[string]string) (M, int, error) {
	value, status, err := requestJSONValue(ctx, method, endpoint, body, headers)
	if err != nil {
		return nil, status, err
	}
	result, ok := value.(map[string]any)
	if !ok {
		return nil, status, errors.New("upstream JSON must be an object")
	}
	return M(result), status, nil
}

func requestJSONValue(ctx context.Context, method, endpoint string, body any, headers map[string]string) (any, int, error) {
	var data []byte
	var e error
	if body != nil {
		data, e = json.Marshal(body)
		if e != nil {
			return nil, 0, e
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))
	if e != nil {
		return nil, 0, errors.New("invalid endpoint")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, e := client.Do(req)
	if e != nil {
		return nil, 0, e
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, response.StatusCode, fmt.Errorf("upstream HTTP %d", response.StatusCode)
	}
	var result any
	decoder := json.NewDecoder(io.LimitReader(response.Body, 32<<20))
	// Session/transcript IDs must retain their decimal representation and precision.
	decoder.UseNumber()
	if e = decoder.Decode(&result); e != nil {
		return nil, response.StatusCode, fmt.Errorf("invalid upstream JSON: %w", e)
	}
	return result, response.StatusCode, nil
}
func (q *request) sourceTokens(row M) (string, string) {
	encrypted := str(row, "credential_encrypted")
	if encrypted == "" {
		return q.fileSourceCredential(row), ""
	}
	plain := must(q.server.Config.Decrypt(encrypted))
	if row["source_type"] == "mts_link" && strings.HasPrefix(plain, tokenPrefix) {
		var value M
		check(json.Unmarshal([]byte(strings.TrimPrefix(plain, tokenPrefix)), &value))
		return str(value, "access_token"), str(value, "refresh_token")
	}
	return plain, ""
}
func (q *request) ssoSource() M {
	row := q.one("SELECT * FROM communication_sources WHERE id=$1 FOR UPDATE", q.r.PathValue("source"))
	if row["source_type"] == "plugin" {
		plugin := q.rows("SELECT id,package_id FROM plugin_installations WHERE source_id=$1", row["id"])
		if len(plugin) != 1 || plugin[0]["package_id"] != "mts_link_meetings" {
			fail(422, "Источник не поддерживает вход МТС Линк")
		}
		settings := q.server.mtsPluginSettings(str(plugin[0], "id"))
		if settings["base_url"] != "" && settings["base_url"] != gateway {
			fail(422, "SSO поддерживается для шлюза https://gw.mts-link.ru")
		}
		return row
	}
	if row["source_type"] != "mts_link" || obj(row, "settings")["base_url"] != gateway {
		fail(422, "SSO поддерживается для шлюза https://gw.mts-link.ru")
	}
	return row
}
func (s *Server) mtsPluginSettings(id string) map[string]string {
	settings := map[string]string{}
	data, err := os.ReadFile(s.pluginSettingsPath(id))
	if err != nil && !os.IsNotExist(err) {
		fail(500, "Cannot read MTS Link plugin settings")
	}
	if err == nil && json.Unmarshal(data, &settings) != nil {
		fail(500, "Invalid MTS Link plugin settings")
	}
	return settings
}
func (q *request) mtsSSOTokens(row M) (string, string) {
	if row["source_type"] != "plugin" {
		return q.sourceTokens(row)
	}
	plugin := q.one("SELECT id FROM plugin_installations WHERE source_id=$1", row["id"])
	settings := q.server.mtsPluginSettings(str(plugin, "id"))
	return settings["access_token"], settings["refresh_token"]
}
func organizations(ctx context.Context, email string) []M {
	payload, status, e := requestJSON(ctx, "POST", gateway+"/ssoExternal/ExternalSSO.GetLoginOrganizationsByEmail", M{"email": email}, nil)
	if e != nil {
		slog.Warn("MTS Link SSO organization lookup failed", "_log_component", "mts_link", "stage", "organizations", "http_status", status, "error", sourceErrorText(e))
		fail(502, "Не удалось получить организации SSO из МТС Линк")
	}
	out := []M{}
	items, ok := obj(payload, "value")["items"].([]any)
	if !ok {
		fail(502, "Некорректный ответ SSO")
	}
	for _, v := range items {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
func ssoFingerprint(row M) string {
	return hash([]any{row["source_type"], row["settings"], row["credential_encrypted"], row["enabled"], row["created_at"]})
}
func (q *request) mtsSSOFingerprint(row M) string {
	if row["source_type"] != "plugin" {
		return ssoFingerprint(row)
	}
	plugin := q.one("SELECT id,enabled,package_version FROM plugin_installations WHERE source_id=$1", row["id"])
	return hash([]any{ssoFingerprint(row), plugin["enabled"], plugin["package_version"],
		q.server.mtsPluginSettings(str(plugin, "id"))})
}
func tokenExchange(ctx context.Context, base, method string, body M) (M, error) {
	result, status, e := requestJSON(ctx, "POST", strings.TrimRight(base, "/")+"/accountUcaas/AccountUcaas."+method, body, nil)
	if e != nil {
		slog.Warn("MTS Link token operation failed", "_log_component", "mts_link", "stage", method, "http_status", status, "error", sourceErrorText(e))
		return nil, errors.New("МТС Линк отклонил вход. Выполните SSO-вход заново.")
	}
	v := obj(result, "value")
	if result["type"] != "Tokens" {
		return nil, errors.New("МТС Линк не вернул пару токенов")
	}
	for _, k := range []string{"accessToken", "refreshToken"} {
		s := str(v, k)
		if len(s) == 0 || len(s) > 32768 {
			return nil, errors.New("invalid token response")
		}
		for _, c := range s {
			if c < 33 || c > 126 {
				return nil, errors.New("invalid token response")
			}
		}
	}
	return M{"access_token": v["accessToken"], "refresh_token": v["refreshToken"]}, nil
}
func (q *request) finishMTSLogin() any {
	q.w.Header().Set("Cache-Control", "no-store")
	m := q.body()
	plain, e := q.server.Config.Decrypt(str(m, "ticket"))
	var ticket M
	if e != nil || json.Unmarshal([]byte(plain), &ticket) != nil || ticket["purpose"] != "mts-link-sso" || ticket["source_id"] != q.r.PathValue("source") || num(ticket, "expires") <= float64(time.Now().Unix()) {
		fail(409, "Сеанс входа истёк. Начните SSO-вход заново.")
	}
	textField(m, "auth_code", 1, 32768, true)
	for _, c := range str(m, "auth_code") {
		if c < 33 || c > 126 {
			fail(422, "Некорректный код входа")
		}
	}
	row := q.ssoSource()
	if q.mtsSSOFingerprint(row) != ticket["fingerprint"] {
		fail(409, "Источник изменился. Начните SSO-вход заново.")
	}
	tokens, e := tokenExchange(q.Context, gateway, "LoginByAuthCode", M{"authCode": m["auth_code"]})
	if e != nil {
		fail(502, e.Error())
	}
	if row["source_type"] == "plugin" {
		plugin := q.one("SELECT id,configuration_completed_at FROM plugin_installations WHERE source_id=$1 FOR UPDATE", row["id"])
		id := str(plugin, "id")
		settings := q.server.mtsPluginSettings(id)
		settings["base_url"] = gateway
		settings["access_token"] = str(tokens, "access_token")
		settings["refresh_token"] = str(tokens, "refresh_token")
		path := q.server.pluginSettingsPath(id)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			fail(500, "Cannot save MTS Link plugin settings")
		}
		if err := os.WriteFile(path, must(json.Marshal(settings)), 0600); err != nil {
			fail(500, "Cannot save MTS Link plugin settings")
		}
		if plugin["configuration_completed_at"] != nil {
			q.exec("UPDATE plugin_installations SET enabled=$2 WHERE id=$1", id, ticket["enable_source"])
			row = q.update("communication_sources", row["id"], M{"enabled": ticket["enable_source"], "last_error": nil, "last_verified_at": nil})
		}
	} else {
		encrypted := must(q.server.Config.Encrypt(tokenPrefix + string(must(json.Marshal(tokens)))))
		row = q.update("communication_sources", row["id"], M{"credential_encrypted": encrypted, "enabled": ticket["enable_source"], "last_error": nil, "last_verified_at": nil})
	}
	return q.sourceRead(row, false)
}

func (s *Server) mtsAuthRoutes() {
	s.route("POST /api/v1/admin/sources/{source}/mts-link/organizations", true, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		q.ssoSource()
		m := q.body()
		textField(m, "email", 3, 320, true)
		out := []M{}
		for _, org := range organizations(q.Context, str(m, "email")) {
			if methods, ok := org["methods"].([]any); ok {
				for i, v := range methods {
					if method, ok := v.(map[string]any); ok {
						kind := ""
						switch method["type"] {
						case "SAMLLoginMethod":
							kind = "SAML"
						case "OAuthLoginMethod":
							kind = "OAuth"
						}
						if kind != "" {
							out = append(out, M{"organization_id": fmt.Sprint(org["id"]), "method_index": i, "name": org["name"], "kind": kind})
						}
					}
				}
			}
		}
		return M{"choices": out}
	})
	s.route("GET /api/v1/admin/sources/{source}/mts-link/login-email", true, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		row := q.ssoSource()
		access, _ := q.mtsSSOTokens(row)
		access = strings.TrimSpace(strings.TrimPrefix(access, "Bearer "))
		if access == "" {
			return M{"email": nil}
		}
		payload, _, e := requestJSON(q.Context, "POST", gateway+"/accountUcaas/AccountUcaas.GetLoginData", nil, map[string]string{"Authorization": "Bearer " + access, "Cookie": "access=" + access})
		if e != nil || payload["type"] != "LoginData" {
			return M{"email": nil}
		}
		return M{"email": obj(payload, "value")["email"]}
	})
	s.route("POST /api/v1/admin/sources/{source}/mts-link/start", true, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		row := q.ssoSource()
		m := q.body()
		textField(m, "email", 3, 320, true)
		textField(m, "organization_id", 1, 256, true)
		index := int(num(m, "method_index"))
		if index < 0 || index > 100 {
			fail(422, "Invalid method index")
		}
		var chosen M
		for _, org := range organizations(q.Context, str(m, "email")) {
			if fmt.Sprint(org["id"]) == m["organization_id"] {
				if methods, ok := org["methods"].([]any); ok && index < len(methods) {
					if item, ok := methods[index].(map[string]any); ok {
						chosen = item
					}
				}
			}
		}
		if chosen == nil {
			fail(422, "Способ SSO изменился. Выберите организацию заново.")
		}
		value := obj(chosen, "value")
		query := url.Values{"email": {str(m, "email")}, "params": {str(value, "params")}, "returnUrl": {"mtslink://mobile/login"}}
		path := ""
		switch chosen["type"] {
		case "SAMLLoginMethod":
			path = "/sso/saml/login"
			query.Set("token", str(value, "connectionToken"))
		case "OAuthLoginMethod":
			path = "/sso/oauth/login"
			query.Set("id", str(value, "clientId"))
		default:
			fail(422, "Unsupported SSO method")
		}
		enabled := true
		if _, ok := m["enable_source"]; ok {
			enabled = boolean(m, "enable_source")
		}
		payload := M{"purpose": "mts-link-sso", "source_id": row["id"], "fingerprint": q.mtsSSOFingerprint(row), "expires": time.Now().Add(15 * time.Minute).Unix(), "enable_source": enabled}
		ticket := must(q.server.Config.Encrypt(string(must(json.Marshal(payload)))))
		return M{"ticket": ticket, "authorization_url": gateway + path + "?" + query.Encode()}
	})
	s.route("POST /api/v1/admin/sources/{source}/mts-link/finish", true, func(q *request) any {
		return q.finishMTSLogin()
	})
	s.route("POST /api/v1/admin/plugin-auth/{plugin}/exchange", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		plugin := q.one("SELECT source_id,package_id FROM plugin_installations WHERE id=$1", id)
		if str(plugin, "package_id") != "mts_link_meetings" {
			fail(404, "Plugin auth exchange is unavailable")
		}
		q.r.SetPathValue("source", str(plugin, "source_id"))
		return q.finishMTSLogin()
	})
	s.mux.HandleFunc("GET /api/v1/admin/mts-link/extension.zip", func(w http.ResponseWriter, r *http.Request) {
		file := filepath.Join(s.Config.WebDir, "downloads", "ai-secretary-extension.zip")
		if _, e := os.Stat(file); e != nil {
			writeJSON(w, 503, M{"detail": "Архив расширения ещё не собран."})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `attachment; filename="ai-secretary-extension.zip"`)
		http.ServeFile(w, r, file)
	})
}
