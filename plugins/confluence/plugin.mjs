import { readFile } from 'node:fs/promises';
import * as tls from 'node:tls';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import { PluginClient, createResourceTransport, createSignedTransport } from './sdk/index.mjs';

const MAX_BODY = 64 * 1024;
const MAX_RESPONSE = 2 * 1024 * 1024;

export function limitUTF8(text, maxBytes = MAX_BODY) {
  const bytes = Buffer.from(String(text));
  if (bytes.length <= maxBytes) return String(text);
  const decoder = new TextDecoder('utf-8', { fatal: true });
  for (let end = maxBytes; end >= maxBytes - 3; end--) {
    try { return decoder.decode(bytes.subarray(0, end)); } catch { /* Drop an incomplete UTF-8 character. */ }
  }
  return '';
}

const pluginLog = (event, level = 'INFO', details = {}) => console.error(JSON.stringify({ event, level, ...details }));

export function baseURL(raw) {
  const url = new URL(raw);
  if (url.protocol !== 'https:' || !url.hostname.includes('.') || url.username || url.password ||
      url.search || url.hash) throw new Error('Confluence requires an HTTPS address');
  url.pathname = url.pathname.replace(/\/$/, '');
  return url;
}

function contextPath(base) {
  return base.pathname.replace(/\/$/, '');
}

export function pageID(reference, base) {
  const url = new URL(reference);
  const context = contextPath(base);
  if (url.origin !== base.origin || context &&
      !url.pathname.startsWith(`${context}/`) && url.pathname !== context) return null;
  const match = url.pathname.match(/(?:^|\/)pages\/(\d+)(?:\/|$)/) ||
    url.pathname.match(/(?:^|\/)viewpage\.action$/) && [null, url.searchParams.get('pageId')];
  return match?.[1] && /^\d+$/.test(match[1]) ? match[1] : null;
}

export function displayPage(reference, base) {
  const url = new URL(reference);
  const context = contextPath(base);
  if (url.origin !== base.origin || context && !url.pathname.startsWith(`${context}/`)) return null;
  const relative = url.pathname.slice(context.length);
  const match = relative.match(/^\/display\/([^/]+)\/([^/]+)$/);
  if (!match) return null;
  return { space: decodeURIComponent(match[1]), title: decodeURIComponent(match[2]).replaceAll('+', ' ') };
}

export function htmlText(html) {
  return String(html || '').replace(/<\s*br\s*\/?\s*>/gi, '\n')
    .replace(/<\/(?:p|div|h[1-6]|li|tr)>/gi, '\n')
    .replace(/<[^>]*>/g, ' ')
    .replace(/&(?:nbsp|#160);/gi, ' ').replace(/&amp;/gi, '&')
    .replace(/&lt;/gi, '<').replace(/&gt;/gi, '>').replace(/&quot;/gi, '"')
    .replace(/&#(?:39|x27);/gi, "'").replace(/[ \t]+/g, ' ')
    .replace(/\n[ \t]+/g, '\n').replace(/\n{3,}/g, '\n\n').trim();
}

function credentials(config) {
  if (config.auth_type === "pat" && config.personal_token) return { Authorization: `Bearer ${config.personal_token}` };
  if (config.api_token && config.api_email) return { Authorization:
    `Basic ${Buffer.from(`${config.api_email}:${config.api_token}`).toString('base64')}` };
  if (config.api_token) return { Authorization: `Bearer ${config.api_token}` };
  return {};
}

export class ConfluenceProvider {
  constructor(config, fetchImpl = fetch) {
    this.base = baseURL(config.base_url);
    this.config = config;
    this.fetch = fetchImpl;
  }

  headers() { return {Accept: 'application/json', ...credentials(this.config)}; }

  async request(path, { signal } = {}) {
    const url = new URL(`${contextPath(this.base)}${path}`, this.base.origin);
    const started = Date.now();
    let response;
    try {
      response = await this.fetch(url, { headers: { Accept: 'application/json', ...credentials(this.config) },
        redirect: 'manual', signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(20000)]) : AbortSignal.timeout(20000) });
      pluginLog('Confluence HTTP response', 'INFO', { url: url.href, http_status: response.status, duration_ms: Date.now() - started });
    } catch (error) {
      pluginLog('Confluence HTTP failed', 'ERROR', { url: url.href, error: String(error?.stack || error) });
      throw error;
    }
    if (response.status === 401 || response.status === 302 || response.status === 303) return { status: 'auth_required' };
    if (response.status === 403) return { status: 'forbidden' };
    if (response.status === 404) return { status: 'not_found' };
    if (!response.ok) return { status: 'unavailable' };
    if (Number(response.headers.get('content-length') || 0) > MAX_RESPONSE) return { status: 'unavailable' };
    const text = await response.text();
    if (text.length > MAX_RESPONSE) return { status: 'unavailable' };
    let data;
    try { data = JSON.parse(text); } catch { return { status: 'auth_required' }; }
    return { status: 'available', data };
  }

  async probe({ signal } = {}) {
    const result = await this.request('/rest/api/user/current', { signal });
    return result.status === 'available';
  }

  async page(reference, { expand = 'version', signal } = {}) {
    const id = pageID(reference, this.base);
    if (id) return this.request(`/rest/api/content/${id}?expand=${expand}`, { signal });
    const display = displayPage(reference, this.base);
    if (!display) return { status: 'not_found' };
    const result = await this.request(`/rest/api/content?spaceKey=${encodeURIComponent(display.space)}` +
      `&title=${encodeURIComponent(display.title)}&expand=${expand}&limit=1`, { signal });
    if (result.status !== 'available') return result;
    return result.data.results?.[0] ? { status: 'available', data: result.data.results[0] } : { status: 'not_found' };
  }

  async availability(reference, options = {}) {
    const result = await this.page(reference, options);
    return { status: result.status };
  }

  async get(reference, options = {}) {
    const result = await this.page(reference, { ...options, expand: 'body.storage,version,ancestors' });
    if (result.status !== 'available') return { status: result.status };
    const page = result.data;
    if (page?.type !== 'page' || !page.title || !page.version?.number || !page.version.when)
      return { status: 'unavailable' };
    // A container page can have an empty body while its title still supplies
    // useful hierarchy context. Treat it as readable so linked messages do
    // not wait forever for content that will never appear.
    const content = limitUTF8(htmlText(page.body?.storage?.value)) || page.title;
    const updated = page.version.when;
    const links = (page.ancestors || []).slice(-1).filter(item => /^\d+$/.test(item.id || ''))
      .map(item => ({ relation: 'parent', reference: `${this.base.origin}${contextPath(this.base)}/pages/viewpage.action?pageId=${item.id}` }));
    return { status: 'available', resource: { type: 'document', title: page.title,
      content, url: reference, version: String(page.version.number), updated_at: updated, links } };
  }

  async search(query, { signal } = {}) {
    const phrase = String(query || '').trim().slice(0, 200).replace(/["\\]/g, ' ').trim();
    if (!phrase) return { status: 'available', results: [] };
    const cql = encodeURIComponent(`type=page and text ~ "${phrase}"`);
    const result = await this.request(`/rest/api/content/search?cql=${cql}&limit=20&expand=body.storage,version`, { signal });
    if (result.status !== 'available') return { status: result.status };
    return { status: 'available', results: (result.data.results || []).slice(0, 20)
      .filter(page => page.type === 'page' && page.title && page.version?.number && page.version.when &&
        htmlText(page.body?.storage?.value))
      .map(page => ({ type: 'document', title: page.title,
        content: limitUTF8(htmlText(page.body.storage.value)),
        url: new URL(page._links?.webui
          ? `${contextPath(this.base)}${page._links.webui}`
          : `${contextPath(this.base)}/pages/viewpage.action?pageId=${page.id}`, this.base.origin).href,
        version: String(page.version.number), updated_at: page.version.when })) };
  }
}

export async function loadConfig(path) {
  const config = JSON.parse(await readFile(path, 'utf8'));
  baseURL(config.base_url);
  if (config.auth_type === 'pat' ? !config.personal_token : !config.api_token) throw new Error('Confluence authentication is not configured');
  for (const key of ['api_email', 'api_token', 'personal_token']) {
    if (config[key] && (typeof config[key] !== 'string' || /[\r\n]/.test(config[key])))
      throw new Error('Invalid Confluence credentials');
  }
  return config;
}

export function trustSystemCAs() {
  // Corporate Confluence can use a root trusted by the OS but absent from
  // Node's bundled CA list. Keep TLS verification enabled for both stores.
  if (typeof tls.getCACertificates === 'function' && typeof tls.setDefaultCACertificates === 'function') {
    const systemCAs = tls.getCACertificates('system');
    if (systemCAs.length) tls.setDefaultCACertificates([...tls.getCACertificates('default'), ...systemCAs]);
  }
}

export function knowledgeStatus(metrics) {
  return {status: 'OK', message: metrics.skipped_attachments
    ? `Индексация завершена; пропущено вложений неподдерживаемых форматов: ${metrics.skipped_attachments}`
    : 'Индексация Confluence завершена'};
}

export function syncFailureStatus(error) {
  if (error?.name === 'PluginApiError' && Number.isInteger(error.status))
    return `Сервер приложения отклонил данные Confluence (HTTP ${error.status})`;
  if (error?.name === 'TimeoutError' || error?.name === 'AbortError')
    return 'Синхронизация Confluence прервана по таймауту';
  return 'Ошибка синхронизации Confluence; подробности в журнале';
}

async function main() {
  const { SECRETARY_PLUGIN_ID: pluginId, SECRETARY_PLUGIN_SECRET: secret,
    SECRETARY_PLUGIN_BASE_URL: gateway, SECRETARY_PLUGIN_CONFIG_FILE: configFile } = process.env;
  if (!pluginId || !secret || !gateway || !configFile) return;
  trustSystemCAs();
  const common = { baseUrl: gateway, pluginId, secret };
  const client = new PluginClient({ resourceTransport: createResourceTransport(common),
    contextTransport: { get: createSignedTransport({ ...common, resource: 'contextGet' }),
      put: createSignedTransport({ ...common, resource: 'contextPut' }),
      delete: createSignedTransport({ ...common, resource: 'contextDelete' }) },
    statusTransport: createSignedTransport({ ...common, resource: 'status' }) });
  const {runPublicationWorker}=await import('./publication.mjs');
  void runPublicationWorker(common,configFile,{connection:true});
  let lastProbe = null;
  for (;;) {
    try {
      const loaded = await loadConfig(configFile);
      const config = loaded;
      if(config.publish_space_key && !config.tracking_scopes){await new Promise(resolve=>setTimeout(resolve,30000));continue;}
      if (config.tracking_scopes && JSON.parse(config.tracking_scopes).length || !config.tracking_scopes && (config.scope_type || config.space_keys)) {
        const {syncKnowledge} = await import('./knowledge.mjs');
        await client.reportStatus('BUSY','Индексация разделов Confluence');
        const metrics = await syncKnowledge(new ConfluenceProvider(config),
          createSignedTransport({...common,resource:'documentSync'}),
          createSignedTransport({...common,resource:'documentExtract'}),
          {progress:metrics=>client.reportStatus('BUSY','Индексация разделов Confluence',{metrics})});
        const status=knowledgeStatus(metrics);
        await client.reportStatus(status.status,status.message,{metrics});
        await new Promise(resolve=>setTimeout(resolve,300000));
        continue;
      }
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 30000);
      try {
        const provider = new ConfluenceProvider(config);
        const probe = provider.probe.bind(provider);
        provider.probe = async options => {
          let available = false;
          try { available = await probe(options); } catch { /* Retry on the next probe. */ }
          if (available !== lastProbe) {
            pluginLog(available ? 'plugin probe succeeded' : 'plugin probe failed', available ? 'INFO' : 'WARN');
            lastProbe = available;
          }
          await client.reportStatus(available ? 'OK' : 'DEGRADED',
            available ? 'Доступ к Confluence подтверждён' : 'Нет доступа к Confluence').catch(() => {});
          return available;
        };
        await client.runResourceWorker(provider, {
          signal: controller.signal, pollMilliseconds: 3000, probeMilliseconds: 30000 });
      } finally { clearTimeout(timer); }
    } catch (error) {
      pluginLog('plugin sync failed', 'WARN', { error: String(error?.stack || error) });
      await client.reportStatus('DEGRADED', syncFailureStatus(error)).catch(() => {});
      await new Promise(resolve => setTimeout(resolve, 30000));
    }
  }
}

if (process.env.SECRETARY_PLUGIN_ID && process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) main().catch(() => { process.exitCode = 1; });
