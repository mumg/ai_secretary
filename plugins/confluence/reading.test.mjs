import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { ConfluenceProvider } from './plugin.mjs';
import { readPage } from './reading.mjs';
import { runPublicationWorker } from './publication.mjs';

const base = 'https://wiki.example.test';
const url = `${base}/pages/viewpage.action?pageId=42`;
const config = { base_url: base, auth_type: 'pat', personal_token: 'synthetic-token' };
const response = (data, status = 200) => new Response(JSON.stringify(data), { status });
const page = (content, version = 7) => ({ type: 'page', title: 'Учебная архитектура',
  version: { number: version, when: '2026-11-01T10:00:00Z' }, body: { storage: { value: `<p>${content}</p>` } } });

test('direct page reading preserves the tail beyond the resource excerpt and Unicode offsets', async () => {
  const text = 'Учебный компонент 🧩 '.repeat(4000) + 'Хвост: журнал изменений.';
  let requests = 0;
  const provider = new ConfluenceProvider(config, async (requestURL, options) => {
    requests++;
    assert.match(String(requestURL), /\/rest\/api\/content\/42\?expand=body.storage,version,ancestors$/);
    assert.equal(options.headers.Authorization, 'Bearer synthetic-token');
    return response(page(text));
  });
  let result = await readPage(provider, { url, limit: 1200 });
  let content = result.content;
  const version = result.version;
  while (result.has_more) {
    result = await readPage(provider, { url, offset: result.next_offset, limit: 1200, expected_version: version });
    content += result.content;
  }
  assert.equal(content, text);
  assert.equal(result.next_offset, null);
  assert.ok(requests > 1);
  assert.equal(result.total_characters, Array.from(text).length);
});

test('page reading distinguishes access failures, connection mismatch and version changes', async () => {
  for (const [status, expected] of [[401, 'auth_required'], [403, 'forbidden'], [404, 'not_found'], [503, 'unavailable']]) {
    const provider = new ConfluenceProvider(config, async () => response({}, status));
    assert.equal((await readPage(provider, { url })).status, expected);
  }
  const provider = new ConfluenceProvider(config, async () => response(page('Новая редакция', 8)));
  assert.deepEqual(await readPage(provider, { url, offset: 100, expected_version: '7' }), { status: 'changed', url, version: '8' });
  let requests = 0;
  const scoped = new ConfluenceProvider({ ...config, base_url: `${base}/wiki` }, async () => { requests++; throw Error('must not fetch'); });
  for (const external of ['https://other.example.test/wiki/pages/viewpage.action?pageId=42', `${base}/pages/viewpage.action?pageId=42`])
    assert.equal((await readPage(scoped, { url: external })).status, 'outside_connection');
  assert.equal((await readPage(scoped, { url: 'invalid' })).status, 'invalid_arguments');
  assert.equal(requests, 0);
  assert.equal((await readPage(provider, { url, limit: 0 })).status, 'invalid_arguments');
  assert.equal((await readPage(provider, { url, offset: 100 })).status, 'invalid_arguments');
  const offline = new ConfluenceProvider(config, async () => { throw Error('network'); });
  assert.equal((await readPage(offline, { url })).status, 'unavailable');
});

test('connection worker executes read_page without publication or indexing', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'synthetic-confluence-read-'));
  const file = join(directory, 'config.json');
  await writeFile(file, JSON.stringify(config));
  const originalFetch = globalThis.fetch;
  const controller = new AbortController();
  let completed, reads = 0;
  globalThis.fetch = async (requestURL, options = {}) => {
    if (String(requestURL).includes('workflow:component-claim'))
      return response({ step: { id: 'step', lease_token: 'lease', component: 'synthetic-wiki:read_page',
        mode: 'live', input: { context: {} }, parameters: { url } } });
    if (String(requestURL).includes('workflow:component-complete')) {
      completed = JSON.parse(options.body);
      controller.abort();
      return response({ accepted: true });
    }
    assert.equal(options.method, undefined);
    assert.match(String(requestURL), /\/rest\/api\/content\/42\?/);
    reads++;
    return response(page('Компоненты связаны очередью.'));
  };
  try {
    await runPublicationWorker({ baseUrl: 'https://api.example.test', pluginId: 'synthetic-wiki', secret: 'a'.repeat(64) }, file,
      { connection: true, signal: controller.signal, pause: async () => { throw Error('Unexpected pause'); } });
    assert.equal(reads, 1);
    assert.equal(completed.output.context.tool_result.status, 'available');
    assert.equal(completed.output.context.tool_result.content, 'Компоненты связаны очередью.');
    assert.equal(completed.output.context.confluence_publication, undefined);
  } finally {
    globalThis.fetch = originalFetch;
    await rm(directory, { recursive: true, force: true });
  }
});
