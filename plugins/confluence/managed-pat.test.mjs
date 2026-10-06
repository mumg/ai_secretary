import { test } from 'node:test';
import assert from 'node:assert/strict';
import { managedPAT } from './managed-pat.mjs';

const now = new Date('2026-10-06T12:00:00.000Z');
const config = { base_url: 'https://wiki.example.test/confluence', auth_type: 'sso',
  managed_pat: 'fictional-initial-pat', managed_pat_id: '12',
  managed_pat_issued_at: '2026-09-01T12:00:00.000Z' };
const response = body => ({ ok: true, headers: { get: () => 'application/json' },
  text: async () => JSON.stringify(body) });

test('managed PAT rotates, persists encrypted context and revokes previous token', async () => {
  const requests = [], writes = [];
  const client = { getContext: async () => ({ found: false }),
    setContext: async (...args) => { writes.push(args); } };
  const fetcher = async (url, options) => {
    requests.push({ url, options });
    return response(options.method === 'POST' ? { rawToken: 'fictional-next-pat', id: 13 } : { userKey: 'fictional-user' });
  };
  const result = await managedPAT(config, client, '/rest/api/user/current', fetcher, now);
  assert.equal(result.config.managed_pat, 'fictional-next-pat');
  assert.equal(requests[0].options.headers.Authorization, 'Bearer fictional-initial-pat');
  assert.equal(requests[0].url, 'https://wiki.example.test/confluence/rest/pat/latest/tokens');
  assert.equal(requests[2].options.method, 'DELETE');
  assert.equal(requests[2].url, 'https://wiki.example.test/confluence/rest/pat/latest/tokens/12');
  assert.equal(writes[0][0], 'managed_pat');
  assert.equal(writes[0][1].token, 'fictional-next-pat');
  assert.equal(writes[0][1].id, '13');
});

test('failed rotation retains working PAT and does not overwrite context', async () => {
  let writes = 0;
  const result = await managedPAT(config, { getContext: async () => ({ found: false }),
    setContext: async () => { writes++; } }, '/rest/api/user/current', async () => ({ ok: false }), now);
  assert.equal(result.config.managed_pat, config.managed_pat);
  assert.equal(result.rotationError, true);
  assert.equal(writes, 0);
});
