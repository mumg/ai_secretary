const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');

test('settings logs load the latest entries and prepend updates from plugins', async t => {
  const root = path.resolve(__dirname, '../../backend/web');
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  const entry = (time, msg, component = 'server', plugin = '') => ({time, level:'INFO', msg, component, plugin});
  let requests = 0;
  w.fetch = async url => {
    if (url.includes('/logs')) {
      requests++;
      return {ok:true,json:async()=>requests === 1 ? {items:[
        entry('2026-10-06T10:00:00Z','HTTP server started'),
        entry('2026-10-06T10:00:01Z','plugin started','plugin','Confluence'),
      ],next:100} : {items:[entry('2026-10-06T10:00:02Z','plugin probe failed','plugin','Confluence')],next:200}};
    }
    return {ok:true,json:async()=>url.endsWith('/sources') ? [] : {items:[]}};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8') +
    '\nwindow.testPollLogs = () => pollLogs(logsGeneration); window.testLogsTimer = () => logsTimer;');
  w.document.querySelector('[data-panel="logs"]').click();
  await new Promise(resolve => setTimeout(resolve, 30));
  const list = w.document.getElementById('logsList');
  assert.equal(list.children.length, 2);
  assert.match(list.firstElementChild.textContent, /Confluence.*plugin started/);
  await w.testPollLogs();
  assert.equal(list.children.length, 3);
  assert.match(list.firstElementChild.textContent, /plugin probe failed/);
  assert.equal(requests, 2);
  w.document.querySelector('[data-panel="sources"]').click();
  assert.equal(w.testLogsTimer(), null);
});
