import { readFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import tls from 'node:tls';
import { createSignedTransport, fetchWithSignal } from './sdk/index.mjs';
import { runToolWorker } from './sdk/tools.mjs';
import { conferenceTools } from './tools.mjs';
import { MTSChatSocket, selectedChatProjects, syncChats } from './chat.mjs';

if (['darwin', 'win32'].includes(process.platform) &&
    typeof tls.getCACertificates === 'function' && typeof tls.setDefaultCACertificates === 'function') {
  tls.setDefaultCACertificates([...tls.getCACertificates('default'), ...tls.getCACertificates('system')]);
}

const log = (event, level = 'INFO', details = {}) => console.log(JSON.stringify({ event, level, ...details }));
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const list = value => Array.isArray(value) ? value : Array.isArray(value?.data) ? value.data :
  Array.isArray(value?.data?.items) ? value.data.items : Array.isArray(value?.items) ? value.items : [];
const text = value => value == null ? '' : String(value);
const date = value => { if (value == null || value === '') return null;
  const result = new Date(value); return Number.isFinite(result.getTime()) && result.getUTCFullYear() >= 0 && result.getUTCFullYear() <= 9999 ? result : null; };
// Node fetch wraps transport failures as "fetch failed" and hides DNS, TLS and
// connection reasons in error.cause; surface that cause everywhere it matters.
export const errorDetail = error => {
  const message = String(error?.message || error);
  const cause = error?.cause ? String(error.cause?.message || error.cause).slice(0, 300) : '';
  return cause ? `${message}: ${cause}` : message;
};

// JavaScript numbers lose precision for MTS Link's decimal session IDs.
export function preciseJSON(raw) {
  let output = '', quoted = false, escaped = false;
  for (let i = 0; i < raw.length;) {
    const c = raw[i];
    if (quoted) {
      output += c; i++;
      if (escaped) escaped = false;
      else if (c === '\\') escaped = true;
      else if (c === '"') quoted = false;
    } else if (c === '"') {
      quoted = true; output += c; i++;
    } else if ((c >= '0' && c <= '9') || c === '-') {
      const match = raw.slice(i).match(/^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/);
      if (!match) { output += c; i++; continue; }
      const value = match[0];
      output += /^\d{16,}$/.test(value) ? `"${value}"` : value;
      i += value.length;
    } else { output += c; i++; }
  }
  return JSON.parse(output);
}

export function loadConfig(raw) {
  const config = JSON.parse(raw);
  const url = new URL(config.base_url);
  if (url.protocol !== 'https:' || !url.hostname.includes('.') || url.username || url.password ||
      url.search || url.hash) throw new Error('MTS Link requires an HTTPS gateway URL');
  if (!config.access_token || typeof config.access_token !== 'string') throw new Error('MTS Link access token is required');
  for (const key of ['access_token', 'refresh_token'])
    if (config[key] && (typeof config[key] !== 'string' || /[\r\n]/.test(config[key])))
      throw new Error(`Invalid ${key}`);
  const poll = Number(config.poll_interval_seconds || 900);
  const days = Number(config.initial_sync_days || 90);
  if (!Number.isInteger(poll) || poll < 10 || poll > 86400 ||
      !Number.isInteger(days) || days < 1 || days > 3650) throw new Error('Invalid synchronization settings');
  return { ...config, base_url: url.href.replace(/\/$/, ''), poll, days,
    monitorPersonal: config.monitor_personal_chats !== 'no', chatProjects: selectedChatProjects(config.chat_projects) };
}

export class MTSLink {
  constructor(config, context, fetchImpl = fetch) {
    this.config = config;
    this.context = context;
    this.fetch = fetchImpl;
    this.signature = createHash('sha256').update(JSON.stringify([
      config.base_url, config.access_token, config.refresh_token || '',
    ])).digest('hex');
    this.tokens = { access: config.access_token.replace(/^Bearer\s+/i, ''), refresh: config.refresh_token || '' };
  }
  async init() {
    const saved = await this.context.get('mts_tokens');
    if (saved.found && saved.value?.signature === this.signature &&
        saved.value.access && saved.value.refresh) this.tokens = saved.value;
  }
  async fetchJSON(path, query, token) {
    const url = new URL(this.config.base_url + path);
    for (const [key, value] of Object.entries(query || {})) {
      if (Array.isArray(value)) value.forEach(item => url.searchParams.append(key, item));
      else url.searchParams.set(key, value);
    }
    const started = Date.now();
    let response;
    try {
      response = await this.fetch(url, { headers: {
        Accept: 'application/json', Authorization: `Bearer ${token}`, Cookie: `access=${token}`,
        'User-Agent': 'AI Secretary MTS Link plugin',
      }, redirect: 'manual', signal: AbortSignal.timeout(45000) });
    } catch (error) {
      log('MTS Link request failed', 'ERROR', { path, error: String(error?.stack || error),
        ...(error?.cause ? { cause: String(error.cause?.message || error.cause).slice(0, 300) } : {}),
        duration_ms: Date.now() - started });
      throw error;
    }
    log('MTS Link response', response.ok ? 'INFO' : 'WARN', { path, http_status: response.status,
      duration_ms: Date.now() - started });
    if (!response.ok) {
      const error = new Error(`MTS Link HTTP ${response.status} for ${path}`);
      error.status = response.status;
      throw error;
    }
    const raw = await response.text();
    if (raw.length > 32 << 20) throw new Error(`MTS Link response too large for ${path}`);
    return preciseJSON(raw);
  }
  async refresh() {
    if (!this.tokens.refresh) throw new Error('MTS Link token expired; set a new access token');
    log('MTS Link token refresh started');
    const path = '/accountUcaas/AccountUcaas.Refresh';
    const url = this.config.base_url + path;
    const started = Date.now();
    let response;
    try {
      response = await this.fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify({ refreshToken: this.tokens.refresh }), redirect: 'manual', signal: AbortSignal.timeout(45000) });
    } catch (error) {
      log('MTS Link request failed', 'ERROR', { path, error: String(error?.stack || error),
        ...(error?.cause ? { cause: String(error.cause?.message || error.cause).slice(0, 300) } : {}),
        duration_ms: Date.now() - started });
      throw error;
    }
    log('MTS Link response', response.ok ? 'INFO' : 'WARN', { path, http_status: response.status,
      duration_ms: Date.now() - started });
    if (!response.ok) throw new Error(`MTS Link token refresh returned HTTP ${response.status}`);
    const payload = preciseJSON(await response.text());
    if (payload.type !== 'Tokens' || !payload.value?.accessToken || !payload.value?.refreshToken)
      throw new Error('MTS Link did not return refreshed tokens');
    this.tokens = { signature: this.signature, access: payload.value.accessToken, refresh: payload.value.refreshToken };
    await this.context.put('mts_tokens', this.tokens);
    log('MTS Link token refresh completed');
  }
  async get(path, query) {
    try { return await this.fetchJSON(path, query, this.tokens.access); }
    catch (error) {
      if (![401, 403].includes(error.status)) throw error;
      await this.refresh();
      return this.fetchJSON(path, query, this.tokens.access);
    }
  }
  async probe() { return this.get('/api/login'); }
}

function payloadURL(value) {
  if (typeof value === 'string') return value.match(/https?:\/\/(?:[a-z0-9-]+\.)*mts-link\.ru\/[^\s<>"']*/i)?.[0]?.replace(/[.,;:!?)\]}>]+$/, '') || '';
  if (Array.isArray(value)) { for (const child of value) { const result = payloadURL(child); if (result) return result; } }
  else if (value && typeof value === 'object') {
    for (const key of ['link', 'url', 'joinLink', 'eventUrl', 'roomUrl', ...Object.keys(value)]) {
      const result = payloadURL(value[key]); if (result) return result;
    }
  }
  return '';
}

export function transcriptRecord(session, state, details, utterances, listed = false) {
  const transcriptID = text(state.transcriptId).trim();
  if (!transcriptID || transcriptID === '0' || state.isDisabled) return null;
  let starts = date(session.startsAt), ends = date(session.endsAt), basis = 'session';
  if (listed || !starts || !ends || ends <= starts) {
    if (!listed && (!state.isPublished || session.activitySessionId == null ||
        text(session.activitySessionId) !== text(state.activitySessionId))) return null;
    const times = utterances.map(item => date(item.dateTime)).filter(Boolean).sort((a, b) => a - b);
    starts = times[0]; ends = times.at(-1); basis = 'transcript';
  }
  if (!starts || !ends || ends <= starts) return null;
  const lines = [], participants = [], structured = [], seen = new Set();
  for (const item of utterances) {
    const body = text(item.text).trim();
    if (!body) continue;
    const speaker = text(item.nickname).trim() || 'Участник';
    const when = date(item.dateTime);
    lines.push(`${when ? when.toISOString().slice(11, 19) + ' · ' : ''}${speaker}\n${body}`);
    const id = item.userId == null ? speaker : text(item.userId);
    structured.push({ text: body, speaker_name: speaker, speaker_id: id,
      ...(when ? { spoken_at: when.toISOString() } : {}) });
    if (!seen.has(id) && participants.length < 200) {
      seen.add(id);
      participants.push({ name: speaker, role: 'speaker', ...(item.userId == null ? {} : { external_id: id }) });
    }
  }
  const body = lines.join('\n\n');
  if (!body) return null;
  return {
    transcript_id: transcriptID, event_session_id: text(session.id), activity_session_id: text(session.activitySessionId),
    event_id: text(session.eventId), title: text(details.transcriptName || session.name || 'Результаты встречи').slice(0, 500),
    owner_name: text(details.ownerName), starts_at: starts.toISOString(), ends_at: ends.toISOString(),
    occurred_at: (date(details.createdAt) || ends).toISOString(), meeting_url: payloadURL(session._entry || session),
    body, utterances: structured, participants, status: text(state.status || 'ready'), visibility: text(state.visibility),
    is_published: Boolean(state.isPublished), time_basis: basis,
  };
}

async function ingest(provider, send, session, state, listed) {
  const id = text(state.transcriptId);
  if (!id || state.isDisabled) return 0;
  let details, utterances;
  try {
    details = (await provider.get(`/api/transcript/${encodeURIComponent(id)}/details`))?.data || {};
    utterances = list(await provider.get(`/api/transcript/${encodeURIComponent(id)}`, { perPage: '10000' }));
  } catch (error) {
    if ([404, 410].includes(error.status)) { log('MTS Link transcript unavailable; retry later', 'WARN', { transcript_id: id }); return 0; }
    throw error;
  }
  const record = transcriptRecord(session, state, details, utterances, listed);
  if (!record) return 0;
  const result = await send({ transcripts: [record] });
  log('MTS Link transcript delivered', 'INFO', { transcript_id: id, created: result.created,
    updated: result.updated, unchanged: result.unchanged });
  return Number(result.created || 0) + Number(result.updated || 0);
}

async function listedTranscripts(provider, session, cutoff) {
  const result = [], seen = new Set();
  let cursor = '';
  for (let page = 0; page < 100; page++) {
    const response = await provider.get(`/api/event-sessions/${encodeURIComponent(text(session.id))}/transcript/list`,
      { perPage: '100', ...(cursor ? { cursor } : {}) });
    for (const item of list(response)) {
      const created = date(item.createdAt);
      if (!created || created >= cutoff) result.push(item);
    }
    const next = text(response?.data?.nextPageCursor);
    if (!next || seen.has(next)) break;
    seen.add(next); cursor = next;
  }
  return result;
}

export async function sync(provider, context, send, now = new Date()) {
  const saved = await context.get('mts_progress');
  let progress = saved.found && saved.value;
  if (!progress || !Number.isInteger(progress.path_index) || !Number.isInteger(progress.page) ||
      progress.path_index < 0 || progress.path_index > 2 || progress.page < 1 || progress.page > 101 ||
      !date(progress.now) || !date(progress.from)) {
    const last = await context.get('mts_last_sync');
    const full = !last.found || !date(last.value?.full_at) || now - date(last.value.full_at) >= 7 * 86400000;
    const from = full ? new Date(now.getTime() - provider.config.days * 86400000) :
      new Date(Math.max(now.getTime() - provider.config.days * 86400000, date(last.value?.at)?.getTime() - 2 * 86400000 || 0));
    progress = { now: now.toISOString(), from: from.toISOString(), full,
      path_index: 0, page: 1, previous: '' };
    await context.put('mts_progress', progress);
  }
  const cutoff = date(progress.from);
  let created = 0;
  for (let pathIndex = progress.path_index; pathIndex < 2; pathIndex++) {
    const path = ['/api/eventsessions/schedule', '/api/eventsessions/endless'][pathIndex];
    let previous = pathIndex === progress.path_index ? progress.previous : '';
    for (let page = pathIndex === progress.path_index ? progress.page : 1; page <= 100; page++) {
      const query = { page: text(page), perPage: '100' };
      if (pathIndex === 0) Object.assign(query, { 'eventType[0]': 'meeting', 'eventType[1]': 'webinar',
        'eventType[2]': 'training', from: progress.from, to: progress.now });
      else query['filters[visibility][eq]'] = 'visible';
      const items = list(await provider.get(path, query));
      const signature = createHash('sha256').update(JSON.stringify(items)).digest('hex');
      if (!items.length || signature === previous) break;
      previous = signature;
      const sessions = [], seen = new Set();
      for (const entry of items) {
        const session = entry.data || entry.eventSession || entry;
        if (session.id == null) continue;
        const key = `${session.id}:${session.activitySessionId || ''}`;
        if (!seen.has(key)) { seen.add(key); sessions.push({ ...session, _entry: entry }); }
      }
      for (let start = 0; start < sessions.length; start += 30) {
        const batch = sessions.slice(start, start + 30);
        const query = {};
        batch.forEach((session, i) => {
          query[`items[${i}][eventSessionId]`] = text(session.id);
          if (session.activitySessionId != null) query[`items[${i}][activitySessionId]`] = text(session.activitySessionId);
        });
        const states = list(await provider.get('/api/event-sessions/activity-sessions/transcript-states', query));
        for (const state of states) {
          const session = batch.find(item => text(item.id) === text(state.eventSessionId) &&
            (item.activitySessionId == null || text(item.activitySessionId) === text(state.activitySessionId)));
          if (session) created += await ingest(provider, send, session, state, false);
        }
      }
      for (const session of sessions) {
        if (!session.isEndless || !session._entry?.hasTranscripts) continue;
        for (const item of await listedTranscripts(provider, session, cutoff))
          created += await ingest(provider, send, session, { transcriptId: item.transcriptId,
            status: 'ready', isPublished: true, visibility: item.visibility }, true);
      }
      progress = { ...progress, path_index: pathIndex, page: page + 1, previous };
      await context.put('mts_progress', progress);
      if (items.length < 100) break;
    }
    progress = { ...progress, path_index: pathIndex + 1, page: 1, previous: '' };
    await context.put('mts_progress', progress);
  }
  const previous = await context.get('mts_last_sync');
  await context.put('mts_last_sync', { at: progress.now,
    full_at: progress.full ? progress.now : previous.value?.full_at || progress.now });
  await context.delete('mts_progress');
  return created;
}

async function main() {
  const { SECRETARY_PLUGIN_ID: pluginId, SECRETARY_PLUGIN_SECRET: secret,
    SECRETARY_PLUGIN_BASE_URL: baseUrl, SECRETARY_PLUGIN_CONFIG_FILE: configFile } = process.env;
  if (!pluginId || !secret || !baseUrl || !configFile) return;
  const common = { baseUrl, pluginId, secret };
  const context = {
    get: async key => createSignedTransport({ ...common, resource: 'contextGet' })({ key }),
    put: async (key, value) => createSignedTransport({ ...common, resource: 'contextPut' })({ key, value }),
    delete: async key => createSignedTransport({ ...common, resource: 'contextDelete' })({ key }),
  };
  const send = createSignedTransport({ ...common, resource: 'meetings' });
  const sendConversations = createSignedTransport({ ...common, resource: 'conversations' });
  const status = createSignedTransport({ ...common, resource: 'status' });
  const toolHandler = id => async (args, execution) => {
    const provider = new MTSLink(loadConfig(await readFile(configFile,'utf8')),context,fetchWithSignal(execution.signal));
    await provider.init();
    return conferenceTools(provider,preciseJSON)[id](args,execution);
  };
  void runToolWorker({transport:common,handlers:{conference_create:toolHandler('conference_create'),conference_get:toolHandler('conference_get')},onError:()=>log('MTS Link tool execution failed','ERROR')});
  for (;;) {
    let delay = 30000;
    try {
      const config = loadConfig(await readFile(configFile, 'utf8'));
      delay = config.poll * 1000;
      const provider = new MTSLink(config, context);
      await provider.init();
      const profile = await provider.probe();
      const chatUserID = String(profile?.value?.userId || profile?.userId || profile?.value?.id || profile?.id || '');
      await status({ status: 'BUSY', message: 'Синхронизация МТС Линк' });
      const count = await sync(provider, context, send);
      const chat = new MTSChatSocket('wss://prod-ws-chat.mts-link.ru/v1', provider.tokens.access);
      let chats;
      try {
        await chat.connect();
        chats = await syncChats(chat, context, sendConversations, { ...config, chatUserID });
      } finally { chat.close(); }
      await status({ status: 'OK', message: 'Синхронизация МТС Линк завершена', metrics: {
        transcripts_created: count, messages_created: chats.created, chats_checked: chats.chats,
        available_channels: chats.availableChannels,
      } });
      log('MTS Link sync completed', 'INFO', { transcripts_created: count,
        messages_created: chats.created, chats_checked: chats.chats, available_channels: chats.availableChannels });
    } catch (error) {
      log('MTS Link sync failed', 'ERROR', { error: String(error?.stack || error) });
      await status({ status: 'DEGRADED', message: errorDetail(error).slice(0, 2000) }).catch(() => {});
      delay = 30000;
    }
    await wait(delay);
  }
}

if (process.env.SECRETARY_PLUGIN_ID) main().catch(error => { log('MTS Link plugin stopped', 'ERROR', { error: String(error) }); process.exitCode = 1; });
