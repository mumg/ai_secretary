import { readFile } from 'node:fs/promises';
import https from 'node:https';
import { PluginClient, createSignedTransport } from './sdk/index.mjs';

export const DATASHEET_ID = 'dstnDMrn5AA7AWGZa3';
export const TABS_URL = `https://tabs.mts.ru/nest/v1/datasheets/${DATASHEET_ID}/dataPack`;
export const APPROVAL_STATUS = 'Новый запрос';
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

export class DataPack {
  constructor(payload) {
    if (payload?.success !== true || payload.code !== 200 ||
        payload.data?.snapshot?.datasheetId !== DATASHEET_ID) throw new DataError('Invalid Tabs dataPack');
    this.snapshot = payload.data.snapshot;
    this.tables = Object.fromEntries(Object.entries(payload.data.foreignDatasheetMap || {}).map(
      ([id, entry]) => [id, entry.snapshot]));
    this.tables[DATASHEET_ID] = this.snapshot;
  }

  fieldId(name) {
    const matches = Object.entries(this.snapshot.meta?.fieldMap || {}).filter(([, field]) =>
      text(field.name).replace(/\s+/g, ' ') === name);
    if (matches.length !== 1) throw new DataError(`Missing or ambiguous Tabs field: ${name}`);
    return matches[0][0];
  }

  value(tableId, recordId, fieldId, depth = 0) {
    if (depth > 10) throw new DataError('Tabs lookup depth exceeded');
    const table = this.tables[tableId];
    const record = table?.recordMap?.[recordId];
    const field = table?.meta?.fieldMap?.[fieldId];
    if (!record || !field) throw new DataError('Missing referenced Tabs record or field');
    const raw = record.data?.[fieldId];
    const prop = field.property || {};
    if (field.type === 14) {
      const linkId = prop.relatedLinkFieldId;
      const link = table.meta.fieldMap[linkId];
      const refs = record.data?.[linkId] || [];
      if (!link || !Array.isArray(refs)) throw new DataError('Invalid Tabs lookup');
      return refs.flatMap(ref => this.value(link.property.foreignDatasheetId,
        ref, prop.lookUpTargetFieldId, depth + 1));
    }
    if (field.type === 20) {
      const number = record.recordMeta?.fieldUpdatedMap?.[fieldId]?.autoNumber;
      return number == null ? [] : [String(number)];
    }
    if (raw == null) return [];
    if (field.type === 3) {
      const option = prop.options?.find(item => item.id === raw);
      if (!option) throw new DataError('Unknown Tabs select option');
      return [option.name];
    }
    if ([1, 19].includes(field.type)) {
      if (!Array.isArray(raw) || raw.some(part => typeof part?.text !== 'string')) {
        throw new DataError('Invalid Tabs text fragments');
      }
      return [raw.map(part => part.text).join('').trim()];
    }
    throw new DataError(`Unsupported Tabs field type: ${field.type}`);
  }

  candidates(cluster) {
    if (!text(cluster)) throw new DataError('Tabs cluster is not configured');
    const fields = Object.fromEntries(['Статус согласования', 'Кластер продукта', 'Название сервиса',
      'Описание сервиса', 'Номер согласования'].map(name => [name, this.fieldId(name)]));
    const found = [];
    for (const [id, record] of Object.entries(this.snapshot.recordMap || {})) {
      const values = name => this.value(DATASHEET_ID, id, fields[name]);
      if (values('Статус согласования')[0] !== APPROVAL_STATUS ||
          !values('Кластер продукта').includes(cluster)) continue;
      const name = values('Название сервиса')[0];
      const number = values('Номер согласования')[0];
      if (!name || !number || !Number.isFinite(record.createdAt) || !Number.isFinite(record.updatedAt)) {
        throw new DataError('Incomplete matching Tabs approval');
      }
      found.push({ id, number, name, description: values('Описание сервиса').join('\n'),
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
      !['cookie', 'authorization'].some(key => text(config[key])) ||
      !text(config.cluster) || config.cluster.length > 255 ||
      ['cookie', 'authorization', 'cluster'].some(key =>
        config[key] !== undefined && typeof config[key] !== 'string')) {
    throw new DataError('Tabs settings are missing or invalid');
  }
  config.cluster = config.cluster.trim();
  return config;
}

export function fetchDataPack(config, { signal } = {}) {
  return new Promise((resolve, reject) => {
    const headers = { Accept: 'application/json' };
    if (config.cookie) headers.Cookie = config.cookie;
    if (config.authorization) headers.Authorization = config.authorization;
    const request = https.get(TABS_URL, { headers, timeout: 60_000, signal }, response => {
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

export async function poll(client, config, now = new Date(), fetcher = fetchDataPack) {
  const records = new DataPack(await fetcher(config)).candidates(config.cluster);
  const result = await client.sendTasks(records.map(record => makeTask(record, now, config.cluster)));
  return { candidates: records.length, created: result.created, unchanged: result.unchanged };
}

export async function run({ client, configFile, clock = () => new Date(), fetcher = fetchDataPack,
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
      await client.reportStatus('OK', `Найдено ${result.candidates}; добавлено ${result.created}`);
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
