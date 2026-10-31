'use strict';
// FastFlowLM is a separate NPU runtime. No GGUF, CPU/GPU fallback or shell commands.
const fs = require('node:fs/promises');
const path = require('node:path');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const net = require('node:net');
const { StringDecoder } = require('node:string_decoder');
const { Readable } = require('node:stream');
const { pipeline } = require('node:stream/promises');
const validID = id => typeof id === 'string' && /^[a-z0-9][a-z0-9.-]*:[a-z0-9][a-z0-9.-]*$/.test(id) && id.length < 100;
async function freePort() {
  const server = net.createServer(); server.listen(0, '127.0.0.1'); await once(server, 'listening');
  const port = server.address().port; await new Promise(resolve => server.close(resolve)); return port;
}
function command(binary, args, options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(binary, args, { cwd: path.dirname(binary), env: options.env, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    options.onChild?.(child); let out = '', bytes = 0; const decoder = new StringDecoder('utf8');
    const timer = setTimeout(() => { child.kill(); reject(Error('NPU runtime timeout')); }, options.timeout || 20000);
    for (const stream of [child.stdout, child.stderr]) stream.on('data', chunk => {
      bytes += chunk.length;
      if (bytes > 2 * 1024 * 1024) { child.kill(); reject(Error('NPU runtime output limit')); }
      else if (stream === child.stdout) out += decoder.write(chunk);
    });
    child.once('error', error => { clearTimeout(timer); reject(error); });
    child.once('close', code => { clearTimeout(timer); resolve({ code, out: out + decoder.end() }); });
  });
}
function jsonOutput(text) { return JSON.parse(text.slice(text.indexOf('{'), text.lastIndexOf('}') + 1)); }
class RyzenAI {
  constructor({ bundle, data, platform = process.platform, run = command, spawnProcess = spawn, request = fetch, port = freePort }) {
    Object.assign(this, { platform, run, spawnProcess, request, port });
    this.binary = path.join(bundle, 'fastflowlm', 'flm.exe'); this.data = path.join(data, 'ryzen-ai');
    this.env = { ...process.env, FLM_MODEL_PATH: path.join(this.data, 'models'), FLM_DISABLE_UPDATE_CHECK: '1' };
    if(platform==='win32') { const key=Object.keys(this.env).find(k=>k.toLowerCase()==='path') || 'Path'; this.env[key]=path.win32.join(process.env.SystemRoot || process.env.WINDIR || 'C:\\Windows','System32','AMD')+';'+(this.env[key] || ''); }
    this.models = []; this.enabled = new Set(); this.state = 'unchecked'; this.tail = Promise.resolve(); this.closed = false;
  }
  async init() {
    if (this.platform !== 'win32') { this.state = 'unsupported_platform'; return; }
    try { await fs.access(this.binary); } catch { this.state = 'runtime_missing'; return; }
    await fs.mkdir(this.env.FLM_MODEL_PATH, { recursive: true, mode: 0o700 });
    try { const saved = JSON.parse(await fs.readFile(path.join(this.data, 'enabled.json'), 'utf8')); this.enabled = new Set(saved.filter(validID)); }
    catch (error) { if (error.code !== 'ENOENT') this.state = 'settings_error'; }
  }
  status() {
    if(this.child && (this.child.exitCode !== null || this.child.signalCode)){this.child=null;this.loaded='';this.endpoint='';this.state='load_failed';}
    return { managed: this.platform === 'win32', runtime: 'FastFlowLM 1.0.11', backend: 'npu', state: this.state,
    compatible: this.compatible === true, loaded_model: this.loaded || '', error: this.error || '',
    models: this.models.map(model => ({ ...model, enabled: this.enabled.has(model.id), downloading: this.downloading === model.id })) }; }
  async check() {
    if (['unsupported_platform', 'runtime_missing', 'settings_error'].includes(this.state)) return this.status();
    if (this.child || this.downloading || this.active || this.mutating) return this.status();
    if (this.checking) return this.checking;
    this.checking = (async () => {
      const result = await this.run(this.binary, ['validate', '--json'], { env: this.env });
      if([53,3221225781,-1073741515].includes(result.code)) {this.compatible=false;this.state='driver_required';return this.status();}
      const validation = jsonOutput(result.out);
      // Skipped checks are not evidence of compatible hardware or driver.
      this.compatible = result.code === 0 && validation.ready === true && validation.amd_device_found === true && validation.npu_driver_ok === true && !validation.checks_skipped;
      this.state = this.compatible ? 'ready' : validation.amd_device_found === false ? 'hardware_missing' : 'driver_required';
      if (this.compatible) await this.refresh();
      return this.status();
    })().catch(() => { this.compatible = false; this.state = 'check_failed'; return this.status(); }).finally(() => { this.checking = null; });
    return this.checking;
  }
  async refresh() {
    const result = await this.run(this.binary, ['list', '--json', '--filter', 'all'], { env: this.env });
    if (result.code !== 0) throw Error('NPU model catalog unavailable');
    const data = jsonOutput(result.out);
    if (!Array.isArray(data.models)) throw Error('Invalid NPU model catalog');
    // Only conversational Qwen models; embedding/ASR/decision artifacts must not enter chat routing.
    this.models = data.models.filter(m => validID(m.name) && /^qwen3(?:[.-][a-z0-9.-]+)?:/.test(m.name) && !m.asr && !m.embedding).map(m => ({
      id: m.name, label: m.name + ' · NPU', installed: m.installed === true, bytes: Number(m.size) || 0,
      context_length: Math.min(16384, Math.max(4096, Number(m.default_context_length) || 8192))
    }));
  }
  model(id) { const model = this.models.find(m => m.id === id); if (!model) throw Error('Unknown NPU model'); return model; }
  async save() { const file = path.join(this.data, 'enabled.json'); await fs.writeFile(file + '.tmp', JSON.stringify([...this.enabled]), { mode: 0o600 }); await fs.rename(file + '.tmp', file); }
  async operate(action, id) {
    if (!validID(id)) throw Error('Invalid NPU model');
    if (!this.compatible) await this.check();
    if (!this.compatible || this.active || this.checking || this.downloading || this.mutating) throw Error('NPU runtime busy or unavailable');
    const model = this.model(id);this.mutating=true;
    try {
    if (action === 'download') {
      this.downloading = id; this.error = ''; this.state = 'downloading';
      this.downloadTask = this.run(this.binary, ['pull', id, '--quiet'], { env: this.env, timeout: 4 * 60 * 60 * 1000, onChild: child => { this.downloadChild = child; } })
        .then(result => { if (result.code !== 0) throw Error('Download failed'); })
        .catch(() => { this.error = 'Не удалось скачать модель NPU. Повторите загрузку.'; })
        .finally(async () => { this.downloading = ''; this.downloadChild = null; try { await this.refresh(); } catch { this.error = 'Не удалось обновить список моделей NPU'; } this.state = this.child ? 'loaded' : 'ready'; });
    } else if (action === 'activate') {
      if (!model.installed) throw Error('Download the NPU model first');
      this.enabled.add(id); await this.save();
    } else if (action === 'deactivate') {
      this.enabled.delete(id); await this.save(); if (this.loaded === id) await this.stop();
    } else if (action === 'delete') {
      if (this.enabled.has(id)) throw Error('Deactivate the NPU model first');
      if (this.loaded === id) await this.stop();
      const result = await this.run(this.binary, ['remove', id, '--quiet'], { env: this.env });
      if (result.code !== 0) throw Error('NPU model removal failed'); await this.refresh();
    } else throw Error('Unknown NPU operation');
    return this.status();
    } finally {this.mutating=false;}
  }
  async stop() {
    const child = this.child; this.child = null; this.loaded = ''; this.endpoint = '';
    if (child && child.exitCode === null) { const done = once(child, 'close').catch(() => {}); child.kill(); await Promise.race([done, new Promise(resolve => setTimeout(resolve, 5000))]); }
    this.state = this.compatible ? 'ready' : this.state;
  }
  async start(id, context, signal) {
    if (this.child && this.loaded === id && this.context === context && this.child.exitCode === null) return;
    await this.stop(); await this.refresh();
    if (!this.model(id).installed || !this.enabled.has(id)) throw Error('Download and activate the NPU model first');
    const port = await this.port(); this.state = 'loading';
    const child = this.spawnProcess(this.binary, ['serve', id, '--host', '127.0.0.1', '--port', String(port), '--cors', '0', '--ctx-len', String(context), '--quiet'],
      { cwd: path.dirname(this.binary), env: this.env, windowsHide: true, stdio: ['ignore', 'ignore', 'ignore'] });
    this.child = child; let failure; child.once('error', error => { failure = error; });
    const endpoint = `http://127.0.0.1:${port}/v1`;
    try {
      const deadline = Date.now() + 180000;
      while (Date.now() < deadline) {
        signal.throwIfAborted(); if (this.closed || failure || child.exitCode !== null || child.signalCode) throw Error('NPU runtime stopped');
        try { const response = await this.request(endpoint + '/models', { signal: AbortSignal.any([signal, AbortSignal.timeout(1500)]) }); await response.body?.cancel(); if (response.ok) { this.loaded = id; this.context = context; this.endpoint = endpoint; this.state = 'loaded'; return; } } catch (error) { if (signal.aborted) throw error; }
        await new Promise(resolve => setTimeout(resolve, 250));
      }
      throw Error('NPU model loading timeout');
    } catch (error) { await this.stop(); this.state = 'load_failed'; throw error; }
  }
  async chat(body, res, signal) {
    if ((this.queued || 0) >= 16) throw Error('NPU queue full'); this.queued=(this.queued || 0)+1;
    const previous = this.tail; let release; this.tail = new Promise(resolve => { release = resolve; });
    try {
      await previous; signal.throwIfAborted(); if (!this.compatible) await this.check(); if (this.closed || !this.compatible) throw Error('NPU unavailable');
      this.active = true;
      const model = this.model(body.model); const context = Number(body.local_context_length || model.context_length);
      if (!Number.isInteger(context) || context < 4096 || context > 16384) throw Error('NPU context must be between 4096 and 16384');
      await this.start(model.id, context, signal);
      const payload = { ...body, think: false }; delete payload.local_context_length; delete payload.local_parallel;
      const response = await this.request(this.endpoint + '/chat/completions', { method: 'POST', signal, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
      res.writeHead(response.status, { 'Content-Type': response.headers.get('content-type') || 'application/json' });
      await pipeline(Readable.fromWeb(response.body), res, { signal });
    } finally { this.active = false; this.queued--; release(); }
  }
  async close() { this.closed = true; this.downloadChild?.kill(); await this.downloadTask; await this.stop(); }
}
module.exports = { RyzenAI, command, jsonOutput, validID };
