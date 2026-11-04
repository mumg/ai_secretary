package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

func catalogAPI(t *testing.T, s *Server, method, address string, body any, status int) M {
	t.Helper()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(method, address, bytes.NewReader(workflowJSON(body)))
	s.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("%s %s: got %d want %d: %s", method, address, response.Code, status, response.Body.String())
	}
	if status == 204 {
		return nil
	}
	result := M{}
	check(json.Unmarshal(response.Body.Bytes(), &result))
	return result
}

func TestSkillScriptPolicyAndCompatibility(t *testing.T) {
	for _, name := range []string{"scripts/run.py", "run.SH", "worker.js", "run.py.txt", "data.zip", "program.exe", "runtime.wasm"} {
		if _, err := inspectSkillPackage(skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-safe"), name: []byte("example")})); err == nil {
			t.Errorf("Script accepted: %s", name)
		}
	}
	for _, content := range []string{"#!/usr/bin/python\nprint(1)", "import os\nprint(1)", "\x7fELFexample", "PK\x03\x04example"} {
		if _, err := inspectSkillPackage(skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-safe"), "example.txt": []byte(content)})); err == nil {
			t.Errorf("Renamed executable accepted")
		}
	}
	if _, err := inspectSkillPackage(skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-safe"), "icon.png": []byte("import os\nprint(1)")})); err == nil {
		t.Fatal("Script renamed to image accepted")
	}
	var raw bytes.Buffer
	writer := zip.NewWriter(&raw)
	header := &zip.FileHeader{Name: "SKILL.md", Method: zip.Deflate}
	header.SetMode(0755)
	file := must(writer.CreateHeader(header))
	_, _ = file.Write(skillMarkdown("synthetic-safe"))
	check(writer.Close())
	if _, err := inspectSkillPackage(raw.Bytes()); err == nil {
		t.Fatal("Executable mode accepted")
	}
	s := testServer(t)
	rawScript := skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("blocked-script"), "run.py": []byte("print('example')")})
	installSkill(t, s, rawScript, "?preview=true", 422)
	installSkill(t, s, rawScript, "", 422)
	unsupported := []byte("---\nname: unsupported-runtime\ndescription: Neutral method\nallowed-tools: Bash\n---\nRun a command.\n")
	preview := installSkill(t, s, unsupported, "?preview=true", 200)
	if boolean(obj(preview, "compatibility"), "installable") {
		t.Fatal("Unsupported runtime declared compatible")
	}
	installSkill(t, s, unsupported, "", 422)
}

func TestSkillCatalogJSONProxyAndRepositoryURLs(t *testing.T) {
	raw := skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-proxy")})
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("synthetic:secret")) {
			t.Error("Proxy authentication missing")
		}
		if r.URL.Path == "/skills.json" {
			_, _ = io.WriteString(w, `{"version":1,"skills":[{"url":"skill.zip"}]}`)
		} else {
			_, _ = w.Write(raw)
		}
	}))
	defer proxy.Close()
	client := must(skillCatalogClient("custom", gatewaylink.ProxySettings{URL: proxy.URL, Username: "synthetic", Password: "secret", AuthMode: "basic"}))
	defer client.CloseIdleConnections()
	entries, err := scanSkillCatalog(context.Background(), client, "http://catalog.example.invalid/skills.json")
	if err != nil || len(entries) != 1 || entries[0].Name != "synthetic-proxy" || entries[0].Error != "" || requests.Load() != 2 {
		t.Fatal("Proxy scan failed", err, entries, requests.Load())
	}
	var direct atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1); _, _ = w.Write(raw) }))
	defer origin.Close()
	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	address := closed.URL
	closed.Close()
	failed := must(skillCatalogClient("custom", gatewaylink.ProxySettings{URL: address}))
	defer failed.CloseIdleConnections()
	if _, _, err := fetchSkillCatalog(context.Background(), failed, origin.URL, maxSkillPackageBytes); err == nil || direct.Load() != 0 {
		t.Fatal("Failed proxy was bypassed")
	}
	for address, expected := range map[string]string{"https://github.com/example/skills": "https://api.github.com/repos/example/skills/zipball/HEAD", "https://github.com/example/skills/tree/main/methods": "https://api.github.com/repos/example/skills/zipball/main", "https://gitlab.example/team/skills/-/tree/main/methods": "https://gitlab.example/api/v4/projects/team%2Fskills/repository/archive.zip?sha=main"} {
		got, _, err := skillCatalogDownloadURL(address)
		if err != nil || got != expected {
			t.Errorf("Repository URL: %s %v", got, err)
		}
	}
}

func TestSkillCatalogAddressesAndSourceCredentials(t *testing.T) {
	for input, expected := range map[string]string{
		"example/skills":    "https://github.com/example/skills",
		" example/skills/ ": "https://github.com/example/skills",
		"https://github.com/example/skills/tree/main/methods": "https://github.com/example/skills/tree/main/methods",
	} {
		if actual := normalizeSkillCatalogAddress(input); actual != expected {
			t.Errorf("Address normalization: %q", actual)
		}
	}
	for _, address := range []string{"https://gitlab.com/team/methods", "https://gitlab.example.test/team/methods", "https://code.example.test/team/methods", "https://code.example.test/team/methods.git", "https://code.example.test/team/methods.v1", "https://code.example.test/team/methods/-/tree/main"} {
		if !skillCatalogRequiresProvider(address) {
			t.Errorf("Repository accepted without a source: %s", address)
		}
	}
	for _, address := range []string{"https://github.com/example/skills", "https://catalog.example.test/methods/skills.json", "https://catalog.example.test/methods/skill.zip"} {
		if skillCatalogRequiresProvider(address) {
			t.Errorf("Public catalog unexpectedly requires a source: %s", address)
		}
	}
	s := testServer(t)
	row := catalogAPI(t, s, "POST", "/api/v1/admin/skill-catalogs", M{"name": "Shared methods", "url": "example/skills"}, 201)
	if row["url"] != "https://github.com/example/skills" || boolean(row, "access_token_set") {
		t.Fatal("GitHub shorthand not saved correctly", row)
	}
	catalogAPI(t, s, "POST", "/api/v1/admin/skill-catalogs", M{"name": "Private methods", "url": "https://github.com/example/private-skills", "access_token": "synthetic-token"}, 422)
	for _, direct := range []bool{false, true} {
		catalogAPI(t, s, "POST", "/api/v1/admin/skill-catalogs", M{"name": "GitLab methods", "url": "https://gitlab.example.test/team/skills", "direct": direct}, 422)
	}
	catalogAPI(t, s, "PATCH", "/api/v1/admin/skill-catalogs/"+str(row, "id"), M{"name": "Shared methods", "url": "example/other-skills"}, 200)
}

func TestSkillCatalogLifecycleAndSharedSkillEnvironment(t *testing.T) {
	s := testServer(t)
	var broken atomic.Bool
	var snapshot atomic.Value
	snapshot.Store(skillArchive(t, map[string][]byte{"collection/safe/SKILL.md": skillMarkdown("catalog-style"), "collection/blocked/SKILL.md": skillMarkdown("blocked-style"), "collection/blocked/run.py": []byte("print('example')")}))
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write(snapshot.Load().([]byte))
	}))
	defer origin.Close()
	a := catalogAPI(t, s, "POST", "/api/v1/admin/skill-catalogs", M{"name": "Primary methods", "url": origin.URL + "/primary.zip", "proxy": M{"mode": "direct"}}, 201)
	if a["status"] != "pending" {
		t.Fatal("Catalog did not enqueue automatic scan", a)
	}
	if !s.processSkillCatalog(context.Background()) {
		t.Fatal("Catalog scan did not run")
	}
	pathA := "/api/v1/admin/skill-catalogs/" + str(a, "id")
	items := workflowRecords(catalogAPI(t, s, "GET", pathA+"/items", nil, 200)["items"])
	if len(items) != 2 {
		t.Fatal("Collection discovery", items)
	}
	var safe, blocked M
	for _, item := range items {
		if item["name"] == "catalog-style" {
			safe = item
		} else {
			blocked = item
		}
	}
	if !boolean(obj(safe, "compatibility"), "installable") || boolean(obj(blocked, "compatibility"), "installable") {
		t.Fatal("Compatibility not checked", items)
	}
	blockedPath := pathA + "/items/" + str(blocked, "item_key")
	catalogAPI(t, s, "POST", blockedPath+"/install", M{"digest": blocked["digest"]}, 422)
	itemPath := pathA + "/items/" + str(safe, "item_key")
	preview := catalogAPI(t, s, "POST", itemPath+"/preview", M{}, 200)
	catalogAPI(t, s, "POST", itemPath+"/install", M{"digest": "stale"}, 409)
	installed := catalogAPI(t, s, "POST", itemPath+"/install", M{"digest": preview["digest"]}, 201)
	ragJob(t, s, func(q *request) {
		if q.skillRead("catalog-style")["digest"] != installed["digest"] || len(q.skillSearch("catalog-style", 10)) != 1 {
			t.Fatal("Catalog skill absent from shared AI environment")
		}
	})
	catalogAPI(t, s, "PATCH", "/api/v1/admin/skills/catalog-style", M{"enabled": false}, 200)
	snapshot.Store(skillArchive(t, map[string][]byte{"SKILL.md": append(skillMarkdown("catalog-style"), []byte("Updated neutral method.")...)}))
	b := catalogAPI(t, s, "POST", "/api/v1/admin/skill-catalogs", M{"name": "Other methods", "url": origin.URL + "/other.zip", "proxy": M{"mode": "direct"}}, 201)
	s.processSkillCatalog(context.Background())
	pathB := "/api/v1/admin/skill-catalogs/" + str(b, "id")
	newItem := workflowRecords(catalogAPI(t, s, "GET", pathB+"/items", nil, 200)["items"])[0]
	newPath := pathB + "/items/" + str(newItem, "item_key")
	catalogAPI(t, s, "POST", newPath+"/install", M{"digest": newItem["digest"]}, 409)
	updated := catalogAPI(t, s, "POST", newPath+"/install", M{"digest": newItem["digest"], "replace_digest": installed["digest"]}, 200)
	if boolean(updated, "enabled") {
		t.Fatal("Update reenabled a disabled skill")
	}
	broken.Store(true)
	catalogAPI(t, s, "POST", pathB+"/scan", M{}, 200)
	s.processSkillCatalog(context.Background())
	failed := catalogAPI(t, s, "GET", pathB+"/items", nil, 200)
	if obj(failed, "catalog")["status"] != "error" || len(workflowRecords(failed["items"])) != 1 {
		t.Fatal("Failed rescan discarded the snapshot", failed)
	}
	catalogAPI(t, s, "DELETE", pathB, nil, 204)
	retained := catalogAPI(t, s, "GET", "/api/v1/admin/skills/catalog-style", nil, 200)
	if retained["digest"] != updated["digest"] || retained["origin_catalog_id"] != nil {
		t.Fatal("Deleting catalog removed or corrupted installed skill", retained)
	}
}

func syntheticRepositoryPlugin(t *testing.T, id string) []byte {
	t.Helper()
	tools := []M{}
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/gitlab/repository-tools.json")), &tools))
	files := M{"safe/SKILL.md": string(skillMarkdown("repository-style")), "safe/assets/theme.json": `{"accent":"112233"}`}
	script := `import {createHash} from 'node:crypto';let text='';for await(const chunk of process.stdin)text+=chunk;const input=JSON.parse(text);if(input.settings.api_token==='denied'){process.stdout.write(JSON.stringify({error:'Synthetic repository access denied'}));}else{const a=input.arguments,revision='` + strings.Repeat("a", 40) + `',files=` + string(workflowJSON(files)) + `;let output;if(input.tool==='repository_tree')output={repository:a.repository,revision,entries:[...Object.keys(files).map(path=>({path,kind:'file',executable:false})),{path:'blocked/SKILL.md',kind:'file',executable:false},{path:'blocked/run.py',kind:'file',executable:false}],next_cursor:null};else{if(!files[a.path])throw Error('Forbidden script was fetched');const bytes=Buffer.from(files[a.path]);const offset=a.offset||0,end=Math.min(bytes.length,offset+a.limit);output={repository:a.repository,revision,path:a.path,encoding:a.encoding,offset,total:bytes.length,next_offset:end<bytes.length?end:null,content:bytes.subarray(offset,end).toString('base64'),sha256:createHash('sha256').update(bytes).digest('hex')};}process.stdout.write(JSON.stringify(output));}`
	for _, tool := range tools {
		obj(obj(tool, "input_schema"), "x-repository")["handler"] = "repository.mjs"
	}
	sum := sha256.Sum256([]byte(script))
	manifest := M{"id": id, "label": "Synthetic repository", "version": "1.0.0", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "repository.mjs", "kind": "tools", "source_mode": "on_demand", "permissions": []string{pluginWorkflowExecute}, "tools": tools, "sha256": M{"repository.mjs": hex.EncodeToString(sum[:])}}
	return skillArchive(t, map[string][]byte{"manifest.json": workflowJSON(manifest), "repository.mjs": []byte(script)})
}

func TestSkillCatalogAutomaticallyUsesRepositoryToolsAndExistingCredentials(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	for _, provider := range []struct{ id, token string }{{"aaa_repository", "denied"}, {"bbb_repository", "allowed"}} {
		uploadSourcePluginPackage(t, s, syntheticRepositoryPlugin(t, provider.id), 201)
		check(writePluginConfig(s.pluginSettingsPath(provider.id), map[string]string{"base_url": "https://gitlab.example.test", "api_token": provider.token}))
	}
	catalog := catalogAPI(t, s, "POST", "/api/v1/admin/skill-catalogs", M{"name": "Repository methods", "url": "https://gitlab.example.test/team/skills", "proxy": M{"mode": "direct"}}, 201)
	if catalog["provider"] != "plugin" || catalog["plugin_id"] != "aaa_repository" {
		t.Fatal("Existing source not selected automatically", catalog)
	}
	if !s.processSkillCatalog(context.Background()) {
		t.Fatal("Repository scan did not run")
	}
	path := "/api/v1/admin/skill-catalogs/" + str(catalog, "id")
	data := catalogAPI(t, s, "GET", path+"/items", nil, 200)
	if obj(data, "catalog")["status"] != "ready" || obj(data, "catalog")["plugin_id"] != "bbb_repository" {
		t.Fatal("Working source not selected without another PAT", data)
	}
	var safe M
	for _, item := range workflowRecords(data["items"]) {
		if item["name"] == "repository-style" {
			safe = item
		}
	}
	if safe == nil {
		t.Fatal("Repository skill missing", data)
	}
	catalogAPI(t, s, "POST", path+"/items/"+str(safe, "item_key")+"/install", M{"digest": safe["digest"]}, 201)
	ragJob(t, s, func(q *request) {
		if q.skillRead("repository-style")["id"] != "repository-style" {
			t.Fatal("Repository skill unavailable")
		}
		found := false
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "bbb_repository:repository_tree" {
				found = true
			}
		}
		if !found {
			t.Fatal("Universal repository interface missing from tool catalog")
		}
	})
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE plugin_installations SET permissions='[]' WHERE id IN ('aaa_repository','bbb_repository')")
	})
	if providers := catalogAPI(t, s, "GET", "/api/v1/admin/skill-catalog-providers", nil, 200); len(workflowRecords(providers["items"])) != 0 {
		t.Fatal("Repository access advertised after permission revoked", providers)
	}
	catalogAPI(t, s, "POST", path+"/scan", M{}, 200)
	s.processSkillCatalog(context.Background())
	if state := catalogAPI(t, s, "GET", path+"/items", nil, 200); obj(state, "catalog")["status"] != "error" {
		t.Fatal("Revoked repository permission did not block the scan", state)
	}
}

func TestSkillCatalogGitLabPackageProvidesUniversalRepositoryTools(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "gitlab.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/gitlab/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatalf("build GitLab: %v: %s", err, output)
	}
	manifest, _, err := inspectPluginPackage(must(os.ReadFile(archive)))
	if err != nil {
		t.Fatal("GitLab package rejected by server", err)
	}
	if len(manifest.SourceCapabilities) != 1 {
		t.Fatal("GitLab source capability missing")
	}
	effective := sourcePluginManifest(workflowMap(manifest), workflowMap(manifest.SourceCapabilities[0]))
	row := M{"package_manifest": effective}
	roles := repositoryToolRoles(row)
	if roles == nil || str(roles["list"], "id") != "repository_tree" || str(roles["read_file"], "id") != "repository_read_file" {
		t.Fatal("Installed GitLab source does not expose the universal repository interface", roles)
	}
	if origin := repositoryProviderOrigin(row, roles, map[string]string{"base_url": "https://gitlab.example.test", "api_token": "synthetic-token"}); origin != "https://gitlab.example.test" {
		t.Fatal("Source URL cannot be matched automatically", origin)
	}
}
