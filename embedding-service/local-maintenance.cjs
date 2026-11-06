'use strict';
// Bounded maintenance of owned llama.cpp children, never arbitrary OS commands.
const os = require('node:os');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
function rejected(category, status = 409) {
  const error = Error(category); error.category = category; error.status = status; return error;
}
function snapshot(owner, kind) {
  if (!owner || !owner.initialized && kind === 'embedding') return { available: false };
  const s = owner.status(), engine = owner.engine, runtime = engine?.diagnostics?.() || null;
  return { available: true, enabled: s.enabled ?? true, state: s.state || (s.loaded_model ? 'ready' : 'idle'),
    ready: !!runtime?.running && (kind === 'embedding' ? !!s.ready : !!s.loaded_model),
    selected_model: s.selected_model || null, loaded_model: s.loaded_model || null,
    active_requests: s.active_requests || 0, queued_requests: owner.queue?.length ?? owner.inference?.pending?.length ?? 0,
    maintenance: !!owner.maintenance, loading: !!(owner.loading || owner.starting),
    engine_version: owner.manifest?.engine || null,
    models: (s.models || []).map(m => ({ id: m.id, installed: m.installed, disabled: !!m.disabled, state: m.state || null })),
    runtime,
    previous_runtime: !runtime && owner.lastEngineDiagnostics ? { ...owner.lastEngineDiagnostics, running: false } : null,
    last_request_error: owner.lastRequestError || null };
}
class LocalMaintenance {
  constructor(embedding, generation, monitor) {
    Object.assign(this, { embedding, generation, monitor }); this.jobs = new Map();
  }
  diagnostics() {
    return { schema_version: 1, observed_at: new Date().toISOString(),
      host: { platform: process.platform, architecture: process.arch, memory_bytes: os.totalmem(), free_memory_bytes: os.freemem() },
      embedding: snapshot(this.embedding, 'embedding'), generation: snapshot(this.generation, 'generation'),
      runtime_acceleration: this.monitor?.status() || null,
      logs: this.embedding?.journal?.status() || { available: false },
      operations: [...this.jobs.values()].slice(-10).map(j => ({ operation_id: j.operation_id, request: j.request,
        state: j.state, reason_code: j.reason_code || null, created_at: j.created_at, finished_at: j.finished_at || null })),
      interpretation: { gpu_confirmation: 'running process and gpu_layers > 0',
        http_400: 'request rejected; CPU placement alone does not explain HTTP 400',
        scope: 'owned llama.cpp engines; external models and FastFlowLM are not managed here' } };
  }
  get(id) { return this.jobs.get(id) || null; }
  restart(args, key) {
    if (typeof key !== 'string' || !uuid.test(key)) throw rejected('idempotency_key_required', 422);
    const previous = this.jobs.get(key);
    if (previous) {
      if (JSON.stringify(previous.request) !== JSON.stringify(args)) throw rejected('idempotency_conflict');
      return previous;
    }
    if (this.pending) throw rejected('maintenance_in_progress');
    if (!['embedding', 'generation', 'all'].includes(args.target) || typeof args.require_gpu !== 'boolean' ||
        args.model_id && (args.target !== 'generation' || !/^[a-z0-9.-]{1,100}$/.test(args.model_id))) throw rejected('invalid_target', 422);
    while (this.jobs.size >= 32) this.jobs.delete(this.jobs.keys().next().value);
    const job = { operation_id: key, request: args, state: 'queued', retry_after_ms: 1000, created_at: new Date().toISOString(), results: [] };
    this.jobs.set(key, job);
    // Acceptance is not completion. The authenticated caller polls this ID.
    this.pending = this.perform(job).catch(error => {
      job.state = 'failed'; job.reason_code = error.category || 'restart_failed';
    }).finally(() => { job.finished_at = new Date().toISOString(); job.retry_after_ms = null; this.pending = null; });
    return job;
  }
  async idle(owner, job, generation) {
    job.state = 'waiting_for_idle';
    const deadline = Date.now() + 120000;
    for (;;) {
      if (owner.closed) throw rejected('service_stopping');
      const active = generation ? owner.active || owner.loading || owner.draining || owner.recovering : owner.admissions || owner.requests || owner.starting || owner.accelerationCheck;
      if (!active) return;
      if (Date.now() > deadline) throw rejected('busy_timeout');
      await delay(50);
    }
  }
  async restartOwner(kind, job) {
    const owner = this[kind], generation = kind === 'generation';
    if (!owner || owner.closed || !generation && !owner.initialized) throw rejected('service_unavailable');
    if (owner.maintenance || owner.busy || owner.downloading || owner.removing) throw rejected('model_busy');
    if (generation && (!owner.loaded || owner.disabled.has(owner.loaded.model) ||
        job.request.model_id && job.request.model_id !== owner.loaded.model)) throw rejected('requested_model_not_loaded');
    if (!generation && (!owner.enabled || !owner.installedVariants.has(owner.variantID(owner.active)))) throw rejected('embedding_disabled_or_missing');
    const before = snapshot(owner, kind);
    owner.maintenance = true;
    try {
      // Existing toggles finish before maintenance; new ones are rejected.
      if (!generation) await owner.toggling;
      await this.idle(owner, job, generation);
      if (!generation && !owner.enabled) throw rejected('embedding_disabled_or_missing');
      if (generation && (!owner.loaded || owner.disabled.has(owner.loaded.model) ||
          job.request.model_id && job.request.model_id !== owner.loaded.model)) throw rejected('requested_model_not_loaded');
      const settings = generation ? { ...owner.loaded } : null;
      job.state = 'restarting';
      const old = owner.engine;
      owner.lastEngineDiagnostics = old?.diagnostics?.() || owner.lastEngineDiagnostics;
      await old?.stop(); owner.engine = null;
      if (owner.closed) throw rejected('service_stopping');
      if (generation) {
        owner.loaded = null; owner.forceCPU = false;
        await owner.prepare(settings);
      } else {
        owner.engines.delete(old); owner.state.ready = false;
        await owner.ensureReady(); // Includes a synthetic embedding vector check.
      }
      if (owner.closed) { await owner.engine?.stop(); throw rejected('service_stopping'); }
      job.state = 'verifying';
      const runtime = owner.engine?.diagnostics?.();
      const after = snapshot(owner, kind);
      const gpu = !!runtime?.running && runtime.acceleration?.backend !== 'cpu' && runtime.acceleration?.gpu_layers > 0;
      job.results.push({ target: kind, before, after, ready: after.ready && !!runtime?.running, gpu_confirmed: gpu,
        embedding_probe: generation ? null : 'passed' });
    } catch (error) {
      if (!job.results.some(r => r.target === kind)) job.results.push({ target: kind, before, after: snapshot(owner, kind), ready: false, gpu_confirmed: false });
      throw error;
    } finally {
      owner.maintenance = false;
      if (generation) void owner.drain();
    }
  }
  async perform(job) {
    const targets = job.request.target === 'all'
      ? [this.embedding?.initialized && this.embedding?.enabled && this.embedding?.installedVariants.has(this.embedding.variantID(this.embedding.active)) ? 'embedding' : null,
        this.generation?.loaded && !this.generation.disabled.has(this.generation.loaded.model) ? 'generation' : null].filter(Boolean)
      : [job.request.target];
    if (!targets.length) throw rejected('no_active_models');
    for (const target of targets) {
      try { await this.restartOwner(target, job); }
      catch (error) {
        job.errors ||= []; job.errors.push({ target, reason_code: error.category || 'restart_failed' });
      }
    }
    const ready = job.results.length === targets.length && job.results.every(r => r.ready);
    const gpu = ready && job.results.every(r => r.gpu_confirmed);
    job.state = ready && (!job.request.require_gpu || gpu) && !job.errors?.length ? 'completed' : 'failed';
    job.reason_code = job.errors?.length ? 'restart_failed' : !ready ? 'not_ready' : job.request.require_gpu && !gpu ? 'gpu_not_confirmed' : 'verified';
  }
}
module.exports = { LocalMaintenance, snapshot };
