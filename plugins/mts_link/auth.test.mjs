import test from 'node:test';
import assert from 'node:assert/strict';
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
