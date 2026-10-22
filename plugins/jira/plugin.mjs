import { readFile } from 'node:fs/promises';
import tls from 'node:tls';
import { PluginClient, createResourceTransport, createSignedTransport } from './sdk/index.mjs';

// Packaged plugin processes have a minimal environment; use the OS trust store
// on desktop systems without weakening TLS verification.
if (['darwin', 'win32'].includes(process.platform) &&
    typeof tls.getCACertificates === 'function' && typeof tls.setDefaultCACertificates === 'function') {
  tls.setDefaultCACertificates([...tls.getCACertificates('default'), ...tls.getCACertificates('system')]);
}

const ISSUE_KEY = /^[A-Za-z][A-Za-z0-9_]*-\d+$/;
const MAX_CONTENT = 64 * 1024;
const MAX_RESPONSE = 2 * 1024 * 1024;
const MAX_LINKS = 20;
const ASSIGNMENT_PAGE_SIZE = 100;
const MAX_ASSIGNED_ISSUES = 20000;
const ASSIGNMENT_IDS_PER_CHUNK = 500;
const ASSIGNMENT_PROGRESS_KEY = 'jira_assignment_progress';
const ASSIGNMENT_RECONCILIATION_MS = 5 * 60 * 1000;

export function needsFullAssignmentSync(state, signature, now) {
  return state.signature !== signature || !Number.isFinite(Date.parse(state.last_sync)) ||
    !Number.isFinite(Date.parse(state.last_full_sync)) ||
    now.getTime() - Date.parse(state.last_full_sync) >= ASSIGNMENT_RECONCILIATION_MS;
}

async function clearAssignmentProgress(client, chunks, signal) {
  await client.deleteContext(ASSIGNMENT_PROGRESS_KEY, { signal });
  for (let index = 0; index < chunks; index++)
    await client.deleteContext(`jira_assignment_ids_${index}`, { signal });
}

async function loadAssignmentProgress(client, signature, lastSync, signal) {
  const saved = await client.getContext(ASSIGNMENT_PROGRESS_KEY, { signal });
  if (!saved.found || !saved.value || typeof saved.value !== 'object') return null;
  const progress = saved.value;
  const chunks = Number(progress.chunks);
  if (!Number.isInteger(chunks) || chunks < 0 || chunks > Math.ceil(MAX_ASSIGNED_ISSUES / ASSIGNMENT_IDS_PER_CHUNK))
    throw new Error('Invalid Jira assignment checkpoint');
  if (progress.signature !== signature || progress.base_last_sync !== (lastSync || null)) {
    await clearAssignmentProgress(client, chunks, signal);
    return null;
  }
  const activeIDs = [];
  for (let index = 0; index < chunks; index++) {
    const chunk = await client.getContext(`jira_assignment_ids_${index}`, { signal });
    if (!chunk.found || !Array.isArray(chunk.value)) throw new Error('Incomplete Jira assignment checkpoint');
    activeIDs.push(...chunk.value);
  }
  if (activeIDs.length !== progress.active_id_count) throw new Error('Incomplete Jira assignment checkpoint');
  return { ...progress, activeIDs };
}

async function saveAssignmentProgress(client, progress, signal) {
  const activeIDs = progress.activeIDs;
  const chunks = Math.ceil(activeIDs.length / ASSIGNMENT_IDS_PER_CHUNK);
  if (chunks) {
    const last = chunks - 1;
    await client.setContext(`jira_assignment_ids_${last}`,
      activeIDs.slice(last * ASSIGNMENT_IDS_PER_CHUNK), { signal });
  }
  const { activeIDs: ignored, ...metadata } = progress;
  await client.setContext(ASSIGNMENT_PROGRESS_KEY,
    { ...metadata, chunks, active_id_count: activeIDs.length }, { signal });
}

const pluginLog = (event, level = 'INFO', details = {}) => console.log(JSON.stringify({ event, level, ...details }));

export function baseURL(raw) {
  const url = new URL(raw);
  if (url.protocol !== 'https:' || !url.hostname.includes('.') || url.username || url.password ||
      url.search || url.hash) throw new Error('Jira requires an HTTPS address');
  url.pathname = url.pathname.replace(/\/$/, '');
  return url;
}

function contextPath(base) { return base.pathname === '/' ? '' : base.pathname; }

export function issueKey(reference, base) {
  let url;
  try { url = new URL(reference); } catch { return null; }
  const context = contextPath(base);
  if (url.origin !== base.origin || !url.pathname.startsWith(`${context}/`)) return null;
  const path = url.pathname.slice(context.length);
  const key = path.match(/^\/browse\/([^/]+)\/?$/)?.[1] ||
    path.match(/^\/jira\/software\/projects\/[^/]+\/issues\/([^/]+)\/?$/)?.[1];
  return key && ISSUE_KEY.test(key) ? key.toUpperCase() : null;
}

function issueURL(base, key) { return `${base.origin}${contextPath(base)}/browse/${key}`; }

function credentials(config) {
  if (config.api_email && config.api_token) return { Authorization:
    `Basic ${Buffer.from(`${config.api_email}:${config.api_token}`).toString('base64')}` };
  if (config.api_token) return { Authorization: `Bearer ${config.api_token}` };
  return {};
}

export function documentText(value) {
  if (typeof value === 'string') return value.trim();
  if (!value || typeof value !== 'object') return '';
  const walk = node => {
    if (!node || typeof node !== 'object') return '';
    if (node.type === 'text') return node.text || '';
    if (node.type === 'inlineCard') return node.attrs?.url || '';
    if (node.type === 'hardBreak') return '\n';
    const children = Array.isArray(node.content) ? node.content.map(walk).join('') : '';
    return ['paragraph', 'heading', 'listItem', 'bulletList', 'orderedList', 'tableRow', 'blockquote']
      .includes(node.type) ? `${children}\n` : children;
  };
  return walk(value).replace(/\n{3,}/g, '\n\n').trim();
}

function textURLs(value) {
  const found = [];
  const visit = node => {
    if (!node || typeof node !== 'object') return;
    if (node.attrs?.url) found.push(node.attrs.url);
    if (Array.isArray(node.marks)) for (const mark of node.marks)
      if (mark.attrs?.href) found.push(mark.attrs.href);
    if (Array.isArray(node.content)) node.content.forEach(visit);
  };
  visit(value);
  for (const match of documentText(value).matchAll(/https:\/\/[^\s<>"']+/g)) found.push(match[0]);
  return found;
}

function safeURL(raw) {
  try {
    const url = new URL(String(raw).replace(/[),.;]+$/, ''));
    return url.protocol === 'https:' && !url.username && !url.password ? url.href : null;
  } catch { return null; }
}

function issueLinks(issue, base, remote = []) {
  const fields = issue.fields || {};
  const links = [];
  const seen = new Set();
  const add = (relation, reference) => {
    const url = safeURL(reference);
    if (url && !seen.has(url) && links.length < MAX_LINKS) {
      seen.add(url); links.push({ relation, reference: url });
    }
  };
  if (fields.parent?.key && ISSUE_KEY.test(fields.parent.key))
    add('parent', issueURL(base, fields.parent.key));
  for (const item of fields.issuelinks || []) {
    const linked = item.outwardIssue || item.inwardIssue;
    if (linked?.key && ISSUE_KEY.test(linked.key)) add('related', issueURL(base, linked.key));
  }
  for (const raw of textURLs(fields.description)) add('references', raw);
  for (const item of remote) add('references', item.object?.url);
  return links;
}

function issueResource(issue, base, remote = []) {
  const fields = issue?.fields;
  if (!fields?.summary || !issue.key || !ISSUE_KEY.test(issue.key)) return null;
  const updated = fields.updated || fields.created;
  if (!updated || Number.isNaN(Date.parse(updated))) return null;
  const content = [
    `Ключ: ${issue.key}`,
    `Название: ${fields.summary}`,
    fields.status?.name && `Статус: ${fields.status.name}`,
    fields.issuetype?.name && `Тип: ${fields.issuetype.name}`,
    fields.assignee?.displayName && `Исполнитель: ${fields.assignee.displayName}`,
    fields.reporter?.displayName && `Автор: ${fields.reporter.displayName}`,
    fields.priority?.name && `Приоритет: ${fields.priority.name}`,
    fields.duedate && `Срок: ${fields.duedate}`,
    documentText(fields.description) && `Описание:\n${documentText(fields.description)}`,
  ].filter(Boolean).join('\n');
  return { type: 'task', title: fields.summary.slice(0, 500), content: content.slice(0, MAX_CONTENT),
    url: issueURL(base, issue.key), version: updated, updated_at: new Date(updated).toISOString(),
    links: issueLinks(issue, base, remote) };
}

export class JiraProvider {
  constructor(config, fetchImpl = fetch) {
    this.base = baseURL(config.base_url);
    this.config = config;
    this.fetch = fetchImpl;
    this.api = config.api_email ? '3' : '2';
  }

  async request(path, { signal } = {}) {
    const url = new URL(`${contextPath(this.base)}${path}`, this.base.origin);
    const started = Date.now();
    try {
      const response = await this.fetch(url, { headers: { Accept: 'application/json', ...credentials(this.config) },
        redirect: 'manual', signal: signal || AbortSignal.timeout(20000) });
      pluginLog('Jira HTTP response', 'INFO', { url: url.href, http_status: response.status, duration_ms: Date.now() - started });
      if (response.status === 401 || response.status >= 300 && response.status < 400)
        return { status: 'auth_required' };
      if (response.status === 403) return { status: 'forbidden' };
      if (response.status === 404) return { status: 'not_found' };
      if (!response.ok || Number(response.headers.get('content-length') || 0) > MAX_RESPONSE)
        return { status: 'unavailable' };
      const body = await response.text();
      if (body.length > MAX_RESPONSE) return { status: 'unavailable' };
      const data = JSON.parse(body);
      if (!data || typeof data !== 'object') return { status: 'unavailable' };
      return { status: 'available', data };
    } catch (error) {
      pluginLog('Jira HTTP failed', 'ERROR', { url: url.href, error: String(error?.stack || error) });
      return { status: 'unavailable' };
    }
  }

  async probe({ signal } = {}) {
    return (await this.request(`/rest/api/${this.api}/myself`, { signal })).status === 'available';
  }

  async issue(reference, options = {}) {
    const key = issueKey(reference, this.base);
    if (!key) return { status: 'not_found' };
    return this.request(`/rest/api/${this.api}/issue/${key}?fields=summary,description,status,issuetype,assignee,reporter,priority,duedate,updated,created,parent,issuelinks`, options);
  }

  async availability(reference, options = {}) {
    const result = await this.issue(reference, options);
    return { status: result.status };
  }

  async get(reference, options = {}) {
    const result = await this.issue(reference, options);
    if (result.status !== 'available') return { status: result.status };
    const key = issueKey(reference, this.base);
    // Remote links are optional; lack of permission must not hide the issue itself.
    const remoteResult = await this.request(`/rest/api/2/issue/${key}/remotelink`, options);
    const remote = remoteResult.status === 'available' && Array.isArray(remoteResult.data)
      ? remoteResult.data : [];
    const resource = issueResource(result.data, this.base, remote);
    return resource ? { status: 'available', resource } : { status: 'unavailable' };
  }

  async search(query, { signal } = {}) {
    const phrase = String(query || '').trim().slice(0, 120).replace(/["\\\r\n]/g, ' ').trim();
    if (!phrase) return { status: 'available', results: [] };
    const jql = encodeURIComponent(`text ~ "${phrase}" ORDER BY updated DESC`);
    const path = this.api === '3' ? `/rest/api/3/search/jql?jql=${jql}` : `/rest/api/2/search?jql=${jql}`;
    const result = await this.request(`${path}&maxResults=20&fields=summary,description,status,issuetype,assignee,reporter,priority,duedate,updated,created,parent,issuelinks`, { signal });
    if (result.status !== 'available') return { status: result.status };
    const results = (Array.isArray(result.data.issues) ? result.data.issues : []).slice(0, 20)
      .map(issue => issueResource(issue, this.base)).filter(Boolean);
    return { status: 'available', results };
  }
}

export function configuredStatuses(config) {
  let statuses;
  try { statuses = JSON.parse(config.allowed_statuses || '[]'); } catch { throw new Error('Invalid Jira status table'); }
  if (!Array.isArray(statuses) || statuses.length > 50 || statuses.some(value =>
    typeof value !== 'string' || !value.trim() || value !== value.trim() || value.length > 100 || /[\r\n\t]/.test(value)) ||
    new Set(statuses.map(value => value.toLocaleLowerCase())).size !== statuses.length)
    throw new Error('Invalid Jira status table');
  return statuses;
}

function sameJiraUser(assignee, myself) {
  for (const key of ['accountId', 'key', 'name']) {
    if (myself[key] && assignee?.[key]) return myself[key] === assignee[key];
  }
  return false;
}

function assignedTask(issue, base) {
  const fields = issue.fields || {};
  if (!String(issue.id || '').match(/^\d+$/) || !ISSUE_KEY.test(issue.key || '') ||
      !fields.summary || !fields.updated || Number.isNaN(Date.parse(fields.updated))) return null;
  const description = documentText(fields.description).slice(0, 20000);
  return { external_id: `jira:${issue.id}`, title: String(fields.summary).slice(0, 500),
    description, source_url: issueURL(base, issue.key), source_updated_at: new Date(fields.updated).toISOString(),
    ...(fields.duedate ? { due_at: `${fields.duedate}T00:00:00Z` } : {}), status: 'NEW' };
}

export function configuredProjects(config) {
 if(config.project_mappings === undefined)return null;
 let mapping;try{mapping=JSON.parse(config.project_mappings);}catch{throw Error('Некорректная таблица проектов Jira');}
 if(!mapping || typeof mapping!=='object' || Array.isArray(mapping) || Object.entries(mapping).some(([key,project])=>!/^[A-Za-z][A-Za-z0-9_]*$/.test(key) || typeof project!=='string' || !project))throw Error('Некорректная таблица проектов Jira');
 return mapping;
}
export async function syncAssignments(provider, taskTransport, { signal, since, recent = {},
  allowedIDs, now = new Date(), resume = null, onCheckpoint } = {}) {
  const statuses = configuredStatuses(provider.config);
  const projects=configuredProjects(provider.config);
  const full = !since;
  const updatedRecent = { ...(resume?.recent || {}) };
  const overlapStart = since ? Date.parse(since) - 2 * 60 * 1000 : 0;
  let resolvedIDs = resume?.allowedIDs || allowedIDs;
  const activeIDs = [...(resume?.activeIDs || [])];
  let count = resume?.count || 0;
  if (statuses.length && (projects===null || Object.keys(projects).length) && !resume?.done) {
    if (!Array.isArray(resolvedIDs) || !resolvedIDs.length) {
      const available = await provider.request(`/rest/api/${provider.api}/status`, { signal });
      if (available.status !== 'available' || !Array.isArray(available.data))
        throw new Error('Jira statuses are unavailable');
      const names = new Set(statuses.map(status => status.toLocaleLowerCase()));
      resolvedIDs = available.data.filter(status => names.has(String(status.name || '').toLocaleLowerCase()) &&
        /^\d+$/.test(String(status.id || ''))).map(status => String(status.id));
      if (!resolvedIDs.length || statuses.some(name => !available.data.some(status =>
        String(status.name || '').toLocaleLowerCase() === name.toLocaleLowerCase())))
        throw new Error('Configured Jira status was not found');
    }
    const self = await provider.request(`/rest/api/${provider.api}/myself`, { signal });
    if (self.status !== 'available') throw new Error('Jira user identity is unavailable');
    const minutes = Math.max(2, Math.ceil((now.getTime() - overlapStart) / 60000));
    const projectFilter=projects===null ? "" : ` AND project in (${Object.keys(projects).map(key=>JSON.stringify(key)).join(",")})`;
    const jql = full ? `assignee = currentUser() AND status in (${resolvedIDs.join(',')})${projectFilter} ORDER BY updated DESC` :
      `assignee = currentUser() AND updated >= "-${minutes}m"${projectFilter} ORDER BY updated DESC`;
    pluginLog('Jira assignment search started', 'INFO', { full, jql, allowed_status_ids: resolvedIDs });
    const allowed = new Set(resolvedIDs);
    let nextToken = resume?.nextToken || '', startAt = resume?.startAt || 0;
    for (let page = resume?.page || 0; page < Math.ceil(MAX_ASSIGNED_ISSUES / ASSIGNMENT_PAGE_SIZE); page++) {
      const params = new URLSearchParams({ jql, maxResults: String(ASSIGNMENT_PAGE_SIZE),
        fields: 'summary,description,status,assignee,duedate,updated,project' });
      if (provider.api === '3' && nextToken) params.set('nextPageToken', nextToken);
      if (provider.api === '2') params.set('startAt', String(startAt));
      const path = provider.api === '3' ? '/rest/api/3/search/jql' : '/rest/api/2/search';
      const reply = await provider.request(`${path}?${params}`, { signal });
      if (reply.status !== 'available' || !Array.isArray(reply.data.issues) ||
          provider.api === '2' && !Number.isSafeInteger(reply.data.total))
        throw new Error('Jira assignment search is unavailable');
      pluginLog('Jira assignment page received', 'INFO', { page: page + 1, count: reply.data.issues.length, total: reply.data.total });
      const tasks = [];
      const seen = new Set();
      for (const issue of reply.data.issues) {
        if (!sameJiraUser(issue.fields?.assignee, self.data)) continue;
        const key=issue.fields?.project?.key || String(issue.key||'').replace(/-\d+$/,'');
        if(projects!==null && !Object.hasOwn(projects,key))continue;
        const task = assignedTask(issue, provider.base);
        if (!task || seen.has(task.external_id)) continue;
        seen.add(task.external_id);
        if (!full && recent[task.external_id] === task.source_updated_at) continue;
        if (Date.parse(task.source_updated_at) >= now.getTime() - 3 * 60 * 1000)
          updatedRecent[task.external_id] = task.source_updated_at;
        if (!allowed.has(String(issue.fields?.status?.id || ''))) {
          task.status = 'COMPLETED';
        }
        tasks.push(task);
      }
      const selected = full ? tasks.filter(task => task.status !== 'COMPLETED') : tasks;
      for (let start = 0; start < selected.length; start += 500) {
        const batch = selected.slice(start, start + 500);
        const result = await taskTransport({ mode: full ? 'assigned_snapshot' : 'assigned_delta', tasks: batch }, { signal });
        pluginLog('Jira assignment batch sent', 'INFO', { mode: full ? 'assigned_snapshot' : 'assigned_delta', count: batch.length, result });
      }
      if (full) {
        const known = new Set(activeIDs);
        for (const task of selected) {
          if (!known.has(task.external_id)) {
            known.add(task.external_id);
            activeIDs.push(task.external_id);
          }
        }
      }
      count += selected.length;
      let done;
      if (provider.api === '3') {
        done = reply.data.isLast === true;
        nextToken = done ? '' : reply.data.nextPageToken;
        if (!done && !nextToken) throw new Error('Incomplete Jira assignment page');
      } else {
        startAt += reply.data.issues.length;
        done = startAt >= reply.data.total;
        if (!done && !reply.data.issues.length) throw new Error('Incomplete Jira assignment page');
      }
      if (!done && page === Math.ceil(MAX_ASSIGNED_ISSUES / ASSIGNMENT_PAGE_SIZE) - 1)
        throw new Error('Too many assigned Jira issues');
      if (onCheckpoint) await onCheckpoint({ page: page + 1, nextToken, startAt, done, count,
        activeIDs, recent: updatedRecent, allowedIDs: resolvedIDs || [] });
      if (done) break;
    }
  }
  if (full) await taskTransport({ mode: 'assigned_snapshot', tasks: [], close_missing: true,
    active_external_ids: activeIDs }, { signal });
  return { count, recent: updatedRecent, allowedIDs: resolvedIDs || [] };
}

export async function loadConfig(path) {
  const config = JSON.parse(await readFile(path, 'utf8'));
  baseURL(config.base_url);
  for (const key of ['api_email', 'api_token']) {
    if (config[key] && (typeof config[key] !== 'string' || /[\r\n]/.test(config[key])))
      throw new Error('Invalid Jira credentials');
  }
  if (!config.api_token || config.api_email && !config.api_token)
    throw new Error('Jira authentication is not configured');
  configuredStatuses(config);
  return config;
}

async function main() {
  const { SECRETARY_PLUGIN_ID: pluginId, SECRETARY_PLUGIN_SECRET: secret,
    SECRETARY_PLUGIN_BASE_URL: gateway, SECRETARY_PLUGIN_CONFIG_FILE: configFile } = process.env;
  if (!pluginId || !secret || !gateway || !configFile) return;
  const common = { baseUrl: gateway, pluginId, secret };
  const client = new PluginClient({ resourceTransport: createResourceTransport(common),
    taskTransport: createSignedTransport({ ...common, resource: 'tasks' }),
    contextTransport: { get: createSignedTransport({ ...common, resource: 'contextGet' }),
      put: createSignedTransport({ ...common, resource: 'contextPut' }),
      delete: createSignedTransport({ ...common, resource: 'contextDelete' }) },
    statusTransport: createSignedTransport({ ...common, resource: 'status' }) });
  for (;;) {
    try {
      const loaded = await loadConfig(configFile);
      const config = loaded;
      const provider = new JiraProvider(config);
      try {
        pluginLog('plugin sync started');
        const signal = AbortSignal.timeout(120000);
        const saved = await client.getContext('jira_assignment_sync', { signal });
        const state = saved.found && saved.value && typeof saved.value === 'object' ? saved.value : {};
        const signature = JSON.stringify([configuredStatuses(config).map(value => value.toLocaleLowerCase()).sort(),configuredProjects(config)]);
        const progress = await loadAssignmentProgress(client, signature, state.last_sync, signal);
        const now = progress ? new Date(progress.now) : new Date();
        if (Number.isNaN(now.getTime())) throw new Error('Invalid Jira assignment checkpoint time');
        const full = progress ? progress.full : needsFullAssignmentSync(state, signature, now);
        const result = await syncAssignments(provider, client.taskTransport, {
          signal, since: full ? undefined : state.last_sync, recent: full ? {} : state.recent,
          allowedIDs: full ? undefined : state.allowed_ids, now, resume: progress,
          onCheckpoint: checkpoint => saveAssignmentProgress(client, { ...checkpoint,
            signature, base_last_sync: state.last_sync || null, now: now.toISOString(), full }, signal) });
        const recent = Object.fromEntries(Object.entries({ ...(state.recent || {}), ...result.recent })
          .filter(([, updated]) => Number.isFinite(Date.parse(updated)) && Date.parse(updated) >= now.getTime() - 3 * 60 * 1000));
        await client.setContext('jira_assignment_sync', { signature, last_sync: now.toISOString(),
          last_full_sync: full ? now.toISOString() : state.last_full_sync,
          allowed_ids: result.allowedIDs, recent }, { signal });
        await clearAssignmentProgress(client, Math.max(progress?.chunks || 0,
          Math.ceil(result.count / ASSIGNMENT_IDS_PER_CHUNK)), signal)
          .catch(error => pluginLog('Jira assignment checkpoint cleanup failed', 'WARN', { error: String(error) }));
        await client.reportStatus('OK', 'Назначения Jira синхронизированы',
          { metrics: { assigned_tasks: result.count } });
        pluginLog('plugin sync completed', 'INFO', { items: result.count, full });
      } catch (error) {
        pluginLog('plugin sync failed', 'WARN', { error: String(error?.stack || error) });
        await client.reportStatus('DEGRADED', 'Не удалось синхронизировать назначения Jira').catch(() => {});
      }
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 30000);
      try {
        await client.runResourceWorker(provider, {
          signal: controller.signal, pollMilliseconds: 3000, probeMilliseconds: 30000 });
      } finally { clearTimeout(timer); }
    } catch (error) {
      pluginLog('plugin authorization failed', 'WARN', { error: String(error?.stack || error) });
      await client.reportStatus('DEGRADED', 'Ожидает доступ к Jira').catch(() => {});
      await new Promise(resolve => setTimeout(resolve, 30000));
    }
  }
}

if (process.env.SECRETARY_PLUGIN_ID) main().catch(() => { process.exitCode = 1; });
