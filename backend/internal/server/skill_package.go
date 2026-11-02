package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const maxSkillPackageBytes = 32 << 20

var skillNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type skillToolRequirement struct {
	PackageID string `json:"package_id"`
	ToolID    string `json:"tool_id"`
	Optional  bool   `json:"optional,omitempty"`
}
type skillRequirements struct {
	Tools []skillToolRequirement `json:"tools"`
}
type skillPackage struct {
	Name, Description, Instructions, Digest string
	Metadata                                M
	Requirements                            skillRequirements
	Files                                   map[string][]byte
}

func skillPackagePath(name string) bool {
	if !fs.ValidPath(name) || name == "." || len(name) > 512 || strings.ContainsAny(name, "\\\x00:") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
func inspectSkillPackage(raw []byte) (skillPackage, error) {
	p := skillPackage{Files: map[string][]byte{}}
	invalid := fmt.Errorf("Некорректный пакет навыка")
	if len(raw) == 0 || len(raw) > maxSkillPackageBytes {
		return p, invalid
	}
	if bytes.HasPrefix(raw, []byte("PK")) {
		archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return p, invalid
		}
		names := map[string]bool{}
		total := 0
		prefix := ""
		found := false
		for _, file := range archive.File {
			if strings.HasPrefix(file.Name, "__MACOSX/") || path.Base(file.Name) == ".DS_Store" {
				continue
			}
			name := strings.TrimSuffix(file.Name, "/")
			if !skillPackagePath(name) || file.Mode()&fs.ModeSymlink != 0 {
				return p, invalid
			}
			if file.FileInfo().IsDir() {
				continue
			}
			if file.Mode().Perm()&0111 != 0 {
				return p, fmt.Errorf("Исполняемые ресурсы навыка запрещены: %s", name)
			}
			if !file.Mode().IsRegular() || names[strings.ToLower(name)] || len(p.Files) >= 128 || file.UncompressedSize64 > 16<<20 {
				return p, invalid
			}
			total += int(file.UncompressedSize64)
			if total > maxSkillPackageBytes {
				return p, invalid
			}
			r, err := file.Open()
			if err != nil {
				return p, invalid
			}
			data, err := io.ReadAll(io.LimitReader(r, (16<<20)+1))
			r.Close()
			if err != nil || len(data) > 16<<20 || uint64(len(data)) != file.UncompressedSize64 {
				return p, invalid
			}
			names[strings.ToLower(name)] = true
			p.Files[name] = data
			if path.Base(name) == "SKILL.md" {
				if found {
					return p, fmt.Errorf("Пакет должен содержать один SKILL.md")
				}
				found = true
				prefix = strings.TrimSuffix(name, "SKILL.md")
			}
		}
		if !found {
			return p, fmt.Errorf("В пакете отсутствует SKILL.md")
		}
		if prefix != "" {
			files := map[string][]byte{}
			for name, data := range p.Files {
				if !strings.HasPrefix(name, prefix) {
					return p, invalid
				}
				files[strings.TrimPrefix(name, prefix)] = data
			}
			p.Files = files
		}
	} else {
		p.Files["SKILL.md"] = raw
	}
	markdown := p.Files["SKILL.md"]
	if len(markdown) > 32<<10 || !utf8.Valid(markdown) {
		return p, fmt.Errorf("SKILL.md должен быть UTF-8 и не превышать 32 КиБ")
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(markdown), "\ufeff"), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return p, fmt.Errorf("В SKILL.md нужен YAML-заголовок с name и description")
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return p, invalid
	}
	end += 4
	var metadata M
	if yaml.Unmarshal([]byte(text[4:end]), &metadata) != nil {
		return p, invalid
	}
	p.Name = str(metadata, "name")
	p.Description = str(metadata, "description")
	p.Instructions = strings.TrimSpace(text[end+5:])
	p.Metadata = metadata
	if len(p.Name) > 64 || !skillNamePattern.MatchString(p.Name) || len([]rune(p.Description)) < 1 || len([]rune(p.Description)) > 1024 || p.Instructions == "" || len(p.Instructions) > 24<<10 {
		return p, fmt.Errorf("Проверьте name, description и размер инструкций навыка")
	}
	// YAML metadata is data only. Normalize it to the JSON-safe API contract.
	encoded, err := json.Marshal(metadata)
	if err != nil || len(encoded) > 16<<10 {
		return p, invalid
	}
	if json.Unmarshal(encoded, &p.Metadata) != nil {
		return p, invalid
	}
	if config, ok := p.Files["secretary.json"]; ok {
		decoder := json.NewDecoder(bytes.NewReader(config))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&p.Requirements) != nil || len(p.Requirements.Tools) > 32 {
			return p, fmt.Errorf("Некорректная декларация инструментов secretary.json")
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			return p, invalid
		}
		for _, tool := range p.Requirements.Tools {
			if !pluginMetricName.MatchString(tool.PackageID) || !pluginMetricName.MatchString(tool.ToolID) {
				return p, invalid
			}
		}
	}
	if err := validateSkillResources(p.Files); err != nil {
		return p, err
	}
	names := make([]string, 0, len(p.Files))
	for name := range p.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		fmt.Fprintf(h, "%s\x00%x\n", name, sha256.Sum256(p.Files[name]))
	}
	p.Digest = fmt.Sprintf("%x", h.Sum(nil))
	return p, nil
}
