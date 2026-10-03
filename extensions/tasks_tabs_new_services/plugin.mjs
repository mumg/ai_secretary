import { readFile } from 'node:fs/promises';
import https from 'node:https';
import { PluginClient, createSignedTransport } from './sdk/index.mjs';

export const DATASHEET_ID = 'dstnDMrn5AA7AWGZa3';
export const TABS_URL = 'https://tabs.mts.ru/workbench';
export const TABS_API_URL = `https://tabs.mts.ru/fusion/v1/datasheets/${DATASHEET_ID}/records`;
export const APPROVAL_STATUS = 'Новый запрос';
const PAGE_SIZE = 500;
const moscowParts = new Intl.DateTimeFormat('en-US', {
  timeZone: 'Europe/Moscow', weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
});

export class DataError extends Error {}

function parts(instant) {
  return Object.fromEntries(moscowParts.formatToParts(instant).map(part => [part.type, part.value]));
}

export function isWorkTime(instant) {
  const p = parts(instant);
  return !['Sat', 'Sun'].includes(p.weekday) && Number(p.hour) >= 9 && Number(p.hour) < 18;
}

export function nextRun(instant) {
  const next = new Date(instant.getTime() + 60_000);
  next.setUTCSeconds(0, 0);
  for (let attempt = 0; attempt < 7 * 24 * 60; attempt++) {
    const p = parts(next);
    if (isWorkTime(next) && Number(p.minute) % 15 === 0) return next;
    next.setTime(next.getTime() + 60_000);
  }
  throw new DataError('No work interval in the next week');
}

function text(value) { return typeof value === 'string' ? value.trim() : ''; }

function values(value) {
  if (value == null) return [];
  if (Array.isArray(value)) return value.flatMap(values);
  if (typeof value === 'string') return [value.trim()];
  if (typeof value === 'number' && Number.isFinite(value)) return [String(value)];
  throw new DataError('Unsupported Tabs API field value');
}

export class RecordsPage {
  constructor(payload, pageNum) {
    const data = payload?.data;
    if (payload?.success !== true || payload.code !== 200 ||
        !Number.isSafeInteger(data?.total) || data.total < 0 ||
        data.pageNum !== pageNum || !Array.isArray(data.records) ||
        data.records.length > PAGE_SIZE || data.records.length > data.total) {
      throw new DataError('Invalid Tabs records response');
    }
    this.total = data.total;
    this.records = data.records;
  }

  candidates(cluster) {
    if (!text(cluster)) throw new DataError('Tabs cluster is not configured');
    const found = [];
    for (const record of this.records) {
      if (!record || typeof record.recordId !== 'string' || !record.recordId ||
          !record.fields || typeof record.fields !== 'object' || Array.isArray(record.fields)) {
        throw new DataError('Invalid Tabs record');
      }
      const field = name => values(record.fields[name]);
      if (field('Статус согласования')[0] !== APPROVAL_STATUS ||
          !field('Кластер продукта').includes(cluster)) continue;
      const name = field('Название сервиса')[0];
      const number = field('Номер согласования')[0];
      if (!name || !number || !Number.isFinite(record.createdAt) || !Number.isFinite(record.updatedAt)) {
        throw new DataError('Incomplete matching Tabs approval');
      }
      found.push({ id: record.recordId, number, name, description: field('Описание сервиса').join('\n'),
        createdAt: record.createdAt, updatedAt: record.updatedAt });
    }
    return found;
  }
}

export function makeTask(record, detectedAt, cluster) {
  if (!text(cluster)) throw new DataError('Tabs cluster is not configured');
  return {
    external_id: record.id,
    title: `Согласовать сервис №${record.number}: ${record.name}`.slice(0, 500),
    description: (`Номер согласования: ${record.number}\nID: ${record.id}\n` +
      `Кластер продукта: ${cluster}\nСтатус согласования: ${APPROVAL_STATUS}\n\n${record.description}`).slice(0, 20_000),
    status: 'NEW', priority: 'HIGH',
    due_at: new Date(detectedAt.getTime() + 3 * 86_400_000).toISOString(),
    source_url: TABS_URL,
    evidence: `Tabs: статус «${APPROVAL_STATUS}»; кластер «${cluster}».`,
    occurred_at: new Date(record.createdAt).toISOString(),
    source_updated_at: new Date(record.updatedAt).toISOString(),
  };
}

export async function loadConfig(path) {
  const config = JSON.parse(await readFile(path, 'utf8'));
  if (!config || typeof config !== 'object' || Array.isArray(config) ||
      !text(config.api_key) || !text(config.cluster) || config.cluster.length > 255 ||
      typeof config.api_key !== 'string' || /[\r\n]/.test(config.api_key) ||
      typeof config.cluster !== 'string') {
    throw new DataError('Tabs settings are missing or invalid');
  }
  config.api_key = config.api_key.trim();
  config.cluster = config.cluster.trim();
  return config;
}

export function fetchRecordsPage(config, pageNum, { signal, get = https.get } = {}) {
  return new Promise((resolve, reject) => {
    const url = new URL(TABS_API_URL);
    url.searchParams.set('fieldKey', 'name');
    url.searchParams.set('pageSize', String(PAGE_SIZE));
    url.searchParams.set('pageNum', String(pageNum));
    const headers = { Accept: 'application/json', Authorization: `Bearer ${config.api_key}` };
    const request = get(url, { headers, timeout: 60_000, signal }, response => {
      if (response.statusCode !== 200) {
        response.resume();
        reject(new DataError(`Tabs HTTP ${response.statusCode}`));
        return;
      }
      const chunks = []; let bytes = 0;
      response.on('data', chunk => {
        bytes += chunk.length;
        if (bytes > 64 << 20) { request.destroy(new DataError('Tabs response too large')); return; }
        chunks.push(chunk);
      });
      response.on('end', () => {
        try { resolve(JSON.parse(Buffer.concat(chunks).toString('utf8'))); }
        catch { reject(new DataError('Invalid Tabs JSON')); }
      });
      response.on('error', reject);
    });
    request.on('timeout', () => request.destroy(new DataError('Tabs timeout')));
    request.on('error', reject);
  });
}

const pause = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));

export async function poll(client, config, now = new Date(), fetcher = fetchRecordsPage) {
  const candidates = [];
  const seen = new Set();
  const seenFields = new Set();
  let total;
  for (let pageNum = 1; pageNum <= 1000; pageNum++) {
    const page = new RecordsPage(await fetcher(config, pageNum), pageNum);
    candidates.push(...page.candidates(config.cluster));
    if (total === undefined) total = page.total;
    if (page.total !== total || (page.records.length === 0 && seen.size < total)) {
      throw new DataError('Tabs records changed during pagination');
    }
    for (const record of page.records) {
      if (seen.has(record.recordId)) throw new DataError('Duplicate Tabs record across pages');
      seen.add(record.recordId);
      for (const name of Object.keys(record.fields)) seenFields.add(name);
    }
    if (seen.size === total) break;
    if (seen.size > total || pageNum === 1000) throw new DataError('Incomplete Tabs records pagination');
  }
  if (total > 0 && ['Статус согласования', 'Кластер продукта', 'Название сервиса',
    'Номер согласования'].some(name => !seenFields.has(name))) {
    throw new DataError('Required Tabs API fields are missing');
  }
  const result = await client.sendTasks(candidates.map(record => makeTask(record, now, config.cluster)));
  return { records: total || 0, candidates: candidates.length, created: result.created || 0,
    updated: result.updated || 0, unchanged: result.unchanged || 0 };
}

export async function run({ client, configFile, clock = () => new Date(), fetcher = fetchRecordsPage,
  sleep = pause, signal } = {}) {
  let target = isWorkTime(clock()) ? clock() : nextRun(clock());
  while (!signal?.aborted) {
    const now = clock();
    if (now < target) {
      await client.reportStatus('OK', 'Ожидает следующего опроса').catch(() => {});
      await sleep(Math.min(30_000, target - now));
      continue;
    }
    try {
      const config = await loadConfig(configFile);
      await client.reportStatus('BUSY', 'Загрузка данных TABS');
      const heartbeat = setInterval(() => {
        client.reportStatus('BUSY', 'Загрузка данных TABS').catch(() => {});
      }, 30_000);
      let result;
      try { result = await poll(client, config, now, fetcher); }
      finally { clearInterval(heartbeat); }
      await client.reportStatus('OK', `Найдено ${result.candidates}; добавлено ${result.created}`, {
        metrics: { poll_records: result.records, poll_candidates: result.candidates,
          poll_created: result.created, poll_updated: result.updated, poll_unchanged: result.unchanged },
      });
    } catch (error) {
      const message = error instanceof DataError && /HTTP 40[13]/.test(error.message) ?
        'Ошибка авторизации TABS' : error?.code === 'ENOENT' ?
          'Ожидает настройки TABS' : 'Ошибка загрузки TABS';
      await client.reportStatus('ERROR', message).catch(() => {});
      // Never log response bodies, URLs, cookies or untrusted error messages.
      console.error(`Tabs poll failed: ${error?.constructor?.name || 'Error'}`);
    }
    target = nextRun(clock());
  }
}

if (process.env.SECRETARY_PLUGIN_ID && process.env.SECRETARY_PLUGIN_SECRET &&
    process.env.SECRETARY_PLUGIN_BASE_URL && process.env.SECRETARY_PLUGIN_CONFIG_FILE) {
  const common = { baseUrl: process.env.SECRETARY_PLUGIN_BASE_URL,
    pluginId: process.env.SECRETARY_PLUGIN_ID, secret: process.env.SECRETARY_PLUGIN_SECRET };
  const client = new PluginClient({
    taskTransport: createSignedTransport({ ...common, resource: 'tasks' }),
    statusTransport: createSignedTransport({ ...common, resource: 'status' }),
  });
  run({ client, configFile: process.env.SECRETARY_PLUGIN_CONFIG_FILE }).catch(() => {
    console.error('Tabs plugin stopped');
    process.exitCode = 1;
  });
}
