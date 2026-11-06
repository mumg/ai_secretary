'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { LlamaLog } = require('../../../embedding-service/llama-log.cjs');
const { serve } = require('../../../embedding-service/desktop.cjs');
const { Engine } = require('../../../embedding-service/llama-runtime.cjs');
const { spawn } = require('node:child_process');

async function fixture(t, options) {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'llama-log-'));
  const log = new LlamaLog(directory, options); await log.init();
  t.after(async () => { await log.flush(); await fs.rm(directory, { recursive: true, force: true }); });
  return log;
}

test('llama stderr projects split lines and never persists private text or unbounded lines', async t => {
  const log = await fixture(t), stream = log.stream({ task: 'embedding', backend: 'vulkan', pid: 12 }, 'stderr');
  stream.write('offloaded 12/'); stream.write('20 layers to GPU\n');
  stream.write('CUDA error: out of memory /private/SYNTHETIC_PATH token=SYNTHETIC_TOKEN prompt=SYNTHETIC_PROMPT\n');
  stream.write('SYNTHETIC_PRIVATE_RESPONSE\n' + 'x'.repeat(20000));
  stream.write('error must not be parsed as a separate line\n');
  stream.write('n_ctx = 8192\n'); stream.end();
  await log.flush();
  const page = log.read();
  assert.deepEqual(page.items.map(r => r.fields.event), ['gpu_placement', 'out_of_memory', 'runtime_parameters']);
  assert.equal(page.items[0].fields.gpu_layers, 12);
  assert.equal(page.items[2].fields.context_length, 8192); assert.equal(page.withheld, 2);
  const disk = await fs.readFile(log.file, 'utf8');
  assert.doesNotMatch(disk, /SYNTHETIC_|private|prompt=|token=/);
  assert.doesNotMatch(JSON.stringify(page), /SYNTHETIC_|private/);
});

test('journal survives rotation and restart, and cursors do not duplicate records', async t => {
  const log = await fixture(t, { maxBytes: 1024 });
  for (let i = 0; i < 30; i++) { log.record('process_ready', { pid: i }); await log.flush(); }
  assert.ok((await fs.stat(log.file)).size <= 1024);
  assert.ok((await fs.stat(log.file + '.1')).size <= 1024);
  const page = log.read(); assert.equal(page.items.length, 30);
  assert.equal(log.read(page.next).items.length, 0);
  log.record('process_exit', { pid: 29, exit_code: 1 }, 'ERROR'); await log.flush();
  assert.equal(log.read(page.next).items.length, 1);
  const restored = new LlamaLog(path.dirname(log.file), { maxBytes: 1024 }); await restored.init();
  assert.equal(restored.read(page.next).reset, true);
  assert.ok(restored.read().items.some(r => r.fields.event === 'process_exit'));
  await restored.flush();
  assert.throws(() => log.read('../../secret'), /Invalid log cursor/);
});

test('disk failure retains bounded in-memory evidence and exposes incomplete persistence', async t => {
  const log = await fixture(t);
  await fs.mkdir(log.file);
  log.record('process_error', { error_code: 'EACCES' }, 'ERROR'); await log.flush();
  assert.equal(log.read().items.length, 1); assert.equal(log.read().persistence_error, true);
  assert.equal(log.read().dropped, 1);
});

test('private log API requires authentication and returns exactly the shared journal', async t => {
  const journal = await fixture(t);
  journal.record('process_ready', { task: 'generation', backend: 'cuda', gpu_layers: 12 });
  const manager = { journal, token: 'synthetic-key', status: () => ({}) }, server = serve(manager, 0);
  await new Promise(resolve => server.once('listening', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  const base = `http://127.0.0.1:${server.address().port}/logs`;
  let response = await fetch(base); assert.equal(response.status, 401); await response.body.cancel();
  const headers = { Authorization: 'Bearer synthetic-key' };
  response = await fetch(base, { headers }); const page = await response.json();
  assert.deepEqual(page.items, journal.read().items);
  response = await fetch(base + '?after=' + encodeURIComponent(page.next), { headers });
  assert.equal((await response.json()).items.length, 0);
  response = await fetch(base + '?after=bad', { headers }); assert.equal(response.status, 422); await response.body.cancel();
});

test('owned child logs startup, placement, readiness and exit without raw process output', async t => {
  const journal = await fixture(t), directory = path.dirname(journal.file);
  await fs.writeFile(path.join(directory, 'key'), 'synthetic-token');
  const engine = new Engine(path.join(directory, 'cpu'), path.join(directory, 'key'), 'synthetic-token', {
    journal, candidates: [{ backend: 'vulkan', binary: path.join(directory, 'gpu') }, { backend: 'cpu', binary: path.join(directory, 'cpu') }],
    probe: async () => [{ id: 'Vulkan0', name: 'Synthetic GPU' }],
    spawn(binary, args, options) { return spawn(process.execPath, [path.join(__dirname, 'fixtures/llama-engine.cjs'), ...args],
      { ...options, env: { ...options.env, FAKE_LLAMA_MODE: 'success' } }); },
  });
  t.after(() => engine.stop());
  await engine.start(path.join(directory, 'synthetic.gguf'), { startupTimeout: 5000 });
  await engine.stop(); await journal.flush();
  const events = journal.read().items.map(r => r.fields.event);
  for (const event of ['process_starting', 'gpu_placement', 'process_ready', 'process_exit']) assert.ok(events.includes(event), event);
  assert.doesNotMatch(JSON.stringify(journal.read()), /synthetic-token|synthetic.gguf/);
});
