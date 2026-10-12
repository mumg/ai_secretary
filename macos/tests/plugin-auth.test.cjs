const { test } = require('node:test');
const assert = require('node:assert/strict');
const { EventEmitter } = require('node:events');
const { PluginAuth, candidateValues, cookieHeader, declaredFlow, preparedStartURL, callbackValue } = require('../plugin-auth.cjs');

const origin = 'http://127.0.0.1:18000';
const requestId = 'd5452c0a-99d1-4c3f-a1dc-6205806f7401';
const tabsFlow = {
  id: 'corporate_sso', label: 'Corporate SSO', start_url: 'https://tabs.example.test/workbench',
  capture: { kind: 'local_storage_token', origin: 'https://tabs.example.test',
    storage_key: 'auth-token', token_field: 'token' },
  verification: { url: 'https://tabs.example.test/api/data', json_path: 'data.id', equals: 'sample-sheet' },
  credential_field: 'authorization', cookie_field: 'cookie', value_prefix: 'Bearer ',
};

function fixture(spec = tabsFlow, { valid = true } = {}) {
  const windows = [], saved = [], sent = [];
  const owner = new EventEmitter(); owner.isDestroyed = () => false;
  owner.webContents = new EventEmitter();
  owner.webContents.mainFrame = { url: `${origin}/admin` };
  owner.webContents.getURL = () => owner.webContents.mainFrame.url;
  owner.webContents.send = (_, message) => sent.push(message);
  class Popup extends EventEmitter {
    constructor(options) {
      super(); this.options = options; this.webContents = new EventEmitter();
      this.webContents.getURL = () => this.url;
      this.webContents.executeJavaScript = async () => JSON.stringify({ space: { user: { token: 'fictional-test-token-12345' } } });
      this.webContents.setWindowOpenHandler = handler => { this.open = handler; };
      windows.push(this);
    }
    removeMenu() {}
    isDestroyed() { return Boolean(this.destroyed); }
    destroy() { this.destroyed = true; this.emit('closed'); }
    loadURL(url) { this.url = url; return Promise.resolve(); }
  }
  const partition = {
    setPermissionRequestHandler() {}, setPermissionCheckHandler() {},
    webRequest: { onHeadersReceived(...args) { partition.interceptor = args.at(-1); } },
    cookies: { get: async () => [{ name: 'session', value: 'fictional-cookie',
      domain: `.${new URL(spec.capture.origin).hostname}` }] },
    fetch: async () => ({ ok: valid, headers: { get: name => name === 'content-type' ? 'application/json' : null },
      json: async () => ({ data: { id: 'sample-sheet' } }) }),
  };
  const ipcMain = new EventEmitter();
  const fetcher = async (url, options) => {
    if (url.endsWith('/api/v1/admin/plugins')) return { ok: true, json: async () => ({ items: [{
      id: 'sample_plugin', permissions: ['tasks.write', 'auth.interactive'], auth_flows: [spec],
    }] }) };
    saved.push({ url, options }); return { ok: true };
  };
  const auth = new PluginAuth({ BrowserWindow: Popup, session: { fromPartition: () => partition },
    ipcMain, fetcher }, owner, () => origin);
  const event = { sender: owner.webContents, senderFrame: owner.webContents.mainFrame };
  return { auth, event, windows, saved, sent, partition };
}

test('registered flow and captures reject undeclared or lookalike origins', () => {
  const plugin = { id: 'sample_plugin', permissions: ['auth.interactive'], auth_flows: [tabsFlow] };
  assert.equal(declaredFlow(plugin, 'corporate_sso'), tabsFlow);
  assert.equal(declaredFlow({ ...plugin, permissions: [] }, 'corporate_sso'), null);
  assert.equal(declaredFlow({ ...plugin, auth_flows: [{ ...tabsFlow, start_url: 'http://tabs.example.test' }] }, 'corporate_sso'), null);
  assert.deepEqual(candidateValues(JSON.stringify({ nested: { token: 'fictional-test-token-12345' } }), 'token'), ['fictional-test-token-12345']);
  assert.equal(cookieHeader([{ name: 'safe', value: 'value', domain: '.tabs.example.test' },
    { name: 'evil', value: 'value', domain: 'tabs.example.test.evil.test' }], 'tabs.example.test'), 'safe=value');
  const redirect = { callback_url: 'https://login.example.test/callback', parameter: 'code' };
  assert.equal(callbackValue('https://login.example.test/callback?code=fake-code', redirect), 'fake-code');
  assert.equal(callbackValue('https://login.example.test.evil.test/callback?code=fake-code', redirect), null);
});

test('browser cookie SSO saves the verified session for one plugin source', async () => {
  const spec = { id: 'corporate_sso', label: 'SSO', start_url: 'https://wiki.example.test/confluence',
    capture: { kind: 'browser_cookie', origin: 'https://wiki.example.test' },
    verification: { url: 'https://wiki.example.test/confluence/rest/api/user/current' },
    credential_field: 'sso_cookie' };
  const f = fixture(spec);
  f.auth.handle(f.event, { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: spec.id });
  await new Promise(resolve => setImmediate(resolve));
  await f.auth.check(f.auth.flow);
  assert.equal(f.saved.length, 1);
  assert.deepEqual(JSON.parse(f.saved[0].options.body), { values: { sso_cookie: 'session=fictional-cookie' } });
  assert.doesNotMatch(JSON.stringify(f.sent), /fictional-cookie/);
});

test('SSO exchanges a session for a verified PAT without saving the cookie', async () => {
  const spec = { id: 'corporate_sso', label: 'SSO', start_url: 'https://wiki.example.test/confluence',
    capture: { kind: 'browser_pat', origin: 'https://wiki.example.test' },
    verification: { url: 'https://wiki.example.test/confluence/rest/api/user/current' },
    credential_field: 'managed_pat', pat_issued_field: 'managed_pat_issued_at', pat_id_field: 'managed_pat_id' };
  const f = fixture(spec);
  const requests = [];
  f.partition.fetch = async (url, options) => {
    requests.push({ url, options });
    const payload = options.method === 'POST' ? { rawToken: 'fictional-managed-token-123', id: 42 }
      : { userKey: 'fictional-user' };
    return { ok: true, headers: { get: name => name === 'content-type' ? 'application/json' : null },
      json: async () => payload };
  };
  f.auth.handle(f.event, { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: spec.id });
  await new Promise(resolve => setImmediate(resolve));
  await f.auth.check(f.auth.flow);
  assert.equal(requests[1].url, 'https://wiki.example.test/confluence/rest/pat/latest/tokens');
  assert.equal(JSON.parse(requests[1].options.body).expirationDuration, 30);
  assert.equal(requests[2].options.credentials, 'omit');
  assert.equal(f.saved.length, 1);
  const values = JSON.parse(f.saved[0].options.body).values;
  assert.equal(values.managed_pat, 'fictional-managed-token-123');
  assert.equal(values.managed_pat_id, '42');
  assert.ok(Number.isFinite(Date.parse(values.managed_pat_issued_at)));
  assert.doesNotMatch(JSON.stringify(values), /fictional-cookie/);
  assert.doesNotMatch(JSON.stringify(f.sent), /fictional-managed-token|fictional-cookie/);
});

test('an already authenticated Confluence session reports why PAT issuance was denied', async () => {
  const spec = { id: 'corporate_sso', label: 'SSO', start_url: 'https://wiki.example.test/confluence',
    capture: { kind: 'browser_pat', origin: 'https://wiki.example.test' },
    verification: { url: 'https://wiki.example.test/confluence/rest/api/user/current' },
    credential_field: 'managed_pat', pat_issued_field: 'managed_pat_issued_at', pat_id_field: 'managed_pat_id' };
  const f = fixture(spec);
  let patRequests = 0;
  f.partition.fetch = async (_url, options) => {
    if (options.method === 'POST') {
      patRequests++;
      return { ok: false, status: 403, headers: { get: () => null } };
    }
    return { ok: true, headers: { get: () => 'application/json' },
      json: async () => ({ userKey: 'fictional-user' }) };
  };
  f.auth.handle(f.event, { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: spec.id });
  await new Promise(resolve => setImmediate(resolve));
  await f.auth.check(f.auth.flow);
  assert.equal(f.windows[0].isDestroyed(), true);
  assert.equal(f.auth.flow, null);
  assert.equal(patRequests, 1);
  assert.equal(f.sent.at(-1).action, 'error');
  assert.match(f.sent.at(-1).message, /HTTP 403/);
  assert.doesNotMatch(JSON.stringify(f.sent), /fictional-cookie/);
  assert.equal(patRequests, 1);
});

test('desktop host verifies declared plugin SSO and keeps credentials out of renderer', async () => {
  const f = fixture();
  const message = { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: 'corporate_sso' };
  f.auth.handle({ ...f.event, senderFrame: { url: `${origin}/admin` } }, message);
  assert.equal(f.windows.length, 0);
  f.auth.handle(f.event, { ...message, authFlowId: 'unknown' });
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(f.windows.length, 0);
  f.auth.handle(f.event, message);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(f.windows.length, 1);
  assert.equal(f.windows[0].options.webPreferences.sandbox, true);
  assert.equal(f.windows[0].options.webPreferences.nodeIntegration, false);
  assert.equal(f.windows[0].options.webPreferences.preload, undefined);
  await f.auth.check(f.auth.flow);
  assert.equal(f.saved.length, 1);
  assert.equal(f.saved[0].url, `${origin}/api/v1/admin/plugins/sample_plugin/settings`);
  assert.deepEqual(JSON.parse(f.saved[0].options.body), { values: {
    authorization: 'Bearer fictional-test-token-12345', cookie: 'session=fictional-cookie',
  } });
  assert.equal(f.sent.at(-1).action, 'complete');
  assert.doesNotMatch(JSON.stringify(f.sent), /fictional-test-token|fictional-cookie/);
});

test('another plugin can register response-location interception without desktop code changes', async () => {
  const spec = { id: 'company_sso', label: 'Company sign-in', start_url: 'https://login.example.test/start',
    capture: { kind: 'response_location_query', origin: 'https://login.example.test',
      callback_url: 'customapp://mobile/login', parameter: 'authCode' },
    verification: {}, credential_field: 'auth_code', value_prefix: '',
  };
  const f = fixture(spec);
  f.auth.handle(f.event, { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: 'company_sso' });
  await new Promise(resolve => setImmediate(resolve));
  let intercepted;
  f.partition.interceptor({ url: 'https://login.example.test/finish', statusCode: 302,
    responseHeaders: { Location: ['customapp://mobile/login?authCode=fake-code'] } },
  result => { intercepted = result; });
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(intercepted, { cancel: true });
  assert.deepEqual(JSON.parse(f.saved[0].options.body), { values: { auth_code: 'fake-code' } });
  assert.equal(f.sent.at(-1).action, 'complete');
  assert.doesNotMatch(JSON.stringify(f.sent), /fake-code/);
});

test('prepared SSO uses the declared callback and exchanges the intercepted code on the server', async () => {
  const spec = { id: 'corporate_sso', label: 'Corporate sign-in',
    start_url: 'https://login.example.test/sso/', start_url_callback_param: 'returnUrl',
    exchange_path: '/api/v1/admin/plugin-auth/{plugin}/exchange',
    capture: { kind: 'response_location_query', origin: 'https://login.example.test',
      callback_url: 'sampleapp://mobile/login', parameter: 'authCode' },
    verification: {}, credential_field: 'access_token' };
  const url = 'https://login.example.test/sso/saml/login?returnUrl=sampleapp%3A%2F%2Fmobile%2Flogin';
  assert.equal(preparedStartURL(url, spec), url);
  assert.equal(preparedStartURL('https://login.example.test.evil.test/sso/saml/login?returnUrl=sampleapp%3A%2F%2Fmobile%2Flogin', spec), null);
  assert.equal(preparedStartURL('https://login.example.test/sso/saml/login?returnUrl=evilapp%3A%2F%2Fmobile%2Flogin', spec), null);
  const f = fixture(spec);
  f.auth.handle(f.event, { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: spec.id,
    authorizationUrl: url, ticket: 'fictional-ticket-12345' });
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(f.windows[0].url, url);
  let intercepted;
  f.partition.interceptor({ url: 'https://login.example.test/sso/saml/finish', statusCode: 302,
    responseHeaders: { Location: ['sampleapp://mobile/login?authCode=fake-code'] } },
  result => { intercepted = result; });
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(intercepted, { cancel: true });
  assert.equal(f.saved[0].url, `${origin}/api/v1/admin/plugin-auth/sample_plugin/exchange`);
  assert.deepEqual(JSON.parse(f.saved[0].options.body), { ticket: 'fictional-ticket-12345',
    auth_code: 'fake-code', authorization_url: url });
  assert.equal(f.sent.at(-1).action, 'complete');
  assert.doesNotMatch(JSON.stringify(f.sent), /fake-code|fictional-ticket/);
});

test('unverified session is never saved', async () => {
  const f = fixture(tabsFlow, { valid: false });
  f.auth.handle(f.event, { action: 'start', flowId: requestId, pluginId: 'sample_plugin', authFlowId: 'corporate_sso' });
  await new Promise(resolve => setImmediate(resolve));
  await f.auth.check(f.auth.flow);
  assert.equal(f.saved.length, 0);
  await f.auth.finish({ action: 'cancelled' });
});
