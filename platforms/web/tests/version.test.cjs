const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { JSDOM } = require("jsdom");
const root = path.resolve(__dirname, "../public");
const settle = () => new Promise(resolve => setTimeout(resolve, 15));

for (const shell of ["index.html", "app.html"]) {
  test(`${shell}: installed version appears in the footer without update polling`, async t => {
    const dom = new JSDOM(fs.readFileSync(path.join(root, shell), "utf8"), {
      url: "http://localhost/admin", runScripts: "outside-only",
    });
    t.after(() => dom.window.close());
    const w = dom.window;
    const requests = [];
    w.fetch = async (url, options) => {
      requests.push([url, options]);
      return { ok: true, json: async () => ({ current_version: "1.2.3" }) };
    };
    w.eval(fs.readFileSync(path.join(root, "assets/version.js"), "utf8"));
    await settle();
    assert.equal(w.document.getElementById("app-version").textContent, "Версия 1.2.3");
    assert.deepEqual(requests.map(([url]) => url), ["/api/v1/system/version"]);
    assert.equal(w.document.getElementById("version-check"), null);
    assert.equal(w.document.getElementById("version-notice"), null);
  });
}


test("footer renders local development identity and rejects malformed metadata",async t=>{
 for(const version of ["1.2.3+dev.20261019090000","1.2.3+dev.<script>","1.2.3+dev.1"]){
  const dom=new JSDOM('<span id="app-version"></span>',{runScripts:'outside-only'});t.after(()=>dom.window.close());
  dom.window.fetch=async()=>({ok:true,json:async()=>({current_version:version})});
  dom.window.eval(fs.readFileSync(path.join(root,'assets/version.js'),'utf8'));await settle();
  assert.equal(dom.window.document.getElementById('app-version').textContent,version==='1.2.3+dev.20261019090000'?'Версия '+version:'');
 }
});
