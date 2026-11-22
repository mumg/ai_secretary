'use strict';
const fs = require('node:fs/promises');
const path = require('node:path');
const { randomUUID } = require('node:crypto');

const events = new Set(['process_starting', 'process_ready', 'process_exit', 'process_error', 'startup_failed',
  'gpu_placement', 'cpu_fallback', 'gpu_restored', 'gpu_recovery_deferred', 'request_failed',
  'out_of_memory', 'context_limit', 'batch_limit', 'model_load_failed', 'runtime_dependency_missing', 'device_error', 'engine_error', 'engine_warning', 'runtime_parameters']);
const categories = new Set(['out_of_memory', 'context_limit', 'batch_limit', 'invalid_request', 'authentication_failed',
  'endpoint_or_model_missing', 'overloaded', 'engine_unavailable', 'transport_or_response_error', 'invalid_embedding_request']);
const numbers = ['pid', 'exit_code', 'gpu_layers', 'total_layers', 'context_length', 'parallel', 'batch_size', 'ubatch_size', 'http_status'];
const cursorPattern = /^[a-f0-9-]{36}:\d{1,16}$/;
const MAX_BYTES = 1024 * 1024;

// Project stderr into technical records before persistence or exposure. Arbitrary
// engine output may include a prompt, generated answer, credentials or file paths.
function project(event, fields = {}) {
  if (!events.has(event)) return null;
  const safe = { event };
  for (const key of numbers) if (Number.isSafeInteger(fields[key])) safe[key] = fields[key];
  if (['embedding', 'generation'].includes(fields.task)) safe.task = fields.task;
  if (['cpu', 'metal', 'cuda', 'rocm', 'vulkan'].includes(fields.backend)) safe.backend = fields.backend;
  if (categories.has(fields.category)) safe.category = fields.category;
  if (['stdout', 'stderr'].includes(fields.stream)) safe.stream = fields.stream;
  if (['ENOENT', 'EACCES', 'EPERM', 'ENOMEM', 'ETIMEDOUT', 'EIO'].includes(fields.error_code)) safe.error_code = fields.error_code;
  if (['SIGTERM', 'SIGKILL', 'SIGSEGV', 'SIGABRT', 'SIGBUS', 'SIGILL'].includes(fields.signal)) safe.signal = fields.signal;
  if (['gpu_unavailable', 'gpu_startup_failed', 'gpu_inference_failed', 'gpu_memory_insufficient', 'gpu_recovery_failed'].includes(fields.reason_code)) safe.reason_code = fields.reason_code;
  return safe;
}

class LlamaLog {
  constructor(directory, { maxBytes = MAX_BYTES } = {}) {
    this.file = path.join(directory, 'llama.jsonl'); this.maxBytes = maxBytes;
    this.epoch = randomUUID(); this.sequence = 0; this.entries = []; this.pending = Promise.resolve();
    this.pendingBytes = 0; this.withheld = 0; this.dropped = 0; this.size = 0;
  }
  async init() {
    try {
      await fs.mkdir(path.dirname(this.file), { recursive: true, mode: 0o700 });
      for (const file of [this.file + '.1', this.file]) {
        let data;
        try {
          const stat = await fs.stat(file);
          // Never read an accidentally replaced/unbounded file into memory.
          if (stat.size > this.maxBytes + 4096) { this.dropped++; continue; }
          data = await fs.readFile(file, 'utf8');
        } catch (error) { if (error.code === 'ENOENT') continue; throw error; }
        for (const line of data.split('\n')) {
          try {
            const record = JSON.parse(line), fields = project(record.fields?.event, record.fields);
            if (!fields || !Number.isFinite(Date.parse(record.time))) continue;
            this.entries.push({ time: record.time, level: ['INFO', 'WARN', 'ERROR'].includes(record.level) ? record.level : 'INFO',
              msg: 'llama.cpp: ' + fields.event, component: 'llama', fields, sequence: ++this.sequence });
          } catch { if (line.trim()) this.dropped++; /* Incomplete final line after a crash. */ }
        }
      }
      this.entries = this.entries.slice(-1000);
      try { this.size = (await fs.stat(this.file)).size; } catch (error) { if (error.code !== 'ENOENT') throw error; }
      // Separate a partial last record left by an interrupted write.
      if (this.size) { await fs.appendFile(this.file, '\n', { mode: 0o600 }); this.size++; }
    } catch { this.persistenceError = true; }
  }
  record(event, fields = {}, level = 'INFO') {
    const safe = project(event, fields); if (!safe) { this.withheld++; return; }
    const entry = { time: new Date().toISOString(), level: ['INFO', 'WARN', 'ERROR'].includes(level) ? level : 'INFO',
      msg: 'llama.cpp: ' + event, component: 'llama', fields: safe, sequence: ++this.sequence };
    this.entries.push(entry); if (this.entries.length > 1000) this.entries.shift();
    const line = JSON.stringify(entry) + '\n', bytes = Buffer.byteLength(line);
    if (this.pendingBytes + bytes > 256 * 1024) { this.dropped++; return; }
    this.pendingBytes += bytes;
    this.pending = this.pending.then(async () => {
      if (this.size + bytes > this.maxBytes) {
        await fs.rm(this.file + '.1', { force: true });
        try { await fs.rename(this.file, this.file + '.1'); } catch (error) { if (error.code !== 'ENOENT') throw error; }
        this.size = 0;
      }
      await fs.appendFile(this.file, line, { mode: 0o600 }); this.size += bytes; this.persistenceError = false;
    }).catch(() => { this.persistenceError = true; this.dropped++; }).finally(() => { this.pendingBytes -= bytes; });
  }
  stream(fields, stream) {
    let partial = '', discard = false;
    const line = text => {
      const source = { ...fields, stream };
      let match = /offloaded (\d+)\/(\d+) layers to GPU/.exec(text);
      if (match) return this.record('gpu_placement', { ...source, gpu_layers: +match[1], total_layers: +match[2] });
      for (const [event, pattern] of [
        ['out_of_memory', /out of memory|failed to allocate|allocation failed/i],
        ['context_limit', /context.{0,40}(exceed|limit)|too many tokens|exceed.{0,40}context/i],
        ['batch_limit', /(?:batch|ubatch|non.causal).{0,60}(?:exceed|small|large|must|fail|assert)/i],
        ['model_load_failed', /failed to (load|open).{0,40}(model|gguf)|invalid (model|gguf)/i],
        ['runtime_dependency_missing', /library not loaded|cannot open shared object file|error while loading shared libraries|DLL.{0,40}not found/i],
        ['device_error', /(?:CUDA|ROCm|HIP|Vulkan|Metal|ggml_backend).{0,80}(?:error|fail)/i],
        ['engine_error', /\berror\b|\bfatal\b|\bassert(?:ion)?\b/i],
        ['engine_warning', /\bwarn(?:ing)?\b/i],
      ]) if (pattern.test(text)) return this.record(event, source, event === 'engine_warning' ? 'WARN' : 'ERROR');
      const parameters = {};
      for (const [name, key] of [['n_ctx', 'context_length'], ['n_batch', 'batch_size'], ['n_ubatch', 'ubatch_size'], ['n_seq_max', 'parallel']]) {
        match = new RegExp('\\b' + name + '\\s*=\\s*(\\d+)\\b').exec(text);
        if (match) parameters[key] = +match[1];
      }
      if (Object.keys(parameters).length) this.record('runtime_parameters', { ...source, ...parameters });
      else if (text.trim()) this.withheld++;
    };
    return {
      write: chunk => {
        // Bound unfinished lines even if the process emits an unbroken prompt.
        for (const part of String(chunk).split(/(?<=\n)/)) {
          const ended = part.endsWith('\n');
          if (!discard) {
            if (partial.length + part.length > 8192) { partial = ''; discard = true; this.withheld++; }
            else partial += part;
          }
          if (ended) { if (!discard) line(partial); partial = ''; discard = false; }
        }
      },
      end: () => { if (partial && !discard) line(partial); partial = ''; discard = false; },
    };
  }
  status() { return { retained: this.entries.length, withheld: this.withheld, dropped: this.dropped, persistence_error: !!this.persistenceError }; }
  read(cursor = '') {
    if (cursor && !cursorPattern.test(cursor)) throw Object.assign(Error('Invalid log cursor'), { status: 422, category: 'invalid_log_cursor' });
    const [epoch, value] = cursor.split(':'), after = Number(value);
    const reset = !cursor || epoch !== this.epoch || after > this.sequence || after < (this.entries[0]?.sequence || 1) - 1;
    const items = reset ? this.entries.slice(-50) : this.entries.filter(e => e.sequence > after).slice(0, 50);
    const last = items.at(-1)?.sequence ?? this.sequence;
    return { items, next: this.epoch + ':' + last, reset, has_more: last < this.sequence, ...this.status() };
  }
  async flush() { await this.pending; }
}
module.exports = { LlamaLog, project, cursorPattern };
