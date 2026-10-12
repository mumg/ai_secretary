'use strict';

const { tr } = require('./i18n.cjs');

const CHANNEL = 'secretary:plugin-auth';
const FLOW_ID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const ID = /^[a-z][a-z0-9_-]{0,109}$/;

function isAdmin(raw, origin) {
  try {
    const url = new URL(raw);
    return url.origin === origin && ['/admin', '/admin/'].includes(url.pathname);
  } catch { return false; }
}

function httpsURL(raw) {
  try {
    const url = new URL(raw);
    return url.protocol === 'https:' && !url.username && !url.password && !url.hash &&
      url.hostname.includes('.') && !/^\d+\.\d+\.\d+\.\d+$/.test(url.hostname) ? url : null;
  } catch { return null; }
}

function candidateValues(raw, field) {
  let value;
  try { value = JSON.parse(raw); } catch { return []; }
  const found = new Set();
  const walk = (node, depth) => {
    if (!node || typeof node !== 'object' || depth > 4 || found.size >= 12) return;
    const token = node[field];
    if (typeof token === 'string' && token.length >= 8 && token.length <= 16384 &&
        /^[\x21-\x7e]+$/.test(token)) found.add(token);
    for (const child of Object.values(node)) walk(child, depth + 1);
  };
  walk(value, 0);
  return [...found];
}

function cookieHeader(cookies, host) {
  return cookies.filter(item => /^[A-Za-z0-9_!#$%&'*+.^`|~-]+$/.test(item.name) &&
    typeof item.value === 'string' && !/[\r\n;]/.test(item.value) &&
    (host === item.domain.replace(/^\./, '') || host.endsWith(`.${item.domain.replace(/^\./, '')}`)))
    .map(item => `${item.name}=${item.value}`).join('; ');
}

function declaredFlow(plugin, id) {
  const flow = plugin?.auth_flows?.find(item => item.id === id);
  if (!flow || !ID.test(plugin.id) || !ID.test(flow.id) ||
      !plugin.permissions?.includes('auth.interactive') ||
      !httpsURL(flow.start_url) || !httpsURL(flow.capture?.origin) ||
      flow.capture.origin !== new URL(flow.capture.origin).origin ||
      !ID.test(flow.credential_field) || (flow.cookie_field && !ID.test(flow.cookie_field)) ||
      !['local_storage_token', 'redirect_query', 'response_location_query', 'browser_cookie', 'browser_pat'].includes(flow.capture.kind)) return null;
  if (flow.exchange_path || flow.start_url_callback_param) {
    if (flow.capture.kind !== 'response_location_query' ||
        flow.exchange_path !== '/api/v1/admin/plugin-auth/{plugin}/exchange' ||
        !/^[A-Za-z][A-Za-z0-9_-]{0,127}$/.test(flow.start_url_callback_param || '') || flow.verification?.url) return null;
  }
  if (flow.capture.kind === 'browser_cookie' || flow.capture.kind === 'browser_pat') {
    if (!flow.verification?.url || flow.cookie_field ||
        new URL(flow.start_url).origin !== flow.capture.origin ||
        new URL(flow.verification.url).origin !== flow.capture.origin) return null;
    if (flow.capture.kind === 'browser_pat' &&
        (!ID.test(flow.pat_issued_field || '') || !ID.test(flow.pat_id_field || '') ||
         flow.pat_issued_field === flow.credential_field || flow.pat_id_field === flow.credential_field ||
         flow.pat_issued_field === flow.pat_id_field)) return null;
    return flow;
  }
  if (flow.verification?.url && (!httpsURL(flow.verification.url) ||
      new URL(flow.verification.url).origin !== flow.capture.origin)) return null;
  if (flow.capture.kind === 'local_storage_token') {
    if (!flow.capture.storage_key || !ID.test(flow.capture.token_field)) return null;
  } else {
    try {
      const callback = new URL(flow.capture.callback_url);
      if (!callback.hostname || callback.username || callback.password || callback.search || callback.hash ||
          !flow.capture.parameter ||
          (flow.capture.kind === 'redirect_query' && callback.origin !== flow.capture.origin)) return null;
    } catch { return null; }
  }
  return flow;
}

function preparedStartURL(raw, flow) {
  if (!flow.exchange_path || !flow.start_url_callback_param) return null;
  try {
    const actual = httpsURL(raw);
    const base = new URL(flow.start_url);
    if (!actual || actual.origin !== base.origin || !actual.pathname.startsWith(base.pathname) ||
        actual.searchParams.getAll(flow.start_url_callback_param).length !== 1 ||
        actual.searchParams.get(flow.start_url_callback_param) !== flow.capture.callback_url) return null;
    return actual.href;
  } catch { return null; }
}

function callbackValue(target, capture) {
  try {
    const actual = new URL(target);
    const expected = new URL(capture.callback_url);
    if (actual.protocol !== expected.protocol || actual.host !== expected.host ||
        actual.pathname !== expected.pathname || actual.hash || actual.username || actual.password ||
        actual.searchParams.getAll(capture.parameter).length !== 1) return null;
    const value = actual.searchParams.get(capture.parameter);
    return value && value.length <= 16384 && /^[\x21-\x7e]+$/.test(value) ? value : null;
  } catch { return null; }
}

function jsonValue(payload, path) {
  return path.split('.').reduce((value, name) => value && typeof value === 'object' ? value[name] : undefined, payload);
}

class PluginAuth {
  constructor({ BrowserWindow, session, ipcMain, fetcher = fetch }, owner, getOrigin) {
    this.BrowserWindow = BrowserWindow;
    this.session = session;
    this.fetcher = fetcher;
    this.owner = owner;
    this.getOrigin = getOrigin;
    this.flow = null;
    this.serial = 0;
    this.receive = (event, message) => this.handle(event, message);
    ipcMain.on(CHANNEL, this.receive);
    owner.webContents.on('did-start-navigation', (_event, _url, inPlace, mainFrame) => {
      if (mainFrame !== false && !inPlace) void this.finish({ action: 'cancelled' });
    });
    owner.on('closed', () => {
      ipcMain.removeListener(CHANNEL, this.receive);
      void this.finish({ action: 'cancelled' });
    });
  }

  allowed(event) {
    return !this.owner.isDestroyed() && event.sender === this.owner.webContents &&
      event.senderFrame === this.owner.webContents.mainFrame &&
      isAdmin(event.senderFrame.url, this.getOrigin());
  }

  send(message) {
    if (!this.owner.isDestroyed() && isAdmin(this.owner.webContents.getURL(), this.getOrigin()))
      this.owner.webContents.send(CHANNEL, { ...message, transport: 'desktop' });
  }

  handle(event, message) {
    if (!this.allowed(event) || !message || typeof message !== 'object') return;
    if (message.action === 'ping') { this.send({ action: 'ready' }); return; }
    if (!FLOW_ID.test(message.flowId || '')) return;
    if (message.action === 'cancel') {
      this.serial++;
      if (this.flow?.id === message.flowId) void this.finish({ action: 'cancelled' });
      return;
    }
    if (message.action !== 'start' || !ID.test(message.pluginId || '') || !ID.test(message.authFlowId || '')) return;
    void this.start(message, ++this.serial);
  }

  async start(message, serial) {
    await this.finish({ action: 'cancelled' });
    const origin = this.getOrigin();
    if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) return;
    let flow;
    try {
      const response = await this.fetcher(`${origin}/api/v1/admin/plugins`, { cache: 'no-store' });
      if (!response.ok) throw Error('Plugin list unavailable');
      const result = await response.json();
      flow = declaredFlow(result.items?.find(item => item.id === message.pluginId), message.authFlowId);
    } catch { /* No untrusted URL or credentials are sent back to the renderer. */ }
    if (serial !== this.serial || this.owner.isDestroyed() ||
        !isAdmin(this.owner.webContents.getURL(), origin)) return;
    const startURL = flow?.exchange_path ? preparedStartURL(message.authorizationUrl, flow) : flow?.start_url;
    if (!flow || !startURL || flow.exchange_path &&
        (typeof message.ticket !== 'string' || message.ticket.length < 16 || message.ticket.length > 8192)) {
      this.send({ action: 'error', flowId: message.flowId,
        message: tr('Сценарий входа плагина недоступен.') });
      return;
    }
    const partition = this.session.fromPartition(`persist:secretary-plugin-auth-${message.pluginId}-${flow.id}`, { cache: false });
    partition.setPermissionRequestHandler((_web, _permission, callback) => callback(false));
    partition.setPermissionCheckHandler(() => false);
    const popup = new this.BrowserWindow({ width: 850, height: 900, parent: this.owner,
      title: flow.label, autoHideMenuBar: true,
      webPreferences: { session: partition, sandbox: true, contextIsolation: true,
        nodeIntegration: false, webviewTag: false, webSecurity: true, safeDialogs: true } });
    popup.removeMenu();
    const active = { id: message.flowId, pluginId: message.pluginId, spec: flow, ticket: message.ticket,
      authorizationUrl: startURL,
      popup, partition, timer: null, poller: null, checking: false };
    this.flow = active;
    active.timer = setTimeout(() => void this.finish({ action: 'error',
      message: tr('Время входа истекло. Начните вход заново.') }), 15 * 60_000);
    if (flow.capture.kind === 'local_storage_token' || flow.capture.kind === 'browser_cookie' || flow.capture.kind === 'browser_pat') {
      active.poller = setInterval(() => void this.check(active), 2_000);
      popup.webContents.on('did-finish-load', () => void this.check(active));
      popup.webContents.on('did-navigate', () => void this.check(active));
    }
    if (flow.capture.kind === 'response_location_query') {
      const filter = { urls: [`${flow.capture.origin}/*`] };
      partition.webRequest.onHeadersReceived(filter, (details, callback) => {
        const location = Object.entries(details.responseHeaders || {})
          .find(([key]) => key.toLowerCase() === 'location')?.[1];
        let value = null;
        try {
          if (Array.isArray(location) && location.length === 1 &&
              new URL(details.url).origin === flow.capture.origin &&
              details.statusCode >= 300 && details.statusCode < 400)
            value = callbackValue(location[0], flow.capture);
        } catch { /* Ignore malformed redirect URLs. */ }
        callback({ cancel: Boolean(value) });
        if (value) void this.save(active, value).catch(() => {});
      });
    }
    popup.webContents.on('will-attach-webview', event => event.preventDefault());
    const navigate = (event, target) => {
      if (flow.capture.kind === 'redirect_query') {
        const value = callbackValue(target, flow.capture);
        if (value) { event.preventDefault(); void this.save(active, value).catch(() => {}); return; }
      }
      const url = httpsURL(target);
      if (!url) event.preventDefault();
    };
    popup.webContents.on('will-navigate', navigate);
    popup.webContents.on('will-redirect', navigate);
    popup.webContents.setWindowOpenHandler(({ url }) => {
      if (httpsURL(url)) void popup.loadURL(url).catch(() => {});
      return { action: 'deny' };
    });
    popup.on('closed', () => void this.finish({ action: 'cancelled' }));
    this.send({ action: 'opened', flowId: active.id });
    void popup.loadURL(startURL).catch(() => {
      if (this.flow === active) void this.finish({ action: 'error',
        message: tr('Не удалось открыть страницу входа. Проверьте подключение и повторите попытку.') });
    });
  }

  async check(active) {
    if (this.flow !== active || active.checking || active.popup.isDestroyed()) return;
    try {
      if (new URL(active.popup.webContents.getURL()).origin !== active.spec.capture.origin) return;
    } catch { return; }
    active.checking = true;
    try {
      if (active.spec.capture.kind === 'browser_cookie' || active.spec.capture.kind === 'browser_pat') {
        await this.save(active, null);
        return;
      }
      const capture = active.spec.capture;
      const script = `(() => { try { return localStorage.getItem(${JSON.stringify(capture.storage_key)}) || ''; } catch { return ''; } })()`;
      const raw = await active.popup.webContents.executeJavaScript(script, true);
      const tokens = candidateValues(raw, capture.token_field);
      for (const token of [...tokens, null]) {
        if (this.flow !== active) return;
        if (token || active.spec.cookie_field) {
          if (await this.save(active, token)) return;
        }
      }
    } catch { /* Navigation and transient API failures are retried while the sign-in window is open. */ }
    finally { active.checking = false; }
  }

  async save(active, token) {
    if (this.flow !== active) return false;
    const spec = active.spec;
    if (spec.exchange_path) {
      if (!token || !/^http:\/\/127\.0\.0\.1:\d+$/.test(this.getOrigin())) return false;
      try {
        const path = spec.exchange_path.replace('{plugin}', encodeURIComponent(active.pluginId));
        const response = await this.fetcher(`${this.getOrigin()}${path}`, {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ ticket: active.ticket, auth_code: token,
            authorization_url: active.authorizationUrl }),
        });
        if (!response.ok) throw Error('Exchange failed');
      } catch {
        if (this.flow === active) await this.finish({ action: 'error',
          message: tr('Не удалось сохранить вход плагина. Повторите попытку.') });
        return false;
      }
      await this.finish({ action: 'complete' });
      return true;
    }
    const source = spec.verification?.url || spec.capture.origin;
    let cookies = '';
    try {
      if (spec.cookie_field || ['browser_cookie', 'browser_pat'].includes(spec.capture.kind)) cookies = cookieHeader(await active.partition.cookies.get({ url: source }),
        new URL(spec.capture.origin).hostname);
    } catch {
      if (spec.capture.kind !== 'local_storage_token' && this.flow === active) await this.finish({ action: 'error',
        message: tr('Не удалось сохранить вход плагина. Повторите попытку.') });
      return false;
    }
    if (!token && !cookies) return false;
    const value = token ? `${spec.value_prefix || ''}${token}` : '';
    let identity;
    if (spec.verification?.url) {
      try {
        const response = await active.partition.fetch(spec.verification.url, {
          headers: value ? { Authorization: value } : {}, credentials: 'include',
        });
        if (!response.ok || Number(response.headers.get('content-length') || 0) > (64 << 20)) return false;
        if (spec.capture.kind === 'browser_cookie' || spec.capture.kind === 'browser_pat') {
          if (!(response.headers.get('content-type') || '').includes('json')) return false;
          if (spec.capture.kind === 'browser_pat') {
            identity = await response.json();
            if (!identity || typeof identity !== 'object' || identity.type === 'anonymous' ||
                !(identity.userKey || identity.username || identity.key || identity.name || identity.accountId)) return false;
          }
        } else {
          const payload = await response.json();
          if (String(jsonValue(payload, spec.verification.json_path)) !== spec.verification.equals) return false;
        }
      } catch { return false; }
    }
    const origin = this.getOrigin();
    if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) return false;
    const values = {};
    let issuedPAT = null;
    if (spec.capture.kind === 'browser_pat') {
      const endpoint = `${spec.start_url.replace(/\/$/, '')}/rest/pat/latest/tokens`;
      let failure = 'PAT API';
      try {
        const issued = await active.partition.fetch(endpoint, {
          method: 'POST', credentials: 'include', redirect: 'manual',
          headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-Atlassian-Token': 'no-check' },
          body: JSON.stringify({ name: 'AI Secretary', expirationDuration: 30 }),
        });
        if (!issued.ok) {
          failure = `PAT API: HTTP ${issued.status}`;
          throw Error('PAT issuance failed');
        }
        if (!(issued.headers.get('content-type') || '').includes('json') ||
            Number(issued.headers.get('content-length') || 0) > 65536) throw Error('PAT response format');
        const payload = await issued.json();
        const pat = payload?.rawToken;
        if (typeof pat !== 'string' || pat.length < 8 || pat.length > 16384 || !/^[\x21-\x7e]+$/.test(pat))
          throw Error('PAT response missing token');
        issuedPAT = { token: pat, id: payload.id == null ? '' : String(payload.id), endpoint };
        const verified = await active.partition.fetch(spec.verification.url, {
          credentials: 'omit', redirect: 'manual', headers: { Authorization: `Bearer ${pat}`, Accept: 'application/json' },
        });
        if (!verified.ok) {
          failure = `PAT verification: HTTP ${verified.status}`;
          throw Error('PAT verification failed');
        }
        if (!(verified.headers.get('content-type') || '').includes('json')) {
          failure = 'PAT verification: response format';
          throw Error('PAT verification failed');
        }
        const bearerIdentity = await verified.json();
        const key = ['userKey', 'username', 'key', 'name', 'accountId'].find(item => identity[item]);
        if (!key || bearerIdentity?.[key] !== identity[key]) {
          failure = 'PAT verification: account mismatch';
          throw Error('PAT identity differs');
        }
        values[spec.credential_field] = pat;
        values[spec.pat_issued_field] = new Date().toISOString();
        if (payload.id !== undefined && payload.id !== null) values[spec.pat_id_field] = String(payload.id);
      } catch {
        if (issuedPAT?.id && /^[0-9]+$/.test(issuedPAT.id)) {
          await active.partition.fetch(`${issuedPAT.endpoint}/${issuedPAT.id}`, {
            method: 'DELETE', credentials: 'omit', redirect: 'manual',
            headers: { Authorization: `Bearer ${issuedPAT.token}` },
          }).catch(() => {});
        }
        if (this.flow === active) await this.finish({ action: 'error',
          message: `${tr('Не удалось создать и проверить персональный токен. Проверьте разрешения PAT на сервере и повторите вход.')} (${failure})` });
        return false;
      }
    }
    if (value || spec.capture.kind === 'browser_cookie') values[spec.credential_field] =
      spec.capture.kind === 'browser_cookie' ? cookies : value;
    if (cookies && spec.cookie_field) values[spec.cookie_field] = cookies;
    try {
      const result = await this.fetcher(`${origin}/api/v1/admin/plugins/${active.pluginId}/settings`, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ values }),
      });
      if (!result.ok) throw Error('Save failed');
    } catch {
      if (issuedPAT?.id && /^[0-9]+$/.test(issuedPAT.id)) {
        await active.partition.fetch(`${issuedPAT.endpoint}/${issuedPAT.id}`, {
          method: 'DELETE', credentials: 'omit', redirect: 'manual',
          headers: { Authorization: `Bearer ${issuedPAT.token}` },
        }).catch(() => {});
      }
      if (this.flow === active) await this.finish({ action: 'error',
        message: tr('Не удалось сохранить вход плагина. Повторите попытку.') });
      return false;
    }
    await this.finish({ action: 'complete' });
    return true;
  }

  async finish(message) {
    const active = this.flow;
    if (!active) return;
    this.flow = null;
    clearTimeout(active.timer);
    clearInterval(active.poller);
    if (active.spec.capture.kind === 'response_location_query')
      active.partition.webRequest.onHeadersReceived(null);
    if (!active.popup.isDestroyed()) active.popup.destroy();
    this.send({ ...message, flowId: active.id });
  }
}

module.exports = { PluginAuth, CHANNEL, candidateValues, cookieHeader, declaredFlow, preparedStartURL, callbackValue, isAdmin };
