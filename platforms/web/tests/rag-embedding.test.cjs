const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../public');
const settle = () => new Promise(resolve => setTimeout(resolve, 20));
test('built-in model settings check updates and disable repeated installation while downloading', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), { url: 'http://localhost/admin', runScripts: 'outside-only' });
  t.after(() => dom.window.close()); const w = dom.window;
  let state = { managed: true, ready: true, state: 'ready', model: 'Sample embedding', revision: '1' };
  const posts = [];
  w.fetch = async (url, opts = {}) => {
    if (opts.method === 'POST') {
      posts.push(url);
      state = url.endsWith('/check') ? { ...state, candidate: { revision: '2' } } : { ...state, busy: true, state: 'downloading', downloaded: 1024, total: 4096 };
    }
    return { ok: true, status: 200, json: async () => url.includes('/rag/embedding') ? state : url.endsWith('/rag/status') ? {} : [] };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/rag-settings.js'), 'utf8'));
  w.document.querySelector('[data-panel="analysisConfig"]').click(); await settle();
  const $ = id => w.document.getElementById(id);
  assert.equal($('rag-embedding').hidden, false);
  assert.equal($('rag-embedding').closest('#localModels'), $('localModels'));
  assert.equal($('localModels').hidden, false);
  assert.equal($('rag-embedding-source').closest('section').id, 'ragEmbeddingSettings');
  assert.equal($('rag-embedding-source').closest('#llmRouting'), $('llmRouting'));
  assert.equal(w.document.querySelector('[data-panel="knowledge"]'), null);
  assert.equal($('rag-embedding-update').disabled, true);
  $('rag-embedding-check').click(); await settle();
  assert.equal($('rag-embedding-update').disabled, false);
  $('rag-embedding-update').click(); await settle();
  $('rag-embedding-update').click();
  assert.equal($('rag-embedding-update').disabled, true);
  assert.equal($('rag-embedding-check').disabled, true);
  assert.deepEqual(posts, ['/api/v1/rag/embedding/check', '/api/v1/rag/embedding/update']);
  assert.match($('rag-embedding-status').textContent, /Загрузка обновления/);
});

test('external embedding form saves an independent key and keeps edits during status refresh', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), { url: 'http://localhost/admin', runScripts: 'outside-only' });
  t.after(() => dom.window.close()); const w = dom.window;
  let state = { managed: false, source: 'external', settings: { source: 'external', url: 'https://example.test/v1/embeddings', model: 'sample-gemma', revision: '1' }, api_key_configured: false };
  const requests = [];
  w.fetch = async (url, opts = {}) => {
    requests.push({ url, ...opts });
    if (opts.method === 'PUT') { const body = JSON.parse(opts.body); state = { ...state, settings: body.settings, api_key_configured: !!body.embedding_api_key }; }
    return { ok: true, status: 200, json: async () => url.includes('/rag/embedding') ? state : {} };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/rag-settings.js'), 'utf8'));
  w.document.querySelector('[data-panel="analysisConfig"]').click(); await settle();
  const $ = id => w.document.getElementById(id);
  assert.equal($('rag-embedding-external').hidden, false); assert.equal($('rag-embedding').hidden, true);
  $('rag-embedding-model').value = 'edited-gemma';
  $('rag-embedding-model').dispatchEvent(new w.Event('input', { bubbles: true }));
  $('rag-embedding-key').value = 'synthetic-key';
  w.document.querySelector('[data-panel="analysisConfig"]').click(); await settle();
  assert.equal($('rag-embedding-model').value, 'edited-gemma');
  $('rag-embedding-test').click(); await settle();
  assert.match($('rag-embedding-source-status').textContent, /Сначала сохраните/);
  $('rag-embedding-source').dispatchEvent(new w.Event('submit', { bubbles: true, cancelable: true })); await settle();
  const body = JSON.parse(requests.find(r => r.method === 'PUT').body);
  assert.equal(body.settings.model, 'edited-gemma'); assert.equal(body.embedding_api_key, 'synthetic-key');
  assert.equal(body.settings.api_key, undefined); assert.equal($('rag-embedding-key').value, '');
  $('rag-embedding-test').click(); await settle();
  assert.ok(requests.some(r => r.method === 'POST' && r.url === '/api/v1/rag/embedding/test'));
  assert.match($('rag-embedding-source-status').textContent, /Подключение проверено/);
  $('rag-embedding-key').value='unused-hidden-key';$('rag-embedding-source-type').value='builtin';
  $('rag-embedding-source-type').dispatchEvent(new w.Event('input',{bubbles:true}));
  $('rag-embedding-source').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
  const builtin=JSON.parse(requests.filter(r=>r.method==='PUT').at(-1).body);
  assert.equal(builtin.settings.source,'builtin');assert.equal(builtin.embedding_api_key,'');
});
