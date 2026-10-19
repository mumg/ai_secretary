import test from 'node:test';
import assert from 'node:assert/strict';
import { ConfluenceProvider, knowledgeStatus, syncFailureStatus, baseURL, displayPage, htmlText, limitUTF8, pageID } from './plugin.mjs';

const base = 'https://wiki.example.test/confluence';
const page = `${base}/pages/viewpage.action?pageId=42`;

test('accepts only page IDs at the configured Confluence origin and context', () => {
  const origin = baseURL(base);
  assert.equal(pageID(page, origin), '42');
  assert.equal(pageID(`${base}/spaces/TEAM/pages/42/Design`, origin), '42');
  assert.equal(pageID('https://wiki.example.test/other/pages/viewpage.action?pageId=42', origin), null);
  assert.equal(pageID('https://wiki.example.test.evil.test/confluence/pages/viewpage.action?pageId=42', origin), null);
  assert.deepEqual(displayPage(`${base}/display/TEAM/Design+Notes`, origin),
    { space: 'TEAM', title: 'Design Notes' });
  assert.throws(() => baseURL('http://wiki.example.test'));
});

test('root Confluence URL keeps REST and page links on the configured host', async () => {
  const root = 'https://wiki.example.test';
  const calls = [];
  const provider = new ConfluenceProvider({ base_url: root, auth_type: 'pat', personal_token: 'example' }, async (url) => {
    calls.push(String(url));
    return new Response(JSON.stringify({ type: 'page', title: 'Example page',
      body: { storage: { value: '<p>Example content</p>' } },
      version: { number: 1, when: '2026-01-01T10:00:00Z' }, ancestors: [{ id: '12' }] }),
    { status: 200, headers: { 'content-type': 'application/json' } });
  });
  assert.equal(pageID(`${root}/pages/viewpage.action?pageId=42`, provider.base), '42');
  assert.deepEqual(displayPage(`${root}/display/TEAM/Example+page`, provider.base),
    { space: 'TEAM', title: 'Example page' });
  assert.equal(await provider.probe(), true);
  assert.equal(calls[0], `${root}/rest/api/user/current`);
  const result = await provider.get(`${root}/pages/viewpage.action?pageId=42`);
  assert.equal(calls[1], `${root}/rest/api/content/42?expand=body.storage,version,ancestors`);
  assert.equal(result.resource.links[0].reference, `${root}/pages/viewpage.action?pageId=12`);
});

test('reads a page with parent context and sends only current source credentials', async () => {
  const calls = [];
  const provider = new ConfluenceProvider({ base_url: base, auth_type: 'pat', personal_token: 'example' }, async (url, options) => {
    calls.push({ url: String(url), options });
    return new Response(JSON.stringify({ type: 'page', title: 'Sample design',
      body: { storage: { value: '<h1>Scope</h1><p>Review &amp; approve.</p>' } },
      version: { number: 3, when: '2026-01-01T10:00:00Z' }, ancestors: [{ id: '12' }] }),
    { status: 200, headers: { 'content-type': 'application/json' } });
  });
  const result = await provider.get(page);
  assert.equal(result.status, 'available');
  assert.equal(result.resource.content, 'Scope\nReview & approve.');
  assert.deepEqual(result.resource.links, [{ relation: 'parent', reference:
    `${base}/pages/viewpage.action?pageId=12` }]);
  assert.match(calls[0].url, /\/confluence\/rest\/api\/content\/42\?/);
  assert.equal(calls[0].options.headers.Authorization, 'Bearer example');
  assert.equal(calls[0].options.redirect, 'manual');
  assert.equal(htmlText('<p>A&nbsp;B</p>'), 'A B');
});

test('empty parent page stays available using its heading as context', async () => {
  const provider = new ConfluenceProvider({ base_url: base, auth_type: 'pat', personal_token: 'example' }, async () =>
    new Response(JSON.stringify({ type: 'page', title: 'Fictional workspace',
      body: { storage: { value: '<p><br /></p>' } },
      version: { number: 2, when: '2026-01-01T10:00:00Z' }, ancestors: [] }),
    { status: 200, headers: { 'content-type': 'application/json' } }));
  const result = await provider.get(`${base}/pages/viewpage.action?pageId=12`);
  assert.equal(result.status, 'available');
  assert.equal(result.resource.content, 'Fictional workspace');
  assert.deepEqual(result.resource.links, []);
});

test('long multibyte page content fits the server byte limit', async () => {
  const content = 'Текст раздела. '.repeat(6000);
  const provider = new ConfluenceProvider({ base_url: base, personal_token: 'example' }, async () =>
    new Response(JSON.stringify({ type: 'page', title: 'Fictional specification',
      body: { storage: { value: `<p>${content}</p>` } },
      version: { number: 1, when: '2026-01-01T10:00:00Z' }, ancestors: [] }),
    { status: 200, headers: { 'content-type': 'application/json' } }));
  const resource = (await provider.get(page)).resource;
  assert.equal(resource.content.length > 0, true);
  assert.ok(Buffer.byteLength(resource.content) <= 64 * 1024);
  assert.equal(content.startsWith(resource.content), true);
  assert.ok(Buffer.byteLength(JSON.stringify(resource)) <= 96 * 1024);
  assert.equal(limitUTF8('абв', 5), 'аб');
});

test('SSO redirect suspends fetching instead of returning a login page as a document', async () => {
  const provider = new ConfluenceProvider({ base_url: base, api_token: 'example' },
    async () => new Response('', { status: 302, headers: { location: 'https://sso.example.test/login' } }));
  assert.deepEqual(await provider.availability(page), { status: 'auth_required' });
});

test('unsupported attachments are skipped without degrading a completed index',()=>{
 assert.deepEqual(knowledgeStatus({documents:12,skipped_attachments:0}),{status:'OK',message:'Индексация Confluence завершена'});
 const result=knowledgeStatus({documents:12,skipped_attachments:5});
 assert.equal(result.status,'OK');assert.match(result.message,/пропущено.*5/);
});

test('document rejection and timeouts are not reported as Confluence authorization failure',()=>{
 const rejected=Object.assign(new Error('Invalid document'),{name:'PluginApiError',status:422});
 assert.equal(syncFailureStatus(rejected),'Сервер приложения отклонил данные Confluence (HTTP 422)');
 assert.match(syncFailureStatus(Object.assign(new Error(),{name:'TimeoutError'})),/таймаут/);
 assert.match(syncFailureStatus(new Error('Synthetic private content')),/Ошибка синхронизации/);
 assert.ok(!syncFailureStatus(new Error('Synthetic private content')).includes('Synthetic private content'));
});
