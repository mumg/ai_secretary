const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require('jsdom');
const root=path.resolve(__dirname,'../public');
const wait=async predicate=>{for(let n=0;n<100;n++){if(predicate())return;await new Promise(r=>setTimeout(r,10));}throw Error('Model editor did not settle');};
function fixture(t){
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window;w.structuredClone=structuredClone;w.HTMLElement.prototype.scrollIntoView=()=>{};
 const el=id=>w.document.getElementById(id),writes=[];
 let model={id:'synthetic',label:'Synthetic model',provider:'openai_compatible',base_url:'https://llm.example.test/v1',model:'saved',enabled:true,api_key_configured:true,is_selected_default:true,settings:{temperature:.2}};
 let state={settings:{llm:{provider:model.provider,base_url:model.base_url,model:model.model,auto_create_confidence:.85,possible_completion_confidence:.8},identity:{},server:{timezone:'UTC'},calendar:{},communication_sources:{},worker:{},notifications:{},document_parser:{max_bytes:1048576}},llm_api_key_configured:true};
 w.fetch=async(url,options={})=>{
  const body=options.body?JSON.parse(options.body):null;
  if(options.method==='PUT'||options.method==='POST')writes.push({url,body});
  let result=[];
  if(url.endsWith('/llm/connections'))result={items:[model],default_settings:{}};
  else if(url.endsWith('/llm/analysis-types'))result={items:[]};
  else if(url.endsWith('/llm/connections/synthetic')){model={...model,...body};result=model;}
  else if(url.endsWith('/llm/connections/synthetic/default'))result=state;
  else if(url.endsWith('/settings')){if(body)state={...state,settings:{...state.settings,...body.settings,llm:{...state.settings.llm,...body.settings.llm}}};result=state;}
  else if(url.endsWith('/status'))result={};
  return{ok:true,json:async()=>structuredClone(result)};
 };
 for(const file of ['admin.js','llm-routing.js'])w.eval(fs.readFileSync(path.join(root,'assets',file),'utf8'));
 return{w,el,writes};
}
test('one model editor opens from its card and general settings never resubmit its credentials',async t=>{
 const{w,el,writes}=fixture(t);await wait(()=>el('llmConnectionList').children.length===1&&el('autoConfidence').value==='0.85');
 assert.equal(el('llmSettings'),null);assert.equal(el('llmProvider'),null);assert.equal(el('llmConnectionForm').hidden,true);
 assert.equal(writes.length,0);
 w.document.querySelector('[data-connection-edit="synthetic"]').click();
 assert.equal(el('llmConnectionForm').hidden,false);assert.equal(el('llmConnectionModels').value,'saved');
 assert.equal(el('llmConnectionKey').type,'password');assert.equal(el('llmConnectionKey').value,'');
 el('llmConnectionKey').value='synthetic-new-key';el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
 await wait(()=>el('llmConnectionForm').hidden);
 assert.equal(writes[0].body.api_key,'synthetic-new-key');assert.equal(el('llmConnectionKey').value,'');
 el('autoConfidence').value='0.9';await w.saveSettings({currentTarget:el('analysisConfig').querySelector('.save-settings')});
 const general=writes.find(x=>x.url.endsWith('/settings'));
 assert.deepEqual(general.body.settings.llm,{auto_create_confidence:.9});assert.equal(general.body.llm_api_key,undefined);assert.equal(general.body.clear_llm_api_key,undefined);
});
test('initial setup uses the same model editor and keeps failed verification editable',async t=>{
 const{w,el,writes}=fixture(t);await wait(()=>el('llmConnectionList').children.length===1);
 let verified=false;
 await w.SecretaryLLMRouting.editDefault({makeDefault:true,onSaved:async()=>verified});
 el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));
 await wait(()=>writes.some(x=>x.url.endsWith('/default'))&&!el('llmConnectionForm').querySelector('[type="submit"]').disabled);
 assert.equal(el('llmConnectionForm').hidden,false);
 verified=true;el('llmConnectionForm').dispatchEvent(new w.Event('submit',{cancelable:true}));await wait(()=>el('llmConnectionForm').hidden);
 assert.equal(w.document.querySelectorAll('#llmConnectionForm').length,1);
});
