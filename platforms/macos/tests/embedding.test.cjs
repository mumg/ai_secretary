const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const { Manager, download, serve } = require('../../../embedding-service/desktop.cjs');
const { AccelerationMonitor } = require('../../../embedding-service/llama-runtime.cjs');
const { LocalMaintenance } = require('../../../embedding-service/local-maintenance.cjs');
const digest = value => crypto.createHash('sha256').update(value).digest('hex');
const base = require('../../../embedding-service/model.json');
function deferred() { let resolve; const promise = new Promise(r => { resolve = r; }); return { promise, resolve }; }
function result() { return { data: [{ index: 0, embedding: [1, ...Array(767).fill(0)] }] }; }
test('repair waits for admitted lazy embedding load without deadlock and validates new vector', { timeout: 5000 }, async t => {
  const started = deferred(), release = deferred(); let starts = 0, probes = 0;
  const { manager } = await fixture(t, { initOptions: { lazy: true }, engineFactory: () => ({
    running: false,
    async start() { starts++; if (starts === 1) { started.resolve(); await release.promise; } this.running = true; },
    async encode() { probes++; return result(); }, async stop() { this.running = false; },
    diagnostics() { return { running: this.running, acceleration: { backend: 'metal', gpu_layers: 12 } }; },
  }) });
  const maintenance = new LocalMaintenance(manager);
  const request = manager.encode({ model: base.model, input: ['synthetic text'] });
  await started.promise;
  const job = maintenance.restart({ target: 'embedding', require_gpu: true }, crypto.randomUUID());
  assert.equal(job.state, 'queued');
  // Embedding maintenance first waits for the asynchronous toggle barrier.
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(job.state, 'waiting_for_idle'); assert.equal(starts, 1);
  release.resolve(); await request; await maintenance.pending;
  assert.equal(job.state, 'completed'); assert.equal(starts, 2); assert.equal(probes, 3);
  assert.equal(manager.admissions, 0); assert.equal(job.results[0].embedding_probe, 'passed');
});

test('invalid embedding payload returns 400 with metadata but no request content', async t => {
  const { manager } = await fixture(t);
  for (const body of [null, { model: 'synthetic-private-model', input: ['synthetic private text'], dimensions: 12 }]) {
    await assert.rejects(manager.encode(body), error => error.status === 400);
  }
  assert.equal(manager.lastRequestError.category, 'invalid_embedding_request');
  assert.equal(manager.lastRequestError.dimensions_valid, false);
  assert.doesNotMatch(JSON.stringify(manager.lastRequestError), /synthetic-private|synthetic private/);
});
async function fixture(t, options = {}) {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'embedding-test-'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  const meta = { ...base, bytes: 3, sha256: digest('old') };
  await fs.writeFile(path.join(root, 'model.json'), JSON.stringify(meta));
  await fs.mkdir(path.join(root, 'data'));
  if (options.bundledModel) await fs.writeFile(path.join(root, 'model.gguf'), options.bundledModel);
  if (!options.startEmpty) await fs.writeFile(path.join(root, 'data', meta.sha256 + '.gguf'), 'old');
  await fs.writeFile(path.join(root, 'key'), 'k'.repeat(48));
  const engines = [];
  const catalog=[{...meta,id:'embeddinggemma-2-bf16',label:'EmbeddingGemma 2 · BF16'},
    {...meta,id:'embeddinggemma-2-q8-0',label:'EmbeddingGemma 2 · Q8_0',filename:'embeddinggemma-2-Q8_0.gguf',sha256:digest('new')}];
  const manager = new Manager({ bundle: root, data: path.join(root, 'data'), keyFile: path.join(root, 'key'), catalog,
    engineFactory: () => { const engine = { stopped: false, async start(file) { this.file = file; }, async encode() { return result(); }, async stop() { this.stopped = true; } }; engines.push(engine); return engine; },
    discover: async () => ({ ...meta, revision: 'b'.repeat(40), sha256: digest('new') }),
    fetchModel: async (meta, file, progress) => { await fs.writeFile(file, meta.sha256===digest('old')?'old':'new'); progress(3, 3); }, ...options });
  t.after(() => manager.close()); await manager.init(options.initOptions); return { manager, root, engines, catalog };
}
test('bundled embedding weights install offline once and do not restore an explicitly deleted model', async t => {
  const {manager,root,engines}=await fixture(t,{startEmpty:true,bundledModel:'old',initOptions:{lazy:true}});
  assert.equal(manager.status().state,'idle');assert.equal(manager.status().models[0].installed,true);
  assert.equal(engines.length,0);
  await manager.removeVariant('embeddinggemma-2-bf16');
  await manager.init({lazy:true});
  assert.equal(manager.status().state,'missing');
  assert.equal(await fs.readFile(path.join(root,'model.gguf'),'utf8'),'old');
});
test('bundled embedding installation preserves selected Q8 model and disabled state', async t => {
  const {manager,root,catalog}=await fixture(t,{startEmpty:true,bundledModel:'old',initOptions:{lazy:true}});
  await fs.writeFile(path.join(root,'data',catalog[1].sha256+'.gguf'),'new');
  await fs.writeFile(path.join(root,'data','active.json'),JSON.stringify(catalog[1]));
  await fs.writeFile(path.join(root,'data','runtime.json'),JSON.stringify({enabled:false}));
  await manager.init({lazy:true});
  assert.equal(manager.status().selected_model,'embeddinggemma-2-q8-0');
  assert.equal(manager.status().state,'disabled');
});
test('corrupt bundled weights never become an installed embedding model', async t => {
  await assert.rejects(fixture(t,{startEmpty:true,bundledModel:'bad',initOptions:{lazy:true}}),/Bundled model checksum mismatch/);
});
test('periodic GPU recovery waits for an embedding boundary and preserves the index profile', async t => {
  t.mock.timers.enable({ apis: ['setInterval'] });
  const { manager, engines } = await fixture(t);
  const monitor = new AccelerationMonitor([manager]); monitor.start(); t.after(() => monitor.stop());
  const engine = engines[0], profile = manager.status().profile;
  const started = deferred(), release = deferred(); let active = false, due = false, checks = 0;
  engine.recoveryDue = () => due;
  engine.recoverGPU = async () => { if (!due) return false; assert.equal(active, false); due = false; checks++; return true; };
  engine.encode = async () => { active = true; started.resolve(); await release.promise; active = false; return result(); };
  const request = manager.encode({ model: base.model, input: ['Synthetic document'] });
  await started.promise; due = true;
  t.mock.timers.tick(30000);
  assert.equal(checks, 0); assert.ok(manager.accelerationCheck);
  const maintenance = manager.accelerationCheck;
  release.resolve(); await request; await maintenance; await monitor.checking;
  assert.equal(checks, 1); assert.equal(manager.status().profile, profile);
  assert.equal(manager.status().active_requests, 0);
  due = true;
  t.mock.timers.tick(30000); await manager.accelerationCheck;
  assert.equal(checks, 2);
  await manager.close(); due = true;
  t.mock.timers.tick(30000); assert.equal(checks, 2);
});

test('embedding deactivation waits for GPU maintenance and never reactivates the model', async t => {
  const { manager, engines, catalog } = await fixture(t);
  const started = deferred(), release = deferred();
  engines[0].recoveryDue = () => true;
  engines[0].recoverGPU = async () => { started.resolve(); await release.promise; return true; };
  const check = manager.checkAcceleration(); await started.promise;
  const disabling = manager.deactivateVariant(catalog[0].id);
  release.resolve(); await check; await disabling;
  assert.equal(manager.status().enabled, false);
  assert.equal(manager.status().loaded_model, null);
  assert.equal(engines[0].stopped, true);
  assert.equal(await manager.checkAcceleration(), false);
});

test('both private status routes expose the same service-wide acceleration summary', async t => {
  const { manager, engines } = await fixture(t);
  engines[0].acceleration = () => ({ requested: 'auto', backend: 'cpu', gpu_layers: 0 });
  const local = { engine: { acceleration: () => ({ requested: 'auto', backend: 'metal', gpu_layers: 9 }) },
    status: () => ({ managed: true, models: [], acceleration: { backend: 'metal', gpu_layers: 9 } }) };
  const monitor = new AccelerationMonitor([manager, local]);
  const server = serve(manager, 0, local, monitor); await new Promise(resolve => server.once('listening', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  const url = `http://127.0.0.1:${server.address().port}`;
  for (const route of ['/status', '/llm/status']) {
    assert.equal((await fetch(url + route)).status, 401);
    const response = await fetch(url + route, { headers: { Authorization: 'Bearer ' + 'k'.repeat(48) } });
    const state = await response.json();
    assert.equal(state.runtime_acceleration.state, 'cpu_fallback');
    assert.equal(state.runtime_acceleration.running_engines, 2);
    assert.equal(state.runtime_acceleration.gpu_engines, 1);
  }
});
test('fresh installation has no embedding weights and both variants download, activate and delete explicitly', async t => {
  const { manager, catalog, engines } = await fixture(t, { startEmpty:true, initOptions:{lazy:true} });
  assert.equal(manager.status().state, 'missing');
  assert.ok(manager.status().models.every(model => !model.installed));
  await assert.rejects(manager.encode({ model:base.model,input:['Synthetic query'] }),/not downloaded/);
  manager.downloadVariant(catalog[0].id); await manager.variantPending;
  assert.equal(manager.status().models[0].installed,true);
  assert.equal(manager.status().loaded_model,null);
  await manager.activateVariant(catalog[0].id);
  assert.equal(manager.status().loaded_model,catalog[0].id);
  await manager.deactivateVariant(catalog[0].id);
  assert.equal(engines[0].stopped,true);
  assert.equal(manager.status().loaded_model,null);
  manager.downloadVariant(catalog[1].id); await manager.variantPending;
  await manager.activateVariant(catalog[1].id);
  assert.equal(manager.status().selected_model,catalog[1].id);
  assert.equal(manager.status().loaded_model,catalog[1].id);
  await manager.removeVariant(catalog[0].id);
  assert.equal(manager.status().models[0].installed,false);
});
test('offline startup, authenticated control API, transactional update and persisted revision', async t => {
  const { manager, root, engines } = await fixture(t);
  const before = manager.status().profile;
  assert.equal(manager.status().engine, base.engine.replace(/-cpu$/, ''));
  assert.ok(before.includes(base.engine));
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
test('downloaded model startup failure reports its technical cause', async t => {
  const { manager } = await fixture(t, { initOptions: { lazy: true },
    engineFactory: () => ({ async start() { throw Error('Local model startup timed out'); }, async stop() {} }) });
  await assert.rejects(manager.ensureReady(), /Local model startup timed out/);
  assert.equal(manager.status().state, 'failed');
  assert.equal(manager.status().error, 'Local model startup timed out');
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

test('interactive search runs between background sequences, with one inference at a time', async t => {
  const { manager, engines } = await fixture(t);
  const started = deferred(), release = deferred(), order = []; let active = 0, peak = 0;
  engines[0].encode = async ([input]) => {
    active++; peak = Math.max(peak, active); order.push(input);
    try { if (input === 'chunk 0') { started.resolve(); await release.promise; } return result(); }
    finally { active--; }
  };
  const background = manager.encode({ model: base.model, input: ['chunk 0', 'chunk 1', 'chunk 2'], priority: 'background' });
  await started.promise;
  const another = manager.encode({ model: base.model, input: ['other chunk'], priority: 'background' });
  const search = manager.encode({ model: base.model, input: ['search query'], priority: 'interactive' });
  release.resolve();
  const [batch] = await Promise.all([background, another, search]);
  assert.equal(peak, 1); assert.deepEqual(order.slice(0, 2), ['chunk 0', 'search query']);
  assert.deepEqual(batch.data.map(row => row.index), [0, 1, 2]); assert.equal(manager.status().active_requests, 0);
});

test('cancelled queued work is removed without entering the engine', async t => {
  const { manager, engines } = await fixture(t);
  const started = deferred(), release = deferred(), order = [];
  engines[0].encode = async ([input]) => { order.push(input); if (input === 'running') { started.resolve(); await release.promise; } return result(); };
  const running = manager.encode({ model: base.model, input: ['running'], priority: 'background' });
  await started.promise;
  const controller = new AbortController();
  const queued = manager.encode({ model: base.model, input: ['cancelled', 'also cancelled'] }, { signal: controller.signal });
  controller.abort(); await assert.rejects(queued, { name: 'AbortError' });
  release.resolve(); await running;
  assert.deepEqual(order, ['running']); assert.equal(manager.status().active_requests, 0);
});

test('HTTP disconnect aborts active inference and stops the remaining batch', async t => {
  const { manager, engines } = await fixture(t);
  const started = deferred(), aborted = deferred(), order = [];
  engines[0].encode = async ([input], { signal }) => {
    order.push(input);
    if (input === 'long chunk') {
      started.resolve();
      await new Promise((resolve, reject) => signal.addEventListener('abort', () => { aborted.resolve(); reject(signal.reason); }, { once: true }));
    }
    return result();
  };
  const server = serve(manager, 0); await new Promise(resolve => server.once('listening', resolve));
  t.after(() => new Promise(resolve => { server.closeAllConnections(); server.close(resolve); }));
  const url = `http://127.0.0.1:${server.address().port}/v1/embeddings`;
  const headers = { Authorization: 'Bearer ' + 'k'.repeat(48), 'Content-Type': 'application/json' };
  const controller = new AbortController();
  const request = fetch(url, { method: 'POST', headers, signal: controller.signal,
    body: JSON.stringify({ model: base.model, input: ['long chunk', 'unused chunk', 'another unused chunk'] }) });
  await started.promise; controller.abort(); await assert.rejects(request, { name: 'AbortError' });
  await aborted.promise;
  const response = await fetch(url, { method: 'POST', headers, body: JSON.stringify({ model: base.model, input: ['new query'] }) });
  assert.equal(response.status, 200); await response.json();
  assert.deepEqual(order, ['long chunk', 'new query']); assert.equal(manager.status().active_requests, 0);
});

test('sustained interactive traffic still admits background work', async t => {
  const { manager, engines } = await fixture(t);
  const started = deferred(), release = deferred(), order = [];
  engines[0].encode = async ([input]) => { order.push(input); if (input === 'first') { started.resolve(); await release.promise; } return result(); };
  const first = manager.encode({ model: base.model, input: ['first'], priority: 'background' });
  await started.promise;
  const background = manager.encode({ model: base.model, input: ['background'], priority: 'background' });
  const queries = Array.from({ length: 8 }, (_, i) => manager.encode({ model: base.model, input: ['query ' + i], priority: 'interactive' }));
  release.resolve(); await Promise.all([first, background, ...queries]);
  assert.ok(order.indexOf('background') > 1 && order.indexOf('background') < order.length - 1);
});

test('external selection unloads Gemma and survives restart without loading bundled weights', async t => {
  const { manager, root, engines } = await fixture(t, { initOptions: { lazy: true } });
  assert.equal(engines.length, 0); assert.equal(manager.status().state, 'idle');
  await Promise.all([manager.encode({ model: base.model, input: ['first query'] }), manager.encode({ model: base.model, input: ['second query'] })]);
  assert.equal(engines.length, 1);
  await manager.setEnabled(false);
  assert.equal(engines[0].stopped, true); assert.equal(manager.engine, null);
  await assert.rejects(manager.encode({ model: base.model, input: ['disabled query'] }), /disabled/);
  // An external deployment need not even have readable local model weights.
  await fs.rm(path.join(root, 'data', digest('old') + '.gguf'));
  const next = new Manager({ bundle: root, data: path.join(root, 'data'), keyFile: path.join(root, 'key'), engineFactory: () => { throw Error('must not start'); } });
  t.after(() => next.close()); await next.init({ lazy: true });
  assert.equal(next.status().state, 'disabled');
  const server = serve(next, 0); await new Promise(resolve => server.once('listening', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  assert.equal((await fetch(`http://127.0.0.1:${server.address().port}/live`)).status, 200);
  await manager.setEnabled(true);
  assert.equal(manager.status().state, 'idle'); assert.equal(engines.length, 1);
});

test('switch to external aborts active and queued embeddings before unloading the engine', async t => {
  const { manager, engines } = await fixture(t);
  const started = deferred();
  engines[0].encode = async (_, { signal }) => {
    started.resolve();
    await new Promise((resolve, reject) => signal.addEventListener('abort', () => reject(signal.reason), { once: true }));
  };
  const active = manager.encode({ model: base.model, input: ['active'] });
  await started.promise;
  const queued = manager.encode({ model: base.model, input: ['queued'] });
  const rejected = Promise.all([assert.rejects(active, /disabled/), assert.rejects(queued, /disabled/)]);
  await manager.setEnabled(false); await rejected;
  assert.equal(manager.requests, 0); assert.equal(engines[0].stopped, true);
});
