const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../public');
const settle = () => new Promise(resolve => setTimeout(resolve, 30));

async function harness(t) {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), { url: 'http://localhost/admin', runScripts: 'outside-only' });
  t.after(() => dom.window.close());
  const w = dom.window;
  w.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  w.HTMLDialogElement.prototype.close = function () { this.open = false; this.dispatchEvent(new w.Event('close')); };
  w.checkMtsExtension = () => {};
  w.confirm = () => true;
  const fields = [
    { id: 'base_url', label: 'Address', required: true },
    { id: 'auth_type', label: 'Тип авторизации', required: true, options: [{value:'token',label:'API token'},{value:'sso',label:'SSO'}] },
    { id: 'token', label: 'Token', secret: true, required: true, when: {field:'auth_type',equals:'token'} },
    { id: 'cookie', label: 'Session', secret: true, hidden: true, required: true, when: {field:'auth_type',equals:'sso'} },
  ];
  const steps = [
    {id:'connection',label:'Connection',fields:['base_url','auth_type']},
    {id:'token',label:'Token',fields:['token'],when:{field:'auth_type',equals:'token'}},
    {id:'sso',label:'SSO',auth_flow:'sso',when:{field:'auth_type',equals:'sso'}},
  ];
  const items = [{ id:'example_wiki', package_id:'example_wiki', label:'Example Wiki', is_template:true,
    icon_url:'/api/v1/admin/plugin-icons/example_wiki', source_capabilities:[{id:'wiki',label:'Wiki'}] }];
  const sources = [], calls = [], saved = {}, uploadResult = {};
  w.fetch = async (url, options = {}) => {
    calls.push([url, options]);
    let result = {};
    if (url.endsWith('/tags')) result = [];
    else if (url.endsWith('/plugins')) result = {items};
    else if (url.endsWith('/plugins/packages')) result = uploadResult;
    else if (url.endsWith('/plugins/example_wiki/adapters')) {
      const {label,capability_id} = JSON.parse(options.body);
      saved.src_adapter = {};
      items.push({id:'src_adapter',source_id:'plugin_adapter',package_id:'example_wiki',capability_id,label,
        is_adapter:true,enabled:false,settings_fields:fields,configuration_steps:steps,settings_values:{},configured_fields:[],auth_flows:[]});
      sources.push({id:'plugin_adapter',label,source_type:'plugin',enabled:false,tags:[],settings:{}});
      result = {id:'src_adapter'};
    }
    else if (url.endsWith('/plugins/example_wiki/sources')) {
      const n = sources.length + 1, id = `src_${n}`;
      const label = JSON.parse(options.body).label;
      saved[id] = {};
      items.push({id,source_id:`plugin_${id}`,package_id:'example_wiki',label,enabled:false,
        settings_fields:fields,configuration_steps:steps,settings_values:{},configured_fields:[],auth_flows:[]});
      sources.push({id:`plugin_${id}`,label,source_type:'plugin',enabled:false,tags:[],settings:{}});
      result = {id};
    } else if (url.endsWith('/sources')) result = sources;
    else if (url.includes('/plugins/src_')) {
      const id = url.split('/plugins/')[1].split('/')[0];
      const plugin = items.find(item => item.id === id);
      if (url.endsWith('/configure:start')) { plugin.enabled = false; plugin.configuration_complete = false; }
      if (url.endsWith('/settings')) {
        const values = JSON.parse(options.body).values;
        if (values.auth_type && values.auth_type !== saved[id].auth_type || values.base_url && values.base_url !== saved[id].base_url) {
          delete saved[id].token; delete saved[id].cookie;
        }
        Object.assign(saved[id], values);
        plugin.settings_values = Object.fromEntries(Object.entries(saved[id]).filter(([key]) => !['token','cookie'].includes(key)));
        plugin.configured_fields = ['token','cookie'].filter(key => saved[id][key]);
        plugin.auth_flows = saved[id].auth_type === 'sso' ? [{id:'sso',label:'Войти через SSO'}] : [];
      }
      if (url.endsWith('/configure:complete')) { plugin.configuration_complete = true; plugin.enabled = true; }
    }
    return {ok:true,status:200,json:async()=>result};
  };
  w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8') + '\n' +
    fs.readFileSync(path.join(root,'assets/plugin-source-wizard.js'),'utf8') + '\nwindow.testFlowId = () => pluginAuthRequestId;');
  await settle();
  const add = async label => {
    w.document.getElementById('addSource').click();
    w.document.getElementById('sourceType').value = 'plugin:example_wiki:wiki';
    w.document.getElementById('sourceType').dispatchEvent(new w.Event('change',{bubbles:true}));
    w.document.getElementById('pluginSourceLabel').value = label;
    w.document.getElementById('sourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
    await settle();
  };
  const submit = async () => {
    w.document.getElementById('pluginSourceWizardForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
    await settle();
  };
  return {w,items,sources,calls,saved,uploadResult,add,submit};
}

test('all plugin sources own authorization without separate connections or Projects buttons', async t => {
 const {w,items,calls,add,submit}=await harness(t);
 for(const id of ['adapterList','addAdapter','adapterDialog','pluginSourceAdapter'])assert.equal(w.document.getElementById(id),null);
 await add('Synthetic direct source');
 w.document.querySelector('[name="base_url"]').value='https://wiki.example.test';
 w.document.querySelector('[name="auth_type"]').value='token';await submit();
 w.document.querySelector('[name="token"]').value='synthetic-secret';await submit();
 assert.equal(items[1].configuration_complete,true);
 const create=calls.find(([url])=>url.endsWith('/plugins/example_wiki/sources'));
 assert.equal(Object.hasOwn(JSON.parse(create[1].body),'adapter_id'),false);
 assert.equal(w.document.querySelector('[data-plugin-action="projects"]'),null);
 assert.equal(calls.some(([url])=>url.endsWith('/adapters')),false);
 assert.doesNotMatch(w.document.getElementById('sourceList').textContent,/synthetic-secret/);
});

test('package upgrade warns and opens updated setup steps', async t => {
  const {w,items,uploadResult,add,submit} = await harness(t);
  await add('Fictional wiki');
  w.document.querySelector('[name="base_url"]').value = 'https://wiki.example.test';
  w.document.querySelector('[name="auth_type"]').value = 'token';
  await submit();
  w.document.querySelector('[name="token"]').value = 'example-token';
  await submit();
  items[1].settings_fields = [...items[1].settings_fields, {id:'space',label:'Space',required:true}];
  items[1].configuration_steps = [{id:'connection',label:'Connection',fields:['base_url','auth_type','space']}, ...items[1].configuration_steps.slice(1)];
  items[1].enabled = false;
  items[1].configuration_complete = false;
  uploadResult.reconfigure_ids = ['src_1'];
  const input = w.document.getElementById('pluginPackage');
  Object.defineProperty(input, 'files', {configurable:true,value:[{name:'sample.secretary-plugin'}]});
  w.document.getElementById('pluginUploadForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
  await settle();
  assert.match(w.document.getElementById('toast').textContent,/Настройки плагина изменились/);
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,true);
  assert.ok(w.document.querySelector('#pluginSourceWizardFields [name="space"]'));
});

test('Jira status list is edited as table rows and stored as a list', async t => {
  const {w,items,saved,add,submit} = await harness(t);
  await add('Fictional Jira');
  items[1].settings_fields = [{id:'allowed_statuses',label:'Статусы задач для назначения',table:true}];
  items[1].configuration_steps = [{id:'assignments',label:'Назначенные задачи',fields:['allowed_statuses']}];
  await w.eval('openPluginSourceWizard("src_1")');
  const addRow = () => w.document.querySelector('[data-plugin-status-add]').click();
  addRow();
  w.document.querySelector('[data-plugin-status-row]').value = 'In Progress';
  addRow();
  w.document.querySelectorAll('[data-plugin-status-row]')[1].value = 'Review';
  await submit();
  assert.deepEqual(JSON.parse(saved.src_1.allowed_statuses), ['In Progress','Review']);
  await w.eval('openPluginSourceWizard("src_1")');
  assert.equal(w.document.querySelectorAll('[data-plugin-status-row]').length, 2);
  w.document.querySelectorAll('[data-plugin-status-remove]')[0].click();
  await submit();
  assert.deepEqual(JSON.parse(saved.src_1.allowed_statuses), ['Review']);
});

test('source addition opens wizard; package management has no configuration; completed source is read-only', async t => {
  const {w,items,calls,saved,add,submit} = await harness(t);
  w.document.querySelector('[data-panel="plugins"]').click();
  await settle();
  assert.equal(w.document.querySelector('#pluginList input, #pluginList select, #pluginList [data-plugin-action="configure"]'),null);
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,false);
  await add('Wiki A');
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,true);
  const url = w.document.querySelector('#pluginSourceWizardFields [name="base_url"]');
  url.value = 'https://wiki-a.example.test';
  url.focus(); url.setSelectionRange(5,5);
  await w.eval('loadSources()');
  assert.equal(w.document.querySelector('#pluginSourceWizardFields [name="base_url"]'),url);
  assert.equal(url.selectionStart,5);
  w.document.querySelector('[name="auth_type"]').value = 'token';
  await submit();
  assert.equal(w.document.querySelector('#pluginSourceWizardFields [name="base_url"]'),null);
  w.document.querySelector('#pluginSourceWizardFields [name="token"]').value = 'example-token';
  await submit();
  assert.equal(items[1].configuration_complete,true);
  assert.equal(saved.src_1.token,'example-token');
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,false);
  assert.equal(w.document.querySelector('#sourceList input'),null);
  assert.doesNotMatch(w.document.getElementById('sourceList').textContent,/example-token/);
  assert.match(w.document.getElementById('sourceList').textContent,/https:\/\/wiki-a.example.test/);
  w.document.querySelector('[data-plugin-action="configure"]').click();
  await settle();
  assert.equal(items[1].enabled,false);
  assert.equal(w.document.querySelector('#pluginSourceWizardFields [name="base_url"]').value,'https://wiki-a.example.test');
  assert.equal(calls.filter(([url])=>url.endsWith('/configure:start')).length,2);
  w.document.getElementById('pluginSourceWizardClose').click();
  await add('Wiki B');
  assert.equal(w.document.querySelector('#pluginSourceWizardFields [name="base_url"]').value,'');
  assert.equal(saved.src_1.token,'example-token');
});

test('existing MTS authorization permits Next without a desktop bridge or repeat login', async t => {
  const {w,items,add,submit} = await harness(t);
  await add('Synthetic existing meetings source');
  const plugin = items[1];
  plugin.package_id = 'mts_link_meetings';
  plugin.settings_values = {base_url:'https://gw.mts-link.ru'};
  plugin.settings_fields = [{id:'base_url',label:'Gateway',required:true}];
  plugin.configuration_steps = [
    {id:'connection',label:'Connection',fields:['base_url']},
    {id:'corporate_sso',label:'Корпоративный вход',auth_flow:'corporate_sso'},
    {id:'chats',label:'Чаты и каналы',fields:[]},
  ];
  plugin.auth_flows = [{id:'corporate_sso',label:'Войти через SSO',handler:'auth.mjs',identity_label:'Email'}];
  plugin.auth_configured = true;
  await w.openPluginSourceWizard(plugin.id);
  await submit();
  const el = id => w.document.getElementById(id);
  assert.match(el('pluginSourceWizardProgress').textContent,/Корпоративный вход/);
  assert.equal(el('pluginSourceWizardNext').disabled,false);
  assert.match(el('pluginSourceWizardFields').textContent,/Вход в источник выполнен/);
  assert.doesNotMatch(el('pluginSourceWizardFields').textContent,/Для SSO откройте/);
  await submit();
  assert.match(el('pluginSourceWizardProgress').textContent,/Чаты и каналы/);
  // Losing credentials must block reuse even if the desktop bridge is ready.
  plugin.auth_configured = false;
  el('pluginSourceWizardBack').click();
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'ready'}}));
  assert.equal(el('pluginSourceWizardNext').disabled,true);
  await submit();
  assert.match(el('pluginSourceWizardProgress').textContent,/Корпоративный вход/);
  assert.equal(plugin.configuration_complete,false);
});

test('SSO wizard requires desktop bridge and captured authorization before completing', async t => {
  const {w,items,add,submit} = await harness(t);
  await add('Wiki SSO');
  w.document.querySelector('[name="base_url"]').value = 'https://wiki.example.test';
  w.document.querySelector('[name="auth_type"]').value = 'sso';
  await submit();
  assert.equal(w.document.querySelector('[name="token"]'),null);
  assert.equal(w.document.querySelector('[name="cookie"]'),null);
  assert.equal(w.document.getElementById('pluginSourceWizardNext').disabled,true);
  assert.match(w.document.getElementById('pluginSourceWizardFields').textContent,/настольном приложении/);
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'ready'}}));
  w.eval('renderPluginSourceWizard()');
  const sso = w.document.querySelector('[data-plugin-action="plugin-auth"]');
  assert.ok(sso);
  sso.click();
  const flowId = w.testFlowId();
  assert.ok(flowId);
  items[1].auth_configured = true;
  items[1].configured_fields = ['cookie'];
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'complete',flowId}}));
  await settle();
  assert.equal(items[1].configuration_complete,true);
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,false);
});

test('MTS SSO is configured in each source wizard through package discovery and the shared desktop bridge', async t => {
  const {w,items,saved,add,submit} = await harness(t);
  await add('Fictional meetings');
  const plugin = items[1];
  plugin.package_id = 'mts_link_meetings';
  plugin.settings_fields = [
    {id:'base_url',label:'Gateway',required:true},
    {id:'access_token',label:'Access token',required:true,secret:true,hidden:true},
    {id:'refresh_token',label:'Refresh token',required:true,secret:true,hidden:true},
  ];
  plugin.configuration_steps = [
    {id:'connection',label:'Connection',fields:['base_url']},
    {id:'corporate_sso',label:'Corporate SSO',auth_flow:'corporate_sso'},
  ];
  plugin.auth_flows = [{id:'corporate_sso',label:'Войти через SSO',handler:'auth.mjs',identity_label:'Рабочий email'}];
  await w.eval('openPluginSourceWizard("src_1")');
  assert.equal(w.document.querySelector('[name="base_url"]').value, 'https://gw.mts-link.ru');
  await submit();
  plugin.auth_flows = [{id:'corporate_sso',label:'Войти через SSO',handler:'auth.mjs',identity_label:'Рабочий email'}];
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'ready'}}));
  const originalFetch = w.fetch;
  w.fetch = async (url, options) => {
    if (url.endsWith('/discover')) return {ok:true,json:async()=>({choices:[{id:'org:0',label:'Example Organization (SAML)'}]})};
    if (url.endsWith('/prepare')) return {ok:true,json:async()=>({ticket:'fictional-ticket-value',
      authorization_url:'https://gw.mts-link.ru/sso/saml/login?returnUrl=mtslink%3A%2F%2Fmobile%2Flogin'})};
    if (url.endsWith('/channel-catalog:refresh')) return {ok:true,json:async()=>({items:[
      {id:'11111111-1111-4111-8111-111111111111',name:'Sample channel'},
    ]})};
    return originalFetch(url,options);
  };
  const posted = [];
  w.postMessage = message => posted.push(message);
  w.document.querySelector('[data-plugin-auth-identity]').value = 'user@example.test';
  w.document.querySelector('[data-plugin-auth-discover]').click();
  await settle();
  assert.equal(w.document.querySelectorAll('[data-plugin-auth-choice] option').length,1);
  w.document.querySelector('[data-plugin-auth-prepare]').click();
  await settle();
  const start = posted.find(message => message.action === 'start');
  assert.equal(start.pluginId, 'src_1');
  assert.equal(start.authFlowId, 'corporate_sso');
  assert.equal(start.ticket, 'fictional-ticket-value');
  assert.equal(w.document.getElementById('pluginSourceWizardClose').disabled,true);
  assert.equal(w.document.getElementById('pluginSourceWizardBack').disabled,true);
  plugin.settings_fields.push(
    {id:'monitor_personal_chats',label:'Отслеживать личные переписки',options:[
      {value:'yes',label:'Да'},{value:'no',label:'Нет'}]},
    {id:'channel_ids',label:'Отслеживаемые каналы',table:true});
  plugin.configuration_steps.push({id:'chats',label:'Чаты и каналы',fields:['monitor_personal_chats','channel_ids']});
  plugin.auth_configured = true;
  plugin.configured_fields = ['access_token','refresh_token'];
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'complete',flowId:start.flowId}}));
  await settle();
  assert.match(w.document.getElementById('pluginSourceWizardProgress').textContent,/Чаты и каналы/);
  assert.equal(w.document.getElementById('pluginSourceWizardNext').disabled,false);
  const personal = w.document.querySelector('[name="monitor_personal_chats"]');
  assert.equal(personal.type,'checkbox');
  assert.equal(personal.checked,true);
  assert.equal(personal.parentElement.className,'plugin-checkbox-label');
  assert.equal(personal.parentElement.firstElementChild,personal);
  assert.equal(personal.nextElementSibling.textContent,'Отслеживать личные переписки');
  assert.equal(w.document.querySelector('[data-plugin-status-add]'),null);
  assert.match(w.document.getElementById('pluginSourceWizardFields').textContent,/Sample channel/);
  personal.checked = false;
  w.document.querySelector('[data-plugin-channel-catalog] input[type="checkbox"]').checked = true;
  await submit();
  assert.equal(saved.src_1.monitor_personal_chats,'no');
  assert.deepEqual(JSON.parse(saved.src_1.channel_ids),['11111111-1111-4111-8111-111111111111']);
});

test('MTS source saves an empty channel selection when channel catalog cannot load', async t => {
  const {w,items,saved,add,submit} = await harness(t);
  await add('Fictional meetings');
  const plugin = items[1];
  plugin.package_id = 'mts_link_meetings';
  plugin.settings_fields = [
    {id:'monitor_personal_chats',label:'Отслеживать личные переписки'},
    {id:'channel_ids',label:'Отслеживаемые каналы',table:true},
  ];
  plugin.configuration_steps = [{id:'chats',label:'Чаты и каналы',fields:['monitor_personal_chats','channel_ids']}];
  const originalFetch = w.fetch;
  w.fetch = async (url, options) => url.endsWith('/channel-catalog:refresh') ?
    {ok:false,status:502,json:async()=>({detail:'Channel catalog unavailable'})} : originalFetch(url,options);
  await w.eval('openPluginSourceWizard("src_1")');
  await settle();
  assert.equal(w.document.querySelectorAll('[data-plugin-channel-catalog] input[type="checkbox"]:checked').length,0);
  await submit();
  assert.equal(saved.src_1.channel_ids,'[]');
  assert.equal(plugin.configuration_complete,true);
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,false);
});

test('SSO wizard rejects an address without HTTPS before saving settings', async t => {
  const {w,add,submit,calls} = await harness(t);
  await add('Wiki SSO');
  w.document.querySelector('[name="base_url"]').value = 'wiki.example.test';
  w.document.querySelector('[name="auth_type"]').value = 'sso';
  await submit();
  assert.equal(w.document.querySelector('[name="base_url"]').value,'wiki.example.test');
  assert.match(w.document.getElementById('pluginSourceWizardError').textContent,/HTTPS-адрес/);
  assert.equal(calls.some(([url]) => url.endsWith('/plugins/src_1/settings')),false);
});

test('wizard blocks every button while saving and restores them after a failed check', async t => {
  const {w,add} = await harness(t);
  await add('Fictional wiki');
  w.document.querySelector('[name="base_url"]').value = 'https://wiki.example.test';
  w.document.querySelector('[name="auth_type"]').value = 'token';
  const originalFetch = w.fetch;
  let failSave;
  w.fetch = (url, options) => url.endsWith('/plugins/src_1/settings')
    ? new Promise(resolve => { failSave = () => resolve({ok:false,status:502,
      json:async()=>({detail:'Temporary failure'})}); })
    : originalFetch(url, options);
  w.document.getElementById('pluginSourceWizardForm').dispatchEvent(
    new w.Event('submit',{bubbles:true,cancelable:true}));
  await settle();
  assert.equal(w.document.getElementById('pluginSourceWizardNext').disabled,true);
  assert.equal(w.document.getElementById('pluginSourceWizardClose').disabled,true);
  failSave();
  await settle();
  assert.equal(w.document.getElementById('pluginSourceWizardNext').disabled,false);
  assert.equal(w.document.getElementById('pluginSourceWizardClose').disabled,false);
  assert.equal(w.document.getElementById('pluginSourceWizardDialog').open,true);
  assert.match(w.document.getElementById('pluginSourceWizardError').textContent,/Temporary failure/);
});

test('SSO PAT failure stays visible in the wizard and allows another attempt', async t => {
  const {w,add,submit} = await harness(t);
  await add('Fictional wiki SSO');
  w.document.querySelector('[name="base_url"]').value = 'https://wiki.example.test';
  w.document.querySelector('[name="auth_type"]').value = 'sso';
  await submit();
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'ready'}}));
  w.eval('renderPluginSourceWizard()');
  w.document.querySelector('[data-plugin-action="plugin-auth"]').click();
  const flowId = w.testFlowId();
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'error',flowId,
      message:'PAT API: HTTP 403'}}));
  const error = w.document.getElementById('pluginSourceWizardError');
  assert.equal(error.hidden, false);
  assert.match(error.textContent, /PAT API: HTTP 403/);
  assert.equal(w.document.getElementById('pluginSourceWizardNext').disabled, true);
  assert.equal(w.document.querySelector('[data-plugin-action="plugin-auth"]').disabled, false);
});

test('SSO completion without saved authorization shows an error instead of silently blocking the wizard', async t => {
  const {w,add,submit} = await harness(t);
  await add('Fictional wiki SSO');
  w.document.querySelector('[name="base_url"]').value = 'https://wiki.example.test';
  w.document.querySelector('[name="auth_type"]').value = 'sso';
  await submit();
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'ready'}}));
  w.eval('renderPluginSourceWizard()');
  w.document.querySelector('[data-plugin-action="plugin-auth"]').click();
  const flowId = w.testFlowId();
  w.dispatchEvent(new w.MessageEvent('message',{source:w,origin:w.location.origin,
    data:{channel:'improver-plugin-auth-v1',from:'desktop',transport:'desktop',action:'complete',flowId}}));
  await settle();
  assert.equal(w.document.getElementById('pluginSourceWizardNext').disabled, true);
  const error = w.document.getElementById('pluginSourceWizardError');
  assert.equal(error.hidden, false);
  assert.match(error.textContent, /данные авторизации не сохранились/);
});


test('direct connections skip adapter selection and remain full source wizards', async t => {
 const {w,items,calls,add} = await harness(t);
 items[0].source_capabilities[0].direct_connection = true;
 const el = id => w.document.getElementById(id);
 assert.equal(el('addAdapter'),null);
 await add('Synthetic direct source');
 assert.equal(el('pluginSourceAdapter'),null);
 const created=calls.find(([url])=>url.endsWith('/plugins/example_wiki/sources'));
 assert.equal(Object.hasOwn(JSON.parse(created[1].body),'adapter_id'),false);
 assert.equal(el('pluginSourceWizardDialog').open,true);
 assert.ok(w.document.querySelector('#pluginSourceWizardFields [name="base_url"]'));
});

test('MTS chats are tracked by project selection and can be disabled', async t => {
 const {w,items,saved,add,submit} = await harness(t);
 await add('Synthetic chats');
 const plugin=items.find(p=>p.id==='src_1');
 plugin.package_id='mts_link_meetings';
 plugin.settings_fields=[{id:'monitor_personal_chats',label:'Отслеживать личные чаты',options:[{value:'yes',label:'Да'},{value:'no',label:'Нет'}]},{id:'chat_projects',label:'Чаты и пространства',multiline:true}];
 plugin.configuration_steps=[{id:'chats',label:'Чаты и каналы',fields:['monitor_personal_chats','chat_projects']}];
 const original=w.fetch;
 const chat='11111111-1111-4111-8111-111111111111', project='22222222-2222-4222-8222-222222222222';
 w.fetch=async(url,options)=>{
  if(url.endsWith('/tags')) return {ok:true,json:async()=>[{id:project,name:'Sample project',path:'Parent / Sample project'}]};
  if(url.includes('/channel-catalog')) return {ok:true,json:async()=>({items:[{id:chat,name:'Sample chat',kind:'channel'},{id:'33333333-3333-4333-8333-333333333333',name:'Personal dialog',kind:'personal'}]})};
  return original(url,options);
 };
 await w.openPluginSourceWizard('src_1'); await settle();
 assert.equal(w.document.querySelector('[data-plugin-chat-projects] input[type="checkbox"]'),null);
 assert.equal(w.document.querySelectorAll('select[data-chat-id]').length,1);
 const personal=w.document.querySelector('[name=monitor_personal_chats]');
 assert.equal(personal.type,'checkbox'); assert.equal(personal.checked,true); personal.checked=false;
 let select=w.document.querySelector('select[data-chat-id]');
 assert.equal(select.options[0].textContent,'Не отслеживать');
 assert.equal(select.value,'');
 select.value=project;
 await submit();
 assert.deepEqual(JSON.parse(saved.src_1.chat_projects),{[chat]:project});
 assert.equal(saved.src_1.monitor_personal_chats,'no');
 await w.openPluginSourceWizard('src_1'); await settle();
 select=w.document.querySelector('select[data-chat-id]');
 assert.equal(select.value,project);
 select.value='root';
 await submit();
 assert.deepEqual(JSON.parse(saved.src_1.chat_projects),{[chat]:'root'});
 await w.openPluginSourceWizard('src_1'); await settle();
 select=w.document.querySelector('select[data-chat-id]');
 assert.equal(select.value,'root');
 assert.equal(select.selectedOptions[0].textContent,'Общее пространство');
 select.value='';
 await submit();
 assert.deepEqual(JSON.parse(saved.src_1.chat_projects),{});
});

test('GitLab groups and repositories save project dropdowns and common space', async t => {
 const {w,items,saved,add,submit}=await harness(t);
 await add('Synthetic GitLab');
 const plugin=items.find(p=>p.id==='src_1');
 plugin.package_id='gitlab_resources';
 plugin.settings_fields=['group_ids','project_ids'].map(id=>({id,label:id,table:true,catalog_handler:'catalog.mjs',project_mapping:true}));
 plugin.configuration_steps=[{id:'selection',label:'Selection',fields:['group_ids','project_ids']}];
 plugin.settings_values={group_ids:'["17"]'};
 const project='22222222-2222-4222-8222-222222222222',original=w.fetch;
 w.fetch=async(url,options)=>{
  if(url.endsWith('/tags'))return {ok:true,json:async()=>[{id:project,name:'Sample project'}]};
  if(url.endsWith('/catalog'))return {ok:true,json:async()=>({items:[{id:url.includes('group_ids')?'17':'42',name:'Sample GitLab entry'}]})};
  return original(url,options);
 };
 await w.openPluginSourceWizard('src_1');await settle();await settle();
 assert.equal(w.document.querySelector('[data-plugin-setting-catalog] input[type=checkbox]'),null);
 let group=w.document.querySelector('select[data-external-id="17"]');
 assert.equal(group.value,'root');assert.equal(group.selectedOptions[0].textContent,'Общее пространство');
 group.value=project;
 w.document.querySelector('select[data-external-id="42"]').value='root';
 await submit();
 assert.deepEqual(JSON.parse(saved.src_1.group_ids),{'17':project});
 assert.deepEqual(JSON.parse(saved.src_1.project_ids),{'42':'root'});
 await w.openPluginSourceWizard('src_1');await settle();await settle();
 assert.equal(w.document.querySelector('select[data-external-id="17"]').value,project);
 w.document.querySelector('select[data-external-id="17"]').value='';
 await submit();
 assert.deepEqual(JSON.parse(saved.src_1.group_ids),{});
});

test('MTS source summary resolves chat and project names without exposing mapping JSON', async t => {
 const {w,items,add}=await harness(t);
 await add('Synthetic chats');
 const chat='11111111-1111-4111-8111-111111111111',other='33333333-3333-4333-8333-333333333333',project='22222222-2222-4222-8222-222222222222';
 Object.assign(items[1],{package_id:'mts_link_meetings',settings_fields:[{id:'chat_projects',label:'Чаты и пространства',multiline:true}],settings_values:{chat_projects:JSON.stringify({[chat]:'root',[other]:project})}});
 const original=w.fetch;
 w.fetch=async(url,options)=>{
  if(url.endsWith('/channel-catalog'))return {ok:true,json:async()=>({items:[{id:chat,name:'Sample <chat>'},{id:other,name:'Sample group'}]})};
  if(url.endsWith('/tags'))return {ok:true,json:async()=>[{id:project,name:'Sample project',path:'Parent / Sample project'}]};
  return original(url,options);
 };
 await w.eval('loadSources()');await settle();
 await w.eval('loadTags()');
 const table=w.document.querySelector('#sourceList .plugin-status-summary table');
 assert.deepEqual([...table.querySelectorAll('th')].map(e=>e.textContent),['Чат','Пространство']);
 assert.deepEqual([...table.querySelectorAll('tbody tr')].map(row=>[...row.cells].map(e=>e.textContent)),[['Sample <chat>','Общее пространство'],['Sample group','Parent / Sample project']]);
 assert.equal(table.querySelector('chat'),null);
 const text=w.document.getElementById('sourceList').textContent;
 for(const raw of [chat,other,project,'"root"'])assert.equal(text.includes(raw),false);
 assert.equal(w.document.querySelectorAll('#sourceList [data-plugin-action="configure"]').length,1);
 w.fetch=async(url,options)=>{
  if(url.endsWith('/channel-catalog'))return {ok:false,status:503,json:async()=>({detail:'Catalog unavailable'})};
  if(url.endsWith('/tags'))return {ok:true,json:async()=>[]};
  return original(url,options);
 };
 items[1].settings_values.chat_projects=JSON.stringify({'44444444-4444-4444-8444-444444444444':project});
 await w.eval('loadTags()');
 await w.eval('loadSources()');await settle();
 const fallback=w.document.querySelector('#sourceList .plugin-status-summary').textContent;
 assert.match(fallback,/Название чата недоступно/);
 assert.match(fallback,/Пространство недоступно/);
 for(const raw of [chat,other,project,'"root"'])assert.equal(fallback.includes(raw),false);
});

test('GitLab source cards show repository and group project mappings without setup prompt', async t => {
 const {w,items,add}=await harness(t);
 await add('Synthetic GitLab mapping');
 const project='22222222-2222-4222-8222-222222222222';
 const plugin=items.find(item=>item.id==='src_1');
 Object.assign(plugin,{package_id:'gitlab_resources',enabled:false,configuration_complete:false,
  settings_fields:[{id:'project_ids',label:'Проекты'},{id:'group_ids',label:'Группы'}].map(field=>({...field,table:true,catalog_handler:'catalog.mjs',project_mapping:true})),
  settings_values:{project_ids:JSON.stringify({'41':project,'42':'root'}),group_ids:JSON.stringify({'17':project})}});
 const original=w.fetch;
 w.fetch=async(url,options)=>{
  if(url.endsWith('/tags'))return {ok:true,json:async()=>[{id:project,name:'Example project',path:'Portfolio / Example project'}]};
  if(url.endsWith('/catalog'))return {ok:true,json:async()=>({items:url.includes('group_ids')?[{id:'17',name:'Example group'}]:[{id:'41',name:'Example <repository>'},{id:'42',name:'Other repository'}]})};
  return original(url,options);
 };
 await w.eval('loadTags()');await w.eval('loadSources()');await settle();
 const tables=()=>[...w.document.querySelectorAll('#sourceList .plugin-status-summary table')];
 const cells=table=>[...table.querySelectorAll('tbody tr')].map(row=>[...row.cells].map(cell=>cell.textContent));
 assert.deepEqual([...tables()[0].querySelectorAll('th')].map(cell=>cell.textContent),['Репозиторий','Пространство приложения']);
 assert.deepEqual([...tables()[1].querySelectorAll('th')].map(cell=>cell.textContent),['Группа','Пространство приложения']);
 assert.deepEqual(cells(tables()[0]),[['Example <repository>','Portfolio / Example project'],['Other repository','Общее пространство']]);
 assert.deepEqual(cells(tables()[1]),[['Example group','Portfolio / Example project']]);
 assert.equal(tables()[0].querySelector('repository'),null);
 assert.doesNotMatch(w.document.getElementById('sourceList').textContent,/Укажите настройки источника/);
 plugin.settings_values={project_ids:'{}',group_ids:'["17"]'};
 await w.eval('loadSources()');await settle();
 assert.deepEqual(cells(tables()[0]),[['Список пуст']]);
 assert.deepEqual(cells(tables()[1]),[['Example group','Общее пространство']]);
 const baseFetch=w.fetch;
 w.fetch=async(url,options)=>{
  const response=await baseFetch(url,options);
  if(!url.endsWith('/sources'))return response;
  const sources=await response.json();sources.find(source=>source.id===plugin.source_id).tags=[{id:project,path:'Portfolio / Example project'}];
  return {ok:true,json:async()=>sources};
 };
 await w.eval('loadSources()');await settle();
 assert.deepEqual(cells(tables()[1]),[['Example group','Portfolio / Example project']]);
});

test('Confluence page lookup saves a numeric ID without loading spaces or validating hidden selections',async t=>{
 const {w,items,saved,add,submit}=await harness(t);
 await add('Synthetic documentation');
 const plugin=items.find(p=>p.id==='src_1');
 Object.assign(plugin,{package_id:'confluence_resources',settings_fields:[
  {id:'scope_type',label:'Область',options:[{value:'page',label:'Страница'},{value:'space',label:'Раздел'}]},
  {id:'space_keys',label:'Разделы',table:true,required:true,catalog_handler:'catalog.mjs',catalog_search:true,when:{field:'scope_type',equals:'space'}},
  {id:'root_page_id',label:'Корневая страница',required:true,catalog_handler:'catalog.mjs',catalog_search:true,catalog_placeholder:'Название, ID или URL страницы',when:{field:'scope_type',equals:'page'}}
 ],configuration_steps:[{id:'scope',label:'Область',fields:['scope_type','space_keys','root_page_id']}],settings_values:{scope_type:'page',space_keys:'[]'}});
 const original=w.fetch,queries=[];
 w.fetch=async(url,options)=>{
  if(url.endsWith('/catalog')) {queries.push(JSON.parse(options.body));return {ok:true,json:async()=>({items:[{id:'12345',name:'Synthetic page'}]})};}
  return original(url,options);
 };
 await w.openPluginSourceWizard('src_1');await settle();
 assert.equal(queries.length,0);
 const input=w.document.querySelector('[data-plugin-remote-search="root_page_id"]');
 input.value='https://wiki.example.test/wiki/pages/viewpage.action?pageId=12345';
 input.dispatchEvent(new w.Event('input',{bubbles:true}));
 w.document.querySelector('[data-plugin-catalog-refresh="root_page_id"]').click();await settle();await settle();
 assert.deepEqual(queries,[{query:input.value}]);
 assert.equal(w.document.querySelector('[name="root_page_id"]').value,'12345');
 await submit();
 assert.equal(saved.src_1.root_page_id,'12345');assert.equal(saved.src_1.scope_type,'page');assert.equal(saved.src_1.space_keys,undefined);
});

test('Confluence title search requires selection among results and keeps lookup errors visible',async t=>{
 const {w,items,saved,add,submit}=await harness(t);await add('Synthetic page search');
 Object.assign(items.find(p=>p.id==='src_1'),{package_id:'confluence_resources',settings_fields:[{id:'root_page_id',label:'Корневая страница',required:true,catalog_search:true,catalog_handler:'catalog.mjs'}],configuration_steps:[{id:'scope',label:'Область',fields:['root_page_id']}],settings_values:{}});
 const original=w.fetch;let fail=false;
 w.fetch=async(url,options)=>url.endsWith('/catalog')?{ok:!fail,status:503,json:async()=>fail?{detail:'Confluence timeout'}:{items:[{id:'12345',name:'Synthetic first'},{id:'12346',name:'Synthetic second'}]}}:original(url,options);
 await w.openPluginSourceWizard('src_1');await settle();
 const search=()=>w.document.querySelector('[data-plugin-remote-search]');
 search().value='Synthetic';search().dispatchEvent(new w.Event('input',{bubbles:true}));
 w.document.querySelector('[data-plugin-catalog-refresh]').click();await settle();await settle();
 assert.equal(w.document.querySelector('[name="root_page_id"]').value,'');
 w.document.querySelector('[data-plugin-catalog-select][data-value="12346"]').click();await submit();
 assert.equal(saved.src_1.root_page_id,'12346');
 await w.openPluginSourceWizard('src_1');await settle();fail=true;
 search().value='Another';search().dispatchEvent(new w.Event('input',{bubbles:true}));
 w.document.querySelector('[data-plugin-catalog-refresh]').click();await settle();await settle();
 assert.match(w.document.getElementById('pluginSourceWizardFields').textContent,/Confluence timeout/);
 assert.equal(w.document.querySelector('[name="root_page_id"]').value,'');
});

test('process plugin cards expose removal without package activation controls',async t=>{
 const {w,items}=await harness(t);
 items.push({id:'mr_review_workflow',package_id:'mr_review_workflow',kind:'workflow',label:'Synthetic process package',package_version:'1.0.2',enabled:true});
 await w.eval('loadPlugins()');await settle();
 const card=w.document.querySelector('[data-plugin-id="mr_review_workflow"]');
 assert.ok(card.querySelector('[data-plugin-action="delete"]'));
 assert.equal(card.querySelector('[data-plugin-action="disable"], [data-plugin-action="enable"]'),null);
});

test('Confluence wizard tracks multiple pages and spaces in a project mapping table without loading a full catalog',async t=>{
 const {w,items,saved,calls,add,submit}=await harness(t);
 await add('Synthetic tracked wiki');
 const plugin=items[1],project='11111111-1111-4111-8111-111111111111';
 plugin.package_id='confluence_resources';
 plugin.settings_fields=[{id:'tracking_scopes',label:'Страницы и разделы',multiline:true,catalog_handler:'catalog.mjs',catalog_search:true}];
 plugin.configuration_steps=[{id:'tracking',label:'Области',fields:['tracking_scopes']}];
 plugin.settings_values={tracking_scopes:'[]'};
 const original=w.fetch,lookups=[];
 w.fetch=async(url,options={})=>{
  if(url.endsWith('/tags'))return {ok:true,json:async()=>[{id:project,name:'Synthetic project'}]};
  if(url.endsWith('/tracking_scopes/catalog')){
   const body=JSON.parse(options.body);lookups.push(body);
   return {ok:true,json:async()=>({items:body.scope_type==='space'?[{id:'TEAM',name:'Synthetic section'}]:body.query==='ambiguous'?[{id:'7',name:'Synthetic first page'},{id:'8',name:'Synthetic second page'}]:[{id:'42',name:'Synthetic root page'}]})};
  }
  return original(url,options);
 };
 await w.openPluginSourceWizard('src_1');
 assert.equal(lookups.length,0);
 const click=selector=>w.document.querySelector(selector).click();
 click('[data-scope-add]');click('[data-scope-add]');
 w.document.querySelector('[data-scope-query="0"]').value='https://wiki.example.test/pages/viewpage.action?pageId=42';
 click('[data-scope-find="0"]');await settle();
 const type=w.document.querySelector('[data-scope-type="1"]');type.value='space';type.dispatchEvent(new w.Event('change',{bubbles:true}));
 w.document.querySelector('[data-scope-query="1"]').value='TEAM';click('[data-scope-find="1"]');await settle();
 w.document.querySelector('[data-scope-project="0"]').value=project;
 click('[data-scope-add]');
 w.document.querySelector('[data-scope-query="2"]').value='ambiguous';click('[data-scope-find="2"]');await settle();
 assert.equal(w.document.querySelectorAll('[data-scope-choose="2"]').length,2);
 click('[data-scope-choose="2"][data-value="8"]');click('[data-scope-remove="2"]');
 await submit();
 const rows=JSON.parse(saved.src_1.tracking_scopes);
 assert.deepEqual(rows,[{type:'page',id:'42',name:'Synthetic root page',project_id:project},{type:'space',id:'TEAM',name:'Synthetic section',project_id:'root'}]);
 assert.equal(lookups.length,3);
 assert.equal(calls.some(([url])=>url.endsWith('/adapters')),false);
 assert.equal(w.document.querySelector('[data-plugin-action="projects"]'),null);
});

test('Confluence table has no fifty row limit and unresolved lookups cannot be saved',async t=>{
 const {w,items,saved,add,submit}=await harness(t);
 await add('Synthetic large wiki');const plugin=items[1];
 plugin.package_id='confluence_resources';plugin.settings_fields=[{id:'tracking_scopes',label:'Tracked pages',multiline:true,catalog_handler:'catalog.mjs',catalog_search:true}];
 plugin.configuration_steps=[{id:'tracking',label:'Tracking',fields:['tracking_scopes']}];
 plugin.settings_values={tracking_scopes:JSON.stringify(Array.from({length:51},(_,i)=>({type:'page',id:String(i+1),name:'Synthetic page '+i,project_id:'root'})))};
 await w.openPluginSourceWizard('src_1');
 w.document.querySelector('[data-scope-add]').click();
 assert.equal(w.document.querySelectorAll('[data-scope-type]').length,52);
 await submit();
 assert.match(w.document.getElementById('pluginSourceWizardError').textContent,/Найдите и выберите/);
 assert.equal(saved.src_1.tracking_scopes,undefined);
 w.document.querySelector('[data-scope-remove="51"]').click();await submit();
 assert.equal(JSON.parse(saved.src_1.tracking_scopes).length,51);
});


test('Confluence data scopes default to the connection project without changing explicit assignments',async t=>{
 const {w,items,sources,add}=await harness(t);await add('Synthetic shared wiki');
 const plugin=items[1],project='11111111-1111-4111-8111-111111111111';plugin.package_id='confluence_resources';
 plugin.settings_fields=[{id:'tracking_scopes',label:'Страницы и разделы',multiline:true,catalog_handler:'catalog.mjs',catalog_search:true}];
 plugin.configuration_steps=[{id:'tracking',label:'Области',fields:['tracking_scopes']}];
 plugin.settings_values={tracking_scopes:JSON.stringify([{type:'space',id:'COMMON',name:'Common section',project_id:'root'}])};
 const original=w.fetch;w.fetch=async(url,options)=>url.endsWith('/tags')?{ok:true,json:async()=>[{id:project,name:'Synthetic project'}]}:original(url,options);
 await w.openPluginSourceWizard('src_1',{defaultProject:project});
 w.document.querySelector('[data-scope-add]').click();
 assert.equal(w.document.querySelector('[data-scope-project="0"]').value,'root');
 assert.equal(w.document.querySelector('[data-scope-project="1"]').value,project);
 assert.equal(w.document.querySelector('[data-scope-type="1"]').value,'page');
 sources[0].tags=[{id:project,name:'Synthetic project'}];
 await w.openPluginSourceWizard('src_1');w.document.querySelector('[data-scope-add]').click();
 assert.equal(w.document.querySelector('[data-scope-project="0"]').value,'root');
 assert.equal(w.document.querySelector('[data-scope-project="1"]').value,project);
});
