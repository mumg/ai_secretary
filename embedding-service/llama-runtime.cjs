'use strict';
// Shared process lifecycle for the bundled embedding and generation engines.
const fs = require('node:fs/promises');
const path = require('node:path');
const net = require('node:net');
const { spawn, execFile } = require('node:child_process');
const { promisify } = require('node:util');
const { once } = require('node:events');
const execute = promisify(execFile);
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const backends = new Set(['cpu', 'metal', 'cuda', 'vulkan']);

function devices(text) {
  const section = String(text).split('Available devices:')[1] || '';
  return [...section.matchAll(/^\s+([\w.-]+): (.*?) \((\d+) MiB, (\d+) MiB free\)\s*$/gm)]
    .filter(match => !/llvmpipe|lavapipe|swiftshader|software rasterizer/i.test(match[2]))
    .map(match => ({ id: match[1], name: match[2], memory: Number(match[3]) * 1024 ** 2, free_memory: Number(match[4]) * 1024 ** 2 }));
}
function vectors(data, count) {
  const indexes = new Set();
  if (!Array.isArray(data.data) || data.data.length !== count) throw Error('Invalid embeddings');
  for (const row of data.data) {
    if (!Number.isInteger(row.index) || row.index < 0 || row.index >= count || indexes.has(row.index) ||
        !Array.isArray(row.embedding) || row.embedding.length !== 768 ||
        row.embedding.some(v => !Number.isFinite(v)) || !row.embedding.some(v => v !== 0)) throw Error('Invalid embeddings');
    indexes.add(row.index);
  }
  return data;
}
async function variants(binary) {
  const directory = path.dirname(binary);
  let manifest;
  try { manifest = JSON.parse(await fs.readFile(path.join(directory, 'engines.json'), 'utf8')); }
  catch (error) { if (error.code === 'ENOENT') return [{ backend: 'cpu', binary }]; throw error; }
  if (!Array.isArray(manifest) || !manifest.length || !manifest.some(item => item.backend === 'cpu')) throw Error('Invalid engine manifest');
  return manifest.map(item => {
    if (!backends.has(item.backend) || typeof item.binary !== 'string' || !item.binary ||
        path.isAbsolute(item.binary) || /^[A-Za-z]:/.test(item.binary) || item.binary.split(/[\\/]/).some(part => !part || part === '..' || part === '.') || /[\0\r\n]/.test(item.binary))
      throw Error('Invalid engine manifest');
    return { backend: item.backend, binary: path.join(directory, item.binary) };
  });
}
function environment(binary) {
  const directory = path.dirname(binary);
  return { ...process.env, PATH: directory + path.delimiter + (process.env.PATH || ''),
    ...(process.platform === 'linux' ? { LD_LIBRARY_PATH: directory + (process.env.LD_LIBRARY_PATH ? ':' + process.env.LD_LIBRARY_PATH : '') } : {}) };
}
async function available(candidate) {
  try {
    const { stdout } = await execute(candidate.binary, ['--list-devices'], {
      env: environment(candidate.binary), timeout: 30000, maxBuffer: 512 * 1024, windowsHide: true,
    });
    const prefix = candidate.backend === 'metal' ? 'mtl' : candidate.backend;
    return devices(stdout).filter(device => device.id.toLowerCase().startsWith(prefix));
  } catch { return []; }
}
async function port() {
  const server = net.createServer(); server.listen(0, '127.0.0.1'); await once(server, 'listening');
  const value = server.address().port; await new Promise(resolve => server.close(resolve)); return value;
}

class Engine {
  constructor(binary, keyFile, token, options = {}) {
    Object.assign(this, { binary, keyFile, token, options });
    this.activeBackend = 'cpu'; this.gpuLayers = 0; this.totalLayers = null; this.selectedDevices = [];
  }
  acceleration() {
    return { requested: this.options.acceleration || process.env.LLAMA_ACCELERATION || 'auto',
      backend: this.activeBackend, devices: this.selectedDevices, gpu_layers: this.gpuLayers,
      total_layers: this.totalLayers, fallback_reason: this.fallbackReason || '' };
  }
  async start(file, settings = {}) {
    this.closed = false; this.file = file; this.settings = settings; this.fallbackReason = '';
    this.candidates = this.options.candidates || await variants(this.binary);
    const mode = this.acceleration().requested;
    if (!['auto', 'cpu'].includes(mode)) throw Error('Invalid acceleration mode');
    let attemptedGPU = false;
    for (const candidate of this.candidates) {
      if (this.closed) throw Error('Engine stopped');
      if (candidate.backend === 'cpu') continue;
      if (mode === 'cpu') break;
      const found = await (this.options.probe || available)(candidate);
      if (this.closed) throw Error('Engine stopped');
      if (!found.length) continue;
      attemptedGPU = true;
      try { await this.launch(candidate, found); return; }
      catch { await this.stopChild(); if (this.closed) throw Error('Engine stopped'); }
    }
    this.fallbackReason = mode === 'cpu' ? '' : attemptedGPU ? 'GPU initialization failed; using CPU' : 'No compatible GPU available';
    await this.launch(this.candidates.find(candidate => candidate.backend === 'cpu'), []);
  }
  async launch(candidate, found) {
    if (!candidate) throw Error('CPU fallback engine missing');
    const settings = this.settings;
    const listen = await port(); this.url = `http://127.0.0.1:${listen}`;
    this.activeBackend = candidate.backend; this.selectedBackend = candidate.backend; this.selectedDevices = found;
    this.gpuLayers = candidate.backend === 'cpu' ? 0 : null; this.totalLayers = null;
    const embedding = (settings.task || 'embedding') === 'embedding';
    const args = ['--model', this.file, '--host', '127.0.0.1', '--port', String(listen),
      '--ctx-size', String((settings.context || (embedding ? 8192 : 16384)) * (embedding ? 1 : (settings.parallel || 1))),
      '--parallel', String(settings.parallel || 1), '--gpu-layers', candidate.backend === 'cpu' ? '0' : 'auto',
      '--device', candidate.backend === 'cpu' ? 'none' : found.map(device => device.id).join(','),
      '--threads', '4', '--no-webui', '--verbosity', '4', '--api-key-file', this.keyFile];
    if (embedding) args.push('--embedding', '--pooling', 'mean', '--batch-size', '8192', '--ubatch-size', '8192');
    else args.push('--jinja', '--alias', settings.model, '--batch-size', '512', '--ubatch-size', '256');
    this.child = (this.options.spawn || spawn)(candidate.binary, args, { stdio: ['ignore', 'ignore', 'pipe'], env: environment(candidate.binary), windowsHide: true });
    // Keep only placement numbers, never engine logs, model paths or prompts.
    let partial = '';
    this.child.stderr.setEncoding('utf8');
    this.child.stderr.on('data', chunk => {
      partial = (partial + chunk).slice(-8192);
      const match = /offloaded (\d+)\/(\d+) layers to GPU/.exec(partial);
      if (match) {
        this.gpuLayers = Number(match[1]); this.totalLayers = Number(match[2]);
        if (!this.gpuLayers) { this.activeBackend = 'cpu'; this.fallbackReason = 'GPU memory insufficient; using CPU'; }
      }
      const last = partial.lastIndexOf('\n'); if (last !== -1) partial = partial.slice(last + 1);
    });
    await once(this.child, 'spawn');
    const deadline = Date.now() + (settings.startupTimeout || (embedding ? 180000 : 120000));
    try {
      while (Date.now() < deadline) {
        if (this.closed || this.child.exitCode !== null || this.child.signalCode !== null) throw Error('Embedding engine exited');
        try { const response = await fetch(this.url + '/health', { signal: AbortSignal.timeout(1000) }); const ready = response.ok; await response.body?.cancel(); if (ready) return; } catch { /* Loading. */ }
        await delay(250);
      }
      throw Error('Local model startup timed out');
    } catch (error) { await this.stopChild(); throw error; }
  }
  async restartCPU() {
    if (this.closed) throw Error('Engine stopped');
    await this.stopChild(); this.fallbackReason = 'GPU inference failed; using CPU';
    await this.launch(this.candidates.find(candidate => candidate.backend === 'cpu'), []);
  }
  async encode(inputs, { signal } = {}) {
    const request = async () => {
      const response = await fetch(this.url + '/v1/embeddings', { method: 'POST',
        headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + this.token },
        body: JSON.stringify({ input: inputs, encoding_format: 'float' }),
        signal: AbortSignal.any([AbortSignal.timeout(60000), ...(signal ? [signal] : [])]) });
      if (!response.ok) { const error = Error('Embedding inference unavailable'); error.status = response.status; throw error; }
      return vectors(await response.json(), inputs.length);
    };
    try { return await request(); }
    catch (error) {
      if (signal?.aborted || this.closed || this.selectedBackend === 'cpu' || (error.status >= 400 && error.status < 500)) throw error;
      await this.restartCPU(); signal?.throwIfAborted(); return request();
    }
  }
  async stopChild() {
    const child = this.child;
    if (!child || child.exitCode !== null || child.signalCode !== null) return;
    const ended = once(child, 'close'); child.kill('SIGTERM');
    const timer = setTimeout(() => child.kill('SIGKILL'), 5000);
    try { await ended; } finally { clearTimeout(timer); }
  }
  async stop() { this.closed = true; await this.stopChild(); }
}
module.exports = { Engine, devices, variants, available, vectors };
