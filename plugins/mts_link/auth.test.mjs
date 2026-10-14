import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { authorize } from './auth.mjs';

test('source authorization discovers an organization, prepares SSO and exchanges the code', async t => {
  const calls = [];
  const original = globalThis.fetch;
  t.after(() => { globalThis.fetch = original; });
  globalThis.fetch = async (url, options) => {
    calls.push({ url, body: JSON.parse(options.body) });
    const value = url.includes('GetLoginOrganizationsByEmail')
      ? { value: { items: [{ id: '12345678901234567890', name: 'Example Organization', methods: [
        { type: 'SAMLLoginMethod', value: { params: 'sample', connectionToken: 'fictional' } },
      ] }] } }
      : { type: 'Tokens', value: { accessToken: 'fictional-access', refreshToken: 'fictional-refresh' } };
    return { ok: true, text: async () => JSON.stringify(value) };
  };
  const identity = 'user@example.test';
  const settings = { base_url: 'https://gw.mts-link.ru' };
  const discovered = await authorize({ action: 'discover', identity, settings });
  assert.deepEqual(discovered.choices, [{ id: '12345678901234567890:0', label: 'Example Organization (SAML)' }]);
  const prepared = await authorize({ action: 'prepare', identity, choice: discovered.choices[0].id, settings });
  const url = new URL(prepared.authorization_url);
  assert.equal(url.origin, 'https://gw.mts-link.ru');
  assert.equal(url.searchParams.get('returnUrl'), 'mtslink://mobile/login');
  assert.equal(url.searchParams.get('token'), 'fictional');
  const exchanged = await authorize({ action: 'exchange', auth_code: 'fictional-code', settings });
  assert.deepEqual(exchanged.credentials, { access_token: 'fictional-access', refresh_token: 'fictional-refresh' });
  assert.equal(calls.at(-1).body.authCode, 'fictional-code');
});

test('source authorization rejects a choice absent from current organizations', async t => {
  const original = globalThis.fetch;
  t.after(() => { globalThis.fetch = original; });
  globalThis.fetch = async () => ({ ok: true, text: async () => JSON.stringify({ value: { items: [] } }) });
  await assert.rejects(() => authorize({ action: 'prepare', identity: 'user@example.test', choice: 'other:0',
    settings: { base_url: 'https://gw.mts-link.ru' } }),
    /Выберите организацию заново/);
});

test('SSO refuses a source configured for another gateway', async () => {
  await assert.rejects(() => authorize({ action: 'discover', identity: 'user@example.test',
    settings: { base_url: 'https://other.example.test' } }), /только для шлюза/);
});

test('authorization driver reports the transport cause instead of a bare fetch failed', t => {
  const directory = mkdtempSync(path.join(tmpdir(), 'mts-auth-'));
  t.after(() => { rmSync(directory, { recursive: true, force: true }); });
  const shim = path.join(directory, 'break-tls.mjs');
  writeFileSync(shim, `import tls from 'node:tls';
const original = tls.connect.bind(tls);
tls.connect = (...args) => { const socket = original(...args);
  setImmediate(() => socket.destroy(new Error('unable to verify the first certificate'))); return socket; };
`);
  const result = spawnSync(process.execPath, ['--import', shim, fileURLToPath(new URL('./auth.mjs', import.meta.url))], {
    input: JSON.stringify({ action: 'discover', identity: 'user@example.test',
      settings: { base_url: 'https://gw.mts-link.ru' } }),
    encoding: 'utf8',
  });
  assert.equal(result.status, 0, result.stderr);
  assert.match(JSON.parse(result.stdout).error, /^fetch failed: unable to verify the first certificate/);
});

test('channel choices load directly with the SSO token and refresh an expired token', async t => {
  const originalSocket = globalThis.WebSocket;
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.WebSocket = originalSocket; globalThis.fetch = originalFetch; });
  const attempts = [];
  const channel = '11111111-1111-4111-8111-111111111111';
  globalThis.WebSocket = class extends EventTarget {
    constructor() { super(); queueMicrotask(() => this.dispatchEvent(new Event('open'))); }
    send(raw) {
      const frame = JSON.parse(raw);
      if (frame.control?.name === 'token') {
        attempts.push(frame.control.param.token);
        queueMicrotask(() => this.dispatchEvent(new MessageEvent('message', { data: JSON.stringify({
          control: { name: 'setTokenResp', param: { status: frame.control.param.token === 'expired-token' ? 'denied' : 'ok' } },
        }) })));
      }
      if (frame.messages?.length) queueMicrotask(() => this.dispatchEvent(new MessageEvent('message', {
        data: JSON.stringify({ messages: [{ id: frame.messages[0].id, type: 'response', result: {
          type: 'ChannelList', value: { items: [{ chatId: channel, name: 'Sample channel' }] },
        } }] }),
      })));
    }
    close() {}
  };
  globalThis.fetch = async (url, options) => {
    assert.match(url, /AccountUcaas.Refresh$/);
    assert.equal(JSON.parse(options.body).refreshToken, 'sample-refresh');
    return { ok: true, text: async () => JSON.stringify({ type: 'Tokens', value: {
      accessToken: 'fresh-token', refreshToken: 'fresh-refresh',
    } }) };
  };
  const result = await authorize({ action: 'channels', settings: { base_url: 'https://gw.mts-link.ru',
    access_token: 'expired-token', refresh_token: 'sample-refresh' } });
  assert.deepEqual(result.items, [{ id: channel, name: 'Sample channel' }]);
  assert.deepEqual(attempts, ['expired-token', 'fresh-token']);
  assert.equal(result.tokens.access, 'fresh-token');
  assert.equal(result.tokens.refresh, 'fresh-refresh');
});
