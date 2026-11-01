const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {JSDOM} = require('jsdom');
const root = path.resolve(__dirname,'../public');
const wait = async predicate => {for(let i=0;i<100;i++){if(predicate())return;await new Promise(r=>setTimeout(r,10));}throw Error('Routing UI timed out');};
function fixture(t,{selected=false,legacy=false}={}) {
  const dom = new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});
  t.after(()=>dom.window.close());const w=dom.window;w.structuredClone=structuredClone;
  const defaultSettings={context_length:16384,temperature:.1,request_timeout_seconds:300,max_parallel_requests:1,max_output_tokens:0};
  let connections=[{id:'external',label:'External',provider:'openai_compatible',base_url:'https://llm.example.test/v1',model:'large',enabled:true,api_key_configured:true,is_selected_default:selected,settings:{temperature:.5}}];
  if(legacy)connections[0]={...connections[0],id:'default',is_selected_default:true};
  const types=[{id:'message_analysis',label:'Анализ сообщения',owner:'system',default_settings:{},settings:{},connection_id:'default'},
    {id:'plugin:synthetic:review',label:'Synthetic review',owner:'synthetic',default_settings:{max_output_tokens:512},settings:{},connection_id:'default'}];
  const writes=[];let slow, mode='normal';
  w.fetch=async(url,options={})=>{
    const body=options.body?JSON.parse(options.body):null;
    if(url.endsWith('/connections')&&(!options.method||options.method==='GET')) return {ok:true,json:async()=>({items:connections,default_settings:defaultSettings})};
    if(url.endsWith('/analysis-types'))return {ok:true,json:async()=>({items:types})};
    if(url.endsWith('/models')){
      if(mode==='slow')return new Promise(resolve=>{slow=resolve;});
      return {ok:true,json:async()=>({models:mode==='empty'?[]:['large','other']})};
    }
    if(url.endsWith('/external/default')){
      writes.push({url,body});connections[0].is_selected_default=true;
      return {ok:true,json:async()=>({settings:{llm:{provider:'openai_compatible',base_url:'https://llm.example.test/v1',model:'large'}}})};
    }
    if(options.method==='DELETE')return {ok:false,status:409,json:async()=>({detail:'Модель назначена типу запроса'})};
    if(url.includes('/analysis-types/')){writes.push({url,body});if(mode==='route-error')return{ok:false,status:503,json:async()=>({detail:'Synthetic save failure'})};const item=types.find(t=>url.endsWith(encodeURIComponent(t.id)));Object.assign(item,body);return{ok:true,json:async()=>body};}
    if(url.endsWith('/test'))return{ok:true,json:async()=>({status:'ok'})};
    if(legacy&&url.endsWith('/connections/default')&&options.method==='PUT'){
      writes.push({url,body});connections=[{...body,id:'migrated',api_key_configured:true,is_selected_default:true}];
      return{ok:true,json:async()=>connections[0]};
    }
    writes.push({url,body});connections.push({...body,id:'new'});return{ok:true,json:async()=>({...body,id:'new'})};
  };
  w.eval(fs.readFileSync(path.join(root,'assets/llm-routing.js'),'utf8'));
  return {w,el:id=>w.document.getElementById(id),writes,types,setMode:v=>{mode=v;},getSlow:()=>slow};
}

test('model connections are independent sources; new connection can select an Ollama model',async t=>{
  const f=fixture(t),{w,el,writes}=f;
  await wait(()=>el('llmConnectionList').children.length===1);
  assert.doesNotMatch(el('llmConnectionList').textContent,/Локальная модель/);
  assert.equal(el('llmDefaultHint').hidden,false);
  el('llmConnectionAdd').click();assert.equal(el('llmConnectionForm').hidden,false);
  el('llmConnectionLabel').value='Synthetic second model';
  el('llmConnectionDiscover').click();await wait(()=>el('llmConnectionModels').options.length===3);
  el('llmConnectionModels').value='other';el('llmConnectionModels').dispatchEvent(new w.Event('change',{bubbles:true}));
  assert.equal(el('llmConnectionModel'),null);
  assert.equal(el('llmConnectionModels').tagName,'SELECT');
  el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
  await wait(()=>writes.length===1);
  assert.equal(writes[0].body.model,'other');assert.equal(writes[0].body.provider,'ollama');
  assert.deepEqual(writes[0].body.settings,{});await wait(()=>el('llmConnectionList').children.length===2);
});


test('upgraded legacy model is selected, editable and appears once in model selector',async t=>{
  const {w,el,writes}=fixture(t,{legacy:true});
  await wait(()=>el('llmConnectionList').children.length===1);
  assert.equal(el('llmDefaultHint').hidden,true);
  assert.ok(el('llmConnectionList').children[0].classList.contains('is-default'));
  const select=w.document.querySelector('[data-route-model="message_analysis"]');
  assert.equal(select.querySelectorAll('option[value="default"]').length,1);
  assert.match(select.selectedOptions[0].textContent,/large/);
  w.document.querySelector('[data-connection-edit="default"]').click();
  assert.equal(el('llmConnectionUrl').value,'https://llm.example.test/v1');
  assert.equal(el('llmConnectionModels').value,'large');
  assert.equal(el('llmConnectionKey').value,'');
  el('llmConnectionDiscover').click();await wait(()=>el('llmConnectionModels').options.length===3);
  el('llmConnectionModels').value='other';
  el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
  await wait(()=>writes.length===1);
  assert.ok(writes[0].url.endsWith('/connections/default'));
  assert.equal(writes[0].body.api_key,'');
  assert.equal(writes[0].body.clear_api_key,false);
  await wait(()=>w.document.querySelector('[data-connection-edit="migrated"]'));
  assert.equal(el('llmConnectionList').children.length,1);
  assert.ok(el('llmConnectionList').children[0].classList.contains('is-default'));
});


test('connected model can be selected as default from its card',async t=>{
  const {w,el,writes}=fixture(t);await wait(()=>el('llmConnectionList').children.length===1);
  const button=w.document.querySelector('[data-connection-default="external"]');
  assert.ok(button);
  button.click();
  await wait(()=>writes.some(item=>item.url.endsWith('/external/default')));
  await wait(()=>el('llmConnectionList').children[0].classList.contains('is-default'));
  assert.doesNotMatch(el('llmConnectionList').children[0].textContent,/По умолчанию/);
  assert.equal(el('llmConnectionList').children.length,1);
  assert.equal(el('llmDefaultHint').hidden,true);
  assert.equal(w.document.querySelector('[data-connection-default="external"]'),null);
  assert.equal(el('llmRoutingStatus').textContent,'Модель назначена по умолчанию');
});


test('failed source deletion preserves connection and shows reason',async t=>{
  const {w,el}=fixture(t);await wait(()=>el('llmConnectionList').children.length===1);
  w.document.querySelector('[data-connection-delete="external"]').click();
  await wait(()=>el('llmRoutingStatus').textContent.includes('назначена'));
  assert.equal(el('llmConnectionList').children.length,1);
});


test('empty discovery and connection changes prevent saving an unselected model',async t=>{
  const f=fixture(t),{w,el,writes}=f;
  await wait(()=>el('llmConnectionList').children.length===1);
  el('llmConnectionAdd').click();
  el('llmConnectionLabel').value='Synthetic connection';
  el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
  assert.equal(writes.length,0);
  f.setMode('empty');el('llmConnectionDiscover').click();
  await wait(()=>el('llmRoutingStatus').textContent.includes('не вернул'));
  assert.doesNotMatch(el('llmRoutingStatus').textContent,/вручную/);
  el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
  assert.equal(writes.length,0);
  f.setMode('normal');el('llmConnectionDiscover').click();
  await wait(()=>el('llmConnectionModels').options.length===3);
  el('llmConnectionModels').value='other';
  el('llmConnectionProvider').value='lmstudio';
  el('llmConnectionProvider').dispatchEvent(new w.Event('change',{bubbles:true}));
  assert.equal(el('llmConnectionModels').value,'');
  el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
  assert.equal(writes.length,0);
});

test('request types form a table with one model dropdown and immediate per-row saving',async t=>{
 const {w,el,writes,types}=fixture(t);await wait(()=>el('llmAnalysisTypeList').children.length===2);
 assert.equal(el('llmAnalysisTypeList').tagName,'TBODY');assert.equal(el('llmRouteForm'),null);assert.equal(el('llmCascadeForm'),null);
 const select=w.document.querySelector('[data-route-model="plugin:synthetic:review"]');
 assert.equal(select.value,'default');assert.equal(select.closest('tr').querySelectorAll('select').length,1);
 select.value='external';select.dispatchEvent(new w.Event('change',{bubbles:true}));
 assert.equal(select.disabled,true);assert.equal(w.document.querySelector('[data-route-model="message_analysis"]').disabled,false);
 await wait(()=>select.closest('td').querySelector('[data-route-status]').textContent==='Сохранено');
 assert.deepEqual(writes[0].body,{connection_id:'external',settings:{}});assert.equal(types[0].connection_id,'default');assert.equal(types[1].connection_id,'external');
 assert.equal(select.disabled,false);await w.SecretaryLLMRouting.reload();
 assert.equal(w.document.querySelector('[data-route-model="plugin:synthetic:review"]').value,'external');
});

test('table dropdown can restore default inheritance without another editor',async t=>{
 const {w,el,writes}=fixture(t,{selected:true});await wait(()=>el('llmAnalysisTypeList').children.length===2);
 const select=w.document.querySelector('[data-route-model="message_analysis"]');
 assert.equal(select.querySelectorAll('option[value="default"]').length,1);assert.match(select.selectedOptions[0].textContent,/External.*large/);
 select.value='external';select.dispatchEvent(new w.Event('change',{bubbles:true}));await wait(()=>!select.disabled);
 select.value='default';select.dispatchEvent(new w.Event('change',{bubbles:true}));await wait(()=>writes.length===2&&!select.disabled);
 assert.deepEqual(writes[1].body,{connection_id:'default',settings:{}});
});

test('failed row save restores its previous model and leaves other rows usable',async t=>{
 const f=fixture(t),{w,el}=f;await wait(()=>el('llmAnalysisTypeList').children.length===2);f.setMode('route-error');
 const select=w.document.querySelector('[data-route-model="message_analysis"]');select.value='external';select.dispatchEvent(new w.Event('change',{bubbles:true}));
 await wait(()=>!select.disabled);assert.equal(select.value,'default');assert.match(select.closest('td').querySelector('[data-route-status]').textContent,/Synthetic/);
 assert.equal(w.document.querySelector('[data-route-model="plugin:synthetic:review"]').disabled,false);
});

test('edited connection discards stale model discovery',async t=>{
 const f=fixture(t),{w,el}=f;await wait(()=>el('llmConnectionList').children.length===1);
 w.document.querySelector('[data-connection-edit="external"]').click();f.setMode('slow');el('llmConnectionDiscover').click();await wait(()=>f.getSlow());
 el('llmConnectionUrl').value='https://other.example.test/v1';el('llmConnectionUrl').dispatchEvent(new w.Event('input'));
 f.getSlow()({ok:true,json:async()=>({models:['stale']})});await new Promise(r=>setTimeout(r,20));
 assert.equal(el('llmConnectionModels').querySelector('option[value="stale"]'),null);
});
