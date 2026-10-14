const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../../backend/web');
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
  w.document.querySelector('[data-panel="knowledge"]').click(); await settle();
  const $ = id => w.document.getElementById(id);
  assert.equal($('rag-embedding').hidden, false);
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
