package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runtimeFilesPackage(t *testing.T, extra map[string][]byte, declared []string) []byte {
	t.Helper()
	raw := syntheticToolsPackage(t, "1.0.0", false)
	archive := must(zip.NewReader(bytes.NewReader(raw), int64(len(raw))))
	files := map[string][]byte{}
	for _, file := range archive.File {
		reader := must(file.Open())
		files[file.Name] = must(io.ReadAll(reader))
		check(reader.Close())
	}
	var manifest M
	check(json.Unmarshal(files["manifest.json"], &manifest))
	manifest["runtime_files"] = declared
	for name, data := range extra {
		files[name] = data
		digest := sha256.Sum256(data)
		obj(manifest, "sha256")[name] = hex.EncodeToString(digest[:])
	}
	files["manifest.json"] = must(json.Marshal(manifest))
	return editorTestZIP(t, files)
}

func TestPluginRuntimeFilesValidateExactPathsHashesAndWasm(t *testing.T) {
	wasm := []byte{'\x00', 'a', 's', 'm', 1, 0, 0, 0}
	valid := runtimeFilesPackage(t, map[string][]byte{"assets/renderer.wasm": wasm, "assets/font.ttf": []byte("Synthetic font")}, []string{"assets/renderer.wasm", "assets/font.ttf"})
	if _, _, err := inspectPluginPackage(valid); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../outside", "/outside", "assets/*", "assets/a?", "assets/a,b", "C:drive", "manifest.json", "missing"} {
		raw := runtimeFilesPackage(t, map[string][]byte{name: []byte("x")}, []string{name})
		if name == "missing" || name == "manifest.json" {
			raw = runtimeFilesPackage(t, nil, []string{name})
		}
		if _, _, err := inspectPluginPackage(raw); err == nil {
			t.Fatalf("accepted unsafe resource %q", name)
		}
	}
	for _, scenario := range []string{"duplicate", "hash", "too-many"} {
		raw := rewritePluginManifest(t, valid, func(m M) {
			switch scenario {
			case "duplicate":
				m["runtime_files"] = []string{"assets/font.ttf", "assets/font.ttf"}
			case "hash":
				obj(m, "sha256")["assets/renderer.wasm"] = "0000000000000000000000000000000000000000000000000000000000000000"
			case "too-many":
				m["runtime_files"] = make([]string, 65)
			}
		})
		if _, _, err := inspectPluginPackage(raw); err == nil {
			t.Fatal("accepted invalid resource declaration", scenario)
		}
	}
	for _, sample := range []struct {
		name     string
		data     []byte
		declared bool
	}{
		{"assets/undeclared.wasm", wasm, false},
		{"assets/bad.wasm", []byte("\x00asm\x02\x00\x00\x00"), true},
		{"assets/native.wasm", []byte("MZnative"), true},
		{"assets/disguised.ttf", []byte("\x7fELFnative"), true},
		{"assets/native.dll", []byte("ordinary"), true},
	} {
		var declared []string
		if sample.declared {
			declared = []string{sample.name}
		}
		if _, _, err := inspectPluginPackage(runtimeFilesPackage(t, map[string][]byte{sample.name: sample.data}, declared)); err == nil {
			t.Fatal("accepted native/undeclared resource", sample.name)
		}
	}
}

func TestPluginRuntimeFilesAreReadOnlyAndDoNotExposeOtherFiles(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	check(os.Mkdir(filepath.Join(dir, "assets"), 0700))
	check(os.WriteFile(filepath.Join(dir, "assets", "allowed.txt"), []byte("Synthetic resource"), 0600))
	check(os.WriteFile(filepath.Join(dir, "assets", "private.txt"), []byte("Synthetic undeclared file"), 0600))
	code := `const fs=require('node:fs'),path=require('node:path');const asset=path.join(__dirname,'assets/allowed.txt');if(fs.readFileSync(asset,'utf8')!=='Synthetic resource')throw Error('resource unavailable');for(const action of [()=>fs.readFileSync(path.join(__dirname,'assets/private.txt')),()=>fs.readdirSync(path.join(__dirname,'assets')),()=>fs.writeFileSync(asset,'changed')]){try{action();throw Error('access unexpectedly granted')}catch(e){if(e.code!=='ERR_ACCESS_DENIED')throw e}}`
	check(os.WriteFile(filepath.Join(dir, "probe.cjs"), []byte(code), 0600))
	command := exec.Command(node, pluginNodeArgs(node, dir, "probe.cjs", "", []string{"assets/allowed.txt"})...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("resource isolation: %v %s", err, output)
	}
}

func TestOfficePackagedPreviewReadsDeclaredResources(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	if _, err := os.Stat("../../../plugins/office/dist/plugin.cjs"); err != nil {
		t.Skip("Build the Office plugin first")
	}
	archive := filepath.Join(t.TempDir(), "office.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/office/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatalf("package: %v %s", err, output)
	}
	raw := must(os.ReadFile(archive))
	manifest, digest, err := inspectPluginPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	directory, _, err := extractPluginPackage(t.TempDir(), "synthetic_office", manifest.ID, digest, raw)
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	check(preparePluginWorkspaceRuntime(directory, workspace))
	args := pluginNodeArgs(node, directory, manifest.Entrypoint, "", manifest.RuntimeFiles, workspace)
	entry := args[len(args)-1]
	code := `const {handlers}=require(process.argv[1]);const api=handlers(),execution={stepId:'00000000-0000-4000-8000-000000000001',workspace:{scopeDirectory:process.argv[2]}};api.create_presentation({slides:[{title:'Учебная схема',notes:'',blocks:[{type:'text',text:'Проверка ресурсов',box:[1,2,8,1]}]}]},execution).then(draft=>api.preview_presentation({resource_id:draft.resource_id,draft_revision:draft.draft_revision},execution)).then(result=>process.stdout.write(result.preview_output.pages[0].data_base64)).catch(error=>{console.error(error);process.exitCode=1});`
	args = append(args[:len(args)-1], "--disallow-code-generation-from-strings", "-e", code, entry, workspace)
	command := exec.Command(node, args...)
	command.Env = append(os.Environ(), "SECRETARY_PLUGIN_ID=")
	output, err := command.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("packaged raster: %v %s", err, exit.Stderr)
		}
		t.Fatalf("packaged raster: %v", err)
	}
	image := must(base64.StdEncoding.DecodeString(string(output)))
	config, err := png.DecodeConfig(bytes.NewReader(image))
	if err != nil || config.Width != 1280 || config.Height <= 0 {
		t.Fatalf("invalid raster output: %+v %v", config, err)
	}
}
