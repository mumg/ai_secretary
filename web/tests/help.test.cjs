const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {JSDOM} = require('jsdom');

const root = path.resolve(__dirname, '../../backend/web');
const settle = () => new Promise(resolve => setTimeout(resolve, 20));

test('built-in guide renders safely and filters sections in the selected language', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'help.html'), 'utf8'), {
    url: 'https://example.test/admin/help', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.localStorage.setItem('secretary.language', 'en');
  const requested = [];
  w.fetch = async url => {
    requested.push(url);
    return {ok: true, text: async () => url.endsWith('changelog.md')
      ? '# Changes\n\n## [0.7.113]\n\nNew guide history.'
      : '# Guide\n\nIntro.\n\n## Tasks\n\nCreate a task. <script>bad()</script>\n\n## Meetings\n\nReview a meeting.'};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/markdown-it.min.js'), 'utf8'));
  w.eval(fs.readFileSync(path.join(root, 'assets/i18n.js'), 'utf8'));
  w.eval(fs.readFileSync(path.join(root, 'assets/help.js'), 'utf8'));
  await settle();
  assert.deepEqual(requested, ['/app/assets/user-guide.en.md']);
  assert.equal(w.document.getElementById('help-back').getAttribute('href'), '/admin');
  assert.equal(w.document.querySelectorAll('#help-toc a').length, 2);
  assert.equal(w.document.querySelector('#help-content script'), null);
  const search = w.document.getElementById('help-search');
  search.value = 'meeting';
  search.dispatchEvent(new w.Event('input'));
  assert.equal(w.document.getElementById('section-1').hidden, true);
  assert.equal(w.document.getElementById('section-2').hidden, false);
  assert.equal(w.document.getElementById('help-count').textContent, 'Sections: 1');
  w.document.getElementById('help-changelog-tab').click();
  await settle();
  assert.deepEqual(requested, ['/app/assets/user-guide.en.md', '/app/assets/changelog.md']);
  assert.equal(w.document.getElementById('help-changelog-tab').getAttribute('aria-pressed'), 'true');
  assert.equal(w.document.querySelector('#help-toc a').textContent, '[0.7.113]');
  assert.equal(w.document.getElementById('help-search-label').textContent, 'Search the changelog');
});
