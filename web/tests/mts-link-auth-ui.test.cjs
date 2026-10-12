const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');

test('legacy MTS source offers token editing while SSO belongs to the plugin source wizard', async t => {
  const root = path.resolve(__dirname, '../../backend/web');
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  w.fetch = async () => ({ ok: true, json: async () => [] });
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  w.openSourceDialog({ id: 'legacy_meetings', label: 'Fictional meetings', source_type: 'mts_link',
    enabled: true, settings: { base_url: 'https://gw.mts-link.ru' }, tags: [], credential_configured: true });
  assert.equal(w.document.getElementById('sourceMtsSso'), null);
  assert.equal(w.document.getElementById('mtsSsoDialog'), null);
  assert.match(w.document.getElementById('sourceFields').textContent, /создайте источник из плагина МТС Линк/);
  assert.equal(w.document.getElementById('credentialLabel').textContent, 'Access token');
  await new Promise(resolve => setTimeout(resolve, 40));
});
