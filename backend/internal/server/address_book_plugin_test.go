package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

func addressBookPluginPackage(t *testing.T, edit func(M)) []byte {
	t.Helper()
	sdk := must(os.ReadFile("../../../plugin-sdk/index.mjs"))
	module := []byte(`import {serveAddressBook} from './sdk/index.mjs';
 await serveAddressBook({search:async({query,settings})=>{
  if(settings.api_token!=='synthetic-private-key'||process.env.SECRETARY_PLUGIN_SECRET)throw Error('private-credentials');
  return {items:[{external_id:'synthetic-profile',name:'Synthetic Plugin Person',email:'plugin@example.test',company:'Synthetic Company',phones:[{label:'Business',value:'+10000000002'}]}],truncated:false};
 }});`)
	files := map[string][]byte{"book.mjs": module, "sdk/index.mjs": sdk}
	hashes := M{}
	for name, data := range files {
		sum := sha256.Sum256(data)
		hashes[name] = hex.EncodeToString(sum[:])
	}
	manifest := M{"id": "synthetic_address_book", "label": "Synthetic address book", "version": "1.0.0", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "book.mjs", "source_mode": "on_demand", "permissions": []string{pluginAddressBookSearch}, "address_book": M{"version": 1, "handler": "book.mjs"}, "sha256": hashes}
	if edit != nil {
		edit(manifest)
	}
	files["manifest.json"] = must(json.Marshal(manifest))
	var packed bytes.Buffer
	z := zip.NewWriter(&packed)
	for name, data := range files {
		entry := must(z.Create(name))
		_, err := entry.Write(data)
		check(err)
	}
	check(z.Close())
	return packed.Bytes()
}
func TestPluginAddressBookPackagePermissionAndHandlerValidation(t *testing.T) {
	raw := addressBookPluginPackage(t, nil)
	if _, _, err := inspectPluginPackage(raw); err != nil {
		t.Fatal("valid address-book-only package rejected", err)
	}
	for _, edit := range []func(M){func(m M) { m["permissions"] = []string{pluginTaskWrite} }, func(m M) { m["address_book"] = M{"version": 2, "handler": "book.mjs"} }, func(m M) { m["address_book"] = M{"version": 1, "handler": "missing.mjs"} }} {
		if _, _, err := inspectPluginPackage(addressBookPluginPackage(t, edit)); err == nil {
			t.Fatal("invalid address book package accepted")
		}
	}
}
func TestPluginAddressBookRunsVerifiedScopedSDKAndImportsContact(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	uploadSourcePluginPackage(t, s, addressBookPluginPackage(t, nil), 201)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_address_book/enable", M{}, 200)
	policySQL(t, s, "UPDATE communication_sources SET enabled=true WHERE id='plugin_synthetic_address_book'")
	check(writePluginConfig(s.pluginSettingsPath("synthetic_address_book"), map[string]string{"api_token": "synthetic-private-key"}))
	result := M(call(t, s, "GET", "/api/v1/address-book/search?q=Synthetic", nil, 200).(map[string]any))
	contacts := addressBookContacts(result)
	if len(contacts) != 1 || contacts[0].Email != "plugin@example.test" || !boolean(result, "complete") {
		t.Fatal("plugin address book failed", result)
	}
	person := M(call(t, s, "POST", "/api/v1/address-book/contacts", M{"provider_id": "plugin_synthetic_address_book", "email": "plugin@example.test"}, 200).(map[string]any))
	if person["primary_email"] != "plugin@example.test" {
		t.Fatal("plugin contact not imported")
	}
}
