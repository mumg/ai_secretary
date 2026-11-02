package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

func (q *request) skillCatalogProxy(body, previous M) M {
	mode := str(body, "mode")
	if mode == "" {
		mode = "system"
	}
	if mode != "system" && mode != "direct" && mode != "custom" {
		fail(422, "Неизвестный режим прокси")
	}
	if mode != "custom" {
		return M{"mode": mode}
	}
	settings := gatewaylink.ProxySettings{URL: strings.TrimSpace(str(body, "url")), AuthMode: str(body, "auth_mode"), Username: strings.TrimSpace(str(body, "username")), Password: str(body, "password")}
	if settings.Password == "" && !boolean(body, "clear_password") && settings.URL == str(previous, "url") && settings.Username == str(previous, "username") && str(previous, "password_cipher") != "" {
		settings.Password = must(q.server.Config.Decrypt(str(previous, "password_cipher")))
	}
	if settings.URL == "" || settings.Validate() != nil {
		fail(422, "Проверьте HTTP(S)-адрес прокси, способ аутентификации, логин и пароль")
	}
	result := M{"mode": mode, "url": settings.URL, "auth_mode": settings.AuthMode, "username": settings.Username, "password_cipher": ""}
	if settings.Password != "" {
		result["password_cipher"] = must(q.server.Config.Encrypt(settings.Password))
	}
	return result
}

func (q *request) skillCatalog(id string) M {
	if !validUUID(id) {
		fail(422, "Некорректный идентификатор каталога")
	}
	return q.one("SELECT * FROM skill_catalogs WHERE id=$1", id)
}
func (q *request) skillCatalogPublic(row M) M {
	out := pick(row, "id", "name", "url", "plugin_id", "provider", "status", "last_error", "scanned_at", "created_at", "updated_at")
	proxy := obj(row, "proxy")
	out["proxy"] = pick(proxy, "mode", "url", "auth_mode", "username")
	out["proxy"].(M)["password_set"] = str(proxy, "password_cipher") != ""
	out["items_count"] = q.one("SELECT count(*) AS n FROM skill_catalog_items WHERE catalog_id=$1", row["id"])["n"]
	return out
}
func (q *request) scanSkillCatalogRow(row M) {
	proxy := obj(row, "proxy")
	settings := gatewaylink.ProxySettings{URL: str(proxy, "url"), AuthMode: str(proxy, "auth_mode"), Username: str(proxy, "username")}
	if cipher := str(proxy, "password_cipher"); cipher != "" {
		settings.Password = must(q.server.Config.Decrypt(cipher))
	}
	client, err := skillCatalogClient(str(proxy, "mode"), settings)
	if err != nil {
		q.exec("UPDATE skill_catalogs SET status='error',last_error=$2,updated_at=now() WHERE id=$1", row["id"], err.Error())
		return
	}
	defer client.CloseIdleConnections()
	scanContext, cancel := context.WithTimeout(q.Context, 60*time.Second)
	defer cancel()
	var entries []skillCatalogEntry
	if str(row, "provider") == "plugin" {
		providers := q.matchingRepositoryProviders(str(row, "url"))
		if len(providers) == 0 {
			err = fmt.Errorf("Настроенное подключение репозитория недоступно")
		}
		for _, provider := range providers {
			candidate := workflowClone(row)
			candidate["plugin_id"] = provider["id"]
			entries, err = q.scanPluginSkillCatalog(scanContext, candidate)
			if err == nil {
				q.exec("UPDATE skill_catalogs SET plugin_id=$2 WHERE id=$1", row["id"], provider["id"])
				break
			}
			if scanContext.Err() != nil {
				break
			}
		}
	} else {
		if skillCatalogRequiresProvider(str(row, "url")) {
			err = fmt.Errorf("Для доступа к репозиторию требуется настроенный источник плагина")
		} else {
			entries, err = scanSkillCatalog(scanContext, client, str(row, "url"))
		}
	}
	if err != nil {
		q.exec("UPDATE skill_catalogs SET status='error',last_error=$2,updated_at=now() WHERE id=$1", row["id"], err.Error())
		return
	}
	q.exec("DELETE FROM skill_catalog_items WHERE catalog_id=$1", row["id"])
	for _, e := range entries {
		if len(e.Raw) > 0 {
			p, validationError := inspectSkillPackage(e.Raw)
			if validationError != nil {
				e.Error = validationError.Error()
				e.Raw = nil
			} else if compatibility := q.skillCompatibility(p); !boolean(compatibility, "installable") {
				e.Error = strings.Join(compatibility["issues"].([]string), "; ")
				e.Raw = nil
			}
		}
		q.exec(`INSERT INTO skill_catalog_items(catalog_id,item_key,name,description,source_url,digest,metadata,requirements,error,package_bytes)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, row["id"], e.Key, e.Name, e.Description, e.SourceURL, e.Digest, workflowJSON(e.Metadata), workflowJSON(e.Requirements), e.Error, e.Raw)
	}
	q.exec("UPDATE skill_catalogs SET status='ready',last_error='',scanned_at=now(),updated_at=now() WHERE id=$1", row["id"])
}

func (s *Server) processSkillCatalog(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	worked, _ := s.job(ctx, func(q *request) bool {
		rows := q.rows("SELECT * FROM skill_catalogs WHERE status='pending' ORDER BY updated_at FOR UPDATE SKIP LOCKED LIMIT 1")
		if len(rows) == 0 {
			return false
		}
		q.scanSkillCatalogRow(rows[0])
		return true
	})
	return worked
}

func (q *request) skillCatalogItem(catalog, key string) M {
	return q.one("SELECT *,encode(package_bytes,'base64') AS package FROM skill_catalog_items WHERE catalog_id=$1 AND item_key=$2", catalog, key)
}
func (q *request) skillCatalogItemPublic(item M) M {
	result := pick(item, "item_key", "name", "description", "source_url", "digest", "metadata", "requirements", "error")
	p := skillPackage{Metadata: obj(item, "metadata"), Requirements: skillRequirements{}}
	check(json.Unmarshal(workflowJSON(item["requirements"]), &p.Requirements))
	compatibility := q.skillCompatibility(p)
	if str(item, "error") != "" {
		compatibility["installable"] = false
		compatibility["ready"] = false
		compatibility["issues"] = []string{str(item, "error")}
	}
	result["compatibility"] = compatibility
	result["dependencies"] = q.skillDependencies(obj(item, "requirements"))
	result["installed"] = nil
	if rows := q.rows("SELECT id,digest,enabled,origin_catalog_id FROM installed_skills WHERE id=$1", str(item, "name")); len(rows) > 0 {
		result["installed"] = rows[0]
	}
	return result
}

func (s *Server) skillCatalogRoutes() {
	s.repositoryProviderRoutes()
	s.route("GET /api/v1/admin/skill-catalogs", true, func(q *request) any {
		items := []M{}
		for _, row := range q.rows("SELECT * FROM skill_catalogs ORDER BY created_at,id") {
			items = append(items, q.skillCatalogPublic(row))
		}
		return M{"items": items}
	})
	s.route("POST /api/v1/admin/skill-catalogs", true, func(q *request) any {
		b := q.body()
		b["url"] = normalizeSkillCatalogAddress(str(b, "url"))
		textField(b, "name", 1, 200, true)
		textField(b, "url", 1, 2048, true)
		u, err := skillCatalogURL(str(b, "url"))
		if err != nil {
			fail(422, err.Error())
		}
		q.exec("SELECT pg_advisory_xact_lock(hashtext('skill-catalogs'))")
		if num(q.one("SELECT count(*) AS n FROM skill_catalogs"), "n") >= 32 {
			fail(422, "Поддерживается до 32 каталогов")
		}
		id := newID()
		proxy := q.skillCatalogProxy(obj(b, "proxy"), nil)
		provider, token := q.skillCatalogAccess(b, nil)
		kind := "url"
		if provider != nil {
			kind = "plugin"
		}
		q.exec("INSERT INTO skill_catalogs(id,name,url,proxy,plugin_id,access_token_cipher,provider) VALUES($1,$2,$3,$4,$5,$6,$7)", id, b["name"], u.String(), workflowJSON(proxy), provider, token, kind)
		q.status = 201
		return q.skillCatalogPublic(q.skillCatalog(id))
	})
	s.route("PATCH /api/v1/admin/skill-catalogs/{catalog}", true, func(q *request) any {
		row := q.skillCatalog(q.id("catalog"))
		b := q.body()
		b["url"] = normalizeSkillCatalogAddress(str(b, "url"))
		textField(b, "name", 1, 200, true)
		textField(b, "url", 1, 2048, true)
		u, err := skillCatalogURL(str(b, "url"))
		if err != nil {
			fail(422, err.Error())
		}
		proxy := q.skillCatalogProxy(obj(b, "proxy"), obj(row, "proxy"))
		provider, token := q.skillCatalogAccess(b, row)
		kind := "url"
		if provider != nil {
			kind = "plugin"
		}
		q.exec("UPDATE skill_catalogs SET name=$2,url=$3,proxy=$4,plugin_id=$5,access_token_cipher=$6,provider=$7,status='pending',updated_at=now() WHERE id=$1", row["id"], b["name"], u.String(), workflowJSON(proxy), provider, token, kind)
		return q.skillCatalogPublic(q.skillCatalog(str(row, "id")))
	})
	s.route("DELETE /api/v1/admin/skill-catalogs/{catalog}", true, func(q *request) any {
		row := q.skillCatalog(q.id("catalog"))
		q.exec("DELETE FROM skill_catalogs WHERE id=$1", row["id"])
		q.status = 204
		return nil
	})
	s.route("POST /api/v1/admin/skill-catalogs/{catalog}/scan", true, func(q *request) any {
		row := q.skillCatalog(q.id("catalog"))
		q.exec("UPDATE skill_catalogs SET status='pending',updated_at=now() WHERE id=$1", row["id"])
		return q.skillCatalogPublic(q.skillCatalog(str(row, "id")))
	})
	s.route("GET /api/v1/admin/skill-catalogs/{catalog}/items", true, func(q *request) any {
		row := q.skillCatalog(q.id("catalog"))
		items := []M{}
		for _, item := range q.rows("SELECT item_key,name,description,source_url,digest,metadata,requirements,error FROM skill_catalog_items WHERE catalog_id=$1 ORDER BY name,item_key", row["id"]) {
			items = append(items, q.skillCatalogItemPublic(item))
		}
		return M{"catalog": q.skillCatalogPublic(row), "items": items}
	})
	s.route("POST /api/v1/admin/skill-catalogs/{catalog}/items/{item}/preview", true, func(q *request) any {
		row := q.skillCatalog(q.id("catalog"))
		item := q.skillCatalogItem(str(row, "id"), q.r.PathValue("item"))
		if str(item, "error") != "" {
			fail(422, str(item, "error"))
		}
		p, err := inspectSkillPackage(must(base64.StdEncoding.DecodeString(str(item, "package"))))
		if err != nil {
			fail(422, err.Error())
		}
		result := q.previewSkillPackage(p)
		result["source"] = M{"catalog_id": row["id"], "catalog_name": row["name"], "url": item["source_url"]}
		return result
	})
	s.route("POST /api/v1/admin/skill-catalogs/{catalog}/items/{item}/install", true, func(q *request) any {
		row := q.skillCatalog(q.id("catalog"))
		item := q.skillCatalogItem(str(row, "id"), q.r.PathValue("item"))
		body := q.body()
		if str(item, "error") != "" {
			fail(422, str(item, "error"))
		}
		if str(body, "digest") == "" || str(body, "digest") != str(item, "digest") {
			fail(409, "Редакция каталога изменилась; повторите проверку навыка")
		}
		p, err := inspectSkillPackage(must(base64.StdEncoding.DecodeString(str(item, "package"))))
		if err != nil {
			fail(422, err.Error())
		}
		if p.Digest != str(body, "digest") {
			fail(409, "Контрольная сумма навыка изменилась")
		}
		return q.installSkillPackage(p, str(body, "replace_digest"), M{"catalog_id": row["id"], "url": item["source_url"]})
	})
}
