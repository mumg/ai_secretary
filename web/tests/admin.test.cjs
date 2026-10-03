const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../../backend/web');
const settle = () => new Promise(resolve => setTimeout(resolve, 20));

test('plugin tab uploads a package and manages access without exposing saved secrets', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  const calls = [];
  let plugins = [];
  let sources = [];
  w.confirm = () => true;
  w.fetch = async (url, options = {}) => {
    calls.push([url, options.method || 'GET']);
    if (url.endsWith('/plugins/packages')) {
      assert.equal(options.headers['Content-Type'], 'application/octet-stream');
      plugins = [{ id: 'sample_chat', label: 'Sample chat', package_version: '1.0.0', enabled: false, runtime_state: 'STOPPED',
        source_id: 'plugin_sample_chat', package_id: 'sample_chat',
        settings_fields: [{ id: 'cookie', label: 'Sample cookie', secret: true }], settings_configured: false,
        permissions: ['conversations.write'] }];
      sources = [{ id: 'plugin_sample_chat', label: 'Sample chat', source_type: 'plugin', enabled: true, tags: [], settings: {} }];
      return { ok: true, json: async () => ({ ...plugins[0], secret: 'one-time-secret' }) };
    }
    if (url.endsWith('/plugins')) return { ok: true, json: async () => ({ items: plugins }) };
    if (url.endsWith('/plugins/sample_chat/settings')) {
      assert.deepEqual(JSON.parse(options.body), { values: { cookie: 'sample=token' } });
      plugins[0].settings_configured = true;
    }
    if (url.endsWith('/plugins/sample_chat/disable')) { plugins[0].enabled = false; plugins[0].runtime_state = 'STOPPED'; }
    if (url.endsWith('/plugins/sample_chat/enable')) { plugins[0].enabled = true; plugins[0].runtime_state = 'RUNNING'; }
    if (url.endsWith('/plugins/sample_chat') && options.method === 'DELETE') { plugins = []; sources = []; }
    return { ok: true, status: options.method === 'DELETE' ? 204 : 200,
      json: async () => url.endsWith('/sources') ? sources : url.endsWith('/tags') ? [] : {} };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  w.document.querySelector('[data-panel="plugins"]').click();
  await settle();
  assert.match(w.document.getElementById('pluginList').textContent, /Плагины ещё не загружены/);
  const input = w.document.getElementById('pluginPackage');
  Object.defineProperty(input, 'files', { configurable: true,
    value: [new w.File(['sample package'], 'sample.secretary-plugin', { type: 'application/octet-stream' })] });
  w.document.getElementById('pluginUploadForm').dispatchEvent(new w.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.equal(w.document.getElementById('pluginSecret'), null);
  assert.doesNotMatch(w.document.body.textContent, /one-time-secret|Ключ плагина показан один раз/);
  assert.match(w.document.getElementById('pluginList').textContent, /Sample chat/);
  assert.equal(w.document.querySelector('#pluginList [data-plugin-settings]'), null);
  const settingsForm = w.document.querySelector('#sourceList [data-plugin-settings="sample_chat"]');
  settingsForm.querySelector('input[name="cookie"]').value = 'sample=token';
  settingsForm.dispatchEvent(new w.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.match(w.document.getElementById('sourceList').textContent, /Настройки сохранены/);
  assert.equal(w.document.querySelector('#sourceList [data-plugin-settings="sample_chat"] [name="cookie"]').value,
    'sample=token', 'saving must not clear the current editor');
  assert.doesNotMatch(w.document.getElementById('pluginList').textContent, /sample=token/);
  assert.match(w.document.getElementById('sourceList').textContent, /ВЫКЛЮЧЕН/);
  w.document.querySelector('#sourceList [data-plugin-action="enable"]').click();
  await settle();
  assert.match(w.document.getElementById('sourceList').textContent, /ВКЛЮЧЁН/);
  w.document.querySelector('#sourceList [data-plugin-action="disable"]').click();
  await settle();
  assert.match(w.document.getElementById('sourceList').textContent, /ВЫКЛЮЧЕН/);
  w.document.querySelector('#pluginList [data-plugin-action="delete"]').click();
  await settle();
  assert.equal(plugins.length, 0);
  assert.equal(sources.length, 0);
  assert.equal(w.document.querySelector('[data-plugin-action="rotate-key"]'), null);
  assert.deepEqual(calls.filter(([, method]) => method === 'POST').map(([url]) => url), [
    '/api/v1/admin/plugins/packages', '/api/v1/admin/plugins/sample_chat/enable',
    '/api/v1/admin/plugins/sample_chat/disable',
  ]);
});

test('one plugin package adds independent sources and displays its declared icon', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  w.HTMLDialogElement.prototype.close = function () { this.open = false; };
  w.checkMtsExtension = () => {};
  const items = [{id:'example_wiki', label:'Example wiki', package_id:'example_wiki', is_template:true,
    icon_url:'/api/v1/admin/plugin-icons/example_wiki', enabled:false, permissions:['resources.read'],
    source_capabilities:[{id:'wiki',label:'Wiki',permissions:['resources.read'],settings_fields:[
      {id:'url',label:'Address'}, {id:'token',label:'Token',secret:true}]}]}];
  const sources = [];
  const requests = [];
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/plugins')) return {ok:true,json:async()=>({items})};
    if (url.endsWith('/plugins/example_wiki/sources')) {
      requests.push(JSON.parse(options.body));
      items.push({id:`src_${requests.length}`,label:requests.at(-1).label,package_id:'example_wiki',
        capability_id:'wiki',source_id:`plugin_src_${requests.length}`,enabled:false,permissions:['resources.read'],
        settings_fields:[{id:'url',label:'Address'},{id:'token',label:'Token',secret:true}],
        icon_url:`/api/v1/admin/plugin-icons/src_${requests.length}`});
      sources.push({id:`plugin_src_${requests.length}`,label:requests.at(-1).label,
        source_type:'plugin',enabled:false,tags:[],settings:{}});
    }
    if (url.endsWith('/plugins/src_1/settings')) {
      const values = JSON.parse(options.body).values;
      items[1].settings_values = {url: values.url};
      items[1].configured_fields = ['token'];
      items[1].settings_configured = true;
    }
    if (url.endsWith('/sources')) return {ok:true,json:async()=>sources};
    return {ok:true,json:async()=>({})};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  w.document.querySelector('[data-panel="plugins"]').click();
  await settle();
  const card = w.document.querySelector('[data-plugin-id="example_wiki"]');
  assert.equal(card.querySelector('img.plugin-icon').getAttribute('src'), '/api/v1/admin/plugin-icons/example_wiki');
  assert.equal(card.querySelector('form, input, select, [data-plugin-action="enable"]'), null);
  w.document.getElementById('addSource').click();
  const type = w.document.getElementById('sourceType');
  type.value = 'plugin:example_wiki:wiki';
  type.dispatchEvent(new w.Event('change', {bubbles:true}));
  assert.equal(w.document.getElementById('nativeSourceFields').hidden, true);
  assert.equal(w.document.getElementById('pluginSourceFields').hidden, false);
  w.document.getElementById('pluginSourceLabel').value = 'Wiki A';
  w.document.getElementById('pluginSourcePrefix').value = 'https://a.example.test/docs/';
  w.document.getElementById('sourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
  await settle();
  assert.deepEqual(requests[0], {capability_id:'wiki',label:'Wiki A',resource_rules:[{
    prefix:'https://a.example.test/docs/',type:'document',operations:['availability','get','search']}]});
  assert.equal(w.document.querySelector('[data-plugin-id="src_1"]'), null);
  assert.ok(w.document.querySelector('[data-configuration-widget="source:plugin_src_1"]'));
  w.document.getElementById('addSource').click();
  type.value = 'plugin:example_wiki:wiki';
  type.dispatchEvent(new w.Event('change', {bubbles:true}));
  w.document.getElementById('pluginSourceLabel').value = 'Wiki B';
  w.document.getElementById('sourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
  await settle();
  const first = w.document.querySelector('[data-plugin-settings="src_1"]');
  const second = w.document.querySelector('[data-plugin-settings="src_2"]');
  assert.ok(first && second);
  first.querySelector('[name="token"]').value = 'first-example-token';
  assert.equal(second.querySelector('[name="token"]').value, '');
  first.querySelector('[name="url"]').value = 'https://a.example.test';
  first.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
  await settle();
  assert.equal(first.querySelector('[name="url"]').value, 'https://a.example.test');
  assert.equal(first.querySelector('[name="token"]').value, 'first-example-token');
  w.document.querySelector('[data-configuration-widget="source:plugin_src_1"]').remove();
  await w.eval('loadSources()');
  const restored = w.document.querySelector('[data-plugin-settings="src_1"]');
  assert.equal(restored.querySelector('[name="url"]').value, 'https://a.example.test');
  assert.equal(restored.querySelector('[name="token"]').value, '');
  assert.match(restored.querySelector('[name="token"]').placeholder, /Ключ сохранён/);
  assert.equal(second.querySelector('[name="url"]').value, '');
});

test('registered plugin SSO is offered only by desktop bridge and hides credential inputs there', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://127.0.0.1:18000/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  let runtimeState = 'STOPPED';
  w.fetch = async url => ({ ok: true, json: async () => url.endsWith('/plugins') ? { items: [{
    id: 'tabs_new_services', source_id: 'plugin_tabs_new_services', label: 'Tabs',
    enabled: runtimeState === 'RUNNING', runtime_state: runtimeState,
    permissions: ['auth.interactive'], auth_flows: [{ id: 'corporate_sso', label: 'Sign in with SSO' }], auth_configured: false,
    settings_fields: [{ id: 'cluster', label: 'Cluster' },
      { id: 'authorization', label: 'Authorization', secret: true, hidden: true }],
  }] } : url.endsWith('/sources') ? [{id:'plugin_tabs_new_services',label:'Tabs',source_type:'plugin',
    enabled:false,tags:[],settings:{}}] : {} });
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  assert.equal(w.document.querySelector('[data-plugin-action="plugin-auth"]'), null);
  assert.ok(w.document.querySelector('input[name="authorization"]'));
  w.dispatchEvent(new w.MessageEvent('message', { source: w, origin: w.location.origin,
    data: { channel: 'improver-plugin-auth-v1', from: 'desktop', transport: 'desktop', action: 'ready' } }));
  assert.ok(w.document.querySelector('[data-plugin-action="plugin-auth"]'));
  assert.equal(w.document.querySelector('input[name="authorization"]'), null);
  const cluster = w.document.querySelector('input[name="cluster"]');
  assert.ok(cluster);
  cluster.value = 'Example cluster';
  cluster.focus();
  cluster.setSelectionRange(4, 4);
  runtimeState = 'RUNNING';
  await w.eval('loadSources()');
  assert.equal(w.document.querySelector('input[name="cluster"]'), cluster,
    'status polling must keep the same input element');
  assert.equal(cluster.value, 'Example cluster');
  assert.equal(w.document.activeElement, cluster);
  assert.equal(cluster.selectionStart, 4);
  assert.match(w.document.querySelector('[data-configuration-widget="source:plugin_tabs_new_services"] .badge').textContent, /ВКЛЮЧЁН/);
});

test('wizard source Save persists and tests again while keeping the form open after failure', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  w.HTMLDialogElement.prototype.close = function () { this.open = false; };
  w.checkMtsExtension = () => {};
  const source = { id: 'mail', label: 'Почта', source_type: 'imap', enabled: true,
    settings: { host: 'mail.example.test', port: 993, tls: true, username: 'user@example.test', initial_assignment_days: 30 },
    tags: [], credential_configured: true };
  const writes = [];
  w.fetch = async (url, options = {}) => {
    if (options.method === 'PUT' && url.endsWith('/sources/mail')) writes.push(JSON.parse(options.body));
    const value = url.endsWith('/sources') ? [source] : url.endsWith('/tags') ? [] : {};
    return { ok: true, json: async () => value };
  };
  let checks = 0;
  w.ConfigurationWidgets = { get: () => ({ verify: async () => {
    checks++;
    if (checks === 1) return false;
    w.document.getElementById('sourceDialog').close();
    return true;
  } }) };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  w.document.body.classList.add('setup-mode');
  w.openSourceDialog(source);
  const dialog = w.document.getElementById('sourceDialog');
  assert.equal(dialog.open, true);
  await w.saveSource({ preventDefault() {} });
  assert.equal(dialog.open, true);
  assert.equal(w.document.getElementById('sourceSubmit').disabled, false);
  await w.saveSource({ preventDefault() {} });
  assert.equal(dialog.open, false);
  assert.equal(checks, 2);
  assert.equal(writes.length, 2);
});

test('model settings save, preserve and remove API key without echoing it', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.structuredClone = structuredClone;
  let state = {
    llm_api_key_configured: true, firebase_configured: false,
    settings: {
      identity: { names: [] }, server: { timezone: 'UTC', public_url: 'https://example.test' },
      calendar: { workday_start: '10:00', workday_end: '17:00', daily_plan_time: '08:00' },
      communication_sources: { initial_sync_days: 30 },
      llm: { base_url: 'http://ollama:11434', model: 'qwen', context_length: 16384,
        temperature: 0.1, auto_create_confidence: 0.85, possible_completion_confidence: 0.8,
        request_timeout_seconds: 300 },
      worker: { batch_size: 10, ranking_interval_seconds: 900, poll_interval_seconds: 60 },
      notifications: { due_soon_minutes: 60, overdue_repeat_hour: 10 },
      document_parser: { max_bytes: 1048576, max_characters: 10000, timeout_seconds: 30 },
    },
  };
  const writes = [];
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/settings')) {
      if (options.method === 'PUT') {
        const body = JSON.parse(options.body);
        writes.push(body);
        state = { ...state, settings: body.settings,
          llm_api_key_configured: body.clear_llm_api_key ? false : Boolean(body.llm_api_key || state.llm_api_key_configured) };
      }
      return { ok: true, json: async () => structuredClone(state) };
    }
    return { ok: true, json: async () => url.endsWith('/status') ? {} : [] };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  const el = id => w.document.getElementById(id);
  assert.equal(el('llmApiKey').type, 'password');
  assert.equal(el('llmApiKey').value, '');
  assert.equal(el('llmKeyState').textContent, 'Ключ сохранён');
  assert.equal(el('llmProvider').value, 'ollama');
  assert.equal(el('llmParallel').value, '1');
  // An older server can omit the notification policy fields.
  assert.equal(el('notificationMode').value, 'immediate');
  assert.equal(el('notificationQuietStart').value, '22:00');
  assert.equal(el('notificationQuietEnd').value, '08:00');
  assert.equal(el('notificationQuiet').checked, false);
  assert.equal(el('notificationDaily').checked, true);
  assert.equal(el('meetingAutomation').value, 'none');
  assert.equal(el('outgoingDrafts'), null);
  assert.equal(el('meetingSignature').textContent, '');
  assert.equal(el('timezone').tagName, 'SELECT');
  assert.equal(el('timezone').value, 'UTC');

  el('meetingAutomation').value = 'draft';
  el('meetingSignature').textContent = 'Best regards';
  el('llmProvider').value = 'openai';
  el('llmUrl').value = 'https://model.example.test/v1';
  el('llmParallel').value = '4';
  el('llmApiKey').value = 'test-key-only';
  await w.saveSettings();
  assert.equal(writes[0].settings.llm.provider, 'openai');
  assert.equal(writes[0].settings.llm.max_parallel_requests, 4);
  assert.deepEqual(writes[0].settings.meeting_results, {automation: 'draft'});
  assert.equal(writes[0].settings.mail_delivery, undefined);
  assert.deepEqual(writes[0].settings.mail_signature, {text: 'Best regards', images: []});
  assert.deepEqual(writes[0].settings.notifications, {
    due_soon_minutes: 60, overdue_repeat_hour: 10, mode: 'immediate',
    quiet_hours_enabled: false, quiet_start: '22:00', quiet_end: '08:00', daily_summary: true,
  });
  el('notificationMode').value = 'digest';
  el('notificationQuiet').checked = true;
  el('notificationQuietStart').value = '23:30';
  el('notificationQuietEnd').value = '07:15';
  el('notificationDaily').checked = false;
  el('meetingAutomation').value = 'send';

  assert.equal(writes[0].llm_api_key, 'test-key-only');
  assert.equal(el('llmApiKey').value, '');
  assert.equal(w.localStorage.length, 0);
  assert.equal(JSON.stringify(state.settings).includes('test-key-only'), false);
  await w.saveSettings();
  assert.equal(writes[1].llm_api_key, null);
  assert.deepEqual(writes[1].settings.meeting_results, {automation: 'send'});
  assert.deepEqual(writes[1].settings.notifications, {
    due_soon_minutes: 60, overdue_repeat_hour: 10, mode: 'digest',
    quiet_hours_enabled: true, quiet_start: '23:30', quiet_end: '07:15', daily_summary: false,
  });
  assert.equal(el('notificationMode').value, 'digest');
  assert.equal(el('notificationQuiet').checked, true);
  assert.equal(el('notificationQuietStart').value, '23:30');
  assert.equal(el('notificationQuietEnd').value, '07:15');
  assert.equal(el('notificationDaily').checked, false);

  assert.equal(el('llmKeyState').textContent, 'Ключ сохранён');
  el('clearLlmApiKey').checked = true;
  await w.saveSettings();
  assert.equal(writes[2].clear_llm_api_key, true);
  assert.equal(el('clearLlmApiKey').checked, false);
  assert.equal(el('llmKeyState').textContent, 'Ключ не настроен');
  const savedLLM = structuredClone(state.settings.llm);
  el('llmProvider').value = 'local';
  el('llmProvider').dispatchEvent(new w.Event('change'));
  el('llmUrl').value = 'invalid hidden URL';
  el('llmApiKey').value = 'hidden-key';
  el('clearLlmApiKey').checked = true;
  await w.saveSettings();
  assert.deepEqual(writes[3].settings.llm, savedLLM);
  assert.equal(writes[3].llm_api_key, null);
  assert.equal(writes[3].clear_llm_api_key, false);
  assert.equal(el('llmProvider').value, 'local');
  assert.equal(el('remoteModelSettings').hidden, true);
  state.local_web_only = true;
  w.populateSettings(structuredClone(state));
  assert.equal(el('firebaseSettings').hidden, true);
  assert.equal(el('devicesMetric').hidden, true);
  assert.equal(el('publicUrl').disabled, true);
  assert.equal(el('localWebNotice').hidden, false);
  assert.match(el('deploymentHint').textContent, /Локальная установка/);
  state.local_web_only = false;
  w.populateSettings(structuredClone(state));
  assert.equal(el('firebaseSettings').hidden, false);
  assert.equal(el('publicUrl').disabled, false);
});

test('signature image is inserted at cursor and saved with the signature', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.structuredClone = structuredClone;
  const alerts = [];
  w.alert = message => alerts.push(message);
  let state = {settings: {
    identity: {names: []}, relationships: {managers: [], reports: []},
    server: {timezone: 'UTC', public_url: 'https://example.test'},
    calendar: {workday_start: '10:00', workday_end: '17:00', daily_plan_time: '08:00'},
    communication_sources: {initial_sync_days: 30},
    llm: {base_url: 'http://ollama:11434', model: 'qwen', context_length: 16384, temperature: 0.1,
      auto_create_confidence: 0.85, possible_completion_confidence: 0.8, request_timeout_seconds: 300},
    worker: {batch_size: 10, ranking_interval_seconds: 900, poll_interval_seconds: 60},
    notifications: {due_soon_minutes: 60, overdue_repeat_hour: 10},
    document_parser: {max_bytes: 1048576, max_characters: 10000, timeout_seconds: 30},
    meeting_results: {automation: 'none'}, mail_signature: {text: 'Regards', images: []},
  }};
  const writes = [];
  let candidateList = [];
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/signature-image-candidates')) return {ok: true, json: async () => candidateList};
    if (url.endsWith('/settings') && options.method === 'PUT') {
      writes.push(JSON.parse(options.body));
      state = {...state, settings: writes.at(-1).settings};
    }
    return {ok: true, json: async () => url.endsWith('/settings') ? structuredClone(state) : []};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  const field = w.document.getElementById('meetingSignature');
  const range = w.document.createRange();
  range.setStart(field.firstChild, 7);
  range.collapse(true);
  w.getSelection().removeAllRanges();
  w.getSelection().addRange(range);
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg==', 'base64');
  const file = new w.File([png], 'logo.png', {type: 'image/png'});
  const paste = new w.Event('paste', {cancelable: true});
  paste.clipboardData = {items: [{kind: 'file', type: 'image/png', getAsFile: () => file}], getData: () => ''};
  field.dispatchEvent(paste);
  await settle();
  assert.equal(paste.defaultPrevented, true);
  assert.equal(field.querySelectorAll('img').length, 1, alerts.join('; '));
  await w.saveSettings();
  assert.match(writes[0].settings.mail_signature.text, /^Regards\[\[image:image_\d+_[a-z0-9]+\]\]$/);
  assert.equal(writes[0].settings.mail_signature.images.length, 1);
  assert.equal(writes[0].settings.mail_signature.images[0].content_type, 'image/png');
  field.replaceChildren();
  const htmlPaste = new w.Event('paste', {cancelable: true});
  htmlPaste.clipboardData = {items: [], files: [], getData: type => type === 'text/html'
    ? `Hello <img src="data:image/png;base64,${png.toString('base64')}"> Regards`
    : 'Hello Regards'};
  field.dispatchEvent(htmlPaste);
  await settle();
  assert.equal(field.querySelectorAll('img').length, 1, alerts.join('; '));
  await w.saveSettings();
  assert.match(writes[1].settings.mail_signature.text, /^Hello \[\[image:image_\d+_[a-z0-9]+\]\] Regards$/);
  assert.equal(writes[1].settings.mail_signature.images.length, 1);
  field.replaceChildren();
  const cidPaste = new w.Event('paste', {cancelable: true});
  cidPaste.clipboardData = {items: [{kind: 'file', type: 'image/png', getAsFile: () => file}], files: [],
    getData: type => type === 'text/html' ? 'Outlook <img src="cid:logo"> signature' : 'Outlook signature'};
  field.dispatchEvent(cidPaste);
  await settle();
  await w.saveSettings();
  assert.match(writes[2].settings.mail_signature.text, /^Outlook \[\[image:image_\d+_[a-z0-9]+\]\] signature$/);
  field.querySelector('img').remove();
  await w.saveSettings();
  assert.equal(writes[3].settings.mail_signature.text, 'Outlook  signature');
  assert.deepEqual(writes[3].settings.mail_signature.images, []);
  field.replaceChildren();
  candidateList = [{content_type: 'image/png', data: png.toString('base64'), uses: 48, width: 66, height: 66},
    {content_type: 'image/png', data: png.toString('base64'), uses: 13, width: 40, height: 20}];
  const recovered = new w.Event('paste', {cancelable: true});
  recovered.clipboardData = {items: [], files: [],
    getData: type => type === 'text/html' ? 'Outlook <img src="cid:unavailable" width="32" height="32"> signature' : 'Outlook signature'};
  field.dispatchEvent(recovered);
  await settle();
  assert.equal(field.querySelectorAll('img').length, 1);
  await w.saveSettings();
  assert.equal(writes[4].settings.mail_signature.images.length, 1);
  field.replaceChildren();
  candidateList = [];
  const unavailableImage = new w.Event('paste', {cancelable: true});
  unavailableImage.clipboardData = {items: [], files: [],
    getData: type => type === 'text/html' ? 'Outlook <img src="cid:unavailable"> signature' : 'Outlook signature'};
  field.dispatchEvent(unavailableImage);
  await settle();
  assert.equal(field.querySelectorAll('img').length, 0);
  assert.equal(field.querySelectorAll('[data-pending-signature-image]').length, 1);
  assert.match(w.document.getElementById('toast').textContent, /Outlook не передал данные изображения/);
});

test('mobile QR is requested explicitly, never persisted, and erased on leaving the tab', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'https://example.test/admin', runScripts: 'outside-only', pretendToBeVisual: true,
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  let issueCount = 0;
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/mobile-identity')) {
      issueCount++;
      assert.equal(options.method, 'POST');
      assert.equal(options.cache, 'no-store');
      assert.deepEqual(JSON.parse(options.body), {});
      return { ok: true, json: async () => ({ qr_image: 'data:image/png;base64,dGVzdA==', server_url: 'https://example.test', expires_at: '2027-09-18T12:00:00Z' }) };
    }
    return { ok: true, json: async () => url.endsWith('/settings') ? {settings: {}} : [] };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  const el = id => w.document.getElementById(id);
  await settle();
  assert.equal(issueCount, 0);
  el('mobileTab').click();
  assert.equal(el('mobileDeviceLabel'), null);
  assert.equal(el('createMobileIdentity').textContent, 'Показать QR-код');
  await w.createMobileIdentity({ preventDefault() {} });
  assert.equal(issueCount, 1);
  assert.equal(el('mobileIdentityResult').hidden, false);
  assert.ok(el('mobileIdentityQR').src.startsWith('data:image/png;base64,'));
  // The browser must preserve integer QR module widths at desktop and mobile sizes.
  const qr = el('mobileIdentityQR');
  Object.defineProperty(qr, 'naturalWidth', {value: 774});
  Object.defineProperty(qr.parentElement, 'clientWidth', {value: 620, configurable: true});
  qr.dispatchEvent(new w.Event('load'));
  assert.equal(qr.style.width, '516px');
  Object.defineProperty(qr.parentElement, 'clientWidth', {value: 360});
  w.dispatchEvent(new w.Event('resize'));
  assert.equal(qr.style.width, '258px');
  assert.equal(w.localStorage.length, 0);
  assert.equal(w.sessionStorage.length, 0);
  w.document.querySelector('[data-panel="sources"]').click();
  assert.equal(el('mobileIdentityResult').hidden, true);
  assert.equal(el('mobileIdentityQR').getAttribute('src'), null);
  assert.equal(el('mobileIdentityInfo').textContent, '');
  // A response arriving after the user hides the QR must never display the key.
  el('mobileTab').click();
  const pending = w.createMobileIdentity({ preventDefault() {} });
  w.hideMobileIdentity();
  await pending;
  assert.equal(el('mobileIdentityResult').hidden, true);
});

test('connection tabs isolate direct settings, identify gateway QR and clear late secrets', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only', pretendToBeVisual: true,
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  const el = id => w.document.getElementById(id);
  let qrCount = 0;
  const writes = [];
  let releaseQR;
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/gateway')) return { ok: true, json: async () => ({state: 'connected', gateway: 'https://gateway.test', installation_id: 'test-uid', qr_available: true, enabled: true}) };
    if (url.endsWith('/gateway/qr')) {
      qrCount++;
      assert.equal(options.cache, 'no-store');
      await new Promise(resolve => { releaseQR = resolve; });
      return { ok: true, json: async () => ({ qr_image: 'data:image/png;base64,Z2F0ZXdheQ==' }) };
    }
    if (url.endsWith('/settings') && options.method === 'PUT') {
      writes.push(JSON.parse(options.body));
      return { ok: true, json: async () => ({settings: {server: {public_url: 'https://direct.test'}}, firebase_configured: true}) };
    }
    return { ok: true, json: async () => url.endsWith('/settings') ? {settings: {server: {public_url: 'https://old.test'}}} : [] };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  assert.ok(el('directConnection').contains(el('publicUrl')));
  assert.ok(el('directConnection').contains(el('firebaseSettings')));
  assert.equal(el('notifications').contains(el('firebaseSettings')), false);
  el('publicUrl').value = 'https://direct.test';
  el('firebaseJson').value = '{"project_id":"test"}';
  await w.saveDirectSettings({preventDefault() {}});
  assert.deepEqual(writes[0], {settings: {server: {public_url: 'https://direct.test'}}, firebase_credentials_json: '{"project_id":"test"}'});
  assert.equal(el('firebaseJson').value, '');
  el('mobileTab').click();
  el('gatewayConnectionTab').click();
  await settle();
  assert.equal(qrCount, 0);
  assert.equal(el('gatewayConnection').hidden, false);
  assert.equal(el('directConnection').hidden, true);
  assert.equal(el('gatewayShowQR').disabled, false);
  el('gatewayShowQR').click();
  await settle();
  el('mobileAppTab').click();
  assert.equal(el('mobileApp').hidden, false);
  assert.equal(el('gatewayConnection').hidden, true);
  assert.equal(el('directConnection').hidden, true);
  assert.equal(el('mobileAppTab').getAttribute('aria-selected'), 'true');
  assert.equal(el('mobileApp').querySelector('img').getAttribute('src'), '/admin/assets/rustore-install-qr.png');
  assert.equal(el('mobileApp').querySelector('a').href, 'https://www.rustore.ru/catalog/app/net.muratov.assistant');
  assert.equal(el('gatewayQR').getAttribute('src'), null);
  el('mobileAppTab').dispatchEvent(new w.KeyboardEvent('keydown', {key: 'ArrowRight', bubbles: true}));
  assert.equal(el('directConnection').hidden, false);
  el('directConnectionTab').click();
  releaseQR();
  await settle();
  assert.equal(el('gatewayQRResult').hidden, true);
  assert.equal(el('gatewayQR').getAttribute('src'), null);
  assert.equal(w.localStorage.length, 0);
  assert.equal(w.sessionStorage.length, 0);
});

test('gateway enrolls without invitation and rotates the identity, clearing the previous QR', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only', pretendToBeVisual: true,
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  const el = id => w.document.getElementById(id);
  const writes = [];
  let state = {state: 'not_configured', gateway: 'https://connect.ai-secretary.co', installation_id: 'auto-uid', qr_available: false, enabled: false};
  let failRotation = false;
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/gateway/enroll') || url.endsWith('/gateway/reregister')) {
      writes.push({url, body: JSON.parse(options.body)});
      if (failRotation) return {ok: false, status: 409, json: async () => ({detail: 'Гейтвей недоступен'})};
      state = {...state, state: 'connected', enabled: true, qr_available: true, installation_id: url.endsWith('/reregister') ? 'new-uid' : 'auto-uid'};
      return {ok: true, json: async () => state};
    }
    if (url.endsWith('/gateway')) return {ok: true, json: async () => state};
    if (url.endsWith('/gateway/qr')) return {ok: true, json: async () => ({qr_image: 'data:image/png;base64,c2VjcmV0'})};
    return {ok: true, json: async () => url.endsWith('/settings') ? {settings: {}} : []};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  assert.equal(el('gatewayAddress').value, 'https://connect.ai-secretary.co');
  for (const id of ['gatewayName', 'gatewayInvitation', 'gatewayPrepare']) assert.equal(el(id), null);
  el('mobileTab').click(); el('gatewayConnectionTab').click();
  await settle();
  assert.equal(el('gatewayUID').value, 'auto-uid');
  assert.equal(writes.length, 0);
  el('gatewayAddress').value = 'https://edited.test';
  await w.loadGateway();
  assert.equal(el('gatewayAddress').value, 'https://edited.test');
  el('gatewayAddress').value = state.gateway;
  el('gatewayForm').dispatchEvent(new w.Event('submit', {cancelable: true}));
  await settle();
  assert.deepEqual(writes[0].body, {gateway: 'https://connect.ai-secretary.co'});
  assert.equal(el('gatewayEnroll').hidden, true);
  assert.equal(el('gatewayReregister').hidden, false);
  el('gatewayShowQR').click(); await settle();
  assert.equal(el('gatewayQRResult').hidden, false);
  failRotation = true;
  el('gatewayReregister').click(); await settle();
  assert.equal(el('gatewayUID').value, 'auto-uid');
  assert.equal(el('gatewayQR').getAttribute('src'), null);
  assert.equal(el('gatewayShowQR').disabled, false);
  failRotation = false;
  el('gatewayReregister').click(); await settle();
  assert.equal(el('gatewayUID').value, 'new-uid');
  assert.equal(el('gatewayQRResult').hidden, true);
  assert.ok(writes[2].url.endsWith('/gateway/reregister'));
  assert.deepEqual(writes[2].body, {gateway: 'https://connect.ai-secretary.co'});
});

test('gateway proxy settings save without showing the password again', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only', pretendToBeVisual: true,
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  const el = id => w.document.getElementById(id);
  let state = {state: 'connected', gateway: 'https://gateway.test', installation_id: 'test-uid', qr_available: true, enabled: true,
    proxy_url: '', proxy_auth_mode: '', proxy_username: '', proxy_password_set: false};
  const writes = [];
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/gateway/proxy')) {
      const body = JSON.parse(options.body);
      writes.push(body);
      state = {...state, proxy_url: body.proxy_url, proxy_auth_mode: body.proxy_auth_mode, proxy_username: body.proxy_username, proxy_password_set: !!body.proxy_password};
      return {ok: true, json: async () => state};
    }
    if (url.endsWith('/gateway')) return {ok: true, json: async () => state};
    return {ok: true, json: async () => url.endsWith('/settings') ? {settings: {}} : []};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  assert.ok(el('proxy').contains(el('gatewayProxyForm')));
  assert.equal(el('proxy').classList.contains('active'), false);
  el('mobileTab').click();
  el('gatewayConnectionTab').click();
  assert.equal(el('proxy').classList.contains('active'), false);
  el('proxyTab').click();
  await settle();
  assert.equal(el('proxy').classList.contains('active'), true);
  assert.equal(el('mobile').classList.contains('active'), false);
  assert.equal(el('proxyTab').classList.contains('active'), true);
  assert.equal(el('gatewayConnection').hidden, false);
  assert.equal(el('gatewayProxySave').form, el('gatewayProxyForm'));
  assert.equal(el('gatewayProxySave').classList.contains('primary'), true);
  assert.equal(el('gatewayProxySave').closest('.bottom-actions').parentElement, el('proxy'));
  assert.equal(el('gatewayProxySave').textContent, 'Сохранить настройки');
  assert.equal(el('gatewayProxyClearPassword').parentElement.querySelector('span').textContent, 'Удалить сохранённый пароль');
  el('gatewayProxyURL').value = 'http://proxy.test:8080';
  el('gatewayProxyUsername').value = 'employee';
  el('gatewayProxyAuthMode').value = 'ntlm';
  el('gatewayProxyPassword').value = 'secret';
  el('gatewayProxyForm').dispatchEvent(new w.Event('submit', {cancelable: true}));
  await settle();
  assert.deepEqual(writes[0], {proxy_url: 'http://proxy.test:8080', proxy_auth_mode: 'ntlm', proxy_username: 'employee', proxy_password: 'secret', clear_password: false});
  assert.equal(el('gatewayProxyPassword').value, '');
  assert.match(el('gatewayProxyPasswordState').textContent, /сохранён/);
  assert.equal(w.localStorage.length, 0);
  assert.equal(w.sessionStorage.length, 0);
});

test('employee tables preserve structured records, edit, add, delete and reject duplicates', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {
    url: 'http://localhost/admin', runScripts: 'outside-only',
  });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.structuredClone = structuredClone;
  let state = { settings: {
    relationships: { managers: [{ name: 'Анна | <b>Иванова</b>', emails: ['anna@example.org', 'work@example.org'] }], reports: [] },
    identity: { names: [] }, server: { timezone: 'UTC' },
    calendar: { workday_start: '10:00', workday_end: '17:00', daily_plan_time: '08:00' },
    communication_sources: { initial_sync_days: 30 },
    llm: { base_url: 'http://ollama:11434', model: 'qwen', context_length: 16384, temperature: 0.1, auto_create_confidence: 0.85, possible_completion_confidence: 0.8, request_timeout_seconds: 300 },
    worker: { batch_size: 10, ranking_interval_seconds: 900, poll_interval_seconds: 60 },
    document_parser: { max_bytes: 1048576, max_characters: 10000, timeout_seconds: 30 },
    notifications: { due_soon_minutes: 60, overdue_repeat_hour: 10 },
  }};
  const writes = [];
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/settings')) {
      if (options.method === 'PUT') { const body = JSON.parse(options.body); writes.push(body); state = { settings: body.settings }; }
      return { ok: true, json: async () => structuredClone(state) };
    }
    return { ok: true, json: async () => url.endsWith('/status') ? {} : [] };
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  const doc = w.document;
  const table = doc.getElementById('relationshipManagers');
  assert.equal(table.rows.length, 1);
  assert.equal(table.querySelector('b'), null);
  assert.equal(table.querySelector('input').value, 'Анна | <b>Иванова</b>');
  assert.deepEqual(JSON.parse(JSON.stringify(w.readEmployees('relationshipManagers'))), state.settings.relationships.managers);
  table.querySelector('input').value = 'Анна Петрова';
  doc.querySelector('[data-add-employee="relationshipReports"]').click();
  const report = doc.getElementById('relationshipReports').rows[0];
  report.querySelector('[data-employee-field="name"]').value = 'Иван';
  const addresses = report.querySelector('[data-employee-field="emails"]');
  addresses.value = 'ivan@example.org, IVAN@example.org';
  assert.throws(() => w.readEmployees('relationshipReports'), /без повторов/);
  addresses.value = 'ivan@example.org, second@example.org';
  await w.saveSettings();
  assert.equal(writes.length, 1);
  assert.equal(writes[0].settings.relationships.managers[0].name, 'Анна Петрова');
  assert.deepEqual(writes[0].settings.relationships.reports[0].emails, ['ivan@example.org', 'second@example.org']);
  doc.getElementById('relationshipReports').querySelector('button').click();
  await w.saveSettings();
  assert.deepEqual(writes[1].settings.relationships.reports, []);
  const added = w.addEmployeeRow('relationshipManagers', { name: 'Другой', emails: ['ANNA@example.org'] });
  await w.saveSettings();
  assert.equal(writes.length, 2, 'duplicate email must prevent a request');
  added.querySelector('[data-employee-field="emails"]').value = 'invalid';
  await w.saveSettings();
  assert.equal(writes.length, 2, 'invalid email must prevent a request');
  added.querySelector('input').value = '  ';
  added.querySelector('[data-employee-field="emails"]').value = 'other@example.org';
  await w.saveSettings();
  assert.equal(writes.length, 2, 'blank employee name must prevent a request');
});
