const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const { createHash } = require('node:crypto');
const { registerIPC, channel } = require('../generated-files.cjs');
const id = '11111111-2222-4333-8444-555555555555';
async function fixture(t, override = {}, openError = '') {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'secretary-open-test-'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  const bytes = Buffer.from('Synthetic document'), requests = [], opened = [];
  const metadata = { id, filename: 'Обзор.pptx', size_bytes: bytes.length,
    sha256: createHash('sha256').update(bytes).digest('hex'), ...override };
  const origin='https://secretary.example.test';
  const frame = { url: origin+'/app/' };
  const contents = { mainFrame: frame, session: { async fetch(url, options) {
    requests.push(url); assert.equal(options.redirect, 'error');
    return new Response(url.endsWith('/download') ? bytes : JSON.stringify(metadata));
  } } };
  let handler;
  registerIPC({ handle(name, fn) { if(name===channel)handler = fn; } }, () => contents,
    () => origin, { async openPath(target) { opened.push(target); return openError; } }, root);
  const event = { sender: contents, senderFrame: frame };
  return { root, requests, opened, metadata, frame, contents, event, open: (value = id, ev = event) => handler(ev, value) };
}
test('generated file opens a private temporary working copy and preserves Office edits', async t => {
  const f = await fixture(t);
  assert.deepEqual(await f.open(), { ok: true });
  const target = f.opened[0];
  assert.equal(path.dirname(path.dirname(target)), f.root);
  assert.equal(path.basename(target), 'Обзор.pptx');
  assert.equal(await fs.readFile(target, 'utf8'), 'Synthetic document');
  if (process.platform !== 'win32') assert.equal((await fs.stat(target)).mode & 0o777, 0o600);
  await fs.writeFile(target, 'Edits in Office');
  assert.deepEqual(await f.open(), { ok: true });
  assert.equal(f.requests.length, 2); assert.equal(f.opened[1], target);
  assert.equal(await fs.readFile(target, 'utf8'), 'Edits in Office');
});
test('generated file rejects arbitrary routes, child frames, remote pages and unsafe file metadata', async t => {
  const f = await fixture(t);
  for (const value of ['../file', 'https://example.com/file', null, {}, id + '/download'])
    assert.deepEqual(await f.open(value), { ok: false });
  assert.deepEqual(await f.open(id, { ...f.event, sender: {} }), { ok: false });
  assert.deepEqual(await f.open(id, { ...f.event, senderFrame: { ...f.frame } }), { ok: false });
  for (const url of ['https://example.com/app/', 'http://127.0.0.1:18001/app/', 'http://127.0.0.1:18000/debug']) {
    f.frame.url = url; assert.deepEqual(await f.open(), { ok: false });
  }
  assert.equal(f.requests.length, 0); assert.equal(f.opened.length, 0);
  for (const filename of ['../file.pptx', 'bad.exe', 'bad.pptm', 'CON.docx', 'file.pptx.']) {
    const bad = await fixture(t, { filename });
    assert.deepEqual(await bad.open(), { ok: false }); assert.equal(bad.opened.length, 0);
  }
});
test('generated file verifies byte length and digest and reports missing application', async t => {
  for (const override of [{ size_bytes: 1 }, { sha256: '0'.repeat(64) }, { id: 'another-file' }]) {
    const f = await fixture(t, override);
    assert.deepEqual(await f.open(), { ok: false }); assert.equal(f.opened.length, 0);
    assert.deepEqual(await fs.readdir(f.root), []);
  }
  const f = await fixture(t, {}, 'Application not installed');
  assert.deepEqual(await f.open(), { ok: false });
  assert.equal(f.opened.length, 1);
});
test('generated file double click creates and opens only one copy', async t => {
  const f = await fixture(t);
  assert.deepEqual(await Promise.all([f.open(), f.open()]), [{ ok: true }, { ok: true }]);
  assert.equal(f.opened.length, 1); assert.equal(f.requests.length, 2);
});

test('local files are selected without HTTP upload and attached through a temporary capability', async t => {
  const root=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-local-files-test-'));
  t.after(()=>fs.rm(root,{recursive:true,force:true}));
  const source=path.join(root,'Документ.txt');await fs.writeFile(source,'Synthetic local text');
  const handlers={},requests=[],opened=[],frame={url:'http://127.0.0.1:18000/app/'};
  const contents={mainFrame:frame,session:{fetch(){throw Error('Document bytes must not use HTTP');}}},event={sender:contents,senderFrame:frame};
  registerIPC({handle(name,fn){handlers[name]=fn;}},()=>contents,()=> 'http://127.0.0.1:18000',
    {async openPath(file){opened.push(file);return '';}},root,{dialog:{async showOpenDialog(){return {filePaths:[source]};}},
      async fetch(url,options){
        if(url.endsWith("/files/formats"))return new Response(JSON.stringify({extensions:{".txt":"text/plain",".synthetic":"application/x-synthetic"}}));
        const body=JSON.parse(options.body);requests.push({url,body});
        assert.equal(options.headers['X-Secretary-Desktop'],'files-v1');assert.equal(options.headers['Content-Type'],'application/json');
        assert.doesNotMatch(options.body,/Synthetic local text|data_base64/);
        const grant=JSON.parse(await fs.readFile(path.join(body.directory,'grant.json'),'utf8'));assert.equal(grant.token,body.token);
        if(url.endsWith('/files'))assert.equal(await fs.readFile(path.join(body.directory,'payload'),'utf8'),'Synthetic local text');
        else {assert.ok(url.endsWith('/open-local'));await fs.writeFile(path.join(body.directory,'Документ.txt'),'Synthetic local text');}
        return new Response(JSON.stringify({id,filename:'Документ.txt',size_bytes:20}));
      }});
  const selection=await handlers['secretary:choose-chat-files'](event);
  assert.equal(selection.files.length,1);assert.equal(requests.length,0);assert.equal(selection.files[0].source,undefined);
  const token=selection.files[0].token,session='22222222-2222-4333-8444-555555555555';
  assert.equal((await handlers['secretary:attach-chat-file'](event,token,session)).id,id);
  assert.equal((await handlers['secretary:attach-chat-file'](event,token,session)).id,id);assert.equal(requests.length,1);
  assert.equal(await fs.stat(requests[0].body.directory).then(()=>true,()=>false),false);
  assert.deepEqual(await handlers[channel](event,id),{ok:true});assert.equal(requests.length,2);
  assert.equal(await fs.readFile(opened[0],'utf8'),'Synthetic local text');
  await fs.writeFile(opened[0],'Local edits');await handlers[channel](event,id);assert.equal(requests.length,2);
  assert.equal(await fs.readFile(opened[1],'utf8'),'Local edits');
  await handlers['secretary:forget-chat-file'](event,token);
  assert.deepEqual(await handlers['secretary:attach-chat-file'](event,token,session),{error:true});
  assert.deepEqual(await handlers['secretary:select-chat-files']({...event,sender:{}},[source]),{files:[],error:true});
});
