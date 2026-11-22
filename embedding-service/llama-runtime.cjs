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
const backends = new Set(['cpu', 'metal', 'cuda', 'rocm', 'vulkan']);
const GPU_CHECK_INTERVAL = 30000;

function failureCategory(status, message = '') {
  if (/out of memory|failed to allocate|allocation failed/i.test(message)) return 'out_of_memory';
  if (/context.{0,40}(exceed|large|limit)|exceed.{0,40}context|too many tokens/i.test(message)) return 'context_limit';
  if (/batch|ubatch|non.causal/i.test(message)) return 'batch_limit';
  if (status === 400 || status === 422) return 'invalid_request';
  if (status === 401 || status === 403) return 'authentication_failed';
  if (status === 404) return 'endpoint_or_model_missing';
  if (status === 429) return 'overloaded';
  return status ? 'engine_unavailable' : 'transport_or_response_error';
}
async function boundedErrorText(response) {
  const reader = response.body?.getReader();
  if (!reader) return '';
  const parts = []; let size = 0;
  // A broken error response must not occupy an inference slot indefinitely.
  const timer = setTimeout(() => { void reader.cancel().catch(() => {}); }, 2000);
  try {
    for (;;) {
      const { value, done } = await reader.read(); if (done) break;
      size += value.length; if (size > 16384) break;
      parts.push(Buffer.from(value));
    }
    return Buffer.concat(parts).toString('utf8');
  } finally { clearTimeout(timer); await reader.cancel().catch(() => {}); }
}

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
function environment(candidate) {
  const directory = path.dirname(candidate.binary);
  const libraries = [directory];
  if (candidate.backend === 'rocm' && process.platform === 'linux') libraries.push('/opt/rocm/lib', '/opt/rocm/lib64');
  if (process.env.LD_LIBRARY_PATH) libraries.push(process.env.LD_LIBRARY_PATH);
  return { ...process.env, PATH: directory + path.delimiter + (process.env.PATH || ''),
    ...(process.platform === 'linux' ? { LD_LIBRARY_PATH: libraries.join(':') } : {}) };
}
async function available(candidate) {
  try {
    const { stdout } = await execute(candidate.binary, ['--list-devices'], {
      env: environment(candidate), timeout: 30000, maxBuffer: 512 * 1024, windowsHide: true,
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
    this.now = options.now || Date.now; this.gpuSeen = false; this.recoveryFailures = 0;
  }
  acceleration() {
    return { requested: this.options.acceleration || process.env.LLAMA_ACCELERATION || 'auto',
      backend: this.activeBackend, devices: this.selectedDevices, gpu_layers: this.gpuLayers,
      total_layers: this.totalLayers, fallback_reason: this.fallbackReason || '',
      gpu_seen: this.gpuSeen, recovering: !!this.recovery,
      last_gpu_check_at: this.lastGPUCheck === undefined ? null : new Date(this.lastGPUCheck).toISOString(),
      next_gpu_check_at: this.recoveryDueTime === undefined || this.accelerationMode() === 'cpu' ? null : new Date(this.recoveryDueTime).toISOString(),
      recovery_failures: this.recoveryFailures };
  }
  diagnostics() {
    const child = this.child;
    return { running: !!child && child.exitCode === null && child.signalCode === null, pid: child?.pid || null, exit_code: child?.exitCode ?? null,
      task: this.settings?.task || 'embedding', context_length: this.settings?.context || ((this.settings?.task === 'chat') ? 16384 : 8192),
      parallel: this.settings?.parallel || 1, batch_size: this.settings?.task === 'chat' ? 512 : 8192,
      ubatch_size: this.settings?.task === 'chat' ? 256 : 8192, pooling: this.settings?.task === 'chat' ? null : 'mean',
      acceleration: this.acceleration(), available_backends: (this.candidates || []).map(c => c.backend), last_error: this.lastError || null,
      failure_count: this.failureCount || 0, last_success_at: this.lastSuccess || null };
  }
  recordFailure(status = null, category = failureCategory(status)) {
    this.failureCount = (this.failureCount || 0) + 1;
    this.lastError = { at: new Date().toISOString(), http_status: status, category };
    this.logEvent('request_failed', { http_status: status, category }, 'ERROR');
    return this.lastError;
  }
  async recordHTTPFailure(response) {
    // Classify a bounded body, then discard it. It may contain user input.
    let text = ''; try { text = await boundedErrorText(response); } catch {}
    return this.recordFailure(response.status, failureCategory(response.status, text));
  }
  accelerationMode() { return this.options.acceleration || process.env.LLAMA_ACCELERATION || 'auto'; }
  logEvent(event, fields = {}, level = 'INFO') {
    this.options.journal?.record(event, { task: this.settings?.task === 'chat' ? 'generation' : 'embedding',
      backend: this.activeBackend, pid: this.child?.pid, ...fields }, level);
  }
  recoveryDue() {
    return !this.closed && this.accelerationMode() === 'auto' && this.activeBackend === 'cpu' &&
      this.candidates?.some(candidate => candidate.backend !== 'cpu') && this.now() >= this.recoveryDueTime;
  }
  logPlacement(event) {
    this.logEvent(({ 'local model CPU fallback': 'cpu_fallback', 'local model GPU restored': 'gpu_restored',
      'local model GPU recovery deferred': 'gpu_recovery_deferred' })[event], { gpu_layers: this.gpuLayers, total_layers: this.totalLayers,
      reason_code: ({ 'No compatible GPU available': 'gpu_unavailable', 'GPU initialization failed; using CPU': 'gpu_startup_failed',
        'GPU inference failed; using CPU': 'gpu_inference_failed', 'GPU memory insufficient; using CPU': 'gpu_memory_insufficient',
        'GPU recovery failed; using CPU': 'gpu_recovery_failed' })[this.fallbackReason] },
    this.activeBackend === 'cpu' ? 'WARN' : 'INFO');
    // Only placement diagnostics: never model files, prompts or engine stderr.
    (this.options.logger || console).info(JSON.stringify({ event, backend: this.activeBackend,
      gpu_layers: this.gpuLayers, gpu_seen: this.gpuSeen, recovery_failures: this.recoveryFailures,
      reason: this.fallbackReason || '', next_gpu_check_at: new Date(this.recoveryDueTime).toISOString() }));
  }
  async start(file, settings = {}) {
    this.closed = false; this.file = file; this.settings = settings; this.fallbackReason = '';
    this.recoveryDueTime = this.now() + GPU_CHECK_INTERVAL;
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
      this.gpuSeen = true;
      attemptedGPU = true;
      try { await this.launch(candidate, found); return; }
      catch { await this.stopChild(); if (this.closed) throw Error('Engine stopped'); }
    }
    this.fallbackReason = mode === 'cpu' ? '' : attemptedGPU ? 'GPU initialization failed; using CPU' : 'No compatible GPU available';
    await this.launch(this.candidates.find(candidate => candidate.backend === 'cpu'), []);
    if (mode !== 'cpu') this.logPlacement('local model CPU fallback');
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
    this.logEvent('process_starting', { pid: null, context_length: settings.context || (embedding ? 8192 : 16384), parallel: settings.parallel || 1 });
    this.child = (this.options.spawn || spawn)(candidate.binary, args, { stdio: ['ignore', 'pipe', 'pipe'], env: environment(candidate), windowsHide: true });
    const child = this.child;
    for (const stream of ['stdout', 'stderr']) {
      const output = child[stream]; if (!output) continue;
      output.setEncoding('utf8');
      const sink = this.options.journal?.stream({ task: embedding ? 'embedding' : 'generation', backend: candidate.backend, pid: child.pid }, stream);
      output.on('data', chunk => sink?.write(chunk));
      output.on('end', () => sink?.end());
    }
    child.on('error', error => this.logEvent('process_error', { pid: child.pid, backend: candidate.backend, error_code: error.code }, 'ERROR'));
    child.once('close', (code, signal) => this.logEvent('process_exit', { pid: child.pid, backend: candidate.backend, exit_code: code, signal }, code === 0 ? 'INFO' : 'WARN'));
    // Placement parsing is independent of the bounded diagnostic journal.
    let partial = '';
    this.child.stderr.setEncoding('utf8');
    this.child.stderr.on('data', chunk => {
      partial = (partial + chunk).slice(-8192);
      const match = /offloaded (\d+)\/(\d+) layers to GPU/.exec(partial);
      if (match) {
        this.gpuLayers = Number(match[1]); this.totalLayers = Number(match[2]);
        if (!this.gpuLayers) { this.activeBackend = 'cpu'; this.fallbackReason = 'GPU memory insufficient; using CPU'; }
        else this.gpuSeen = true;
      }
      const last = partial.lastIndexOf('\n'); if (last !== -1) partial = partial.slice(last + 1);
    });
    try { await once(this.child, 'spawn'); }
    catch (error) { this.logEvent('startup_failed', {}, 'ERROR'); throw error; }
    const deadline = Date.now() + (settings.startupTimeout || (embedding ? 180000 : 120000));
    try {
      while (Date.now() < deadline) {
        if (this.closed || this.child.exitCode !== null || this.child.signalCode !== null) throw Error('Embedding engine exited');
        try { const response = await fetch(this.url + '/health', { signal: AbortSignal.timeout(1000) }); const ready = response.ok; await response.body?.cancel(); if (ready) { this.logEvent('process_ready', { gpu_layers: this.gpuLayers, total_layers: this.totalLayers }); return; } } catch { /* Loading. */ }
        await delay(250);
      }
      throw Error('Local model startup timed out');
    } catch (error) { this.logEvent('startup_failed', {}, 'ERROR'); await this.stopChild(); throw error; }
  }
  async restartCPU() {
    if (this.closed) throw Error('Engine stopped');
    await this.stopChild(); this.fallbackReason = 'GPU inference failed; using CPU';
    await this.launch(this.candidates.find(candidate => candidate.backend === 'cpu'), []);
    this.recoveryDueTime = this.now() + GPU_CHECK_INTERVAL;
    this.logPlacement('local model CPU fallback');
  }
  // The owner must call this between inferences, under its queue/idle barrier.
  // Probe before retiring CPU; a failed GPU attempt restores CPU automatically.
  recoverGPU() {
    if (this.recovery) return this.recovery;
    if (!this.recoveryDue()) return Promise.resolve(false);
    this.recovery = this.tryRecoverGPU().finally(() => { this.recovery = null; });
    return this.recovery;
  }
  async tryRecoverGPU() {
    this.lastGPUCheck = this.now();
    this.recoveryDueTime = this.now() + GPU_CHECK_INTERVAL;
    let retiredCPU = false;
    try {
      for (const candidate of this.candidates) {
        if (candidate.backend === 'cpu') continue;
        const found = await (this.options.probe || available)(candidate);
        if (this.closed) return false;
        if (!found.length) continue;
        this.gpuSeen = true;
        await this.stopChild(); retiredCPU = true;
        if (this.closed) return false;
        try {
          await this.launch(candidate, found);
          if (this.gpuLayers === null || this.gpuLayers <= 0) throw Error('GPU placement not confirmed');
          if ((this.settings.task || 'embedding') === 'embedding') await this.embeddingRequest(['task: search result | query: Test document']);
          if (this.closed) return false;
          this.fallbackReason = ''; this.recoveryFailures = 0;
          this.logPlacement('local model GPU restored');
          return true;
        } catch {
          await this.stopChild();
          if (this.closed) return false;
        }
      }
    } catch {
      // Probe failures are transient, not proof that the machine has no GPU.
    }
    if (this.closed) return false;
    this.recoveryFailures++;
    this.recoveryDueTime = this.now() + Math.min(300000, GPU_CHECK_INTERVAL * 2 ** Math.min(this.recoveryFailures, 4));
    if (retiredCPU) {
      this.fallbackReason = 'GPU recovery failed; using CPU';
      await this.launch(this.candidates.find(candidate => candidate.backend === 'cpu'), []);
    }
    this.logPlacement('local model GPU recovery deferred');
    return false;
  }
  async embeddingRequest(inputs, { signal } = {}) {
    const response = await fetch(this.url + '/v1/embeddings', { method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + this.token },
      body: JSON.stringify({ input: inputs, encoding_format: 'float' }),
      signal: AbortSignal.any([AbortSignal.timeout(60000), ...(signal ? [signal] : [])]) });
    if (!response.ok) {
      const detail = await this.recordHTTPFailure(response);
      const error = Error('Embedding inference unavailable'); error.status = response.status;
      error.category = detail.category; error.recorded = true; throw error;
    }
    const result = vectors(await response.json(), inputs.length);
    this.lastSuccess = new Date().toISOString(); return result;
  }
  async encode(inputs, { signal } = {}) {
    const request = () => this.embeddingRequest(inputs, { signal });
    try { return await request(); }
    catch (error) {
      if (!error.recorded && !signal?.aborted) this.recordFailure(error.status || null);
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
  async stop() { this.closed = true; await this.stopChild(); await this.recovery; }
}

// One watchdog for the whole llama.cpp service, independent of model identity.
// Owners supply safe queue boundaries; the watchdog never interrupts inference.
class AccelerationMonitor {
  constructor(owners, { now = Date.now } = {}) { this.owners = owners; this.now = now; this.gpuSeen = false; }
  start() {
    if (this.timer || this.closed) return;
    this.timer = setInterval(() => { void this.check(); }, GPU_CHECK_INTERVAL); this.timer.unref();
  }
  check() {
    if (this.closed) return Promise.resolve();
    if (this.checking) return this.checking;
    this.lastChecked = this.now();
    this.checking = Promise.allSettled(this.owners.map(owner => {
      try { return owner.checkAcceleration(); } catch (error) { return Promise.reject(error); }
    }))
      .finally(() => { this.checking = null; });
    return this.checking;
  }
  status() {
    const placements = this.owners.filter(owner => {
      const engine = owner.engine, child = engine?.child;
      return engine && !engine.closed && (!child || (child.exitCode === null && child.signalCode === null));
    }).map(owner => owner.engine.acceleration());
    this.gpuSeen ||= placements.some(p => p.gpu_seen || p.gpu_layers > 0);
    const gpu = placements.filter(p => p.backend !== 'cpu' && p.gpu_layers > 0).length;
    const fallback = placements.filter(p => p.backend === 'cpu' && p.requested !== 'cpu').length;
    const unknown = placements.filter(p => p.backend !== 'cpu' && !(p.gpu_layers > 0)).length;
    const recovering = placements.some(p => p.recovering) || this.owners.some(owner => !owner.closed && (owner.accelerationPending || owner.accelerationCheck || owner.recovering));
    return { state: recovering ? 'recovering' : fallback ? 'cpu_fallback' : unknown ? 'gpu_unconfirmed' : gpu ? 'gpu' : placements.length ? 'cpu_requested' : 'idle',
      check_interval_seconds: GPU_CHECK_INTERVAL / 1000,
      last_checked_at: this.lastChecked === undefined ? null : new Date(this.lastChecked).toISOString(),
      running_engines: placements.length, gpu_engines: gpu, cpu_fallback_engines: fallback, unconfirmed_engines: unknown,
      gpu_seen: this.gpuSeen, backends: [...new Set(placements.map(p => p.backend))] };
  }
  async stop() { this.closed = true; clearInterval(this.timer); this.timer = null; await this.checking; }
}
module.exports = { Engine, AccelerationMonitor, devices, variants, available, vectors, GPU_CHECK_INTERVAL };
