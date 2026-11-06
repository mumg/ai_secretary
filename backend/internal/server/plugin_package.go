package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"net"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const maxPluginPackage = 32 << 20

var pluginVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var pluginCallbackScheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)

type pluginManifest struct {
	Editors                    []pluginEditor             `json:"editors,omitempty"`
	FileTransport              string                     `json:"file_transport,omitempty"`
	WorkspaceFiles             bool                       `json:"workspace_files,omitempty"`
	Tools                      []pluginTool               `json:"tools,omitempty"`
	FileReaders                []pluginFileReader         `json:"file_readers,omitempty"`
	AddressBook                *pluginAddressBook         `json:"address_book,omitempty"`
	Diagnostics                *pluginDiagnostics         `json:"diagnostics,omitempty"`
	SourceMode                 string                     `json:"source_mode,omitempty"`
	ConnectionCheck            string                     `json:"connection_check,omitempty"`
	Kind                       string                     `json:"kind,omitempty"`
	StatusMetrics              []sourceMetricDefinition   `json:"status_metrics,omitzero"`
	ID                         string                     `json:"id"`
	Label                      string                     `json:"label"`
	Version                    string                     `json:"version"`
	APIVersion                 string                     `json:"api_version"`
	Permissions                []string                   `json:"permissions"`
	Runtime                    string                     `json:"runtime"`
	Entrypoint                 string                     `json:"entrypoint"`
	RuntimeFiles               []string                   `json:"runtime_files,omitempty"`
	AdoptSourceID              string                     `json:"adopt_source_id,omitempty"`
	AuthFlows                  []pluginAuthFlow           `json:"auth_flows,omitempty"`
	SettingsFields             []pluginSettingsField      `json:"settings_fields,omitempty"`
	ConfigurationSteps         []pluginConfigurationStep  `json:"configuration_steps,omitempty"`
	ResourceRules              []pluginResourceRule       `json:"resource_rules,omitempty"`
	SHA256                     map[string]string          `json:"sha256"`
	Icon                       string                     `json:"icon,omitempty"`
	SourceCapabilities         []pluginSourceCapability   `json:"source_capabilities,omitempty"`
	DeleteImportedDataOnDelete bool                       `json:"delete_imported_data_on_delete,omitempty"`
	AnalysisTypes              []pluginAnalysisType       `json:"analysis_types,omitempty"`
	WorkflowComponents         []workflowPluginComponent  `json:"workflow_components,omitempty"`
	WorkflowDefinitions        []pluginWorkflowDefinition `json:"workflow_definitions,omitempty"`
}

type pluginWorkflowDefinition struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Graph       workflowGraph `json:"graph"`
}

type workflowPluginComponent struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description,omitempty"`
	LLMInstructions  string   `json:"llm_instructions"`
	Category         string   `json:"category,omitempty"`
	Version          int      `json:"version"`
	Icon             string   `json:"icon"`
	Outputs          []string `json:"outputs"`
	ParametersSchema M        `json:"parameters_schema"`
	ContextSchema    M        `json:"context_schema,omitempty"`
	Reads            []string `json:"reads,omitempty"`
	Writes           []string `json:"writes,omitempty"`
	Capabilities     []string `json:"capabilities,omitempty"`
	SideEffects      bool     `json:"side_effects,omitempty"`
	SimulationSafe   bool     `json:"simulation_safe,omitempty"`
	Idempotent       bool     `json:"idempotent,omitempty"`
}

type pluginSourceCapability struct {
	Tools                      []pluginTool              `json:"tools,omitempty"`
	FileReaders                []pluginFileReader        `json:"file_readers,omitempty"`
	AddressBook                *pluginAddressBook        `json:"address_book,omitempty"`
	Diagnostics                *pluginDiagnostics        `json:"diagnostics,omitempty"`
	WorkflowComponents         []workflowPluginComponent `json:"workflow_components,omitempty"`
	DirectConnection           bool                      `json:"direct_connection,omitempty"`
	SourceMode                 string                    `json:"source_mode,omitempty"`
	ConnectionCheck            string                    `json:"connection_check,omitempty"`
	AdapterType                string                    `json:"adapter_type,omitempty"`
	StatusMetrics              []sourceMetricDefinition  `json:"status_metrics,omitzero"`
	ID                         string                    `json:"id"`
	Label                      string                    `json:"label"`
	Permissions                []string                  `json:"permissions"`
	SettingsFields             []pluginSettingsField     `json:"settings_fields,omitempty"`
	AuthFlows                  []pluginAuthFlow          `json:"auth_flows,omitempty"`
	ConfigurationSteps         []pluginConfigurationStep `json:"configuration_steps,omitempty"`
	ResourceRules              []pluginResourceRule      `json:"resource_rules,omitempty"`
	Icon                       string                    `json:"icon,omitempty"`
	DeleteImportedDataOnDelete bool                      `json:"delete_imported_data_on_delete,omitempty"`
}

type pluginResourceRule struct {
	URLSetting string   `json:"url_setting"`
	Pattern    string   `json:"pattern"`
	Type       string   `json:"type"`
	Operations []string `json:"operations"`
}

func validPluginResourceRule(rule pluginResourceRule) bool {
	if rule.Type != "task" && rule.Type != "document" || len(rule.Operations) < 2 || len(rule.Operations) > 3 {
		return false
	}
	if !sourceID.MatchString(rule.URLSetting) || len(rule.Pattern) == 0 || len(rule.Pattern) > 512 ||
		strings.Contains(rule.Pattern, "https://") {
		return false
	}
	if _, err := regexp.Compile(rule.Pattern); err != nil {
		return false
	}
	seen := map[string]bool{}
	for _, operation := range rule.Operations {
		if operation != "availability" && operation != "get" && operation != "search" || seen[operation] {
			return false
		}
		seen[operation] = true
	}
	return seen["availability"] && seen["get"]
}

func validPluginIcon(name string, files map[string]*zip.File) bool {
	if name == "" {
		return true
	}
	file := files[name]
	if file == nil || !strings.HasSuffix(strings.ToLower(name), ".png") || file.UncompressedSize64 > 512<<10 {
		return false
	}
	reader, err := file.Open()
	if err != nil {
		return false
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, (512<<10)+1))
	if err != nil || len(content) > 512<<10 {
		return false
	}
	config, err := png.DecodeConfig(bytes.NewReader(content))
	if err != nil || config.Width < 16 || config.Height < 16 || config.Width > 1024 || config.Height > 1024 {
		return false
	}
	_, err = png.Decode(bytes.NewReader(content))
	return err == nil
}

type pluginAuthFlow struct {
	When                  *pluginSettingCondition `json:"when,omitempty"`
	ID                    string                  `json:"id"`
	Label                 string                  `json:"label"`
	StartURL              string                  `json:"start_url"`
	StartURLSetting       string                  `json:"start_url_setting,omitempty"`
	VerifyPath            string                  `json:"verify_path,omitempty"`
	Capture               pluginAuthCapture       `json:"capture"`
	Verification          pluginAuthVerify        `json:"verification"`
	CredentialField       string                  `json:"credential_field"`
	PATIssuedField        string                  `json:"pat_issued_field,omitempty"`
	PATIDField            string                  `json:"pat_id_field,omitempty"`
	CookieField           string                  `json:"cookie_field,omitempty"`
	ValuePrefix           string                  `json:"value_prefix,omitempty"`
	StartURLCallbackParam string                  `json:"start_url_callback_param,omitempty"`
	ExchangePath          string                  `json:"exchange_path,omitempty"`
	Handler               string                  `json:"handler,omitempty"`
	IdentityLabel         string                  `json:"identity_label,omitempty"`
	ExtraCredentialFields []string                `json:"extra_credential_fields,omitempty"`
}

type pluginAuthCapture struct {
	Kind        string `json:"kind"`
	Origin      string `json:"origin"`
	StorageKey  string `json:"storage_key,omitempty"`
	TokenField  string `json:"token_field,omitempty"`
	CallbackURL string `json:"callback_url,omitempty"`
	Parameter   string `json:"parameter,omitempty"`
}

type pluginAuthVerify struct {
	URL      string `json:"url,omitempty"`
	JSONPath string `json:"json_path,omitempty"`
	Equals   string `json:"equals,omitempty"`
}

func pluginHTTPS(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	return u, err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		strings.Contains(u.Hostname(), ".") && net.ParseIP(u.Hostname()) == nil &&
		u.User == nil && u.Fragment == ""
}

func validPluginAuthFlow(flow pluginAuthFlow, fields map[string]pluginSettingsField) bool {
	if flow.ExchangePath != "" || flow.StartURLCallbackParam != "" {
		if flow.Capture.Kind != "response_location_query" ||
			flow.ExchangePath != "/api/v1/admin/plugin-auth/{plugin}/exchange" ||
			!regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,127}$`).MatchString(flow.StartURLCallbackParam) ||
			flow.Verification.URL != "" || flow.ValuePrefix != "" || flow.CookieField != "" {
			return false
		}
	}
	if flow.Handler != "" {
		if flow.ExchangePath == "" || len(flow.IdentityLabel) == 0 || len(flow.IdentityLabel) > 100 ||
			len(flow.ExtraCredentialFields) > 4 || flow.Handler != path.Clean(flow.Handler) ||
			strings.HasPrefix(flow.Handler, "/") || strings.HasPrefix(flow.Handler, "../") ||
			!strings.HasSuffix(flow.Handler, ".mjs") {
			return false
		}
		seenExtras := map[string]bool{}
		for _, name := range flow.ExtraCredentialFields {
			field := fields[name]
			if name == flow.CredentialField || seenExtras[name] || !field.Secret || !field.Hidden {
				return false
			}
			seenExtras[name] = true
		}
	} else if flow.IdentityLabel != "" || len(flow.ExtraCredentialFields) > 0 {
		return false
	}
	if flow.Capture.Kind == "browser_cookie" || flow.Capture.Kind == "browser_pat" {
		field := fields[flow.StartURLSetting]
		credential := fields[flow.CredentialField]
		patFields := flow.PATIssuedField == "" && flow.PATIDField == ""
		if flow.Capture.Kind == "browser_pat" {
			issued := fields[flow.PATIssuedField]
			id := fields[flow.PATIDField]
			patFields = issued.ID != "" && issued.Hidden && id.ID != "" && id.Hidden &&
				flow.PATIssuedField != flow.PATIDField && flow.PATIssuedField != flow.CredentialField &&
				flow.PATIDField != flow.CredentialField
		}
		return flow.StartURL == "" && flow.Capture.Origin == "" &&
			patFields &&
			flow.Capture.StorageKey == "" && flow.Capture.TokenField == "" &&
			flow.Capture.CallbackURL == "" && flow.Capture.Parameter == "" &&
			flow.Verification.URL == "" && flow.Verification.JSONPath == "" &&
			flow.Verification.Equals == "" && flow.CookieField == "" &&
			flow.ValuePrefix == "" && field.ID != "" && !field.Secret &&
			credential.Secret && credential.Hidden &&
			strings.HasPrefix(flow.VerifyPath, "/") && !strings.HasPrefix(flow.VerifyPath, "//") &&
			!strings.ContainsAny(flow.VerifyPath, "?#\\") && len(flow.VerifyPath) < 256 &&
			sourceID.MatchString(flow.ID) && clean(flow.Label) != ""
	}
	start, ok := pluginHTTPS(flow.StartURL)
	if !ok || len(flow.StartURL) > 2048 || !sourceID.MatchString(flow.ID) ||
		clean(flow.Label) == "" || len([]rune(flow.Label)) > 100 || len(flow.ValuePrefix) > 100 ||
		strings.ContainsFunc(flow.ValuePrefix, func(r rune) bool { return r < 32 || r > 126 }) {
		return false
	}
	origin, ok := pluginHTTPS(flow.Capture.Origin)
	if !ok || origin.String() != origin.Scheme+"://"+origin.Host ||
		start.Hostname() == "" || flow.Capture.Origin == "" {
		return false
	}
	credential := fields[flow.CredentialField]
	if !credential.Secret || !credential.Hidden {
		return false
	}
	if flow.CookieField != "" {
		cookie := fields[flow.CookieField]
		if !cookie.Secret || !cookie.Hidden || flow.CookieField == flow.CredentialField {
			return false
		}
	}
	switch flow.Capture.Kind {
	case "local_storage_token":
		if flow.Capture.StorageKey == "" || len(flow.Capture.StorageKey) > 128 ||
			!sourceID.MatchString(flow.Capture.TokenField) ||
			flow.Capture.CallbackURL != "" || flow.Capture.Parameter != "" {
			return false
		}
	case "redirect_query":
		callback, valid := pluginHTTPS(flow.Capture.CallbackURL)
		if !valid || callback.RawQuery != "" || callback.Scheme+"://"+callback.Host != origin.Scheme+"://"+origin.Host ||
			flow.Capture.Parameter == "" || len(flow.Capture.Parameter) > 128 ||
			flow.Capture.StorageKey != "" || flow.Capture.TokenField != "" {
			return false
		}
	case "response_location_query":
		callback, err := url.Parse(flow.Capture.CallbackURL)
		if err != nil || !pluginCallbackScheme.MatchString(callback.Scheme) ||
			callback.Host == "" || callback.User != nil || callback.RawQuery != "" || callback.Fragment != "" ||
			len(flow.Capture.CallbackURL) > 2048 || flow.Capture.Parameter == "" ||
			len(flow.Capture.Parameter) > 128 || flow.Capture.StorageKey != "" || flow.Capture.TokenField != "" {
			return false
		}
	default:
		return false
	}
	if flow.Verification.URL != "" {
		check, valid := pluginHTTPS(flow.Verification.URL)
		if !valid || check.Scheme+"://"+check.Host != origin.Scheme+"://"+origin.Host || len(flow.Verification.URL) > 2048 ||
			flow.Verification.JSONPath == "" || len(flow.Verification.JSONPath) > 255 ||
			len(flow.Verification.Equals) > 255 {
			return false
		}
	} else if flow.Verification.JSONPath != "" || flow.Verification.Equals != "" {
		return false
	}
	return true
}

type pluginSettingCondition struct {
	Field  string `json:"field"`
	Equals string `json:"equals"`
}
type pluginSettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type pluginConfigurationStep struct {
	ID       string                  `json:"id"`
	Label    string                  `json:"label"`
	Fields   []string                `json:"fields,omitempty"`
	AuthFlow string                  `json:"auth_flow,omitempty"`
	When     *pluginSettingCondition `json:"when,omitempty"`
}

type pluginSettingsField struct {
	ProjectMapping     bool                    `json:"project_mapping,omitempty"`
	Scope              string                  `json:"scope,omitempty"`
	Options            []pluginSettingOption   `json:"options,omitempty"`
	When               *pluginSettingCondition `json:"when,omitempty"`
	ID                 string                  `json:"id"`
	Label              string                  `json:"label"`
	CatalogHandler     string                  `json:"catalog_handler,omitempty"`
	CatalogSearch      bool                    `json:"catalog_search,omitempty"`
	CatalogPlaceholder string                  `json:"catalog_placeholder,omitempty"`
	IntegerMin         int                     `json:"integer_min,omitempty"`
	IntegerMax         int                     `json:"integer_max,omitempty"`
	Secret             bool                    `json:"secret"`
	Required           bool                    `json:"required,omitempty"`
	Multiline          bool                    `json:"multiline,omitempty"`
	Table              bool                    `json:"table,omitempty"`
	Hidden             bool                    `json:"hidden,omitempty"`
}

func nativePluginFile(name string, prefix []byte) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".node", ".dylib", ".dll", ".exe", ".wasm", ".a", ".o"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	if strings.HasSuffix(lower, ".so") || strings.Contains(lower, ".so.") {
		return true
	}
	return bytes.HasPrefix(prefix, []byte("\x7fELF")) || bytes.HasPrefix(prefix, []byte("MZ")) ||
		bytes.HasPrefix(prefix, []byte("\x00asm")) ||
		(len(prefix) >= 4 && (bytes.Equal(prefix[:4], []byte("\xcf\xfa\xed\xfe")) ||
			bytes.Equal(prefix[:4], []byte("\xfe\xed\xfa\xcf")) ||
			bytes.Equal(prefix[:4], []byte("\xca\xfe\xba\xbe")) ||
			bytes.Equal(prefix[:4], []byte("\xbe\xba\xfe\xca"))))
}

// Inspect every archive entry before storing a package. No ZIP member is
// extracted by the API process; future runners must use only verified paths.
func inspectPluginPackage(raw []byte) (pluginManifest, string, error) {
	invalid := errors.New("invalid plugin package")
	var manifest pluginManifest
	if len(raw) == 0 || len(raw) > maxPluginPackage {
		return manifest, "", invalid
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return manifest, "", invalid
	}
	files := map[string]*zip.File{}
	var total uint64
	for _, file := range archive.File {
		name := file.Name
		if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") ||
			path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") ||
			!file.Mode().IsRegular() || file.Mode().Perm()&0111 != 0 || files[name] != nil || len(files) >= 4096 {
			return manifest, "", invalid
		}
		total += file.UncompressedSize64
		if file.UncompressedSize64 > 64<<20 || total > 96<<20 {
			return manifest, "", invalid
		}
		files[name] = file
	}
	entry := files["manifest.json"]
	if entry == nil || entry.UncompressedSize64 > 65536 {
		return manifest, "", invalid
	}
	reader, err := entry.Open()
	if err != nil {
		return manifest, "", invalid
	}
	content, err := io.ReadAll(io.LimitReader(reader, 65537))
	_ = reader.Close()
	if err != nil || len(content) > 65536 {
		return manifest, "", invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&manifest) != nil || decoder.Decode(new(any)) != io.EOF {
		return manifest, "", invalid
	}
	if !sourceID.MatchString(manifest.ID) || len(manifest.ID) > 110 ||
		clean(manifest.Label) == "" || len([]rune(manifest.Label)) > 255 ||
		!pluginVersion.MatchString(manifest.Version) || manifest.APIVersion != "0.1.0" ||
		(manifest.Kind != "" && manifest.Kind != "integration" && manifest.Kind != "workflow" && manifest.Kind != "tools") || manifest.Runtime != "nodejs" || len(manifest.SHA256) != len(files)-1 ||
		len(manifest.Entrypoint) == 0 || files[manifest.Entrypoint] == nil ||
		!(strings.HasSuffix(manifest.Entrypoint, ".js") || strings.HasSuffix(manifest.Entrypoint, ".cjs") ||
			strings.HasSuffix(manifest.Entrypoint, ".mjs")) {
		return manifest, "", invalid
	}
	if manifest.FileTransport != "" && (manifest.FileTransport != "binary" || manifest.Kind != "tools") {
		return manifest, "", invalid
	}
	if manifest.WorkspaceFiles && manifest.FileTransport != "binary" {
		return manifest, "", invalid
	}
	runtimeFiles := map[string]bool{}
	if len(manifest.RuntimeFiles) > 64 {
		return manifest, "", invalid
	}
	for _, name := range manifest.RuntimeFiles {
		// Exact package members only. Node permission paths must not contain
		// wildcards, option separators or Windows drive/stream syntax.
		if len(name) > 512 || strings.ContainsAny(name, "*?,:\\\x00") || files[name] == nil ||
			name == "manifest.json" || runtimeFiles[name] {
			return manifest, "", invalid
		}
		runtimeFiles[name] = true
	}
	if !validPluginEditors(manifest, files) {
		return manifest, "", invalid
	}
	if manifest.FileTransport == "binary" {
		for _, permission := range manifest.Permissions {
			if permission != pluginWorkflowExecute {
				return manifest, "", invalid
			}
		}
	}
	for _, capability := range manifest.SourceCapabilities {
		for _, tool := range capability.Tools {
			if tool.BinaryOutput || tool.PreviewFormat != "" {
				return manifest, "", invalid
			}
		}
	}
	for _, tool := range manifest.Tools {
		if tool.PreviewExportTool != "" {
			found := false
			for _, target := range manifest.Tools {
				if target.ID == tool.PreviewExportTool && target.BinaryOutput {
					found = true
				}
			}
			if !found {
				return manifest, "", invalid
			}
		}
		if (tool.BinaryOutput || tool.PreviewFormat != "") && manifest.FileTransport != "binary" {
			return manifest, "", invalid
		}
	}
	if manifest.Kind == "tools" {
		if len(manifest.Tools) == 0 || len(manifest.SourceCapabilities) > 0 || manifest.SourceMode != "on_demand" || manifest.AdoptSourceID != "" || manifest.ConnectionCheck != "" || len(manifest.AuthFlows) > 0 || len(manifest.SettingsFields) > 0 || len(manifest.ConfigurationSteps) > 0 || len(manifest.ResourceRules) > 0 || manifest.AddressBook != nil || len(manifest.WorkflowDefinitions) > 0 || len(manifest.AnalysisTypes) > 0 {
			return manifest, "", invalid
		}
		for _, permission := range manifest.Permissions {
			if permission != pluginWorkflowExecute && permission != pluginFilesRead && permission != pluginFilesWrite {
				return manifest, "", invalid
			}
		}
	}
	manifest.Label = clean(manifest.Label)
	if !validMetricDefinitions(manifest.StatusMetrics) || !validPluginDiagnostics(manifest.Diagnostics, manifest.ID) {
		return manifest, "", invalid
	}
	seen := map[string]bool{}
	for _, permission := range manifest.Permissions {
		if (permission != pluginFilesRead && permission != pluginFilesWrite && permission != pluginAddressBookSearch && permission != pluginConversationWrite && permission != pluginTaskWrite && permission != pluginMeetingWrite && permission != "auth.interactive" && permission != pluginResourceRead && permission != pluginLLMAnalyze && permission != pluginDocumentExtract && permission != pluginDocumentWrite && permission != pluginWorkflowSubmit && permission != pluginWorkflowExecute) || seen[permission] {
			return manifest, "", invalid
		}
		seen[permission] = true
	}
	if !validPluginAddressBook(manifest.AddressBook, files, seen[pluginAddressBookSearch]) {
		return manifest, "", invalid
	}
	if len(seen) == 0 || manifest.Kind == "workflow" && (!seen[pluginWorkflowExecute] || len(manifest.SourceCapabilities) > 0) {
		return manifest, "", invalid
	}
	if len(manifest.AnalysisTypes) > 64 || len(manifest.AnalysisTypes) > 0 && !seen[pluginLLMAnalyze] {
		return manifest, "", invalid
	}
	if len(manifest.WorkflowDefinitions) > 16 || len(manifest.WorkflowDefinitions) > 0 && (!seen[pluginWorkflowExecute] || manifest.Kind != "workflow") {
		return manifest, "", invalid
	}
	processIDs := map[string]bool{}
	for _, process := range manifest.WorkflowDefinitions {
		if !sourceID.MatchString(process.ID) || len(process.ID) > 64 || processIDs[process.ID] || clean(process.Name) == "" || len([]rune(process.Name)) > 200 || len([]rune(process.Description)) > 2000 || len(process.Graph.Nodes) == 0 || len(process.Graph.Nodes) > 200 || len(workflowJSON(process.Graph)) > 2<<20 {
			return manifest, "", invalid
		}
		processIDs[process.ID] = true
	}
	analysisIDs := map[string]bool{}
	if !validWorkflowComponents(manifest.WorkflowComponents, seen, files) || !validPluginTools(manifest.Tools, manifest.WorkflowComponents, seen, files) || !validPluginFileReaders(manifest.FileReaders, manifest.Tools, seen, manifest.FileTransport == "binary") {
		return manifest, "", invalid
	}
	for _, analysis := range manifest.AnalysisTypes {
		if !pluginMetricName.MatchString(analysis.ID) || analysisIDs[analysis.ID] ||
			clean(analysis.Label) == "" || len([]rune(analysis.Label)) > 255 ||
			len([]rune(analysis.Description)) > 2000 || validateLLMOverrides(M(analysis.DefaultSettings)) != nil {
			return manifest, "", invalid
		}
		analysisIDs[analysis.ID] = true
	}
	if len(manifest.ResourceRules) > 16 || len(manifest.ResourceRules) > 0 && !seen[pluginResourceRead] {
		return manifest, "", invalid
	}
	rulePrefixes := map[string]bool{}
	for _, rule := range manifest.ResourceRules {
		if !validPluginResourceRule(rule) || rulePrefixes[rule.URLSetting] {
			return manifest, "", invalid
		}
		rulePrefixes[rule.URLSetting] = true
	}
	if manifest.AdoptSourceID != "" && (!sourceID.MatchString(manifest.AdoptSourceID) ||
		len(manifest.AdoptSourceID) > 110 || !seen[pluginTaskWrite]) {
		return manifest, "", invalid
	}
	if manifest.SourceMode != "" && manifest.SourceMode != "poll" && manifest.SourceMode != "on_demand" {
		return manifest, "", invalid
	}
	if manifest.ConnectionCheck != "" && (files[manifest.ConnectionCheck] == nil || !strings.HasSuffix(manifest.ConnectionCheck, ".mjs")) {
		return manifest, "", invalid
	}
	if len(manifest.SettingsFields) > 16 {
		return manifest, "", invalid
	}
	fieldIDs := map[string]bool{}
	fieldDefs := map[string]pluginSettingsField{}
	for _, field := range manifest.SettingsFields {
		if !sourceID.MatchString(field.ID) || len(field.ID) > 64 ||
			fieldIDs[field.ID] || clean(field.Label) == "" || len([]rune(field.Label)) > 100 ||
			field.CatalogHandler != "" && (!field.Table && !field.CatalogSearch || files[field.CatalogHandler] == nil || !strings.HasSuffix(field.CatalogHandler, ".mjs")) {
			return manifest, "", invalid
		}
		fieldIDs[field.ID] = true
		fieldDefs[field.ID] = field
	}
	for _, rule := range manifest.ResourceRules {
		if fieldDefs[rule.URLSetting].ID == "" || fieldDefs[rule.URLSetting].Secret {
			return manifest, "", invalid
		}
	}
	if len(manifest.AuthFlows) > 4 || len(manifest.AuthFlows) > 0 && !seen["auth.interactive"] {
		return manifest, "", invalid
	}
	flowIDs := map[string]bool{}
	for _, flow := range manifest.AuthFlows {
		if flowIDs[flow.ID] || !validPluginAuthFlow(flow, fieldDefs) ||
			flow.Handler != "" && files[flow.Handler] == nil {
			return manifest, "", invalid
		}
		flowIDs[flow.ID] = true
	}
	if !validPluginConfiguration(manifest.SettingsFields, manifest.AuthFlows, manifest.ConfigurationSteps) {
		return manifest, "", invalid
	}
	if !validPluginIcon(manifest.Icon, files) || len(manifest.SourceCapabilities) > 16 {
		return manifest, "", invalid
	}
	if len(manifest.SourceCapabilities) > 0 && (manifest.AdoptSourceID != "" ||
		len(manifest.SettingsFields) > 0 || len(manifest.AuthFlows) > 0 || len(manifest.ResourceRules) > 0 || len(manifest.ConfigurationSteps) > 0) {
		return manifest, "", invalid
	}
	capabilityIDs := map[string]bool{}
	for _, capability := range manifest.SourceCapabilities {
		if capability.AdapterType != "" && (!sourceID.MatchString(capability.AdapterType) || len(capability.AdapterType) > 64) {
			return manifest, "", invalid
		}
		if !validMetricDefinitions(capability.StatusMetrics) || !validPluginDiagnostics(capability.Diagnostics, manifest.ID) || !sourceID.MatchString(capability.ID) || len(capability.ID) > 64 || capabilityIDs[capability.ID] ||
			clean(capability.Label) == "" || len([]rune(capability.Label)) > 100 ||
			len(capability.Permissions) == 0 || len(capability.Permissions) > len(manifest.Permissions) ||
			len(capability.SettingsFields) > 16 || len(capability.AuthFlows) > 4 ||
			len(capability.ResourceRules) > 16 || !validPluginIcon(capability.Icon, files) {
			return manifest, "", invalid
		}
		capabilityIDs[capability.ID] = true
		capPermissions := map[string]bool{}
		for _, permission := range capability.Permissions {
			if !seen[permission] || capPermissions[permission] {
				return manifest, "", invalid
			}
			capPermissions[permission] = true
		}
		if !capPermissions[pluginConversationWrite] && !capPermissions[pluginTaskWrite] && !capPermissions[pluginMeetingWrite] && !capPermissions[pluginResourceRead] && !capPermissions[pluginLLMAnalyze] && !capPermissions[pluginDocumentWrite] && !capPermissions[pluginWorkflowExecute] && !capPermissions[pluginAddressBookSearch] ||
			len(capability.AuthFlows) > 0 && !capPermissions["auth.interactive"] ||
			len(capability.ResourceRules) > 0 && !capPermissions[pluginResourceRead] {
			return manifest, "", invalid
		}
		if !validPluginAddressBook(capability.AddressBook, files, capPermissions[pluginAddressBookSearch]) {
			return manifest, "", invalid
		}
		if capability.SourceMode != "" && capability.SourceMode != "poll" && capability.SourceMode != "on_demand" {
			return manifest, "", invalid
		}
		if capability.ConnectionCheck != "" && (files[capability.ConnectionCheck] == nil || !strings.HasSuffix(capability.ConnectionCheck, ".mjs")) {
			return manifest, "", invalid
		}
		if !validWorkflowComponents(capability.WorkflowComponents, capPermissions, files) || !validPluginTools(capability.Tools, capability.WorkflowComponents, capPermissions, files) || !validPluginFileReaders(capability.FileReaders, capability.Tools, capPermissions) {
			return manifest, "", invalid
		}
		capFields := map[string]pluginSettingsField{}
		for _, field := range capability.SettingsFields {
			if !sourceID.MatchString(field.ID) || len(field.ID) > 64 || capFields[field.ID].ID != "" ||
				clean(field.Label) == "" || len([]rune(field.Label)) > 100 ||
				field.CatalogHandler != "" && (!field.Table && !field.CatalogSearch || files[field.CatalogHandler] == nil || !strings.HasSuffix(field.CatalogHandler, ".mjs")) {
				return manifest, "", invalid
			}
			capFields[field.ID] = field
		}
		capFlows := map[string]bool{}
		for _, flow := range capability.AuthFlows {
			if capFlows[flow.ID] || !validPluginAuthFlow(flow, capFields) ||
				flow.Handler != "" && files[flow.Handler] == nil {
				return manifest, "", invalid
			}
			capFlows[flow.ID] = true
		}
		if !validPluginConfiguration(capability.SettingsFields, capability.AuthFlows, capability.ConfigurationSteps) {
			return manifest, "", invalid
		}
		capRules := map[string]bool{}
		for _, rule := range capability.ResourceRules {
			if capRules[rule.URLSetting] || !validPluginResourceRule(rule) ||
				capFields[rule.URLSetting].ID == "" || capFields[rule.URLSetting].Secret {
				return manifest, "", invalid
			}
			capRules[rule.URLSetting] = true
		}
	}
	for name, file := range files {
		if name == "manifest.json" {
			continue
		}
		if file.UncompressedSize64 > 64<<20 || len(manifest.SHA256[name]) != 64 ||
			name == manifest.Entrypoint && file.UncompressedSize64 == 0 {
			return manifest, "", invalid
		}
		reader, err := file.Open()
		if err != nil {
			return manifest, "", invalid
		}
		content, readErr := io.ReadAll(io.LimitReader(reader, (64<<20)+1))
		_ = reader.Close()
		// Declared WebAssembly v1 resources run in Node's existing WASM sandbox.
		// Native libraries/executables remain forbidden, including disguised files.
		wasmResource := runtimeFiles[name] && strings.HasSuffix(name, ".wasm") &&
			bytes.HasPrefix(content, []byte{'\x00', 'a', 's', 'm', 1, 0, 0, 0})
		if readErr != nil || len(content) > 64<<20 || nativePluginFile(name, content[:min(len(content), 4)]) && !wasmResource {
			return manifest, "", invalid
		}
		digest := sha256.Sum256(content)
		if hex.EncodeToString(digest[:]) != manifest.SHA256[name] {
			return manifest, "", invalid
		}
	}
	digest := sha256.Sum256(raw)
	return manifest, hex.EncodeToString(digest[:]), nil
}

func validWorkflowComponents(components []workflowPluginComponent, permissions map[string]bool, files map[string]*zip.File) bool {
	if len(components) > 64 || len(components) > 0 && !permissions[pluginWorkflowExecute] {
		return false
	}
	ids := map[string]bool{}
	for _, c := range components {
		if clean(c.LLMInstructions) == "" || len([]rune(c.LLMInstructions)) > 16000 || strings.ContainsRune(c.LLMInstructions, 0) {
			return false
		}
		if !pluginMetricName.MatchString(c.ID) || ids[c.ID] || clean(c.Name) == "" || len([]rune(c.Name)) > 255 || (c.Version < 1 || c.Version > 1000) || c.Icon == "" || !validPluginIcon(c.Icon, files) || len(c.Outputs) < 1 || len(c.Outputs) > 16 || c.ParametersSchema == nil || c.SideEffects && len(c.Reads) == 0 {
			return false
		}
		if _, err := workflowCompileSchema(c.ParametersSchema); err != nil {
			return false
		}
		if c.ContextSchema != nil {
			if _, err := workflowCompileSchema(c.ContextSchema); err != nil {
				return false
			}
		}
		ids[c.ID] = true
	}
	return true
}
