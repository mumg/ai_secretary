'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { JSDOM } = require('jsdom');
const root = path.resolve(__dirname, '../public');
const settle = () => new Promise(r => setTimeout(r, 20));
test('local Qwen downloads explicitly, activates into connections and can become default', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});
  t.after(()=>dom.window.close());const w=dom.window;
  let state={managed:true,loaded_model:null,models:[{id:'qwen3-4b-q4-k-m',label:'Qwen3 4B',bytes:2497280256,license:'Apache 2.0',installed:false}]};
  const requests=[],connections=[];
  w.SecretaryLLMRouting={reload:async()=>{}};
  w.fetch=async(url,opts={})=>{
    requests.push({url,...opts});
    if(url.endsWith('/download'))state={...state,models:state.models.map(m=>({...m,installed:true}))};
    if(url.endsWith('/activate')){state={...state,loaded_model:state.models[0].id};if(!connections.length)connections.push({id:'synthetic',provider:'llama_cpp',model:state.models[0].id,enabled:true});}
    if(url.endsWith('/synthetic/default')){connections[0].is_selected_default=true;return {ok:true,json:async()=>({settings:{llm:{provider:'llama_cpp',base_url:'http://127.0.0.1',model:state.models[0].id}}})};}
    if(url.endsWith('/deactivate'))state={...state,loaded_model:null};
    return {ok:true,json:async()=>url.endsWith('/connections')?{items:connections}:state};
  };
  w.eval(fs.readFileSync(path.join(root,'assets/local-models.js'),'utf8'));await settle();
  const $=s=>w.document.querySelector(s);
  assert.equal($('#localModels').hidden,false);
  assert.equal($('#rag-embedding').closest('#localModels'), $('#localModels'));
  assert.equal(requests.filter(r=>r.method==='POST').length,0);
  assert.equal($('#localOllama'),null);
  assert.equal(w.document.querySelector('option[value="local"]'),null);
  assert.equal($('#localModelsList article').dataset.state,'missing');
  $('[data-action="download"]').click();await settle();
  assert.equal(requests.filter(r=>r.url.endsWith('/download')).length,1);
  assert.equal($('#localModelsList article').dataset.state,'installed');
  $('[data-action="activate"]').click();await settle();
  assert.equal($('#localModelsList article').dataset.state,'active');
  assert.match($('#localModelsList').textContent,/Подключена/);
  $('[data-action="default"]').click();await settle();
  assert.equal(requests.filter(r=>r.url.endsWith('/synthetic/default')&&r.method==='POST').length,1);
  assert.match($('#localModelsList').textContent,/По умолчанию/);
  $('[data-action="deactivate"]').click();await settle();
  assert.equal($('#localModelsList article').dataset.state,'installed');
  assert.ok($('[data-action="delete"]'));
});
test('download progress and GPU placement display safely', async t => {
  const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});t.after(()=>dom.window.close());const w=dom.window;
  w.fetch=async()=>({ok:true,json:async()=>({managed:true,acceleration:{backend:'metal',gpu_layers:37,total_layers:37},models:[{id:'sample',label:'<img src=x onerror=alert(1)>',bytes:100,downloaded:42,state:'downloading',license:'Apache 2.0'}]})});
  w.eval(fs.readFileSync(path.join(root,'assets/local-models.js'),'utf8'));await settle();
  assert.match(w.document.getElementById('localModelsStatus').textContent,/METAL.*37\/37/);
  assert.match(w.document.getElementById('localModelsList').textContent,/42%/);
  assert.equal(w.document.querySelector('#localModelsList img'),null);
  assert.ok(w.document.querySelector('[data-action="cancel"]'));
});

test('local model settings show service-wide GPU status instead of one model placement', async t => {
  const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});
  t.after(()=>dom.window.close());const w=dom.window;
  w.fetch=async()=>({ok:true,json:async()=>({managed:true,models:[],acceleration:{backend:'metal',gpu_layers:9,total_layers:9},
    runtime_acceleration:{state:'cpu_fallback',running_engines:2,gpu_engines:1,cpu_fallback_engines:1}})});
  w.eval(fs.readFileSync(path.join(root,'assets/local-models.js'),'utf8'));await settle();
  const text=w.document.getElementById('localModelsStatus').textContent;
  assert.match(text,/llama\.cpp.*Используется CPU/);assert.match(text,/Движков на GPU: 1 из 2/);
  assert.doesNotMatch(text,/METAL/);
});

test('first-run model setup refreshes installation progress outside an active settings tab', async t => {
  const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});t.after(()=>dom.window.close());const w=dom.window;
  w.document.body.classList.add('setup-model');let poll,requests=0;
  w.setInterval=fn=>{poll=fn;return 1;};
  w.fetch=async()=>{requests++;return {ok:true,json:async()=>({managed:true,models:[]})};};
  w.eval(fs.readFileSync(path.join(root,'assets/local-models.js'),'utf8'));await settle();
  assert.equal(w.document.getElementById('analysisConfig').classList.contains('active'),false);
  poll();await settle();assert.equal(requests,4);
});
