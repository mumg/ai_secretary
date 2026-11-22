'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { Engine, devices, variants, available, AccelerationMonitor, GPU_CHECK_INTERVAL } = require('../../../embedding-service/llama-runtime.cjs');

// The fixture is a real subprocess and can start slowly on a busy test host.
const fixtureStartupTimeout = 20_000;

test('one service watchdog checks every llama.cpp runtime and exposes CPU fallback even when another runtime uses GPU', async t => {
  t.mock.timers.enable({ apis: ['setInterval'] });
  const cpu = { requested: 'auto', backend: 'cpu', gpu_layers: 0 };
  const gpu = { requested: 'auto', backend: 'metal', gpu_layers: 9 };
  let firstChecks = 0, secondChecks = 0;
  const owners = [
    { engine: { acceleration: () => cpu }, checkAcceleration() { firstChecks++; throw Error('Synthetic probe failure'); } },
    { engine: { acceleration: () => gpu }, async checkAcceleration() { secondChecks++; } },
  ];
  const monitor = new AccelerationMonitor(owners, { now: () => 60000 });
  monitor.start(); monitor.start(); t.after(() => monitor.stop());
  t.mock.timers.tick(GPU_CHECK_INTERVAL); await monitor.checking;
  assert.equal(firstChecks, 1); assert.equal(secondChecks, 1);
  assert.equal(monitor.status().state, 'cpu_fallback');
  assert.equal(monitor.status().gpu_engines, 1); assert.equal(monitor.status().cpu_fallback_engines, 1);
  assert.equal(monitor.status().gpu_seen, true);
  cpu.requested = 'cpu'; assert.equal(monitor.status().state, 'gpu');
  gpu.gpu_layers = null; assert.equal(monitor.status().state, 'gpu_unconfirmed');
  owners.forEach(owner => { owner.engine.closed = true; });
  assert.equal(monitor.status().state, 'idle'); assert.equal(monitor.status().running_engines, 0);
  assert.equal(monitor.status().gpu_seen, true);
  await monitor.stop(); t.mock.timers.tick(GPU_CHECK_INTERVAL);
  assert.equal(firstChecks, 1); assert.equal(secondChecks, 1);
});

test('GPU discovery rejects software rendering and engine manifests cannot escape their directory', async t => {
  const found = devices('Available devices:\n  Vulkan0: Synthetic GPU (4096 MiB, 3000 MiB free)\n  Vulkan1: llvmpipe (4096 MiB, 3000 MiB free)\n');
  assert.equal(found.length, 1); assert.equal(found[0].memory, 4096 * 1024 ** 2);
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'engine-manifest-'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  const binary = path.join(root, 'llama-server');
  assert.deepEqual(await variants(binary), [{ backend: 'cpu', binary }]);
  await fs.writeFile(path.join(root, 'engines.json'), JSON.stringify([{ backend: 'cpu', binary: '../outside' }]));
  await assert.rejects(variants(binary), /manifest/);
});

test('ROCm manifest probes the HIP executable and selects only its hardware devices',
  { skip: process.platform === 'win32' }, async t => {
    const root = await fs.mkdtemp(path.join(os.tmpdir(), 'rocm-probe-'));
    t.after(() => fs.rm(root, { recursive: true, force: true }));
    await fs.copyFile(path.join(__dirname, '../../../embedding-service/engines-linux-rocm.json'), path.join(root, 'engines.json'));
    const candidates = await variants(path.join(root, 'llama-server'));
    assert.deepEqual(candidates.map(item => item.backend), ['rocm', 'vulkan', 'cpu']);
    const [rocm] = candidates;
    await fs.mkdir(path.dirname(rocm.binary));
    await fs.writeFile(rocm.binary, `#!/bin/sh
[ "$1" = "--list-devices" ] || exit 1
echo 'Available devices:
  ROCm0: Synthetic AMD GPU (4096 MiB, 3000 MiB free)
  Vulkan0: Other backend (4096 MiB, 3000 MiB free)'
`, { mode: 0o755 });
    assert.deepEqual((await available(rocm)).map(device => device.id), ['ROCm0']);
  });

for (const mode of ['success', 'startup-failure', 'inference-failure', 'no-gpu']) {
  test(`engine placement and CPU fallback: ${mode}`, async t => {
    const root = await fs.mkdtemp(path.join(os.tmpdir(), 'llama-lifecycle-'));
    t.after(() => fs.rm(root, { recursive: true, force: true }));
    const key = path.join(root, 'key'); await fs.writeFile(key, 'synthetic-private-key');
    const launches = [];
    const engine = new Engine(path.join(root, 'cpu'), key, 'synthetic-private-key', {
      candidates: [{ backend: 'vulkan', binary: path.join(root, 'gpu') }, { backend: 'cpu', binary: path.join(root, 'cpu') }],
      probe: async () => mode === 'no-gpu' ? [] : [{ id: 'Vulkan0', name: 'Synthetic GPU' }],
      spawn(binary, args, options) {
        launches.push({ binary: path.basename(binary), args });
        return spawn(process.execPath, [path.join(__dirname, 'fixtures/llama-engine.cjs'), ...args], { ...options, env: { ...options.env, FAKE_LLAMA_MODE: mode } });
      },
    });
    t.after(() => engine.stop());
    await engine.start(path.join(root, 'synthetic.gguf'), { startupTimeout: fixtureStartupTimeout });
    const encoded = await engine.encode(['Synthetic instruction']);
    assert.equal(encoded.data[0].embedding.length, 768);
    assert.equal(engine.acceleration().backend, mode === 'success' ? 'vulkan' : 'cpu');
    if (mode === 'success') assert.equal(engine.acceleration().gpu_layers, 9);
    else assert.ok(engine.acceleration().fallback_reason);
    const last = launches.at(-1).args;
    assert.equal(last[last.indexOf('--device') + 1], mode === 'success' ? 'Vulkan0' : 'none');
    assert.deepEqual(launches.map(x => x.binary), mode === 'success' ? ['gpu'] : mode === 'no-gpu' ? ['cpu'] : ['gpu', 'cpu']);
    await engine.stop(); assert.notEqual(engine.child.exitCode ?? engine.child.signalCode, null);
  });
}

async function recoveryFixture(t, options = {}) {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'gpu-recovery-'));
  t.after(() => fs.rm(root, { recursive: true, force: true }));
  const key = path.join(root, 'key'); await fs.writeFile(key, 'synthetic-private-key');
  const state = { now: 0, present: false, mode: 'success', launches: [], probes: 0, logs: [] };
  const engine = new Engine(path.join(root, 'cpu'), key, 'synthetic-private-key', {
    candidates: [{ backend: 'metal', binary: path.join(root, 'gpu') }, { backend: 'cpu', binary: path.join(root, 'cpu') }],
    now: () => state.now,
    probe: async () => { state.probes++; return state.present ? [{ id: 'MTL0', name: 'Synthetic GPU' }] : []; },
    logger: { info: entry => state.logs.push(JSON.parse(entry)) },
    spawn(binary, args, settings) {
      state.launches.push(path.basename(binary));
      return spawn(process.execPath, [path.join(__dirname, 'fixtures/llama-engine.cjs'), ...args],
        { ...settings, env: { ...settings.env, FAKE_LLAMA_MODE: state.mode } });
    }, ...options,
  });
  t.after(() => engine.stop());
  await engine.start(path.join(root, 'synthetic.gguf'), { startupTimeout: fixtureStartupTimeout });
  return { engine, state };
}

test('GPU watchdog recovers from an initially missing GPU and from an inference fallback', async t => {
  const { engine, state } = await recoveryFixture(t);
  assert.equal(engine.acceleration().backend, 'cpu');
  assert.equal(engine.acceleration().gpu_seen, false);
  state.present = true; state.now += GPU_CHECK_INTERVAL;
  assert.equal(await engine.recoverGPU(), true);
  assert.equal(engine.acceleration().backend, 'metal');
  assert.equal(engine.acceleration().gpu_layers, 9);
  assert.equal(engine.acceleration().gpu_seen, true);
  assert.equal(engine.acceleration().fallback_reason, '');
  await engine.restartCPU();
  assert.equal(engine.recoveryDue(), false);
  state.now += GPU_CHECK_INTERVAL;
  assert.equal(await engine.recoverGPU(), true);
  assert.equal((await engine.encode(['Synthetic text'])).data.length, 1);
  assert.deepEqual(state.launches, ['cpu', 'gpu', 'cpu', 'gpu']);
  assert.equal(state.logs.filter(row => row.event === 'local model GPU restored').length, 2);
  assert.ok(!JSON.stringify(state.logs).includes('synthetic.gguf'));
});

for (const mode of ['startup-failure', 'inference-failure', 'zero-offload']) {
  test(`GPU watchdog restores working CPU and backs off after ${mode}`, async t => {
    const { engine, state } = await recoveryFixture(t);
    state.present = true; state.mode = mode; state.now += GPU_CHECK_INTERVAL;
    assert.equal(await engine.recoverGPU(), false);
    assert.equal(engine.acceleration().backend, 'cpu');
    assert.equal(engine.acceleration().gpu_layers, 0);
    assert.equal(engine.acceleration().recovery_failures, 1);
    assert.equal((await engine.encode(['Synthetic text'])).data.length, 1);
    const probes = state.probes;
    state.now += GPU_CHECK_INTERVAL;
    assert.equal(await engine.recoverGPU(), false);
    assert.equal(state.probes, probes);
    state.mode = 'success'; state.now += GPU_CHECK_INTERVAL;
    assert.equal(await engine.recoverGPU(), true);
    assert.equal(engine.acceleration().recovery_failures, 0);
  });
}

test('absent GPU is periodically rechecked with a bounded backoff and never restarts CPU', async t => {
  const { engine, state } = await recoveryFixture(t);
  for (let attempt = 0; attempt < 8; attempt++) {
    state.now = Date.parse(engine.acceleration().next_gpu_check_at);
    assert.equal(await engine.recoverGPU(), false);
    assert.ok(Date.parse(engine.acceleration().next_gpu_check_at) - state.now <= 300000);
  }
  assert.equal(state.probes, 9); assert.deepEqual(state.launches, ['cpu']);
});

test('explicit CPU mode never probes or enables GPU', async t => {
  const { engine, state } = await recoveryFixture(t, { acceleration: 'cpu' });
  state.present = true; state.now += 600000;
  assert.equal(await engine.recoverGPU(), false);
  assert.equal(state.probes, 0); assert.equal(engine.acceleration().next_gpu_check_at, null);
});

test('concurrent GPU checks share one attempt; shutdown during discovery cannot resurrect a child', async t => {
  let release; const gate = new Promise(resolve => { release = resolve; });
  const { engine, state } = await recoveryFixture(t);
  state.now += GPU_CHECK_INTERVAL;
  engine.options.probe = async () => { await gate; return [{ id: 'MTL0', name: 'Synthetic GPU' }]; };
  const a = engine.recoverGPU(), b = engine.recoverGPU();
  assert.equal(a, b);
  const stopped = engine.stop(); release();
  assert.equal(await a, false); await stopped;
  assert.deepEqual(state.launches, ['cpu']);
  assert.equal(await engine.recoverGPU(), false);
});
