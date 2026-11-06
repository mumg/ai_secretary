const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');

test('llama logs join the timeline, filter separately, reset without duplicates and preserve application logs on failure', async t => {
  const root = path.resolve(__dirname, '../public');
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), { url: 'http://localhost/admin', runScripts: 'outside-only' });
  t.after(() => dom.window.close()); const w = dom.window;
  const app = { time: '2026-10-06T10:00:00Z', level: 'INFO', msg: 'Application ready', component: 'server' };
  const llama = { time: '2026-10-06T10:00:01Z', level: 'ERROR', msg: 'llama.cpp: out_of_memory', component: 'llama', fields: { task: 'embedding' } };
  let count = 0; const urls = [];
  w.fetch = async url => {
    let result = { items: [] };
    if (url.includes('/logs')) {
      urls.push(url); count++;
      result = { items: count === 1 ? [app] : [], next: 100, llama_logs: count < 3
        ? { items: [llama], next: 'synthetic-cursor', reset: true, withheld: 4 }
        : { status: 'unavailable', reason_code: 'local_service_unavailable' } };
    }
    return { ok: true, json: async () => url.endsWith('/sources') ? [] : result };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8') + '\nwindow.testPollLogs = () => pollLogs(logsGeneration);');
  w.document.querySelector('[data-panel="logs"]').click(); await new Promise(resolve => setTimeout(resolve, 30));
  const list = w.document.getElementById('logsList'), filter = w.document.getElementById('logsComponentFilter');
  assert.equal(list.children.length, 2); assert.match(list.firstElementChild.textContent, /llama.cpp.*out_of_memory/);
  assert.match(w.document.getElementById('llamaLogsInfo').textContent, /4/);
  await w.testPollLogs(); assert.equal(list.children.length, 2); assert.match(urls[1], /llama_after=synthetic-cursor/);
  filter.value = 'llama'; filter.dispatchEvent(new w.Event('change')); assert.equal(list.children.length, 1);
  await w.testPollLogs(); assert.equal(w.document.getElementById('logsError').hidden, false);
  filter.value = 'all'; filter.dispatchEvent(new w.Event('change')); assert.equal(list.children.length, 2);
});

test('settings logs load the latest entries and prepend updates from plugins', async t => {
  const root = path.resolve(__dirname, '../public');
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

test('installed plugins have separate log filters and GitLab project names appear in source details', async t => {
  const root = path.resolve(__dirname, '../public');
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  const items = [
    {id:'gitlab_resources',package_id:'gitlab_resources',label:'GitLab',is_template:true},
    {id:'sample_custom_plugin',package_id:'sample_custom_plugin',label:'Sample plugin',is_template:true},
    {id:'src_demo',package_id:'gitlab_resources',source_id:'plugin_src_demo',label:'Demo GitLab',
      enabled:true,configuration_complete:true,settings_fields:[
        {id:'project_ids',label:'Проекты',table:true,catalog_handler:'catalog.mjs'},
        {id:'group_ids',label:'Группы',table:true,catalog_handler:'catalog.mjs'},
      ],settings_values:{project_ids:'["42"]',group_ids:'["17"]'}},
  ];
  w.fetch = async url => {
    let result = {};
    if (url.endsWith('/plugins')) result = {items};
    else if (url.endsWith('/sources')) result = [{id:'plugin_src_demo',label:'Demo GitLab',
      source_type:'plugin',enabled:true,tags:[],settings:{}}];
    else if (url.includes('/project_ids/catalog')) result = {items:[{id:'42',name:'Example / Demo'}]};
    else if (url.includes('/group_ids/catalog')) result = {items:[{id:'17',name:'Example group'}]};
    return {ok:true,status:200,json:async()=>result};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8') +
    '\nwindow.testLoadSources = loadSources; window.testSetLogs = entries => {logsEntries = entries; renderLogs();};');
  await w.testLoadSources();
  await new Promise(resolve => setTimeout(resolve, 20));
  const source = w.document.getElementById('sourceList').textContent;
  assert.match(source, /Example \/ Demo/);
  assert.match(source, /Example group/);
  assert.doesNotMatch(source, /\b42\b/);
  const filter = w.document.getElementById('logsComponentFilter');
  assert.ok([...filter.options].some(option => option.value === 'plugin:GitLab'));
  assert.ok([...filter.options].some(option => option.value === 'plugin:sample_custom_plugin'));
  assert.ok(![...filter.options].some(option => option.value === 'plugin'));
  w.testSetLogs([
    {time:'2026-10-14T08:00:00Z',level:'INFO',msg:'GitLab sync',component:'plugin',plugin:'GitLab'},
    {time:'2026-10-14T08:00:01Z',level:'INFO',msg:'Custom sync',component:'plugin',plugin:'sample_custom_plugin'},
  ]);
  filter.value = 'plugin:GitLab';
  filter.dispatchEvent(new w.Event('change'));
  const list = w.document.getElementById('logsList');
  assert.equal(list.children.length, 1);
  assert.match(list.textContent, /GitLab sync/);
});
