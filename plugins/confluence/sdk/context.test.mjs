import test from 'node:test';
import assert from 'node:assert/strict';
import { PluginClient, createContextTransport } from './index.mjs';

test('context client keeps missing values distinct from JSON null', async () => {
  const values = new Map();
  const client = new PluginClient({ contextTransport: {
    get: async ({key}) => values.has(key) ? {found: true, value: values.get(key)} : {found: false},
    put: async ({key, value}) => { values.set(key, value); return {saved: true}; },
    delete: async ({key}) => ({deleted: values.delete(key)}),
  }});
  assert.deepEqual(await client.getContext('last_sync_at'), {found: false});
  await client.setContext('last_sync_at', null);
  assert.deepEqual(await client.getContext('last_sync_at'), {found: true, value: null});
  await client.setContext('last_sync_at', '2026-10-05T09:00:00Z');
  assert.equal((await client.getContext('last_sync_at')).value, '2026-10-05T09:00:00Z');
  assert.deepEqual(await client.deleteContext('last_sync_at'), {deleted: true});
  await assert.rejects(client.setContext('Invalid key', 1), /invalid context key/);
  await assert.rejects(client.setContext('large', 'x'.repeat(65536)), /64 KiB/);
});

test('context transport uses signed per-instance routes', async () => {
  const paths = [];
  const transport = createContextTransport({
    baseUrl: 'http://127.0.0.1:18000', pluginId: 'src_example', secret: 'a'.repeat(64),
    fetchImpl: async (url, options) => {
      paths.push(new URL(url).pathname);
      assert.equal(options.method, 'POST');
      assert.match(options.headers['X-Plugin-Signature'], /^[a-f0-9]{64}$/);
      return {status: 200, json: async () => ({found: false})};
    },
  });
  await transport.get({key: 'last_sync_at'});
  await transport.put({key: 'last_sync_at', value: '2026-10-05T09:00:00Z'});
  await transport.delete({key: 'last_sync_at'});
  assert.deepEqual(paths, ['context:get', 'context:put', 'context:delete']
    .map(action => `/api/v1/plugins/src_example/${action}`));
});
