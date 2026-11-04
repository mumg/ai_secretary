package server

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

var skillCatalogGitHubShorthand = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*/?$`)

func normalizeSkillCatalogAddress(address string) string {
	address = strings.TrimSpace(address)
	if skillCatalogGitHubShorthand.MatchString(address) {
		return "https://github.com/" + strings.TrimSuffix(address, "/")
	}
	return address
}

// Repository URLs outside GitHub use a configured source. Explicit data URLs
// remain available for standalone JSON indexes, ZIP collections and SKILL.md.
func skillCatalogRequiresProvider(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "github.com" || host == "api.github.com" || host == "raw.githubusercontent.com" || host == "codeload.github.com" {
		return false
	}
	if strings.Contains(host, "gitlab") || u.Query().Get("provider") == "gitlab" || strings.Contains(u.Path, "/-/") {
		return true
	}
	ext := strings.ToLower(path.Ext(strings.TrimRight(u.Path, "/")))
	if ext == ".zip" || ext == ".json" || ext == ".md" {
		return false
	}
	return len(strings.Split(strings.Trim(u.Path, "/"), "/")) >= 2
}

func (q *request) skillCatalogAccess(body, previous M) (any, string) {
	if str(body, "access_token") != "" {
		fail(422, "PAT каталога не требуется; доступ к GitLab настраивается в источнике плагина")
	}
	if id := str(body, "plugin_id"); id != "" {
		q.repositoryProvider(id)
		return id, ""
	}
	if !boolean(body, "direct") {
		if providers := q.matchingRepositoryProviders(str(body, "url")); len(providers) > 0 {
			for _, provider := range providers {
				if provider["id"] == previous["plugin_id"] {
					return provider["id"], ""
				}
			}
			return providers[0]["id"], ""
		}
		if str(previous, "provider") == "plugin" && str(previous, "url") == str(body, "url") {
			fail(422, "Настроенное подключение репозитория недоступно; восстановите источник")
		}
	}
	if skillCatalogRequiresProvider(str(body, "url")) {
		fail(422, "Для GitLab подключите источник плагина с доступом к репозиторию; PAT используется из источника")
	}
	return nil, ""
}
