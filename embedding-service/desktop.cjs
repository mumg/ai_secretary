'use strict';
// Local supervisor: packaged engine, explicit model downloads, transactional updates.
const fs = require('node:fs/promises');
const { createReadStream } = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const http = require('node:http');
const { Engine, vectors, AccelerationMonitor } = require('./llama-runtime.cjs');
const { LocalMaintenance } = require('./local-maintenance.cjs');
const REPO = 'ggml-org/embeddinggemma-2-GGUF';
const FILE = 'embeddinggemma-2-BF16.gguf';
const Q8_FILE = 'embeddinggemma-2-Q8_0.gguf';
const MODEL = 'google/embeddinggemma-2';
const variantCatalog = require('./embedding-models.json');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
async function hash(file) { const h = crypto.createHash('sha256'); for await (const part of createReadStream(file)) h.update(part); return h.digest('hex'); }
async function atomic(file, value) {
  const temp = file + '.' + crypto.randomUUID() + '.tmp';
  try { await fs.writeFile(temp, JSON.stringify(value), { mode: 0o600 }); await fs.rename(temp, file); }
  finally { await fs.rm(temp, { force: true }); }
}
function validate(meta) {
  if (meta.model !== MODEL || meta.repo !== REPO || ![FILE, Q8_FILE].includes(meta.filename) ||
      !/^[a-f0-9]{40}$/.test(meta.revision) || !/^[a-f0-9]{64}$/.test(meta.sha256) ||
      !Number.isSafeInteger(meta.bytes) || meta.bytes < 1 || meta.bytes > 2 * 1024 ** 3)
    throw Error('Invalid model manifest');
  return meta;
}
async function secureFetch(url, options = {}) {
  // No credentials leave the machine. Only HTTPS redirects are followed.
  for (let i = 0; i < 8; i++) {
    if (new URL(url).protocol !== 'https:') throw Error('HTTPS required');
    const response = await fetch(url, { ...options, redirect: 'manual' });
    if ([301, 302, 303, 307, 308].includes(response.status)) {
      const next = response.headers.get('location'); await response.body?.cancel();
      if (!next) throw Error('Invalid redirect'); url = new URL(next, url).href; continue;
    }
    if (!response.ok) { await response.body?.cancel(); throw Error('Model download unavailable'); }
    return response;
  }
  throw Error('Too many redirects');
}
async function latest() {
  const response = await secureFetch(`https://huggingface.co/api/models/${REPO}?blobs=true`, { signal: AbortSignal.timeout(30000) });
  const data = await response.json();
  const file = data.siblings?.find(f => f.rfilename === FILE);
  return validate({ model: MODEL, repo: REPO, filename: FILE, revision: data.sha, sha256: file?.lfs?.sha256, bytes: file?.lfs?.size });
}
async function download(meta, destination, progress) {
  validate(meta);
  const temp = destination + '.partial';
  const response = await secureFetch(`https://huggingface.co/${REPO}/resolve/${meta.revision}/${meta.filename}`, { signal: AbortSignal.timeout(30 * 60 * 1000) });
  const output = await fs.open(temp, 'w', 0o600);
  let bytes = 0; const digest = crypto.createHash('sha256');
  try {
    for await (const chunk of response.body) {
      bytes += chunk.length;
      if (bytes > meta.bytes) throw Error('Model size mismatch');
      digest.update(chunk); await output.writeFile(chunk); progress(bytes, meta.bytes);
    }
    if (bytes !== meta.bytes || digest.digest('hex') !== meta.sha256) throw Error('Model checksum mismatch');
    await output.sync(); await output.close(); await fs.rename(temp, destination);
  } finally { await output.close().catch(() => {}); await fs.rm(temp, { force: true }); }
}
// Queue individual sequences, rather than whole batches. A search can run
// after the current index chunk, without competing engine requests or abandoned
// batches filling the engine's internal queue. Periodically admit background
// work even when interactive queries keep arriving.
class InferenceQueue {
  constructor() { this.pending = []; this.running = false; this.interactiveRun = 0; }
  run(action, { signal, priority }) {
    signal.throwIfAborted();
    if (this.pending.length >= 64) return Promise.reject(Error('Embedding queue is full'));
    return new Promise((resolve, reject) => {
      const job = { action, signal, priority, resolve, reject };
      job.abort = () => {
        const index = this.pending.indexOf(job);
        if (index !== -1) { this.pending.splice(index, 1); reject(signal.reason); }
      };
      signal.addEventListener('abort', job.abort, { once: true });
      this.pending.push(job); void this.drain();
    });
  }
  async drain() {
    if (this.running) return;
    this.running = true;
    try {
      while (this.pending.length) {
        const preferred = this.interactiveRun >= 4 ? 'background' : 'interactive';
        const index = this.pending.findIndex(job => job.priority === preferred);
        const [job] = this.pending.splice(index === -1 ? 0 : index, 1);
        job.signal.removeEventListener('abort', job.abort);
        this.interactiveRun = job.priority === 'interactive' ? this.interactiveRun + 1 : 0;
        try { job.signal.throwIfAborted(); job.resolve(await job.action()); }
        catch (error) { job.reject(error); }
      }
    } finally { this.running = false; }
  }
}
class Manager {
  constructor({ bundle, data, keyFile, engineFactory, journal, discover = latest, fetchModel = download, catalog = variantCatalog.models }) {
    Object.assign(this, { bundle, data, keyFile, engineFactory, journal, discover, fetchModel });
    this.state = { state: 'starting', ready: false, candidate: null, error: '', downloaded: 0, total: 0 };
    this.requests = 0; this.busy = false;
    this.inference = new InferenceQueue(); this.shutdown = new AbortController();
    this.engines = new Set();
    this.enabled = true; this.work = new AbortController();
    this.variants = catalog.map(model => ({ ...validate(model) }));
    this.installedVariants = new Set(); this.variantProgress = null;
  }
  // Retain the original encoder profile across CPU/GPU placement: weights and
  // vector semantics are the same. Runtime placement is reported separately.
  profile(meta) { return `${MODEL}:${meta.sha256}:${this.manifest.engine}:768:mean-v1`; }
  async init({ lazy = false } = {}) {
    this.manifest = JSON.parse(await fs.readFile(path.join(this.bundle, 'model.json'))); validate(this.manifest);
    this.token = (await fs.readFile(this.keyFile, 'utf8')).trim(); if (this.token.length < 32) throw Error('Missing local service key');
    this.engineFactory ||= () => new Engine(path.join(this.bundle, 'engine', process.platform === 'win32' ? 'llama-server.exe' : 'llama-server'), this.keyFile, this.token, { journal: this.journal });
    await fs.mkdir(this.data, { recursive: true, mode: 0o700 });
    await this.seedBundledModel();
    for (const model of this.variants) {
      try { if ((await fs.stat(this.variantFile(model))).size === model.bytes) this.installedVariants.add(model.id); }
      catch (error) { if (error.code !== 'ENOENT') throw error; }
    }
    let meta = this.manifest, file = this.variantFile(this.manifest);
    try {
      const saved = validate(JSON.parse(await fs.readFile(path.join(this.data, 'active.json'))));
      if (saved.filename !== FILE && !this.variants.some(model => model.filename === saved.filename && model.sha256 === saved.sha256 && model.revision === saved.revision)) throw Error('Unknown embedding variant');
      const cached = path.join(this.data, saved.sha256 + '.gguf');
      meta = saved; file = cached;
    } catch (error) { if (error.code !== 'ENOENT') this.state.error = 'Saved model unavailable; select a downloaded model'; }
    this.active = meta; this.file = file; this.describe(meta);
    try { if ((await fs.stat(file)).size === meta.bytes) this.installedVariants.add(this.variantID(meta)); }
    catch (error) { if (error.code !== 'ENOENT') throw error; }
    try { this.enabled = JSON.parse(await fs.readFile(path.join(this.data, 'runtime.json'))).enabled !== false; }
    catch (error) { if (error.code !== 'ENOENT') throw Error('Invalid embedding runtime settings'); }
    this.initialized = true;
    this.state.state = !this.enabled ? 'disabled' : this.installedVariants.has(this.variantID(meta)) ? 'idle' : 'missing';
    if (!lazy && this.enabled && this.state.state === 'idle') await this.ensureReady();
  }
  describe(meta) {
    Object.assign(this.state, { model: MODEL, revision: meta.revision, profile: this.profile(meta), engine: this.manifest.engine.replace(/-cpu$/, ''), bytes: meta.bytes });
  }
  variantID(meta) { return meta.filename === Q8_FILE ? 'embeddinggemma-2-q8-0' : 'embeddinggemma-2-bf16'; }
  variant(id) {
    const model = this.variants.find(item => item.id === id);
    if (!model) throw Error('Unknown embedding model');
    return this.active && this.variantID(this.active) === id && this.active.sha256 !== model.sha256 ? this.active : model;
  }
  variantFile(model) { return path.join(this.data, model.sha256 + '.gguf'); }
  async seedBundledModel() {
    const bundled = path.join(this.bundle, 'model.gguf');
    let info;
    try { info = await fs.lstat(bundled); }
    catch (error) { if (error.code === 'ENOENT') return; throw error; }
    if (!info.isFile() || info.isSymbolicLink() || info.size !== this.manifest.bytes) throw Error('Invalid bundled embedding model');
    const marker = path.join(this.data, 'bundled-' + this.manifest.sha256 + '.json');
    try { await fs.access(marker); return; }
    catch (error) { if (error.code !== 'ENOENT') throw error; }
    const destination = this.variantFile(this.manifest);
    try {
      await fs.access(destination);
      // A cached/updated model and explicit activation/deactivation remain the
      // user's choice. Never overwrite them on an application upgrade.
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
      const temporary = destination + '.' + crypto.randomUUID() + '.tmp';
      try {
        await fs.copyFile(bundled, temporary);
        if ((await fs.stat(temporary)).size !== this.manifest.bytes || await hash(temporary) !== this.manifest.sha256) throw Error('Bundled model checksum mismatch');
        await fs.chmod(temporary, 0o600);
        await fs.rename(temporary, destination);
      } finally { await fs.rm(temporary, { force: true }); }
    }
    // Deleting the model later must survive a restart, even when weights are
    // still present in the installed application's bundle.
    await atomic(marker, { sha256: this.manifest.sha256 });
  }
  async load() {
    const meta = this.active, file = this.file;
    this.state.state = 'starting';
    try {
      if (await hash(file) !== meta.sha256) throw Error('Model checksum mismatch');
      await this.activate(meta, file);
    }
    catch (error) {
      this.state.ready = false; this.state.state = error.code === 'ENOENT' ? 'missing' : 'failed';
      this.state.error = ['Local model startup timed out', 'Embedding engine exited', 'Model checksum mismatch'].includes(error.message)
        ? error.message : 'Embedding model startup failed';
      throw Error(this.state.error);
    }
  }
  async ensureReady() {
    if (!this.enabled || this.closed) throw Error('Built-in embeddings disabled');
    if (!this.installedVariants.has(this.variantID(this.active))) throw Error('Embedding model not downloaded');
    if (this.engine && this.state.ready) return;
    if (!this.starting) this.starting = this.load().finally(() => { this.starting = null; });
    await this.starting;
    if (!this.enabled || this.closed) throw Error('Built-in embeddings disabled');
  }
  setEnabled(enabled) {
    if (this.maintenance) throw Error('Model maintenance in progress');
    const operation = (this.toggling || Promise.resolve()).then(() => this.toggleEnabled(enabled));
    this.toggling = operation.catch(() => {}); return operation;
  }
  async toggleEnabled(enabled) {
    await atomic(path.join(this.data, 'runtime.json'), { enabled });
    const wasEnabled = this.enabled;
    this.enabled = enabled;
    if (!enabled) {
      this.work.abort(Error('Built-in embeddings disabled'));
      await this.starting?.catch(() => {});
      while (this.requests) await delay(20);
      await this.engine?.stop(); this.engines.delete(this.engine); this.engine = null;
      this.state.ready = false; this.state.state = 'disabled';
    } else {
      if (!wasEnabled) this.work = new AbortController();
      if (!this.engine) { this.state.ready = false; this.state.state = this.installedVariants.has(this.variantID(this.active)) ? 'idle' : 'missing'; }
    }
    return this.status();
  }
  async activate(meta, file, persist = false) {
    const next = this.engineFactory();
    this.engines.add(next);
    try {
      await next.start(file); vectors(await next.encode(['task: search result | query: Test document']), 1);
      if (this.closed || !this.enabled) throw Error('Built-in embeddings disabled');
      // Do not retire an engine while an embedding batch is using it.
      while (this.requests) await delay(20);
      if (persist) await atomic(path.join(this.data, 'active.json'), meta);
      const old = this.engine; this.engine = next; this.active = meta; this.file = file;
      this.describe(meta); Object.assign(this.state, { ready: true, state: 'ready', error: '' });
      await old?.stop();
      this.engines.delete(old);
    } catch (error) { this.lastEngineDiagnostics = next.diagnostics?.(); await next.stop(); this.engines.delete(next); throw error; }
  }
  status() {
    const selected = this.variantID(this.active || this.manifest);
    const loaded = this.enabled && this.state.ready && this.engine ? selected : null;
    const models = this.variants.map(model => ({ id: model.id, label: model.label,
      bytes: model.bytes, installed: this.installedVariants.has(model.id), bundled: false,
      ...(this.variantProgress?.id === model.id ? this.variantProgress : {}) }));
    return { managed: true, busy: this.busy, enabled: this.enabled, selected_model: selected, loaded_model: loaded,
      models, active_requests: this.requests, ...this.state, acceleration: this.engine?.acceleration?.() || null };
  }
  downloadVariant(id) {
    const model = this.variant(id);
    if (this.closed || this.busy || this.maintenance) throw Error('Model operation already running');
    if (this.installedVariants.has(id)) return this.status();
    this.busy = true;
    this.variantProgress = { id, state: 'downloading', downloaded: 0, total: model.bytes, error: '' };
    this.variantPending = (async () => {
      try {
        await this.fetchModel(model, this.variantFile(model), (downloaded, total) => Object.assign(this.variantProgress, { downloaded, total }));
        this.installedVariants.add(id); this.variantProgress.state = 'installed';
        if (this.enabled && this.variantID(this.active) === id && !this.state.ready) this.state.state = 'idle';
      } catch {
        this.variantProgress.state = 'failed'; this.variantProgress.error = 'Model download failed; retry installation';
      } finally { this.busy = false; }
    })();
    return this.status();
  }
  async activateVariant(id) {
    if (this.closed || this.busy || this.maintenance) throw Error('Model operation already running');
    const meta = this.variant(id);
    if (!this.installedVariants.has(id)) throw Error('Model not installed');
    const file = this.variantFile(meta);
    if (this.enabled && this.state.ready && this.variantID(this.active) === id) return this.status();
    this.busy = true;
    const wasEnabled = this.enabled;
    try {
      if (!wasEnabled) await this.setEnabled(true);
      if (await hash(file) !== meta.sha256) throw Error('Model checksum mismatch');
      await this.activate(meta, file, true);
      return this.status();
    } catch (error) {
      if (!wasEnabled) await this.setEnabled(false);
      throw error;
    } finally { this.busy = false; }
  }
  async deactivateVariant(id) {
    if (this.closed || this.busy || this.maintenance) throw Error('Model operation already running');
    if (this.variantID(this.active) !== id) throw Error('Model is not selected');
    await this.setEnabled(false);
    return this.status();
  }
  async removeVariant(id) {
    const model = this.variant(id);
    if (this.closed || this.busy || this.maintenance || (this.variantID(this.active) === id && this.state.ready)) throw Error('Model is active or busy');
    await fs.rm(this.variantFile(model), { force: true });
    this.installedVariants.delete(id);
    if (this.variantID(this.active) === id) this.state.state = this.enabled ? 'missing' : 'disabled';
    if (this.variantProgress?.id === id) this.variantProgress = null;
    return this.status();
  }
  async check() {
    if (this.busy || this.maintenance) throw Error('Model operation already running');
    if (this.variantID(this.active) !== 'embeddinggemma-2-bf16') throw Error('Select BF16 to check its updates');
    this.busy = true; this.state.error = '';
    try { const meta = await this.discover(); validate(meta); this.state.checked = true; this.state.candidate = meta.sha256 === this.active.sha256 ? null : meta; return this.status(); }
    catch { this.state.error = 'Update check failed; current model retained'; throw Error(this.state.error); }
    finally { this.busy = false; }
  }
  update() {
    if (!this.enabled) throw Error('Built-in embeddings disabled');
    if (this.busy || this.maintenance) throw Error('Model operation already running');
    if (!this.state.candidate) throw Error('Check for a model update first');
    this.busy = true; const meta = this.state.candidate;
    Object.assign(this.state, { state: 'downloading', error: '', downloaded: 0, total: meta.bytes });
    this.pending = (async () => {
      const file = path.join(this.data, meta.sha256 + '.gguf');
      try {
        await this.fetchModel(meta, file, (downloaded, total) => Object.assign(this.state, { downloaded, total }));
        this.installedVariants.add('embeddinggemma-2-bf16');
        if (this.enabled) { this.state.state = 'validating'; await this.activate(meta, file, true); }
        else { await atomic(path.join(this.data, 'active.json'), meta); this.active = meta; this.file = file; this.describe(meta); this.state.state = 'disabled'; }
        this.state.candidate = null;
        // Retain only the active download; the offline bundle is always the fallback.
        const retained = new Set([path.basename(file), ...this.variants.filter(model => this.installedVariants.has(model.id)).map(model => path.basename(this.variantFile(this.variant(model))))]);
        for (const name of await fs.readdir(this.data)) if (/^[a-f0-9]{64}\.gguf$/.test(name) && !retained.has(name)) await fs.rm(path.join(this.data, name), { force: true });
      } catch { this.state.state = !this.enabled ? 'disabled' : this.engine ? 'ready' : 'failed'; this.state.error = 'Model update failed; current model retained'; }
      finally { this.busy = false; }
    })();
    return this.status();
  }
  async encode(body, { signal } = {}) {
    if (!body || typeof body !== 'object' || Array.isArray(body)) body = {};
    if (body.model !== MODEL || !Array.isArray(body.input) || !body.input.length || body.input.length > 16 ||
        body.input.some(v => typeof v !== 'string' || !v.trim() || v.length > 16000) ||
        (body.dimensions ?? 768) !== 768 || (body.encoding_format ?? 'float') !== 'float' ||
        (body.priority !== undefined && !['interactive', 'background'].includes(body.priority))) {
      this.lastRequestError = { at: new Date().toISOString(), http_status: 400, category: 'invalid_embedding_request',
        model_matches: body.model === MODEL, input_count: Array.isArray(body.input) ? body.input.length : null,
        expected_model: MODEL, expected_dimensions: 768, max_inputs: 16, max_input_chars: 16000,
        invalid_inputs: Array.isArray(body.input) ? body.input.filter(v => typeof v !== 'string' || !v.trim() || v.length > 16000).length : null,
        priority_valid: body.priority === undefined || ['interactive', 'background'].includes(body.priority),
        dimensions_valid: (body.dimensions ?? 768) === 768, encoding_valid: (body.encoding_format ?? 'float') === 'float' };
      this.journal?.record('request_failed', { task: 'embedding', http_status: 400, category: 'invalid_embedding_request' }, 'ERROR');
      throw Object.assign(Error('Invalid embedding request'), { status: 400, category: 'invalid_embedding_request' });
    }
    signal = AbortSignal.any([this.shutdown.signal, this.work.signal, ...(signal ? [signal] : [])]);
    signal.throwIfAborted();
    while (this.maintenance) { signal.throwIfAborted(); await delay(20); }
    this.admissions = (this.admissions || 0) + 1;
    let admitted = false;
    try {
      await this.ensureReady();
      signal.throwIfAborted();
      const profile = this.profile(this.active), engine = this.engine;
      const priority = body.priority || (body.input.length === 1 ? 'interactive' : 'background');
      this.requests++; admitted = true;
      // One sequence at a time avoids the non-causal encoder's aggregate batch limit.
      const data = [];
      for (const input of body.input) {
        const result = await this.inference.run(() => engine.encode([input], { signal }), { signal, priority });
        signal.throwIfAborted();
        data.push({ ...result.data[0], index: data.length });
      }
      return { object: 'list', model: MODEL, profile, data };
    } finally { if (admitted) this.requests--; this.admissions--; }
  }
  checkAcceleration() {
    if (this.accelerationCheck) return this.accelerationCheck;
    if (this.closed || this.maintenance || !this.enabled || this.busy || !this.state.ready || !this.engine?.recoveryDue?.()) return Promise.resolve(false);
    const engine = this.engine;
    const signal = AbortSignal.any([this.shutdown.signal, this.work.signal]);
    // Count maintenance as an engine user so activation/deactivation cannot race it.
    this.requests++;
    this.accelerationCheck = this.inference.run(() => engine.recoverGPU(), { signal, priority: 'background' })
      .finally(() => { this.requests--; this.accelerationCheck = null; });
    return this.accelerationCheck;
  }
  async close() {
    this.closed = true; this.shutdown.abort(Error('Service stopped'));
    await this.variantPending; await Promise.all([...this.engines].map(e => e.stop()));
    await this.accelerationCheck?.catch(() => {});
  }
}
function serve(manager, listen, local = null, accelerationMonitor = null, npu = null) {
  const maintenance = new LocalMaintenance(manager, local, accelerationMonitor);
  const server = http.createServer(async (req, res) => {
    const reply = (code, value) => { if (res.destroyed || res.writableEnded) return; if (res.headersSent) { res.destroy(); return; } res.writeHead(code, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(value)); };
    // No CORS; also require a private key, including all management operations.
    if (req.method === 'GET' && req.url === '/live') return reply(manager.initialized ? 200 : 503, {status: manager.initialized ? 'ok' : 'starting'});
    const actual = Buffer.from(req.headers.authorization || ''), expected = Buffer.from('Bearer ' + manager.token);
    if (actual.length !== expected.length || !crypto.timingSafeEqual(actual, expected)) return reply(401, { error: 'Unauthorized' });
    try {
      if (req.method === 'GET' && (req.url === '/logs' || req.url.startsWith('/logs?'))) {
        if (!manager.journal) return reply(503, { reason_code: 'logs_unavailable' });
        return reply(200, manager.journal.read(new URL(req.url, 'http://localhost').searchParams.get('after') || ''));
      }
      if (req.method === 'GET' && req.url === '/diagnostics') return reply(200, maintenance.diagnostics());
      if (req.method === 'GET' && /^\/maintenance\/[a-f0-9-]{36}$/.test(req.url)) {
        const job = maintenance.get(req.url.split('/')[2]); return reply(job ? 200 : 404, job || { error: 'operation_not_found' });
      }
      const repair = /^\/maintenance\/restart\/(embedding|generation|all)\/(gpu|ready)(?:\/([a-z0-9.-]+))?$/.exec(req.url);
      if (req.method === 'POST' && repair) {
        const job = maintenance.restart({ target: repair[1], require_gpu: repair[2] === 'gpu', model_id: repair[3] || null }, req.headers['idempotency-key']);
        return reply(202, job);
      }
      if (npu && req.method === 'GET' && req.url === '/npu/status') return reply(200, npu.status());
      if (npu && req.method === 'POST' && req.url === '/npu/check') return reply(200, await npu.check());
      const npuOperation = /^\/npu\/(download|activate|deactivate|delete)\/([a-z0-9.:-]+)$/.exec(req.url);
      if (npu && req.method === 'POST' && npuOperation) return reply(npuOperation[1] === 'download' ? 202 : 200, await npu.operate(npuOperation[1], npuOperation[2]));
      if (npu && req.method === 'GET' && req.url === '/npu/v1/models') return reply(200, { object: 'list', data: npu.status().models.filter(m => m.installed && m.enabled).map(m => ({ id: m.id, object: 'model', owned_by: 'FastFlowLM' })) });
      const runtime = accelerationMonitor ? { runtime_acceleration: accelerationMonitor.status() } : {};
      if (local && req.method === 'GET' && req.url === '/llm/status') return reply(200, { ...local.status(), ...runtime });
      if (local && req.method === 'GET' && req.url === '/v1/models') return reply(200, { object: 'list', data: local.status().models.filter(model => model.installed).map(model => ({ id: model.id, object: 'model', owned_by: 'Qwen' })) });
      const operation = /^\/llm\/(download|cancel|delete|activate|deactivate)\/([a-z0-9.-]+)$/.exec(req.url);
      if (local && req.method === 'POST' && operation) {
        const [, action, id] = operation;
        return reply(action === 'download' ? 202 : 200, await (action === 'download' ? local.download(id) : action === 'cancel' ? local.cancel(id) :
          action === 'delete' ? local.remove(id) : action === 'activate' ? local.activate(id) : local.deactivate(id)));
      }
      if (req.method === 'GET' && ['/health', '/status'].includes(req.url)) return reply(req.url === '/health' && !manager.state.ready ? 503 : 200, { ...manager.status(), ...runtime });
      if (req.method === 'POST' && req.url === '/check') return reply(200, await manager.check());
      if (req.method === 'POST' && req.url === '/update') return reply(202, manager.update());
      if (req.method === 'POST' && req.url === '/disable') return reply(200, await manager.setEnabled(false));
      if (req.method === 'POST' && req.url === '/enable') return reply(200, await manager.setEnabled(true));
      const embeddingOperation = /^\/models\/(embeddinggemma-2-(?:bf16|q8-0))\/(download|activate|deactivate|delete)$/.exec(req.url);
      if (req.method === 'POST' && embeddingOperation) {
        const [, id, action] = embeddingOperation;
        const result = await (action === 'download' ? manager.downloadVariant(id) : action === 'activate' ? manager.activateVariant(id) :
          action === 'deactivate' ? manager.deactivateVariant(id) : manager.removeVariant(id));
        return reply(action === 'download' ? 202 : 200, result);
      }
      if (req.method === 'POST' && (req.url === '/v1/embeddings' || (local && req.url === '/v1/chat/completions') || (npu && req.url === '/npu/v1/chat/completions'))) {
        const controller = new AbortController();
        const cancel = () => { if (!res.writableFinished) controller.abort(); };
        req.once('aborted', cancel); res.once('close', cancel);
        try {
          let size = 0; const parts = [];
          for await (const chunk of req) { size += chunk.length; if (size > 4 * 1024 * 1024) return reply(413, { error: 'Request too large' }); parts.push(chunk); }
          const body = JSON.parse(Buffer.concat(parts));
          if (req.url === '/npu/v1/chat/completions') { await npu.chat(body, res, controller.signal); return; }
          if (req.url === '/v1/chat/completions') { await local.chat(body, res, controller.signal); return; }
          return reply(200, await manager.encode(body, { signal: controller.signal }));
        } finally { req.removeListener('aborted', cancel); res.removeListener('close', cancel); }
      }
      reply(404, { error: 'Not found' });
    } catch (error) {
      const code = Number.isInteger(error.status) && error.status >= 400 && error.status <= 599 ? error.status : 503;
      reply(code, { error: 'Local model operation unavailable', reason_code: error.category || 'operation_unavailable', ...manager.status() });
    }
  });
  server.requestTimeout = 70000; server.listen(listen, process.env.EMBEDDING_HOST || '127.0.0.1'); return server;
}
async function main() {
  const { LlamaLog } = require('./llama-log.cjs');
  const journal = new LlamaLog(path.join(process.env.EMBEDDING_DATA_DIR, 'logs'));
  await journal.init();
  const manager = new Manager({ bundle: __dirname, data: process.env.EMBEDDING_DATA_DIR, keyFile: process.env.RAG_EMBEDDING_KEY_FILE, journal });
  // The HTTP control endpoint remains available during model loading.
  manager.token = (await fs.readFile(manager.keyFile, 'utf8')).trim();
  const { LocalModels } = require('./local-models.cjs');
  const local = new LocalModels({ bundle: __dirname, data: process.env.EMBEDDING_DATA_DIR, keyFile: manager.keyFile, token: manager.token, logger: console, journal });
  await local.init();
  const { RyzenAI } = require('./ryzen-ai.cjs');
  const npu = new RyzenAI({ bundle: __dirname, data: process.env.EMBEDDING_DATA_DIR });
  await npu.init();
  const accelerationMonitor = new AccelerationMonitor([manager, local]);
  const server = serve(manager, Number(process.env.EMBEDDING_PORT), local, accelerationMonitor, npu);
  const stop = async signal => {
    console.log(JSON.stringify({ event: 'local model service stopping', signal, model: local.downloadState.id,
      download_state: local.downloadState.state, downloaded_bytes: local.downloadState.downloaded }));
    server.close(); await Promise.all([manager.close(), local.close(), npu.close()]); await accelerationMonitor.stop(); await journal.flush(); process.exit(0);
  };
  process.once('SIGTERM', () => void stop('SIGTERM')); process.once('SIGINT', () => void stop('SIGINT'));
  await manager.init({ lazy: true });
  accelerationMonitor.start();
  local.resumePending();
  setInterval(() => {
    const child = manager.engine?.child;
    if (child && (child.exitCode !== null || child.signalCode !== null)) {
      manager.engines.delete(manager.engine); manager.engine = null;
      manager.state.ready = false; manager.state.state = manager.enabled ? 'idle' : 'disabled';
    }
  }, 1000).unref();
}
if (require.main === module) main().catch(() => { console.error('Embedding service startup failed'); process.exit(1); });
module.exports = { Manager, Engine, validate, vectors, download, hash, secureFetch, serve, main };
