'use strict';
// Explicit installation of checksum-pinned models; inference never downloads.
const fs = require('node:fs/promises');
const { createReadStream } = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { once } = require('node:events');
const { Engine } = require('./llama-runtime.cjs');
const { hash, secureFetch } = require('./desktop.cjs');

class LocalModels {
  constructor({ bundle, data, keyFile, token, catalog, engineFactory, fetchModel = secureFetch, logger = null, journal }) {
    Object.assign(this, { bundle, data: path.join(data, 'llm'), keyFile, token, catalog, engineFactory, fetchModel, logger, journal });
    this.installed = new Set(); this.verified = new Set(); this.queue = []; this.active = 0;
    this.disabled = new Set();
    this.downloadState = {}; this.shutdown = new AbortController();
  }
  async init() {
    this.catalog ||= JSON.parse(await fs.readFile(path.join(this.bundle, 'llm-models.json')));
    if (this.catalog.schema !== 1 || !Array.isArray(this.catalog.models)) throw Error('Invalid local model catalog');
    const ids = new Set();
    for (const model of this.catalog.models) {
      const legacy = /^qwen3-(4|8|14|32)b-q4-k-m$/.exec(model.id);
      const qwen3 = legacy && model.repo === `Qwen/Qwen3-${legacy[1]}B-GGUF` &&
        model.filename === `Qwen3-${legacy[1]}B-Q4_K_M.gguf`;
      const small = /^qwen3\.5-(4|9|27)b-q4-k-m$/.exec(model.id);
      const qwen35 = small && model.repo === `unsloth/Qwen3.5-${small[1]}B-GGUF` &&
        model.filename === `Qwen3.5-${small[1]}B-Q4_K_M.gguf`;
      const qwen36 = (model.id === 'qwen3.6-27b-q4-k-m' && model.repo === 'unsloth/Qwen3.6-27B-GGUF' &&
        model.filename === 'Qwen3.6-27B-Q4_K_M.gguf') ||
        (model.id === 'qwen3.6-35b-a3b-ud-q4-k-m' && model.repo === 'unsloth/Qwen3.6-35B-A3B-GGUF' &&
        model.filename === 'Qwen3.6-35B-A3B-UD-Q4_K_M.gguf');
      const qwen38 = model.id === 'qwen3.8-27b-ud-q4-k-m' && model.repo === 'unsloth/Qwen3.8-27B-GGUF' &&
        model.filename === 'Qwen3.8-27B-UD-Q4_K_M.gguf';
      if (!(qwen3 || qwen35 || qwen36 || qwen38) || ids.has(model.id) ||
          !/^[a-f0-9]{40}$/.test(model.revision) || !/^[a-f0-9]{64}$/.test(model.sha256) || !Number.isSafeInteger(model.bytes) || model.bytes <= 0 || model.bytes > 50 * 1024 ** 3) throw Error('Invalid local model catalog');
      ids.add(model.id);
    }
    await fs.mkdir(this.data, { recursive: true, mode: 0o700 });
    try {
      const runtime = JSON.parse(await fs.readFile(path.join(this.data, 'runtime.json')));
      if (!Array.isArray(runtime.disabled) || runtime.disabled.some(id => !ids.has(id))) throw Error('Invalid local model settings');
      this.disabled = new Set(runtime.disabled);
    } catch (error) { if (error.code !== 'ENOENT') throw error; }
    for (const model of this.catalog.models) {
      const partial = this.file(model) + '.partial', marker = partial + '.json';
      try {
        const [saved, stat] = await Promise.all([fs.readFile(marker, 'utf8').then(JSON.parse), fs.stat(partial)]);
        if (saved.sha256 !== model.sha256 || saved.bytes !== model.bytes || stat.size > model.bytes) throw Error('Stale partial model');
        if (!this.resume || stat.mtimeMs > this.resume.mtimeMs) this.resume = { id: model.id, bytes: stat.size, mtimeMs: stat.mtimeMs };
      } catch {
        await Promise.all([fs.rm(partial, { force: true }), fs.rm(marker, { force: true })]);
      }
      try { if ((await fs.stat(this.file(model))).size === model.bytes) this.installed.add(model.id); }
      catch (error) { if (error.code !== 'ENOENT') throw error; }
    }
    this.engineFactory ||= () => new Engine(path.join(this.bundle, 'engine', process.platform === 'win32' ? 'llama-server.exe' : 'llama-server'), this.keyFile, this.token, { journal: this.journal });
  }
  model(id) { const model = this.catalog.models.find(model => model.id === id); if (!model) throw Error('Unknown local model'); return model; }
  file(model) { return path.join(this.data, model.id + '.gguf'); }
  status() {
    const child = this.engine?.child;
    const live = this.loaded && (!child || (child.exitCode === null && child.signalCode === null));
    return { managed: true, default_model: this.catalog.default_model, active_requests: this.active,
      loaded_model: live ? this.loaded.model : null, acceleration: live ? this.engine.acceleration?.() || null : null,
      models: this.catalog.models.map(model => ({ id: model.id, label: model.label, bytes: model.bytes, license: model.license, license_url: model.license_url,
        installed: this.installed.has(model.id), disabled: this.disabled.has(model.id), ...(this.downloadState.id === model.id ? this.downloadState : {}) })) };
  }
  async saveRuntime() {
    const destination = path.join(this.data, 'runtime.json'), temp = destination + '.' + crypto.randomUUID() + '.tmp';
    try { await fs.writeFile(temp, JSON.stringify({ disabled: [...this.disabled] }), { mode: 0o600 }); await fs.rename(temp, destination); }
    finally { await fs.rm(temp, { force: true }); }
  }
  async activate(id) {
    this.model(id);
    if (this.closed || this.maintenance || this.active || this.loading || this.draining || this.queue.length || this.downloading || this.removing) throw Error('Model is busy');
    if (!this.installed.has(id)) throw Error('Model not installed; use Download in settings');
    const wasDisabled = this.disabled.delete(id);
    this.loading = true;
    try {
      await this.prepare({ model: id, context: 16384, parallel: 1 });
      if (wasDisabled) await this.saveRuntime();
      return this.status();
    } catch (error) { if (wasDisabled) this.disabled.add(id); throw error; }
    finally { this.loading = false; void this.drain(); }
  }
  async deactivate(id) {
    this.model(id);
    if (this.closed || this.maintenance || this.active || this.loading || this.draining || this.queue.length || this.downloading || this.removing) throw Error('Model is busy');
    this.loading = true;
    try {
      this.disabled.add(id); await this.saveRuntime();
      if (this.loaded?.model === id) { await this.engine?.stop(); this.engine = null; this.loaded = null; }
      return this.status();
    } finally { this.loading = false; void this.drain(); }
  }
  resumePending() {
    if (!this.resume || this.closed || this.downloading) return this.status();
    const { id } = this.resume;
    this.resume = null;
    return this.download(id);
  }
  download(id) {
    const model = this.model(id);
    if (this.closed) throw Error('Service stopped');
    if (this.downloading || this.maintenance) throw Error('Model operation already running');
    if (this.installed.has(id)) return this.status();
    this.downloading = new AbortController();
    this.downloadState = { id, state: 'downloading', downloaded: 0, total: model.bytes, error: '' };
    const userCancel = this.downloading;
    const signal = AbortSignal.any([userCancel.signal, this.shutdown.signal, AbortSignal.timeout(24 * 60 * 60 * 1000)]);
    this.pending = (async () => {
      const file = this.file(model), temporary = file + '.partial', marker = temporary + '.json';
      let response, output, discard = false;
      try {
        let count = 0;
        try { count = (await fs.stat(temporary)).size; }
        catch (error) { if (error.code !== 'ENOENT') throw error; }
        this.downloadState.downloaded = count;
        this.logger?.log(JSON.stringify({ event: 'local model download started', model: id, resumed_bytes: count, total_bytes: model.bytes }));
        const disk = await fs.statfs(this.data);
        if (disk.bavail * disk.bsize < model.bytes - count + 64 * 1024 ** 2) throw Error('Insufficient disk space');
        await fs.writeFile(marker, JSON.stringify({ sha256: model.sha256, bytes: model.bytes }), { mode: 0o600 });
        signal.throwIfAborted();
        const url = `https://huggingface.co/${model.repo}/resolve/${model.revision}/${model.filename}`;
        if (count < model.bytes) {
          response = await this.fetchModel(url, { signal, ...(count ? { headers: { Range: `bytes=${count}-` } } : {}) });
          if (count && response.status === 200) {
            await response.body?.cancel(); response = null;
            await fs.rm(temporary, { force: true }); count = 0;
            response = await this.fetchModel(url, { signal });
          } else if (count && (response.status !== 206 || response.headers.get('content-range') !== `bytes ${count}-${model.bytes - 1}/${model.bytes}`)) {
            discard = true; throw Error('Invalid model download range');
          }
        }
        const digest = crypto.createHash('sha256');
        if (count) for await (const chunk of createReadStream(temporary)) digest.update(chunk);
        this.downloadState.downloaded = count;
        output = await fs.open(temporary, count ? 'a' : 'w', 0o600);
        for await (const chunk of response?.body || []) {
          signal.throwIfAborted(); count += chunk.length;
          if (count > model.bytes) { discard = true; throw Error('Model size mismatch'); }
          digest.update(chunk); await output.writeFile(chunk); this.downloadState.downloaded = count;
        }
        if (count !== model.bytes || digest.digest('hex') !== model.sha256) { discard = true; throw Error('Model checksum mismatch'); }
        await output.sync(); await output.close(); output = null;
        await fs.rename(temporary, file); this.installed.add(id); this.verified.add(id);
        await fs.rm(marker, { force: true });
        this.downloadState.state = 'installed';
        this.logger?.log(JSON.stringify({ event: 'local model download completed', model: id, bytes: count }));
      } catch (error) {
        discard ||= userCancel.signal.aborted;
        this.downloadState.state = userCancel.signal.aborted ? 'cancelled' : 'failed';
        this.downloadState.error = error.message === 'Insufficient disk space' ? error.message : userCancel.signal.aborted ? '' : 'Model download failed; retry installation';
        this.logger?.warn(JSON.stringify({ event: 'local model download stopped', model: id,
          downloaded_bytes: this.downloadState.downloaded, error: String(error),
          reason: userCancel.signal.aborted ? 'cancelled' : this.shutdown.signal.aborted ? 'service_stopped' : signal.aborted ? 'timeout' : 'failed' }));
      } finally {
        await response?.body?.cancel().catch(() => {}); await output?.close();
        if (discard) await Promise.all([fs.rm(temporary, { force: true }), fs.rm(marker, { force: true })]);
        this.downloading = null;
      }
    })();
    return this.status();
  }
  cancel(id) { this.model(id); if (this.downloadState.id === id) this.downloading?.abort(); return this.status(); }
  async remove(id) {
    const model = this.model(id);
    if (this.maintenance || this.removing || this.active || this.loading || this.queue.length || this.loaded?.model === id || (this.downloading && this.downloadState.id === id)) throw Error('Model is busy');
    this.removing = true;
    try {
      await fs.rm(this.file(model), { force: true }); this.installed.delete(id); this.verified.delete(id);
      if (this.disabled.delete(id)) await this.saveRuntime();
      if (this.downloadState.id === id) this.downloadState = {};
      return this.status();
    } finally { this.removing = false; }
  }
  async prepare(settings) {
    const model = this.model(settings.model);
    if (!this.installed.has(model.id)) throw Error('Model not installed; use Download in settings');
    if (!this.verified.has(model.id)) {
      if (await hash(this.file(model)) !== model.sha256) { this.installed.delete(model.id); throw Error('Model checksum mismatch; reinstall model'); }
      this.verified.add(model.id);
    }
    const child = this.engine?.child;
    const dead = child && (child.exitCode !== null || child.signalCode !== null);
    if (this.forceCPU && JSON.stringify(this.loaded) === JSON.stringify(settings) && this.engine) {
      await this.engine.restartCPU(); this.forceCPU = false; return;
    }
    if (JSON.stringify(this.loaded) === JSON.stringify(settings) && this.engine && !dead) return;
    await this.engine?.stop(); this.engine = this.engineFactory(); this.loaded = null; this.forceCPU = false;
    await this.engine.start(this.file(model), { ...settings, task: 'chat' }); this.loaded = settings;
  }
  run(body, action, signal) {
    signal = AbortSignal.any([this.shutdown.signal, ...(signal ? [signal] : [])]);
    signal.throwIfAborted(); this.model(body.model);
    if (this.removing) return Promise.reject(Error('Model is busy'));
    // Fail before queueing: a missing model is unavailable, never an invitation
    // to download or to advance the analysis cascade.
    if (!this.installed.has(body.model)) return Promise.reject(Error('Model not installed; use Download in settings'));
    if (this.disabled.has(body.model)) return Promise.reject(Error('Local model is deactivated'));
    const settings = { model: body.model, context: body.local_context_length ?? 16384, parallel: body.local_parallel ?? 1 };
    if (!Number.isInteger(settings.context) || settings.context < 4096 || settings.context > 131072 || !Number.isInteger(settings.parallel) || settings.parallel < 1 || settings.parallel > 16) throw Error('Invalid local model settings');
    if (this.queue.length >= 64) return Promise.reject(Error('Local model queue is full'));
    return new Promise((resolve, reject) => {
      const job = { settings, action, signal, resolve, reject };
      job.abort = () => { const index = this.queue.indexOf(job); if (index !== -1) { this.queue.splice(index, 1); reject(signal.reason); } };
      signal.addEventListener('abort', job.abort, { once: true }); this.queue.push(job); void this.drain();
    });
  }
  async drain() {
    if (this.maintenance || this.draining || this.loading || this.recovering || this.closed) return;
    this.draining = true;
    try {
      if (this.accelerationPending) {
        if (this.active) return;
        this.accelerationPending = false;
        this.loading = true;
        try { await this.engine?.recoverGPU?.(); } catch { /* prepare will restart a failed child before the next request. */ }
        finally { this.loading = false; }
        if (this.closed) return;
      }
      while (this.queue.length && !this.maintenance) {
        if (this.forceCPU && this.active) break;
        const job = this.queue[0];
        if (this.active && (JSON.stringify(job.settings) !== JSON.stringify(this.loaded) || this.active >= job.settings.parallel)) break;
        this.queue.shift(); job.signal.removeEventListener('abort', job.abort);
        try {
          job.signal.throwIfAborted(); this.loading = true; await this.prepare(job.settings); this.loading = false;
          job.signal.throwIfAborted(); this.active++;
          Promise.resolve().then(() => job.action(this.engine, job.signal)).then(job.resolve, job.reject).finally(() => { this.active--; void this.drain(); });
        } catch (error) { this.loading = false; job.reject(error); }
      }
    } finally { this.draining = false; }
  }
  async chat(body, res, signal) {
    if (!Array.isArray(body.messages) || !body.messages.length) throw Error('Invalid chat request');
    return this.run(body, async (engine, requestSignal) => {
      const payload = { ...body, chat_template_kwargs: { enable_thinking: false } };
      delete payload.local_context_length; delete payload.local_parallel;
      const send = async () => {
        let response;
        try { response = await fetch(engine.url + '/v1/chat/completions', { method: 'POST', signal: requestSignal,
          headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + this.token }, body: JSON.stringify(payload) }); }
        catch (error) { if (!requestSignal.aborted) engine.recordFailure?.(); throw error; }
        if (!response.ok && engine.recordHTTPFailure) {
          const detail = await engine.recordHTTPFailure(response);
          return new Response(JSON.stringify({ error: { message: 'Local model request failed', code: detail.category } }),
            { status: response.status, headers: { 'Content-Type': 'application/json' } });
        }
        return response;
      };
      let response;
      try { response = await send(); if (response.status >= 500) throw Error('GPU inference failed'); }
      catch (error) {
        await response?.body?.cancel();
        // A CPU restart is safe only before an answer is emitted and while no
        // other request is using this engine.
        if (requestSignal.aborted || engine.selectedBackend === 'cpu') throw error;
        if (this.active !== 1 || this.loaded.parallel !== 1) { this.forceCPU = true; throw error; }
        await engine.restartCPU(); response = await send();
      }
      try {
        res.writeHead(response.status, { 'Content-Type': response.headers.get('content-type') || 'application/json' });
        for await (const chunk of response.body) { requestSignal.throwIfAborted(); if (!res.write(chunk)) await once(res, 'drain', { signal: requestSignal }); }
        res.end();
        if (response.ok) engine.lastSuccess = new Date().toISOString();
      } finally { await response.body?.cancel().catch(() => {}); }
    }, signal);
  }
  checkAcceleration() {
    if (this.recovering) return this.recovering;
    if (this.closed || this.maintenance || this.removing || this.disabled.has(this.loaded?.model) || !this.engine?.recoveryDue?.()) return Promise.resolve(false);
    this.accelerationPending = true;
    if (this.active || this.loading || this.draining || this.forceCPU) return Promise.resolve(false);
    this.accelerationPending = false;
    this.loading = true;
    this.recovering = this.engine.recoverGPU().finally(() => {
      this.loading = false; this.recovering = null; void this.drain();
    });
    return this.recovering;
  }
  async close() {
    this.closed = true; this.shutdown.abort();
    await this.pending; await this.engine?.stop(); await this.recovering?.catch(() => {});
  }
}
module.exports = { LocalModels };
