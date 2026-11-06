'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { LocalMaintenance, snapshot } = require('../../../embedding-service/local-maintenance.cjs');
const { serve } = require('../../../embedding-service/desktop.cjs');
const { Engine } = require('../../../embedding-service/llama-runtime.cjs');

function generation(layers = 12) {
  const settings = { model: 'qwen3-4b-q4-k-m', context: 8192, parallel: 2 };
  const engine = () => ({ stopped: false, diagnostics() {
    return { running: !this.stopped, acceleration: { backend: 'vulkan', gpu_layers: layers } };
  }, async stop() { this.stopped = true; } });
  return { loaded: settings, disabled: new Set(), queue: [], engine: engine(), active: 0, starts: 0,
    status() { return { loaded_model: this.loaded?.model, active_requests: this.active }; },
    async prepare(next) { this.starts++; assert.deepEqual(next, settings); this.engine = engine(); this.loaded = next; },
    async drain() { this.drained = true; } };
}

test('repair waits for active work, deduplicates acceptance, and preserves model settings', async () => {
  const owner = generation(), old = owner.engine, maintenance = new LocalMaintenance(null, owner);
  owner.active = 1;
  const args = { target: 'generation', require_gpu: true }, key = randomUUID();
  const job = maintenance.restart(args, key);
  assert.equal(job.state, 'waiting_for_idle');
  assert.equal(owner.maintenance, true); assert.equal(old.stopped, false);
  assert.equal(maintenance.restart({ ...args }, key), job);
  assert.throws(() => maintenance.restart({ ...args, require_gpu: false }, key), /idempotency_conflict/);
  assert.throws(() => maintenance.restart(args, randomUUID()), /maintenance_in_progress/);
  owner.active = 0; await maintenance.pending;
  assert.equal(job.state, 'completed'); assert.equal(job.reason_code, 'verified');
  assert.equal(job.results[0].gpu_confirmed, true);
  assert.equal(old.stopped, true); assert.equal(owner.starts, 1);
  assert.equal(owner.maintenance, false); assert.equal(owner.drained, true);
  assert.equal(maintenance.restart(args, key), job); assert.equal(owner.starts, 1);
});

for (const layers of [0, null]) test(`healthy process with ${layers} GPU layers cannot satisfy GPU requirement`, async () => {
  const owner = generation(layers), maintenance = new LocalMaintenance(null, owner);
  const job = maintenance.restart({ target: 'generation', require_gpu: true }, randomUUID());
  await maintenance.pending;
  assert.equal(job.state, 'failed'); assert.equal(job.reason_code, 'gpu_not_confirmed');
  assert.equal(job.results[0].ready, true); assert.equal(owner.maintenance, false);
});

test('CPU-ready repair is permitted only when GPU is not required; failed restart releases queue', async () => {
  const owner = generation(0), maintenance = new LocalMaintenance(null, owner);
  let job = maintenance.restart({ target: 'generation', require_gpu: false }, randomUUID());
  await maintenance.pending; assert.equal(job.state, 'completed');
  owner.prepare = async () => { throw Error('synthetic private path or prompt'); };
  job = maintenance.restart({ target: 'generation', require_gpu: false }, randomUUID());
  await maintenance.pending;
  assert.equal(job.state, 'failed'); assert.equal(owner.maintenance, false);
  assert.equal(owner.drained, true); assert.equal(snapshot(owner, 'generation').runtime, null);
  assert.equal(snapshot(owner, 'generation').previous_runtime.running, false);
  assert.doesNotMatch(JSON.stringify(job), /synthetic private/);
});

test('model selected during an already running load is revalidated before stopping it', async () => {
  const owner = generation(), old = owner.engine, maintenance = new LocalMaintenance(null, owner);
  owner.loading = true;
  const job = maintenance.restart({ target: 'generation', model_id: owner.loaded.model, require_gpu: true }, randomUUID());
  owner.loaded = { ...owner.loaded, model: 'qwen3-8b-q4-k-m' }; owner.loading = false;
  await maintenance.pending;
  assert.equal(job.state, 'failed'); assert.equal(old.stopped, false); assert.equal(owner.starts, 0);
  assert.equal(job.errors[0].reason_code, 'requested_model_not_loaded');
});

test('management HTTP requires private authentication and a UUID before accepting repair', async t => {
  const owner = generation(), manager = { token: 'synthetic-key', initialized: false, status: () => ({}) };
  const server = serve(manager, 0, owner);
  await new Promise(resolve => server.once('listening', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  const base = `http://127.0.0.1:${server.address().port}`;
  let response = await fetch(base + '/diagnostics'); assert.equal(response.status, 401); await response.body.cancel();
  const headers = { Authorization: 'Bearer synthetic-key' };
  response = await fetch(base + '/diagnostics', { headers });
  assert.equal(response.status, 200); assert.equal((await response.json()).generation.ready, true);
  assert.equal(owner.starts, 0);
  response = await fetch(base + '/maintenance/restart/generation/gpu', { method: 'POST', headers });
  assert.equal(response.status, 422); await response.body.cancel(); assert.equal(owner.starts, 0);
  const key = randomUUID(); headers['Idempotency-Key'] = key;
  response = await fetch(base + '/maintenance/restart/generation/gpu', { method: 'POST', headers });
  assert.equal(response.status, 202); assert.equal((await response.json()).operation_id, key);
  response = await fetch(base + '/maintenance/' + key, { headers });
  assert.equal((await response.json()).state, 'completed');
  response = await fetch(base + '/maintenance/' + randomUUID(), { headers });
  assert.equal(response.status, 404); await response.body.cancel();
});

test('HTTP 400 is classified without leaking body or restarting GPU engine', async t => {
  const engine = new Engine('synthetic-binary', 'synthetic-key-file', 'synthetic-token');
  engine.url = 'http://127.0.0.1'; engine.selectedBackend = 'vulkan'; engine.activeBackend = 'vulkan';
  engine.restartCPU = async () => assert.fail('400 must not restart the engine');
  t.mock.method(globalThis, 'fetch', async () => new Response('context limit exceeded: synthetic confidential text', { status: 400 }));
  await assert.rejects(engine.encode(['synthetic input']), error => error.status === 400 && error.category === 'context_limit');
  assert.equal(engine.diagnostics().last_error.http_status, 400);
  assert.equal(engine.diagnostics().failure_count, 1);
  assert.doesNotMatch(JSON.stringify(engine.diagnostics()), /confidential|synthetic-token|synthetic-key-file|synthetic input/);
});
