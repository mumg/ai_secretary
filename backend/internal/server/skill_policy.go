package server

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strings"
)

var skillScriptExtension = regexp.MustCompile(`(?i)\.(py|pyw|pyc|pyo|ipynb|sh|bash|zsh|fish|ps1|psm1|bat|cmd|js|mjs|cjs|jsx|ts|tsx|vbs|vbe|wsf|lua|rb|pl|php|r|go|java|class|jar|exe|dll|so|dylib|wasm|zip|tar|gz|bz2|xz|7z|rar)(\.|$)`)
var skillRenamedScript = regexp.MustCompile(`(?m)^\s*(?:import (?:os|sys|subprocess|socket|pathlib)\b|from [\w.]+ import |def \w+\(|function \w+\s*\()`)
var skillRuntimeRequirement = regexp.MustCompile(`(?i)\b(python\d*|bash|powershell|node(?:\.js)?|npm|pip\d*|uv|shell|terminal|exec|subprocess|docker)\b`)
var skillRuntimeCommand = regexp.MustCompile("(?im)(?:^|[\\n`])\\s*(?:python[0-9.]*|pip[0-9]*|bash|pwsh|powershell|node|npm|npx|uv|curl|wget)\\s+\\S+")

func validateSkillResources(files map[string][]byte) error {
	allowed := map[string]bool{}
	for _, ext := range strings.Fields(".md .txt .rst .json .yaml .yml .toml .ini .xml .csv .tsv .svg .png .jpg .jpeg .gif .webp .pdf .ttf .otf .woff .woff2") {
		allowed[ext] = true
	}
	for name, data := range files {
		lower := strings.ToLower(name)
		ext := strings.ToLower(path.Ext(name))
		plainNotice := ext == "" && strings.Contains(" license licence notice copying authors ", " "+path.Base(lower)+" ")
		if skillScriptExtension.MatchString(lower) || strings.Contains("/"+lower+"/", "/scripts/") || !allowed[ext] && !plainNotice {
			return fmt.Errorf("Навык содержит запрещённый скрипт, архив или неподдерживаемый ресурс: %s", name)
		}
		prefix := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
		if bytes.HasPrefix(prefix, []byte("#!")) || nativePluginFile(name, data[:min(4, len(data))]) || bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("\x00asm")) {
			return fmt.Errorf("Исполняемые файлы и вложенные архивы запрещены: %s", name)
		}
		formats := map[string][][]byte{".png": {[]byte("\x89PNG")}, ".jpg": {{0xff, 0xd8, 0xff}}, ".jpeg": {{0xff, 0xd8, 0xff}}, ".gif": {[]byte("GIF8")}, ".pdf": {[]byte("%PDF-")}, ".ttf": {{0, 1, 0, 0}, []byte("ttcf")}, ".otf": {[]byte("OTTO")}, ".woff": {[]byte("wOFF")}, ".woff2": {[]byte("wOF2")}, ".webp": {[]byte("RIFF")}}
		if signatures := formats[ext]; len(signatures) > 0 {
			valid := false
			for _, signature := range signatures {
				valid = valid || bytes.HasPrefix(data, signature)
			}
			if !valid {
				return fmt.Errorf("Содержимое ресурса не соответствует формату данных: %s", name)
			}
		}
		if (ext == ".txt" || ext == ".rst" || plainNotice) && skillRenamedScript.Match(data) {
			return fmt.Errorf("Ресурс содержит скрипт вместо данных: %s", name)
		}
		if ext == ".svg" && regexp.MustCompile(`(?i)<script\b|\bon\w+\s*=|javascript:`).Match(data) {
			return fmt.Errorf("Скрипты в SVG запрещены: %s", name)
		}
		if ext == ".pdf" && (bytes.Contains(data, []byte("/JavaScript")) || bytes.Contains(data, []byte("/Launch"))) {
			return fmt.Errorf("Активное содержимое PDF запрещено: %s", name)
		}
	}
	return nil
}

func (q *request) skillCompatibility(p skillPackage) M {
	issues, warnings := []string{}, []string{}
	if skillRuntimeCommand.MatchString(p.Instructions) {
		issues = append(issues, "Инструкция требует выполнения команд; нужна адаптация к инструментам приложения")
	}
	if err := validateSkillResources(p.Files); err != nil {
		issues = append(issues, err.Error())
	}
	for _, field := range []string{"compatibility", "allowed-tools", "requires", "dependencies"} {
		value := p.Metadata[field]
		if value == nil || value == "" {
			continue
		}
		if skillRuntimeRequirement.Match(workflowJSON(value)) {
			issues = append(issues, "Навык требует недоступный исполнитель команд: "+field)
		} else {
			issues = append(issues, "Требование совместимости нуждается в адаптации для приложения: "+field)
		}
	}
	dependencies := q.skillDependencies(workflowMap(p.Requirements))
	if !boolean(dependencies, "available") {
		warnings = append(warnings, "Для выполнения нужны отсутствующие инструменты плагинов")
	}
	return M{"installable": len(issues) == 0, "ready": len(issues) == 0 && boolean(dependencies, "available"), "issues": issues, "warnings": warnings}
}
