const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {JSDOM} = require('jsdom');

const assets = path.resolve(__dirname, '../../backend/web/assets');
const load = name => fs.readFileSync(path.join(assets, name), 'utf8');

test('theme choice is shown next to language, persists, and follows system changes', t => {
  const dom = new JSDOM('<html><head><meta name="color-scheme" content="dark"></head><body><div data-language-settings></div><div data-theme-settings></div></body></html>', {
    url: 'https://example.test/admin/', runScripts: 'outside-only'
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  let dark = false;
  let onChange;
  w.matchMedia = () => ({get matches() { return dark; }, addEventListener(event, listener) { onChange = listener; }});
  w.localStorage.setItem('secretary.theme', 'system');
  for (const file of ['translations.js', 'i18n.js', 'theme.js']) w.eval(load(file));
  w.document.dispatchEvent(new w.Event('DOMContentLoaded'));
  const select = w.document.querySelector('[data-theme-settings] select');
  assert.equal(select.value, 'system');
  assert.equal(w.document.documentElement.dataset.theme, 'light');
  assert.equal(w.document.querySelector('meta[name="color-scheme"]').content, 'light');
  dark = true;
  onChange();
  assert.equal(w.document.documentElement.dataset.theme, 'dark');
  select.value = 'light';
  select.dispatchEvent(new w.Event('change'));
  assert.equal(w.localStorage.getItem('secretary.theme'), 'light');
  assert.equal(w.document.documentElement.dataset.theme, 'light');
  dark = false;
  onChange();
  assert.equal(w.document.documentElement.dataset.theme, 'light');
});

test('all application pages initialize the saved theme before styles load', () => {
  for (const page of ['index.html', 'app.html', 'help.html', 'reports.html', 'report-new.html']) {
    const html = fs.readFileSync(path.resolve(__dirname, '../../backend/web', page), 'utf8');
    assert.ok(html.includes('/assets/theme.js'), page);
    assert.ok(html.indexOf('/assets/theme.js') < html.indexOf('rel="stylesheet"'), page);
  }
  const app = fs.readFileSync(path.resolve(__dirname, '../../backend/web/app.html'), 'utf8');
  assert.ok(app.includes('data-theme-settings'), 'Remote main window exposes theme choice');
});

test('Remote theme follows the desktop preference across changing bridge origins', t => {
  const saved = [];
  for (const port of [18001, 18002]) {
    const dom = new JSDOM('<html><head><meta name="color-scheme" content="dark"></head><body><div data-theme-settings></div></body></html>', {
      url: `http://127.0.0.1:${port}/app/`, runScripts: 'outside-only'
    });
    t.after(() => dom.window.close());
    const w = dom.window;
    w.matchMedia = () => ({matches: false, addEventListener() {}});
    w.SecretaryConnection = {themePreference: 'light', saveTheme: value => { saved.push(value); return Promise.resolve(); }};
    w.localStorage.setItem('secretary.theme', 'dark');
    w.eval(load('theme.js'));
    w.document.dispatchEvent(new w.Event('DOMContentLoaded'));
    assert.equal(w.document.documentElement.dataset.theme, 'light');
    assert.equal(w.document.querySelector('[data-theme-settings] select').value, 'light');
    w.SecretaryTheme.setTheme('dark');
    assert.equal(saved.at(-1), 'dark');
  }
});

test('Remote connection screen changes theme before connecting', t => {
  const remote = path.resolve(__dirname, '../../light-desktop');
  const dom = new JSDOM(fs.readFileSync(path.join(remote, 'connect.html'), 'utf8'), {
    url: 'file:///remote/connect.html', runScripts: 'outside-only'
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  let saved;
  w.matchMedia = () => ({matches: false, addEventListener() {}});
  w.SecretaryConnection = {themePreference: 'dark', saveTheme: value => { saved = value; return Promise.resolve(); }};
  w.eval(fs.readFileSync(path.join(remote, 'connect.cjs'), 'utf8'));
  const select = w.document.getElementById('theme');
  select.value = 'light';
  select.dispatchEvent(new w.Event('change'));
  assert.equal(w.document.documentElement.dataset.theme, 'light');
  assert.equal(saved, 'light');
});
