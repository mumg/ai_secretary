const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../public');
const tick = () => new Promise(resolve => setTimeout(resolve, 20));
async function waitFor(predicate) {
  for (let i = 0; i < 100; i++) { if (predicate()) return; await tick(); }
  throw Error('UI update timed out');
}

test('LLM dropdown discovers automatically, saves selection and ignores stale connection responses', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), {url:'http://localhost/admin',runScripts:'outside-only'});
  t.after(() => dom.window.close());
  const w = dom.window;
  w.structuredClone = structuredClone;
  const el = id => w.document.getElementById(id);
  let state = {settings:{
    llm:{provider:'openai',base_url:'https://llm.example.test/v1',model:'saved',context_length:32768,temperature:0.1,auto_create_confidence:0.85,possible_completion_confidence:0.8,request_timeout_seconds:60},
    identity:{},server:{timezone:'UTC'},calendar:{},communication_sources:{},worker:{},notifications:{},document_parser:{}
  },llm_api_key_configured:true};
  const requests = [], writes = [];
  let mode = 'normal', release;
  w.fetch = async (url, options = {}) => {
    if (url.endsWith('/llm/models')) {
      assert.equal(options.method, 'POST');
      assert.equal(options.cache, 'no-store');
      requests.push(JSON.parse(options.body));
      if (mode === 'pending') return new Promise(resolve => { release = resolve; });
      if (mode === 'error') return {ok:false,json:async()=>({detail:'API HTTP 401'})};
      return {ok:true,json:async()=>({models:mode === 'empty' ? [] : ['saved','other']})};
    }
    if (url.endsWith('/settings')) {
      if (options.method === 'PUT') { const body = JSON.parse(options.body); writes.push(body); state = {...state,settings:body.settings}; }
      return {ok:true,json:async()=>structuredClone(state)};
    }
    return {ok:true,json:async()=>url.endsWith('/status') ? {} : []};
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/admin.js'), 'utf8'));
  await waitFor(() => el('llmModel').options.length === 3);
  assert.equal(el('contextLength'),null);
  assert.equal(el('llmModel').tagName,'SELECT');
  assert.equal(el('llmModel').value,'saved');
  assert.deepEqual(requests[0],{provider:'openai',base_url:'https://llm.example.test/v1',api_key:'',clear_api_key:false});
  el('llmModel').value='other';
  await w.saveSettings();
  assert.equal(writes[0].settings.llm.model,'other');
  assert.equal(writes[0].settings.llm.context_length,32768);
  await waitFor(() => el('llmModel').options.length === 3);
  mode='pending';
  el('llmUrl').value='https://slow.example.test/v1';
  el('llmUrl').dispatchEvent(new w.Event('input'));
  await waitFor(() => release);
  mode='normal';
  el('llmUrl').value='https://new.example.test/v1';
  el('llmApiKey').value='draft-test-key';
  el('llmApiKey').dispatchEvent(new w.Event('input'));
  await waitFor(() => requests.at(-1).base_url === 'https://new.example.test/v1');
  assert.equal(requests.at(-1).api_key,'draft-test-key');
  release({ok:true,json:async()=>({models:['stale']})});
  await tick();
  assert.equal(el('llmModel').querySelector('option[value="stale"]'),null);
  assert.equal(el('llmModel').value,'other');
  mode='error';
  el('refreshLlmModels').click();
  await waitFor(() => el('llmModelsStatus').textContent.includes('401'));
  assert.equal(el('llmModel').value,'other');
  el('llmManualModel').click();
  assert.equal(el('llmCustomModelField').hidden,false);
  el('llmCustomModel').value='custom-model';
  await w.saveSettings();
  assert.equal(writes.at(-1).settings.llm.model,'custom-model');
  mode='empty';
  el('refreshLlmModels').click();
  await waitFor(() => el('llmModelsStatus').textContent.includes('не вернул'));
  assert.equal(el('llmModel').value,'custom-model');
  const before = requests.length;
  el('llmUrl').value='not a URL';
  el('llmUrl').dispatchEvent(new w.Event('input'));
  await waitFor(() => el('llmModelsStatus').textContent.includes('Укажите URL'));
  assert.equal(requests.length,before);
  mode='normal';
  el('llmUrl').value='http://localhost:11434';
  el('llmProvider').value='lmstudio';
  el('llmProvider').dispatchEvent(new w.Event('change'));
  await waitFor(() => requests.at(-1).provider === 'lmstudio');
  assert.equal(el('llmUrl').value,'http://localhost:1234/v1');
  assert.equal(el('lmstudioUrlHint').hidden,false);
  assert.equal(el('openaiKeySettings').hidden,false);
  assert.equal(requests.at(-1).api_key,'');
  el('llmManualModel').click();
  el('llmCustomModel').value='sample/alternative-instruct';
  el('llmApiKey').value='local-test-key';
  await w.saveSettings();
  assert.equal(writes.at(-1).settings.llm.provider,'lmstudio');
  assert.equal(writes.at(-1).settings.llm.model,'sample/alternative-instruct');
  assert.equal(writes.at(-1).llm_api_key,'local-test-key');
  el('llmProvider').value='openai_compatible';
  el('llmProvider').dispatchEvent(new w.Event('change'));
  assert.equal(el('compatibleUrlHint').hidden,false);
  assert.equal(el('lmstudioUrlHint').hidden,true);
  assert.equal(w.localStorage.length,0);
});
