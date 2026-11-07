const { test } = require("node:test"),
  assert = require("node:assert/strict"),
  fs = require("node:fs"),
  path = require("node:path");
const { JSDOM } = require("jsdom");
const flush = () => new Promise((r) => setImmediate(r));
test('editable chat preview has one main image and no duplicate inline thumbnail', async t => {
 const dom=new JSDOM('<section class="chat-preview"><a href="/api/v1/files/00000000-0000-4000-8000-000000000001/download">sample.example</a><figure><img data-preview-image src="/page.png"></figure></section>',{url:'https://example.invalid/app/',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window;
 w.fetch=async url=>({ok:true,json:async()=>url.endsWith('/formats')?{extensions:{'.example':'application/x-example'}}:{id:'00000000-0000-4000-8000-000000000001',editor:{document_id:'doc',revision:1}}});
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/plugin-editors.js'),'utf8'));
 await flush();await flush();
 assert.equal(w.document.querySelector('.chat-preview button'),null);
 assert.equal(w.document.querySelector('.plugin-editor-preview'),null);
 assert.equal(w.document.querySelectorAll('img').length,1);
});
async function fixture(t) {
  const dom = new JSDOM("<body></body>", {
    url: "https://example.invalid/app/",
    runScripts: "outside-only",
  });
  t.after(async () => {
    await flush();
    dom.window.document.querySelector("dialog")?.close();
    await flush();
    dom.window.close();
  });
  const w = dom.window;
  w.HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  w.HTMLDialogElement.prototype.close = function () {
    this.dispatchEvent(new w.Event("close"));
  };
  const id = "00000000-0000-4000-8000-000000000001",
    requests = [];
  let conflict = false;
  w.fetch = async (url, options = {}) => {
    requests.push({ url, options });
    let body = {};
    let ok = true;
    if (url.endsWith("/formats"))
      body = { extensions: { ".example": "application/x-example" } };
    else if (url.endsWith("/editor-preview")) body = { pages: [] };
    else if (options.method === "POST") {
      ok = !conflict;
      body = ok
        ? {
            id,
            filename: "test.example",
            editor: { revision: 2, document_id: "doc" },
          }
        : { detail: "Conflict" };
    } else
      body = {
        file: { id, filename: "test.example" },
        revision: 1,
        package_digest: "digest",
        entry_url: "/assets/example/editor.html",
        data_base64: "eA==",
      };
    return { ok, status: ok ? 200 : 409, json: async () => body };
  };
  w.eval(
    fs.readFileSync(
      path.join(__dirname, "../public/assets/plugin-editors.js"),
      "utf8",
    ),
  );
  await w.SecretaryPluginEditors.open(id);
  const frame = w.document.querySelector("iframe");
  let initial;
  frame.contentWindow.postMessage = (m) => (initial = m);
  frame.onload();
  const message = (data, source = frame.contentWindow, origin = "null") =>
    w.dispatchEvent(
      new w.MessageEvent("message", {
        source,
        origin,
        data: {
          channel: "secretary-editor",
          version: 1,
          session: initial.session,
          ...data,
        },
      }),
    );
  return {
    w,
    frame,
    requests,
    message,
    initial,
    set conflict(v) {
      conflict = v;
    },
  };
}
test("opaque editor rejects forged source, origin and stale session", async (t) => {
  const f = await fixture(t);
  const save = { type: "save", revision: 1, data_base64: "eA==" };
  f.message(save, f.w);
  f.message(save, f.frame.contentWindow, "https://example.invalid");
  f.message({ ...save, session: "old" });
  await flush();
  assert.equal(f.requests.filter((r) => r.options.method === "POST").length, 0);
  f.message({ type: "ready" });
  f.message(save);
  await flush();
  assert.equal(
    f.requests.filter(
      (r) => r.url.endsWith("/editor") && r.options.method === "POST",
    ).length,
    1,
  );
  assert.equal(f.frame.getAttribute("sandbox"), "allow-scripts");
});

test("editor toolbar uses the authenticated bridge and preserves controls on state updates", async t => {
  const f = await fixture(t), w = f.w;
  assert.equal(f.initial.features.toolbar, true);
  assert.equal(w.document.querySelector('header').textContent.includes('test.example'), false);
  const controls = [
    {id:'export',type:'button',label:'Скачать изображение',paths:['M12 3v12'],hidden:false},
    {id:'scope',type:'select',label:'Область',options:[{value:'current',label:'Текущая'},{value:'all',label:'Все'}],value:'current'},
  ];
  f.message({type:'toolbar', controls}, w);
  assert.equal(w.document.querySelector('[data-toolbar]').children.length, 0);
  f.message({type:'ready'});
  f.message({type:'toolbar', controls});
  const button = w.document.querySelector('[data-control="export"]');
  const select = w.document.querySelector('[data-control="scope"]');
  assert.equal(button.getAttribute('aria-label'), 'Скачать изображение');
  assert.ok(button.querySelector('svg path'));
  const sent=[];
  f.frame.contentWindow.postMessage = m => sent.push(m);
  button.click();
  assert.equal(sent.at(-1).type,'toolbar-action');
  assert.equal(sent.at(-1).id,'export');
  select.value='all';select.dispatchEvent(new w.Event('change'));
  assert.equal(sent.at(-1).value,'all');
  f.message({type:'toolbar',controls:[{...controls[0],disabled:true},{...controls[1],value:'all'}],status:'Обработка…'});
  assert.equal(w.document.querySelector('[data-control="scope"]'),select);
  assert.equal(button.disabled,true);
  assert.equal(select.value,'all');
  f.message({type:'toolbar',controls:[{...controls[0],type:'script'}]});
  assert.equal(w.document.querySelector('[data-toolbar]').children.length,2);
  f.message({type:'toolbar',controls:[{...controls[0],hidden:true},controls[1]]});
  assert.equal(button.hidden,true);
});
test("dirty close waits for a choice; conflict offers copy without silently overwriting", async (t) => {
  const f = await fixture(t);
  f.message({ type: "ready" });
  f.message({ type: "changed", dirty: true });
  f.w.document.querySelector("[data-close]").click();
  assert.ok(f.w.document.querySelector("[data-unsaved]"));
  f.w.document.querySelector("[data-unsaved] button:last-child").click();
  assert.ok(f.w.document.querySelector("dialog"));
  f.conflict = true;
  f.message({ type: "save", revision: 1, data_base64: "eA==" });
  await flush();
  assert.equal(f.w.document.querySelector("[data-copy]").hidden, false);
  f.conflict = false;
  f.w.document.querySelector("[data-copy]").click();
  await flush();
  const posts = f.requests.filter(
    (r) => r.url.endsWith("/editor") && r.options.method === "POST",
  );
  assert.equal(JSON.parse(posts.at(-1).options.body).save_copy, true);
});

test("changes made during an in-flight save remain dirty", async (t) => {
  const f = await fixture(t);
  f.message({ type: "ready" });
  const fetch = f.w.fetch;
  let release;
  const gate = new Promise((resolve) => (release = resolve));
  f.w.fetch = async (url, options = {}) => {
    if (options.method === "POST" && url.endsWith("/editor")) await gate;
    return fetch(url, options);
  };
  f.message({ type: "save", revision: 1, data_base64: "eA==" });
  f.message({ type: "changed", dirty: true });
  release();
  await flush();
  await flush();
  f.w.document.querySelector("[data-close]").click();
  assert.ok(
    f.w.document.querySelector("[data-unsaved]"),
    "later edits must not be discarded by the save acknowledgement",
  );
});

test('save and close publishes preview failure before removing the editor',async t=>{
 const f=await fixture(t),events=[],fetch=f.w.fetch;
 f.w.fetch=async(url,options)=>url.endsWith('/editor-preview')
  ? {ok:false,status:422,json:async()=>({detail:'Invalid editor response'})}
  : fetch(url,options);
 f.w.addEventListener('secretary-editor-preview',e=>events.push(e.detail));
 f.message({type:'ready'});
 f.message({type:'changed',dirty:true});
 f.w.document.querySelector('[data-close]').click();
 f.w.document.querySelector('[data-unsaved] button').click();
 f.message({type:'save',revision:1,data_base64:'eA=='});
 await flush();await flush();
 assert.equal(f.w.document.querySelector('dialog'),null);
 assert.equal(events.length,1);
 assert.equal(events[0].error,'Invalid editor response');
 assert.equal(events[0].file.editor.revision,2);
});
