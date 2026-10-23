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
  let state = { managed: true, ready: true, state: 'ready', model: 'Sample embedding', revision: '1',
    settings:{source:'builtin'},selected_model:'embeddinggemma-2-bf16',loaded_model:'embeddinggemma-2-bf16',
    models:[{id:'embeddinggemma-2-bf16',label:'EmbeddingGemma 2 · BF16',bytes:100,installed:true}] };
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

test('embedding variants show download states and activation selects the search model', async t => {
  const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});
  t.after(()=>dom.window.close());const w=dom.window;
  let state={managed:true,state:'missing',ready:false,model:'google/embeddinggemma-2',settings:{source:'builtin'},
    selected_model:'embeddinggemma-2-bf16',loaded_model:null,models:[
      {id:'embeddinggemma-2-bf16',label:'EmbeddingGemma 2 · BF16',bytes:557950176,installed:false},
      {id:'embeddinggemma-2-q8-0',label:'EmbeddingGemma 2 · Q8_0',bytes:309855456,installed:true}]};
  const actions=[];
  w.fetch=async(url,opts={})=>{
    if(url.includes('/models/')&&opts.method==='POST'){
      actions.push(url);
      if(url.endsWith('/download'))state.models[0].installed=true;
      if(url.endsWith('/activate'))state={...state,state:'ready',ready:true,selected_model:'embeddinggemma-2-q8-0',loaded_model:'embeddinggemma-2-q8-0'};
      if(url.endsWith('/deactivate'))state={...state,state:'disabled',ready:false,loaded_model:null};
    }
    return {ok:true,json:async()=>url.includes('/rag/embedding')?state:{}};
  };
  w.eval(fs.readFileSync(path.join(root,'assets/rag-settings.js'),'utf8'));await settle();
  const $=selector=>w.document.querySelector(selector);
  assert.equal($('#embeddingModelsList article:first-child').dataset.state,'missing');
  assert.equal($('#embeddingModelsList article:last-child').dataset.state,'installed');
  $('#embeddingModelsList [data-embedding-action="download"]').click();await settle();
  assert.equal($('#embeddingModelsList article:first-child').dataset.state,'installed');
  $('#embeddingModelsList article:last-child [data-embedding-action="activate"]').click();await settle();
  assert.equal($('#embeddingModelsList article:last-child').dataset.state,'active');
  assert.match($('#embeddingModelsList article:last-child').textContent,/По умолчанию/);
  $('#embeddingModelsList article:last-child [data-embedding-action="deactivate"]').click();await settle();
  assert.equal($('#embeddingModelsList article:last-child').dataset.state,'installed');
  assert.ok($('#embeddingModelsList article:last-child [data-embedding-action="delete"]'));
  assert.equal(actions.length,3);
});

test('missing selected embedding model shows a configuration error until installed', async t => {
  const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});
  t.after(()=>dom.window.close());const w=dom.window;
  let state={managed:true,state:'missing',ready:false,settings:{source:'builtin'},
    configuration_error:'embedding_model_missing',configuration_message:'Ошибка настройки: скачайте выбранную модель EmbeddingGemma 2 в «Локальных моделях» или выберите внешний источник эмбеддингов.',
    selected_model:'embeddinggemma-2-bf16',models:[{id:'embeddinggemma-2-bf16',label:'EmbeddingGemma 2 · BF16',bytes:10,installed:false}]};
  w.fetch=async url=>({ok:true,json:async()=>url.includes('/rag/embedding')?state:{}});
  w.eval(fs.readFileSync(path.join(root,'assets/rag-settings.js'),'utf8'));await settle();
  const $=id=>w.document.getElementById(id);
  assert.match($('rag-embedding-error').textContent,/Ошибка настройки.*скачайте/);
  assert.equal($('rag-embedding-source-status').getAttribute('role'),'alert');
  assert.match($('rag-embedding-source-status').textContent,/Ошибка настройки/);
  assert.ok(w.document.querySelector('[data-embedding-action="download"]'));
  state={...state,state:'idle',configuration_error:undefined,configuration_message:undefined,models:[{...state.models[0],installed:true}]};
  w.document.querySelector('[data-panel="analysisConfig"]').click();await settle();
  assert.equal($('rag-embedding-error').textContent,'');
  assert.equal($('rag-embedding-source-status').getAttribute('role'),'status');
  state={...state,state:'missing',settings:{source:'external'}};
  w.document.querySelector('[data-panel="analysisConfig"]').click();await settle();
  assert.equal($('rag-embedding-error').textContent,'');
});
