const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../public');
const settle = () => new Promise(resolve => setTimeout(resolve, 20));
async function waitFor(predicate, timeoutMs = 2000) {
  const deadline = Date.now() + timeoutMs;
  while (!predicate()) {
    if (Date.now() >= deadline) throw new Error('Timed out waiting for asynchronous UI update');
    await settle();
  }
}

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
  w.ConfigurationWidgets = { setChecking: () => {}, get: () => ({ verify: async () => {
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
  for(const id of ['sourceDialog','pluginSourceWizardDialog','folderSourceDialog','dataSourceDialog']){
    const cancel=new w.Event('cancel',{cancelable:true});
    w.document.getElementById(id).dispatchEvent(cancel);
    assert.equal(cancel.defaultPrevented,true,id);
  }
  await w.saveSource({ preventDefault() {} });
  assert.equal(dialog.open, true);
  assert.equal(w.document.getElementById('sourceSubmit').disabled, false);
  await w.saveSource({ preventDefault() {} });
  assert.equal(dialog.open, false);
  assert.equal(checks, 2);
  assert.equal(writes.length, 2);
  w.document.body.classList.remove('setup-mode');
  const normalCancel=new w.Event('cancel',{cancelable:true});
  dialog.dispatchEvent(normalCancel);assert.equal(normalCancel.defaultPrevented,false);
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
      identity: { names: [] }, server: { timezone: 'UTC', public_url: 'https://example.test', response_language: 'en' },
      calendar: { workday_start: '10:00', workday_end: '17:00', daily_plan_time: '08:00' },
      communication_sources: { initial_sync_days: 30 },
      llm: { base_url: 'http://ollama:11434', model: 'qwen', context_length: 16384,
        temperature: 0.1, auto_create_confidence: 0.85, possible_completion_confidence: 0.8,
        request_timeout_seconds: 300 },
      worker: { batch_size: 10, ranking_interval_seconds: 900, poll_interval_seconds: 60, processing_paused: false },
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
        state = { ...state, settings: {...state.settings, ...body.settings,
          analysis_filters: {...(state.settings.analysis_filters || {}), ...(body.settings.analysis_filters || {})}},
          llm_api_key_configured: body.clear_llm_api_key ? false : Boolean(body.llm_api_key || state.llm_api_key_configured),
          filter_reconciliation: body.settings.analysis_filters ? {state: 'queued'} : null };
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
  assert.equal(el('outgoingDrafts').checked, false);
  assert.match(el('outgoingDrafts').closest('fieldset').querySelector('legend').textContent, /Автоматизация/);
  assert.equal(el('meetingSignature').textContent, '');
  assert.equal(el('timezone').tagName, 'SELECT');
  assert.equal(el('timezone').value, 'UTC');

  el('analysisExcludedAddresses').value = 'notice@example.test, archive@example.test';
  await w.saveSettings({currentTarget: el('analysisConfig').querySelector('.save-settings')});
  assert.deepEqual(writes[0].settings.analysis_filters.excluded_addresses,
    ['notice@example.test', 'archive@example.test']);
  assert.equal(el('analysisExcludedAddresses').value, 'notice@example.test\narchive@example.test');
  assert.equal(writes[0].settings.worker.processing_paused, undefined);
  assert.equal(writes[0].settings.server.response_language, undefined);
  assert.match(el('toast').textContent, /выполнится в фоне/);
  assert.doesNotMatch(el('toast').textContent, /Архив проверен|NaN/);
  w.populateSettings(structuredClone(state));
  assert.equal(el('analysisExcludedAddresses').value, 'notice@example.test\narchive@example.test');

  state.settings.analysis_filters.excluded_addresses = ['new@example.test'];
  el('meetingAutomation').value = 'draft';
  el('outgoingDrafts').checked = true;
  await w.saveSettings({currentTarget: el('analysis').querySelector('.save-settings')});
  assert.equal(writes[1].settings.analysis_filters, undefined);
  assert.deepEqual(state.settings.analysis_filters.excluded_addresses, ['new@example.test']);
  w.populateSettings(structuredClone(state));
  assert.equal(el('analysisExcludedAddresses').value, 'new@example.test');

  el('meetingSignature').textContent = 'Best regards';
  el('llmProvider').value = 'openai';
  el('llmUrl').value = 'https://model.example.test/v1';
  el('llmParallel').value = '4';
  el('llmApiKey').value = 'test-key-only';
  await w.saveSettings();
  assert.equal(writes[2].settings.llm.provider, 'openai');
  assert.equal(writes[2].settings.llm.max_parallel_requests, 4);
  assert.deepEqual(writes[2].settings.meeting_results, {automation: 'draft'});
  assert.deepEqual(writes[2].settings.automation, {outgoing_mail_to_drafts: true});
  w.populateSettings(structuredClone(state));
  assert.equal(el('outgoingDrafts').checked, true);
  assert.equal(writes[2].settings.mail_delivery, undefined);
  assert.deepEqual(writes[2].settings.mail_signature, {text: 'Best regards', images: []});
  assert.deepEqual(writes[2].settings.notifications, {
    due_soon_minutes: 60, overdue_repeat_hour: 10, mode: 'immediate',
    quiet_hours_enabled: false, quiet_start: '22:00', quiet_end: '08:00', daily_summary: true,
  });
  el('notificationMode').value = 'digest';
  el('notificationQuiet').checked = true;
  el('notificationQuietStart').value = '23:30';
  el('notificationQuietEnd').value = '07:15';
  el('notificationDaily').checked = false;
  el('meetingAutomation').value = 'send';

  assert.equal(writes[2].llm_api_key, 'test-key-only');
  assert.equal(el('llmApiKey').value, '');
  assert.equal(w.localStorage.length, 0);
  assert.equal(JSON.stringify(state.settings).includes('test-key-only'), false);
  await w.saveSettings();
  assert.equal(writes[3].llm_api_key, null);
  assert.deepEqual(writes[3].settings.meeting_results, {automation: 'send'});
  assert.deepEqual(writes[3].settings.notifications, {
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
  assert.equal(writes[4].clear_llm_api_key, true);
  assert.equal(el('clearLlmApiKey').checked, false);
  assert.equal(el('llmKeyState').textContent, 'Ключ не настроен');
  const savedLLM = structuredClone(state.settings.llm);
  el('llmProvider').value = 'llama_cpp';
  el('llmProvider').dispatchEvent(new w.Event('change'));
  el('llmUrl').value = 'invalid hidden URL';
  el('llmApiKey').value = 'hidden-key';
  el('clearLlmApiKey').checked = true;
  await w.saveSettings();
  assert.deepEqual(writes[5].settings.llm, {...savedLLM,provider:'llama_cpp',base_url:'http://127.0.0.1',model:'qwen3-4b-q4-k-m'});
  assert.equal(writes[5].llm_api_key, null);
  assert.equal(writes[5].clear_llm_api_key, false);
  assert.equal(el('llmProvider').value, 'llama_cpp');
  assert.equal(el('remoteModelSettings').hidden, false);
  assert.equal(el('llmUrl').closest('label').hidden, true);
  state.local_web_only = true;
  w.populateSettings(structuredClone(state));
  assert.equal(el('firebaseSettings').hidden, true);
  assert.equal(el('publicUrl').disabled, true);
  assert.equal(el('localWebNotice').hidden, false);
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
  await waitFor(() => field.querySelectorAll('img').length === 1);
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
  await waitFor(() => field.querySelectorAll('img').length === 1);
  assert.equal(field.querySelectorAll('img').length, 1, alerts.join('; '));
  await w.saveSettings();
  assert.match(writes[1].settings.mail_signature.text, /^Hello \[\[image:image_\d+_[a-z0-9]+\]\] Regards$/);
  assert.equal(writes[1].settings.mail_signature.images.length, 1);
  field.replaceChildren();
  const cidPaste = new w.Event('paste', {cancelable: true});
  cidPaste.clipboardData = {items: [{kind: 'file', type: 'image/png', getAsFile: () => file}], files: [],
    getData: type => type === 'text/html' ? 'Outlook <img src="cid:logo"> signature' : 'Outlook signature'};
  field.dispatchEvent(cidPaste);
  await waitFor(() => field.querySelectorAll('img').length === 1);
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
  await waitFor(() => field.querySelectorAll('img').length === 1);
  assert.equal(field.querySelectorAll('img').length, 1);
  await w.saveSettings();
  assert.equal(writes[4].settings.mail_signature.images.length, 1);
  field.replaceChildren();
  candidateList = [];
  const unavailableImage = new w.Event('paste', {cancelable: true});
  unavailableImage.clipboardData = {items: [], files: [],
    getData: type => type === 'text/html' ? 'Outlook <img src="cid:unavailable"> signature' : 'Outlook signature'};
  field.dispatchEvent(unavailableImage);
  await waitFor(() => field.querySelectorAll('[data-pending-signature-image]').length === 1);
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

test('settings begin with tabs and health checks work without the overview header',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});t.after(()=>dom.window.close());const w=dom.window;w.structuredClone=structuredClone;
 w.fetch=async url=>({ok:true,status:200,json:async()=>String(url).endsWith('/status')?{sources:2,tasks:3,devices:0,llm_connections:4,ollama:'0.34.2'}:[]});
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));await settle();await w.loadStatus();
 assert.equal(w.document.querySelector('.intro'),null);
 assert.equal(w.document.getElementById('statusMetrics'),null);
 assert.equal(w.document.querySelector('.shell > :not([hidden])').tagName,'NAV');
 assert.equal(w.document.getElementById('healthText').textContent,'Сервер работает');
 assert.equal(w.document.getElementById('healthDot').classList.contains('ok'),true);
});

// A profile save must not normalize the hidden local-model URL or test the LLM.
test('identity save preserves local LLM and never verifies the model', async t => {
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
    llm: { provider: 'llama_cpp', base_url: 'http://127.0.0.1:18081', model: 'qwen', context_length: 16384, temperature: 0.1, auto_create_confidence: 0.85, possible_completion_confidence: 0.8, request_timeout_seconds: 300 },
    worker: { batch_size: 10, ranking_interval_seconds: 900, poll_interval_seconds: 60 },
    document_parser: { max_bytes: 1048576, max_characters: 10000, timeout_seconds: 30 },
    notifications: { due_soon_minutes: 60, overdue_repeat_hour: 10 },
  }};
  const savedLLM = structuredClone(state.settings.llm);
  const writes = [], checks = [];
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/settings')) {
      if (options.method === 'PUT') {
        writes.push(JSON.parse(options.body));
        state = {...state, settings: {...state.settings, ...writes.at(-1).settings}};
      }
      return {ok: true, json: async () => structuredClone(state)};
    }
    return {ok: true, json: async () => url.endsWith('/status') ? {} : []};
  };
  w.ConfigurationWidgets = {setChecking() {}, get: id => ({verify: async () => {checks.push(id);}})};
  w.document.addEventListener('secretary:settings-saved', event => {
    if (event.detail.llm) checks.push('llm');
    if (event.detail.panel) checks.push(event.detail.panel);
  });
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await settle();
  const el = id => w.document.getElementById(id);
  for (const wizard of [false, true]) {
    if (wizard) w.document.body.classList.add('setup-mode', 'setup-identity');
    el('identityNames').value = 'Вера Вымышленная';
    el('relationshipManagers').querySelector('input').value = 'Ирина Тестовая';
    // A pending edit in another panel must not become part of this save.
    el('llmApiKey').value = 'unsaved-model-key';
    el('clearLlmApiKey').checked = true;
    await w.saveSettings({currentTarget: el('analysis').querySelector('.save-settings')});
    await settle();
    assert.deepEqual(writes.at(-1).settings.llm, savedLLM);
    assert.deepEqual(writes.at(-1).settings.identity.names, ['Вера Вымышленная']);
    assert.equal(writes.at(-1).settings.relationships.managers[0].name, 'Ирина Тестовая');
    assert.equal(writes.at(-1).llm_api_key, null);
    assert.equal(writes.at(-1).clear_llm_api_key, false);
    assert.doesNotMatch(el('toast').textContent, /Internal server error/);
  }
  assert.equal(writes.length, 2);
  assert.equal(checks.includes('llm'), false);
  assert.ok(checks.includes('identity'));
});
