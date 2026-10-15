package server

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPluginSignatureAgreesWithCanonicalSDK(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is unavailable")
	}
	root, err := filepath.Abs("../../../plugin-sdk")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "signature-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct{ Secret, Timestamp, Nonce, Method, Path, Body, Signature string }
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, v := range vectors {
		if got := hex.EncodeToString(pluginRequestSignature(v.Secret, v.Timestamp, v.Nonce, v.Method, v.Path, []byte(v.Body))); got != v.Signature {
			t.Fatalf("Go signature differs for %s", v.Path)
		}
	}
	script := `import {readFileSync} from 'node:fs'; import {pathToFileURL} from 'node:url';
const sdk=await import(pathToFileURL(process.argv[1])); const vectors=JSON.parse(readFileSync(process.argv[2]));
for(const v of vectors) if(sdk.signPluginRequest(v)!==v.signature) throw new Error('JS signature differs');`
	if output, err := exec.Command(node, "--input-type=module", "-e", script, filepath.Join(root, "index.mjs"), filepath.Join(root, "signature-vectors.json")).CombinedOutput(); err != nil {
		t.Fatalf("SDK signature contract: %v %s", err, output)
	}
}
