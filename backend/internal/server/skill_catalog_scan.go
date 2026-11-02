package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

type skillCatalogEntry struct {
	Key, Name, Description, SourceURL, Digest, Error string
	Metadata                                         M
	Requirements                                     skillRequirements
	Raw                                              []byte
}

func skillCatalogURL(address string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || len(address) > 2048 {
		return nil, fmt.Errorf("Укажите HTTP(S) URL каталога без логина и фрагмента")
	}
	return u, nil
}

func skillCatalogClient(mode string, proxy gatewaylink.ProxySettings) (*http.Client, error) {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	var transport *http.Transport
	var err error
	switch mode {
	case "", "system":
		transport = base
	case "direct":
		transport, err = gatewaylink.ExplicitProxyTransport(base, gatewaylink.ProxySettings{})
	case "custom":
		if proxy.URL == "" {
			return nil, fmt.Errorf("Укажите адрес прокси")
		}
		transport, err = gatewaylink.ExplicitProxyTransport(base, proxy)
	default:
		return nil, fmt.Errorf("Неизвестный режим прокси")
	}
	if err != nil {
		return nil, fmt.Errorf("Некорректные настройки прокси")
	}
	return &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, previous []*http.Request) error {
		if len(previous) >= 5 {
			return fmt.Errorf("Слишком много перенаправлений каталога")
		}
		if _, err := skillCatalogURL(req.URL.String()); err != nil {
			return err
		}
		if previous[len(previous)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("Перенаправление HTTPS в HTTP запрещено")
		}
		return nil
	}}, nil
}

func fetchSkillCatalog(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, string, error) {
	if _, err := skillCatalogURL(address); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, "", fmt.Errorf("Некорректный URL ресурса каталога")
	}
	req.Header.Set("User-Agent", "AI-Secretary-Skill-Catalog")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("Не удалось загрузить каталог или ресурс; проверьте URL, соединение и прокси")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("Сервер каталога вернул HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return nil, "", fmt.Errorf("Ресурс каталога превышает допустимый размер")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, "", fmt.Errorf("Ресурс каталога повреждён или превышает допустимый размер")
	}
	return data, resp.Request.URL.String(), nil
}

// Repository archives are snapshots, not clones; only skill subtrees become
// candidates. The archive's wrapper directory is excluded from item identities.
func skillCatalogDownloadURL(address string) (download, subtree string, err error) {
	u, err := skillCatalogURL(address)
	if err != nil {
		return "", "", err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	ref := u.Query().Get("ref")
	if ref == "" {
		ref = "HEAD"
	}
	subtree = strings.Trim(u.Query().Get("path"), "/")
	if u.Hostname() == "github.com" && len(parts) >= 2 && (len(parts) == 2 || len(parts) >= 4 && parts[2] == "tree") {
		if len(parts) >= 4 {
			ref = parts[3]
			subtree = strings.Join(parts[4:], "/")
		}
		return "https://api.github.com/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(strings.TrimSuffix(parts[1], ".git")) + "/zipball/" + url.PathEscape(ref), subtree, nil
	}
	project := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	if at := strings.Index(project, "/-/tree/"); at >= 0 {
		tail := strings.Split(project[at+8:], "/")
		project = project[:at]
		ref = tail[0]
		subtree = strings.Join(tail[1:], "/")
	} else if u.Hostname() != "gitlab.com" && u.Query().Get("provider") != "gitlab" {
		return address, "", nil
	}
	if strings.Contains(project, "/-/") || strings.HasSuffix(u.Path, ".zip") {
		return address, "", nil
	}
	if len(strings.Split(project, "/")) < 2 {
		return "", "", fmt.Errorf("Укажите URL проекта GitLab")
	}
	query := url.Values{"sha": {ref}}
	return u.Scheme + "://" + u.Host + "/api/v4/projects/" + url.PathEscape(project) + "/repository/archive.zip?" + query.Encode(), subtree, nil
}

func catalogEntry(raw []byte, source, fallback string) skillCatalogEntry {
	p, err := inspectSkillPackage(raw)
	key := sha256.Sum256([]byte(fallback))
	e := skillCatalogEntry{Key: hex.EncodeToString(key[:20]), Name: p.Name, Description: p.Description, SourceURL: source, Digest: p.Digest, Metadata: p.Metadata, Requirements: p.Requirements}
	if e.Name == "" {
		e.Name = fallback
	}
	if e.Metadata == nil {
		e.Metadata = M{}
	}
	if err != nil {
		e.Error = err.Error()
	} else {
		e.Raw = raw
	}
	return e
}

func skillCatalogArchive(raw []byte, source, subtree string) ([]skillCatalogEntry, error) {
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(archive.File) > 10000 {
		return nil, fmt.Errorf("Некорректный или слишком большой архив каталога")
	}
	roots := []string{}
	wrapper := ""
	if len(archive.File) > 0 {
		if at := strings.Index(archive.File[0].Name, "/"); at >= 0 {
			wrapper = archive.File[0].Name[:at+1]
		}
	}
	var unpacked uint64
	for _, file := range archive.File {
		if !strings.HasPrefix(file.Name, wrapper) {
			wrapper = ""
		}
		if file.UncompressedSize64 > 128<<20 {
			return nil, fmt.Errorf("Ресурс каталога превышает 128 МиБ")
		}
		unpacked += file.UncompressedSize64
		if unpacked > 128<<20 {
			return nil, fmt.Errorf("Распакованный каталог превышает 128 МиБ")
		}
		if path.Base(file.Name) == "SKILL.md" {
			roots = append(roots, strings.TrimSuffix(file.Name, "SKILL.md"))
		}
	}
	sort.Strings(roots)
	if len(roots) == 0 {
		return nil, fmt.Errorf("В каталоге не найден SKILL.md")
	}
	entries := []skillCatalogEntry{}
	total := 0
	for _, root := range roots {
		relative := strings.Trim(strings.TrimPrefix(root, wrapper), "/")
		if subtree != "" && relative != subtree && !strings.HasPrefix(relative, subtree+"/") {
			continue
		}
		if len(entries) >= 128 {
			return nil, fmt.Errorf("В одном каталоге поддерживается до 128 навыков; подключите нужную папку")
		}
		var packed bytes.Buffer
		writer := zip.NewWriter(&packed)
		problem := ""
		count, size := 0, 0
		for _, file := range archive.File {
			if !strings.HasPrefix(file.Name, root) || file.FileInfo().IsDir() {
				continue
			}
			name := strings.TrimPrefix(file.Name, root)
			count++
			size += int(file.UncompressedSize64)
			if !skillPackagePath(name) || file.Mode()&fs.ModeSymlink != 0 || file.Mode().Perm()&0111 != 0 || !file.Mode().IsRegular() {
				problem = "Пакет содержит запрещённый путь, ссылку или исполняемый файл: " + name
				break
			}
			if count > 128 || size > maxSkillPackageBytes || file.UncompressedSize64 > 16<<20 {
				problem = "Навык превышает ограничения ресурсов"
				break
			}
			reader, openErr := file.Open()
			if openErr != nil {
				problem = "Повреждённый ресурс навыка"
				break
			}
			data, readErr := io.ReadAll(io.LimitReader(reader, (16<<20)+1))
			reader.Close()
			if readErr != nil || uint64(len(data)) != file.UncompressedSize64 {
				problem = "Повреждённый ресурс навыка"
				break
			}
			member, createErr := writer.Create(name)
			if createErr != nil {
				problem = "Некорректный ресурс навыка"
				break
			}
			if _, writeErr := member.Write(data); writeErr != nil {
				problem = "Некорректный ресурс навыка"
				break
			}
		}
		if closeErr := writer.Close(); closeErr != nil {
			problem = "Некорректный архив навыка"
		}
		e := catalogEntry(packed.Bytes(), source, relative)
		if problem != "" {
			e.Error = problem
			e.Raw = nil
		}
		total += len(e.Raw)
		if total > 64<<20 {
			return nil, fmt.Errorf("Проверенные пакеты каталога превышают 64 МиБ")
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("В выбранной папке не найдены навыки")
	}
	return entries, nil
}

func scanSkillCatalog(ctx context.Context, client *http.Client, address string) ([]skillCatalogEntry, error) {
	download, subtree, err := skillCatalogDownloadURL(address)
	if err != nil {
		return nil, err
	}
	data, final, err := fetchSkillCatalog(ctx, client, download, 64<<20)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, []byte("PK")) {
		return skillCatalogArchive(data, final, subtree)
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("---")) {
		return []skillCatalogEntry{catalogEntry(data, final, final)}, nil
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		base, _ := url.Parse(final)
		base.Path = strings.TrimRight(base.Path, "/") + "/skills.json"
		base.RawQuery = ""
		data, final, err = fetchSkillCatalog(ctx, client, base.String(), 1<<20)
		if err != nil {
			return nil, fmt.Errorf("Укажите URL JSON-индекса, ZIP-коллекции или репозитория GitHub/GitLab")
		}
	}
	var index struct {
		Version int `json:"version"`
		Skills  []struct {
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"skills"`
	}
	if len(data) > 1<<20 || json.Unmarshal(data, &index) != nil || index.Version != 1 || len(index.Skills) == 0 || len(index.Skills) > 128 {
		return nil, fmt.Errorf("Нужен JSON-индекс версии 1 с массивом skills (от 1 до 128 URL пакетов)")
	}
	base, _ := url.Parse(final)
	entries := []skillCatalogEntry{}
	seen := map[string]bool{}
	total := 0
	for _, item := range index.Skills {
		u, parseErr := url.Parse(item.URL)
		if parseErr != nil || item.URL == "" {
			return nil, fmt.Errorf("Некорректная ссылка в индексе каталога")
		}
		source := base.ResolveReference(u).String()
		if seen[source] {
			return nil, fmt.Errorf("Индекс содержит повторяющийся URL")
		}
		seen[source] = true
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Истекло время сканирования каталога")
		}
		raw, _, loadErr := fetchSkillCatalog(ctx, client, source, maxSkillPackageBytes)
		e := catalogEntry(raw, source, source)
		if loadErr != nil {
			e.Error = loadErr.Error()
			e.Raw = nil
		}
		if item.SHA256 != "" {
			sum := sha256.Sum256(raw)
			if !strings.EqualFold(item.SHA256, hex.EncodeToString(sum[:])) {
				e.Error = "Контрольная сумма пакета не совпала с индексом"
				e.Raw = nil
			}
		}
		total += len(e.Raw)
		if total > 64<<20 {
			return nil, fmt.Errorf("Проверенные пакеты каталога превышают 64 МиБ")
		}
		entries = append(entries, e)
	}
	return entries, nil
}
