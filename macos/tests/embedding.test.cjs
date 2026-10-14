const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const { Manager, download, serve } = require('../../embedding-service/desktop.cjs');
const digest = value => crypto.createHash('sha256').update(value).digest('hex');
const base = require('../../embedding-service/model.json');
function result() { return { data: [{ index: 0, embedding: [1, ...Array(767).fill(0)] }] }; }
async function fixture(t, options = {}) {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'embedding-test-'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  const meta = { ...base, bytes: 3, sha256: digest('old') };
  await fs.writeFile(path.join(root, 'model.json'), JSON.stringify(meta));
  await fs.writeFile(path.join(root, 'model.gguf'), 'old');
  await fs.writeFile(path.join(root, 'key'), 'k'.repeat(48));
  const engines = [];
  const manager = new Manager({ bundle: root, data: path.join(root, 'data'), keyFile: path.join(root, 'key'),
    engineFactory: () => { const engine = { stopped: false, async start(file) { this.file = file; }, async encode() { return result(); }, async stop() { this.stopped = true; } }; engines.push(engine); return engine; },
    discover: async () => ({ ...meta, revision: 'b'.repeat(40), sha256: digest('new') }),
    fetchModel: async (meta, file, progress) => { await fs.writeFile(file, 'new'); progress(3, 3); }, ...options });
  t.after(() => manager.close()); await manager.init(); return { manager, root, engines };
}
test('offline startup, authenticated control API, transactional update and persisted revision', async t => {
  const { manager, root, engines } = await fixture(t);
  const before = manager.status().profile;
  const server = serve(manager, 0); await new Promise(resolve => server.once('listening', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  const url = `http://127.0.0.1:${server.address().port}`;
  assert.equal((await fetch(url + '/update', { method: 'POST' })).status, 401);
  const headers = { Authorization: 'Bearer ' + 'k'.repeat(48) };
  assert.equal((await fetch(url + '/status', { headers })).status, 200);
  await manager.check(); manager.update(); await manager.pending;
  assert.notEqual(manager.status().profile, before); assert.equal(engines[0].stopped, true);
  assert.equal(JSON.parse(await fs.readFile(path.join(root, 'data/active.json'))).sha256, digest('new'));
  const embedded = await manager.encode({ model: base.model, input: ['first', 'second'] });
  assert.equal(embedded.profile, manager.status().profile); assert.deepEqual(embedded.data.map(x => x.index), [0, 1]);
});
test('interrupted download retains the running model and does not persist a candidate', async t => {
  const { manager, root, engines } = await fixture(t, { fetchModel: async () => { throw Error('network'); } });
  const before = manager.status().profile; await manager.check(); manager.update(); await manager.pending;
  assert.equal(manager.status().profile, before); assert.equal(manager.status().ready, true);
  assert.equal(engines[0].stopped, false); assert.match(manager.status().error, /retained/);
  await assert.rejects(fs.stat(path.join(root, 'data/active.json')), { code: 'ENOENT' });
});
test('incompatible updated model is rejected before switching the active engine', async t => {
  const { manager, engines } = await fixture(t); const before = manager.status().profile;
  const factory = manager.engineFactory;
  manager.engineFactory = () => { const e = factory(); e.encode = async () => ({ data: [{ index: 0, embedding: [1] }] }); return e; };
  await manager.check(); manager.update(); await manager.pending;
  assert.equal(manager.status().profile, before); assert.equal(engines[0].stopped, false); assert.equal(engines[1].stopped, true);
});
test('model download checks size and SHA-256 and removes partial files', async t => {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'embedding-download-')); t.after(() => fs.rm(root, { recursive: true, force: true }));
  const saved = global.fetch; t.after(() => { global.fetch = saved; });
  global.fetch = async () => new Response('bad');
  const file = path.join(root, 'model');
  await assert.rejects(download({ ...base, bytes: 3, sha256: digest('new') }, file, () => {}), /checksum/);
  assert.deepEqual(await fs.readdir(root), []);
  global.fetch = async () => new Response('new');
  await download({ ...base, bytes: 3, sha256: digest('new') }, file, () => {});
  assert.equal(await fs.readFile(file, 'utf8'), 'new');
});
