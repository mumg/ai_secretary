'use strict';
// Local supervisor: packaged engine + offline model, transactional model updates.
const fs = require('node:fs/promises');
const { createReadStream } = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const http = require('node:http');
const { Engine, vectors } = require('./llama-runtime.cjs');
const REPO = 'ggml-org/embeddinggemma-2-GGUF';
const FILE = 'embeddinggemma-2-BF16.gguf';
const MODEL = 'google/embeddinggemma-2';
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
async function hash(file) { const h = crypto.createHash('sha256'); for await (const part of createReadStream(file)) h.update(part); return h.digest('hex'); }
async function atomic(file, value) {
  const temp = file + '.' + crypto.randomUUID() + '.tmp';
  try { await fs.writeFile(temp, JSON.stringify(value), { mode: 0o600 }); await fs.rename(temp, file); }
  finally { await fs.rm(temp, { force: true }); }
}
function validate(meta) {
  if (meta.model !== MODEL || meta.repo !== REPO || meta.filename !== FILE ||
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
  const response = await secureFetch(`https://huggingface.co/${REPO}/resolve/${meta.revision}/${FILE}`, { signal: AbortSignal.timeout(30 * 60 * 1000) });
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
  constructor({ bundle, data, keyFile, engineFactory, discover = latest, fetchModel = download }) {
    Object.assign(this, { bundle, data, keyFile, engineFactory, discover, fetchModel });
    this.state = { state: 'starting', ready: false, candidate: null, error: '', downloaded: 0, total: 0 };
    this.requests = 0; this.busy = false;
    this.inference = new InferenceQueue(); this.shutdown = new AbortController();
    this.engines = new Set();
    this.enabled = true; this.work = new AbortController();
  }
  // Retain the original encoder profile across CPU/GPU placement: weights and
  // vector semantics are the same. Runtime placement is reported separately.
  profile(meta) { return `${MODEL}:${meta.sha256}:${this.manifest.engine}:768:mean-v1`; }
  async init({ lazy = false } = {}) {
    this.manifest = JSON.parse(await fs.readFile(path.join(this.bundle, 'model.json'))); validate(this.manifest);
    this.token = (await fs.readFile(this.keyFile, 'utf8')).trim(); if (this.token.length < 32) throw Error('Missing local service key');
    this.engineFactory ||= () => new Engine(path.join(this.bundle, 'engine', process.platform === 'win32' ? 'llama-server.exe' : 'llama-server'), this.keyFile, this.token);
    await fs.mkdir(this.data, { recursive: true, mode: 0o700 });
    let meta = this.manifest, file = path.join(this.bundle, 'model.gguf');
    try {
      const saved = validate(JSON.parse(await fs.readFile(path.join(this.data, 'active.json'))));
      const cached = path.join(this.data, saved.sha256 + '.gguf');
      meta = saved; file = cached;
    } catch (error) { if (error.code !== 'ENOENT') this.state.error = 'Saved model unavailable; using bundled model'; }
    this.active = meta; this.file = file; this.describe(meta);
    try { this.enabled = JSON.parse(await fs.readFile(path.join(this.data, 'runtime.json'))).enabled !== false; }
    catch (error) { if (error.code !== 'ENOENT') throw Error('Invalid embedding runtime settings'); }
    this.initialized = true;
    this.state.state = this.enabled ? 'idle' : 'disabled';
    if (!lazy && this.enabled) await this.ensureReady();
  }
  describe(meta) {
    Object.assign(this.state, { model: MODEL, revision: meta.revision, profile: this.profile(meta), engine: this.manifest.engine.replace(/-cpu$/, ''), bytes: meta.bytes });
  }
  async load() {
    const meta = this.active, file = this.file;
    this.state.state = 'starting';
    try {
      if (await hash(file) !== meta.sha256) throw Error('Model checksum mismatch');
      await this.activate(meta, file);
    }
    catch (error) {
      if (file === path.join(this.bundle, 'model.gguf')) {
        this.state.state = 'failed';
        this.state.error = ['Local model startup timed out', 'Embedding engine exited'].includes(error.message)
          ? error.message : 'Bundled model startup failed';
        throw Error(this.state.error);
      }
      this.state.error = 'Updated model incompatible; using bundled model';
      if (await hash(path.join(this.bundle, 'model.gguf')) !== this.manifest.sha256) throw Error('Bundled model checksum mismatch');
      await this.activate(this.manifest, path.join(this.bundle, 'model.gguf'));
      await fs.rm(path.join(this.data, 'active.json'), { force: true });
    }
  }
  async ensureReady() {
    if (!this.enabled || this.closed) throw Error('Built-in embeddings disabled');
    if (this.engine && this.state.ready) return;
    if (!this.starting) this.starting = this.load().finally(() => { this.starting = null; });
    await this.starting;
    if (!this.enabled || this.closed) throw Error('Built-in embeddings disabled');
  }
  setEnabled(enabled) {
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
      if (!this.engine) { this.state.ready = false; this.state.state = 'idle'; }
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
      this.describe(meta); Object.assign(this.state, { ready: true, state: 'ready' });
      await old?.stop();
      this.engines.delete(old);
    } catch (error) { await next.stop(); this.engines.delete(next); throw error; }
  }
  status() { return { managed: true, busy: this.busy, active_requests: this.requests, ...this.state, acceleration: this.engine?.acceleration?.() || null }; }
  async check() {
    if (this.busy) throw Error('Model operation already running');
    this.busy = true; this.state.error = '';
    try { const meta = await this.discover(); validate(meta); this.state.checked = true; this.state.candidate = meta.sha256 === this.active.sha256 ? null : meta; return this.status(); }
    catch { this.state.error = 'Update check failed; current model retained'; throw Error(this.state.error); }
    finally { this.busy = false; }
  }
  update() {
    if (!this.enabled) throw Error('Built-in embeddings disabled');
    if (this.busy) throw Error('Model operation already running');
    if (!this.state.candidate) throw Error('Check for a model update first');
    this.busy = true; const meta = this.state.candidate;
    Object.assign(this.state, { state: 'downloading', error: '', downloaded: 0, total: meta.bytes });
    this.pending = (async () => {
      const file = path.join(this.data, meta.sha256 + '.gguf');
      try {
        await this.fetchModel(meta, file, (downloaded, total) => Object.assign(this.state, { downloaded, total }));
        if (this.enabled) { this.state.state = 'validating'; await this.activate(meta, file, true); }
        else { await atomic(path.join(this.data, 'active.json'), meta); this.active = meta; this.file = file; this.describe(meta); this.state.state = 'disabled'; }
        this.state.candidate = null;
        // Retain only the active download; the offline bundle is always the fallback.
        for (const name of await fs.readdir(this.data)) if (/^[a-f0-9]{64}\.gguf$/.test(name) && name !== path.basename(file)) await fs.rm(path.join(this.data, name), { force: true });
      } catch { this.state.state = !this.enabled ? 'disabled' : this.engine ? 'ready' : 'failed'; this.state.error = 'Model update failed; current model retained'; }
      finally { this.busy = false; }
    })();
    return this.status();
  }
  async encode(body, { signal } = {}) {
    if (body.model !== MODEL || !Array.isArray(body.input) || !body.input.length || body.input.length > 16 ||
        body.input.some(v => typeof v !== 'string' || !v.trim() || v.length > 16000) ||
        (body.dimensions ?? 768) !== 768 || (body.encoding_format ?? 'float') !== 'float' ||
        (body.priority !== undefined && !['interactive', 'background'].includes(body.priority))) throw Error('Invalid embedding request');
    signal = AbortSignal.any([this.shutdown.signal, this.work.signal, ...(signal ? [signal] : [])]);
    signal.throwIfAborted();
    await this.ensureReady();
    signal.throwIfAborted();
    const priority = body.priority || (body.input.length === 1 ? 'interactive' : 'background');
    const profile = this.profile(this.active), engine = this.engine;
    this.requests++;
    try {
      // One sequence at a time avoids the non-causal encoder's aggregate batch limit.
      const data = [];
      for (const input of body.input) {
        const result = await this.inference.run(() => engine.encode([input], { signal }), { signal, priority });
        signal.throwIfAborted();
        data.push({ ...result.data[0], index: data.length });
      }
      return { object: 'list', model: MODEL, profile, data };
    } finally { this.requests--; }
  }
  async close() { this.closed = true; this.shutdown.abort(Error('Service stopped')); await Promise.all([...this.engines].map(e => e.stop())); }
}
function serve(manager, listen, local = null) {
  const server = http.createServer(async (req, res) => {
    const reply = (code, value) => { if (res.destroyed || res.writableEnded) return; if (res.headersSent) { res.destroy(); return; } res.writeHead(code, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(value)); };
    // No CORS; also require a private key, including all management operations.
    if (req.method === 'GET' && req.url === '/live') return reply(manager.initialized ? 200 : 503, {status: manager.initialized ? 'ok' : 'starting'});
    const actual = Buffer.from(req.headers.authorization || ''), expected = Buffer.from('Bearer ' + manager.token);
    if (actual.length !== expected.length || !crypto.timingSafeEqual(actual, expected)) return reply(401, { error: 'Unauthorized' });
    try {
      if (local && req.method === 'GET' && req.url === '/llm/status') return reply(200, local.status());
      if (local && req.method === 'GET' && req.url === '/v1/models') return reply(200, { object: 'list', data: local.status().models.filter(model => model.installed).map(model => ({ id: model.id, object: 'model', owned_by: 'Qwen' })) });
      const operation = /^\/llm\/(download|cancel|delete)\/([a-z0-9-]+)$/.exec(req.url);
      if (local && req.method === 'POST' && operation) {
        const [, action, id] = operation;
        return reply(action === 'download' ? 202 : 200, await (action === 'download' ? local.download(id) : action === 'cancel' ? local.cancel(id) : local.remove(id)));
      }
      if (req.method === 'GET' && ['/health', '/status'].includes(req.url)) return reply(req.url === '/health' && !manager.state.ready ? 503 : 200, manager.status());
      if (req.method === 'POST' && req.url === '/check') return reply(200, await manager.check());
      if (req.method === 'POST' && req.url === '/update') return reply(202, manager.update());
      if (req.method === 'POST' && req.url === '/disable') return reply(200, await manager.setEnabled(false));
      if (req.method === 'POST' && req.url === '/enable') return reply(200, await manager.setEnabled(true));
      if (req.method === 'POST' && (req.url === '/v1/embeddings' || (local && req.url === '/v1/chat/completions'))) {
        const controller = new AbortController();
        const cancel = () => { if (!res.writableFinished) controller.abort(); };
        req.once('aborted', cancel); res.once('close', cancel);
        try {
          let size = 0; const parts = [];
          for await (const chunk of req) { size += chunk.length; if (size > 4 * 1024 * 1024) return reply(413, { error: 'Request too large' }); parts.push(chunk); }
          const body = JSON.parse(Buffer.concat(parts));
          if (req.url === '/v1/chat/completions') { await local.chat(body, res, controller.signal); return; }
          return reply(200, await manager.encode(body, { signal: controller.signal }));
        } finally { req.removeListener('aborted', cancel); res.removeListener('close', cancel); }
      }
      reply(404, { error: 'Not found' });
    } catch { reply(503, { error: 'Local model operation unavailable', ...manager.status() }); }
  });
  server.requestTimeout = 70000; server.listen(listen, process.env.EMBEDDING_HOST || '127.0.0.1'); return server;
}
async function main() {
  const manager = new Manager({ bundle: __dirname, data: process.env.EMBEDDING_DATA_DIR, keyFile: process.env.RAG_EMBEDDING_KEY_FILE });
  // The HTTP control endpoint remains available during model loading.
  manager.token = (await fs.readFile(manager.keyFile, 'utf8')).trim();
  const { LocalModels } = require('./local-models.cjs');
  const local = new LocalModels({ bundle: __dirname, data: process.env.EMBEDDING_DATA_DIR, keyFile: manager.keyFile, token: manager.token });
  await local.init();
  const server = serve(manager, Number(process.env.EMBEDDING_PORT), local);
  const stop = async () => { server.close(); await Promise.all([manager.close(), local.close()]); process.exit(0); };
  process.once('SIGTERM', stop); process.once('SIGINT', stop);
  await manager.init({ lazy: true });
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
