'use strict';
const {test}=require('node:test');const assert=require('node:assert/strict');const fs=require('node:fs');const path=require('node:path');const {JSDOM}=require('jsdom');
const publicRoot=path.resolve(__dirname,'../public'),settle=()=>new Promise(r=>setTimeout(r,25));
test('NPU settings require an explicit check, download and connection; never select a default automatically',async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(publicRoot,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});t.after(()=>dom.window.close());const w=dom.window,requests=[];
 let state={managed:true,state:'unchecked',models:[],compatible:false},reloads=0;w.SecretaryLLMRouting={reload:async()=>{reloads++;}};
 w.fetch=async(url,options={})=>{requests.push({url,...options});if(options.method==='POST'){
  if(url.endsWith('/check'))state={...state,state:'ready',compatible:true,models:[{id:'qwen3-it:4b',label:'Qwen · NPU',installed:false,bytes:10}]};
  if(url.endsWith('/download'))state={...state,models:state.models.map(m=>({...m,installed:true}))};
  if(url.endsWith('/activate'))state={...state,models:state.models.map(m=>({...m,enabled:true}))};
 }return {ok:true,json:async()=>state};};
 w.eval(fs.readFileSync(path.join(publicRoot,'assets/ryzen-ai.js'),'utf8'));await settle();
 const $=id=>w.document.getElementById(id);assert.equal($('ryzenAI').hidden,false);assert.equal(requests.filter(r=>r.method==='POST').length,0);
 $('ryzenAICheck').click();await settle();assert.match($('ryzenAIStatus').textContent,/NPU готов/);
 $('ryzenAIModels').querySelector('button').click();await settle();assert.match($('ryzenAIModels').textContent,/Подключить/);
 $('ryzenAIModels').querySelector('button').click();await settle();assert.match($('ryzenAIModels').textContent,/Подключена/);assert.ok(reloads>0);
 assert.equal(requests.some(r=>r.url.endsWith('/default')),false);assert.ok(requests.some(r=>r.url.includes('/qwen3-it%3A4b/activate')));
});
