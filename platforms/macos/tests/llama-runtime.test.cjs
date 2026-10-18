'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { Engine, devices, variants } = require('../../../embedding-service/llama-runtime.cjs');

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
    await engine.start(path.join(root, 'synthetic.gguf'), { startupTimeout: 5000 });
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
