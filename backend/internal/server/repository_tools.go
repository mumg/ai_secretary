package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

// The interface is an input-schema annotation, so these remain ordinary tools
// usable by AI chat/workflows as well as by the catalog's utility adapter.
func repositoryToolRoles(row M) map[string]M {
	roles := map[string]M{}
	for _, tool := range workflowRecords(obj(row, "package_manifest")["tools"]) {
		contract := obj(obj(tool, "input_schema"), "x-repository")
		operation, handler := str(contract, "operation"), str(contract, "handler")
		if num(contract, "version") != 1 || operation != "list" && operation != "read_file" || boolean(tool, "side_effects") || !boolean(tool, "idempotent") {
			continue
		}
		if !fs.ValidPath(handler) || !strings.HasSuffix(handler, ".mjs") || str(obj(obj(row, "package_manifest"), "sha256"), handler) == "" {
			continue
		}
		if roles[operation] != nil {
			return nil
		}
		roles[operation] = tool
	}
	if roles["list"] == nil || roles["read_file"] == nil {
		return nil
	}
	return roles
}
func (q *request) repositoryProvider(id string) M {
	rows := q.rows(`SELECT p.id,p.source_id,p.package_id,p.package_manifest,p.package_sha256,p.permissions
 FROM plugin_installations p WHERE p.id=$1 AND p.enabled AND NOT p.is_template
 AND (p.source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=p.source_id AND s.enabled))`, id)
	if len(rows) == 0 || repositoryToolRoles(rows[0]) == nil || !pluginPermissionsSubset([]string{pluginWorkflowExecute}, stringsArray(rows[0]["permissions"])) {
		fail(422, "Подключение плагина не предоставляет доступный интерфейс репозитория")
	}
	return rows[0]
}
func repositoryProviderOrigin(row M, roles map[string]M, settings map[string]string) string {
	key := str(obj(obj(roles["list"], "input_schema"), "x-repository"), "origin_setting")
	if key == "" {
		key = "base_url"
	}
	declared := key == "base_url"
	for _, field := range workflowRecords(obj(row, "package_manifest")["settings_fields"]) {
		if str(field, "id") == key {
			if boolean(field, "secret") {
				return ""
			}
			declared = true
		}
	}
	if !declared {
		return ""
	}
	address, err := skillCatalogURL(settings[key])
	if err != nil {
		return ""
	}
	return address.String()
}
func (s *Server) repositoryProviderRoutes() {
	s.route("GET /api/v1/admin/skill-catalog-providers", true, func(q *request) any {
		items := []M{}
		for _, row := range q.rows(`SELECT p.id,p.package_id,p.package_manifest,p.permissions,coalesce(s.label,p.package_manifest->>'label',p.id) AS label
 FROM plugin_installations p LEFT JOIN communication_sources s ON s.id=p.source_id
 WHERE p.enabled AND NOT p.is_template AND (p.source_id IS NULL OR s.enabled) ORDER BY p.id`) {
			if roles := repositoryToolRoles(row); roles != nil {
				if !pluginPermissionsSubset([]string{pluginWorkflowExecute}, stringsArray(row["permissions"])) {
					continue
				}
				settings, err := q.server.effectivePluginSettings(q.Context, q.db, str(row, "id"))
				if err != nil {
					continue
				}
				origin := repositoryProviderOrigin(row, roles, settings)
				if origin == "" {
					continue
				}
				public := pick(row, "id", "label", "package_id")
				public["origin"] = origin
				items = append(items, public)
			}
		}
		return M{"items": items}
	})
}

func (q *request) matchingRepositoryProviders(address string) []M {
	u, err := skillCatalogURL(address)
	if err != nil {
		return nil
	}
	items := []M{}
	for _, row := range q.rows(`SELECT p.id,p.package_id,p.package_manifest,p.permissions FROM plugin_installations p
 WHERE p.enabled AND NOT p.is_template AND (p.source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=p.source_id AND s.enabled)) ORDER BY p.id`) {
		roles := repositoryToolRoles(row)
		if roles == nil || !pluginPermissionsSubset([]string{pluginWorkflowExecute}, stringsArray(row["permissions"])) {
			continue
		}
		settings, e := q.server.effectivePluginSettings(q.Context, q.db, str(row, "id"))
		if e != nil {
			continue
		}
		base, e := skillCatalogURL(repositoryProviderOrigin(row, roles, settings))
		if e != nil {
			continue
		}
		prefix := strings.TrimRight(base.Path, "/")
		if strings.EqualFold(u.Host, base.Host) && u.Scheme == base.Scheme && (u.Path == prefix || strings.HasPrefix(u.Path, prefix+"/")) {
			row["origin"] = base.String()
			items = append(items, row)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return len(str(items[i], "origin")) > len(str(items[j], "origin")) })
	return items
}

func (q *request) callRepositoryTool(ctx context.Context, plugin, operation string, args M, proxy M) (result M, err error) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(apiError); ok {
				err = fmt.Errorf("%s", e.Detail)
			} else {
				err = fmt.Errorf("Не удалось вызвать интерфейс репозитория")
			}
		}
	}()
	row := q.repositoryProvider(plugin)
	tool := repositoryToolRoles(row)[operation]
	if !workflowValidateSchema(obj(tool, "input_schema"), args) {
		return nil, fmt.Errorf("Некорректные параметры интерфейса репозитория")
	}
	settings, e := q.server.effectivePluginSettings(ctx, q.db, plugin)
	if e != nil {
		return nil, fmt.Errorf("Настройки подключения репозитория недоступны")
	}
	connection := gatewaylink.ProxySettings{URL: str(proxy, "url"), AuthMode: str(proxy, "auth_mode"), Username: str(proxy, "username")}
	if cipher := str(proxy, "password_cipher"); cipher != "" {
		connection.Password = must(q.server.Config.Decrypt(cipher))
	}
	proxyURL, closeProxy, e := repositoryProxy(ctx, repositoryProviderOrigin(row, repositoryToolRoles(row), settings), str(proxy, "mode"), connection)
	if e != nil {
		return nil, fmt.Errorf("Не удалось настроить прокси репозитория")
	}
	defer closeProxy()
	oldContext := q.Context
	q.Context = ctx
	defer func() { q.Context = oldContext }()
	result = q.runPluginAuth(plugin, row, M{"handler": str(obj(obj(tool, "input_schema"), "x-repository"), "handler")}, settings,
		M{"action": "repository_tool", "tool": tool["id"], "arguments": args, "http_proxy": proxyURL})
	if !workflowValidateSchema(obj(tool, "output_schema"), result) {
		return nil, fmt.Errorf("Плагин вернул несовместимый ответ интерфейса репозитория")
	}
	return result, nil
}

func (q *request) scanPluginSkillCatalog(ctx context.Context, catalog M) ([]skillCatalogEntry, error) {
	plugin := str(catalog, "plugin_id")
	if plugin == "" {
		return nil, fmt.Errorf("Подключение репозитория удалено; выберите доступный плагин")
	}
	files := []M{}
	cursor, revision := "", ""
	seen := map[string]bool{}
	for page := 0; page < 100; page++ {
		args := M{"repository": catalog["url"], "recursive": true}
		if revision != "" {
			args["revision"] = revision
		}
		if cursor != "" {
			args["cursor"] = cursor
		}
		listing, err := q.callRepositoryTool(ctx, plugin, "list", args, obj(catalog, "proxy"))
		if err != nil {
			return nil, err
		}
		resolved := str(listing, "revision")
		if resolved == "" || revision != "" && resolved != revision {
			return nil, fmt.Errorf("Ревизия репозитория изменилась во время чтения")
		}
		revision = resolved
		for _, file := range workflowRecords(listing["entries"]) {
			name := str(file, "path")
			if !fs.ValidPath(name) || seen[name] {
				return nil, fmt.Errorf("Плагин вернул некорректные или повторяющиеся пути")
			}
			seen[name] = true
			files = append(files, file)
			if len(files) > 10000 {
				return nil, fmt.Errorf("В репозитории более 10000 записей; выберите папку навыков")
			}
		}
		cursor = str(listing, "next_cursor")
		if cursor == "" {
			break
		}
		if page == 99 {
			return nil, fmt.Errorf("Превышено число страниц репозитория")
		}
	}
	roots := []string{}
	for _, file := range files {
		if path.Base(str(file, "path")) == "SKILL.md" {
			roots = append(roots, strings.TrimSuffix(str(file, "path"), "SKILL.md"))
		}
	}
	if len(roots) == 0 || len(roots) > 128 {
		return nil, fmt.Errorf("В папке должно быть от 1 до 128 навыков")
	}
	entries := []skillCatalogEntry{}
	catalogBytes := 0
	for _, root := range roots {
		var packed bytes.Buffer
		writer := zip.NewWriter(&packed)
		problem := ""
		count, total := 0, 0
		for _, file := range files {
			name := str(file, "path")
			if !strings.HasPrefix(name, root) || str(file, "kind") == "directory" {
				continue
			}
			relative := strings.TrimPrefix(name, root)
			count++
			if !skillPackagePath(relative) || str(file, "kind") != "file" || boolean(file, "executable") || skillScriptExtension.MatchString(relative) || strings.Contains("/"+strings.ToLower(relative), "/scripts/") {
				problem = "Репозиторий навыка содержит запрещённый ресурс: " + relative
				break
			}
			if count > 128 {
				problem = "Навык содержит более 128 ресурсов"
				break
			}
			var data []byte
			offset := 0
			expectedSHA := ""
			expectedTotal := -1
			for {
				response, err := q.callRepositoryTool(ctx, plugin, "read_file", M{"repository": catalog["url"], "revision": revision, "path": name, "encoding": "base64", "offset": offset, "limit": 2 << 20}, obj(catalog, "proxy"))
				if err != nil {
					problem = err.Error()
					break
				}
				if str(response, "revision") != revision || str(response, "path") != name || num(response, "offset") != float64(offset) || str(response, "encoding") != "base64" {
					problem = "Плагин вернул другой файл или ревизию"
					break
				}
				if expectedSHA == "" {
					expectedSHA = str(response, "sha256")
					expectedTotal = int(num(response, "total"))
				}
				if str(response, "sha256") != expectedSHA || num(response, "total") != float64(expectedTotal) {
					problem = "Содержимое файла изменилось между порциями"
					break
				}
				chunk, err := base64.StdEncoding.DecodeString(str(response, "content"))
				if err != nil || len(chunk) > 2<<20 {
					problem = "Некорректные байты ресурса репозитория"
					break
				}
				data = append(data, chunk...)
				if len(data) > 16<<20 {
					problem = "Ресурс навыка превышает 16 МиБ"
					break
				}
				if response["next_offset"] == nil {
					sum := sha256.Sum256(data)
					if len(data) != expectedTotal || hex.EncodeToString(sum[:]) != expectedSHA {
						problem = "Контрольная сумма или длина файла репозитория не совпала"
					}
					break
				}
				next := int(num(response, "next_offset"))
				if next <= offset || next != len(data) {
					problem = "Некорректная пагинация файла репозитория"
					break
				}
				offset = next
			}
			if problem != "" {
				break
			}
			total += len(data)
			if total > maxSkillPackageBytes {
				problem = "Навык превышает 32 МиБ"
				break
			}
			member, err := writer.Create(relative)
			if err != nil {
				problem = "Некорректный путь ресурса"
				break
			}
			_, _ = member.Write(data)
		}
		_ = writer.Close()
		entry := catalogEntry(packed.Bytes(), str(catalog, "url"), root)
		if problem != "" {
			entry.Error = problem
			entry.Raw = nil
			if entry.Name == "" {
				entry.Name = root
			}
		}
		// Bind the entry to the exact repository revision, independently of ZIP bytes.
		key := sha256.Sum256([]byte(root))
		entry.Key = hex.EncodeToString(key[:20])
		entry.Metadata["repository_revision"] = revision
		catalogBytes += len(entry.Raw)
		if catalogBytes > 64<<20 {
			return nil, fmt.Errorf("Пакеты каталога превышают 64 МиБ")
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
