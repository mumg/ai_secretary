const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require('jsdom');
const tick=()=>new Promise(resolve=>setImmediate(resolve));
function fixture(t){
 const dom=new JSDOM('<div id="toolbar"></div><div id="host"></div>',{url:'http://localhost/app/',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window,calls=[],selected=[];
 w.HTMLDialogElement.prototype.showModal=function(){this.setAttribute('open','');};
 w.HTMLDialogElement.prototype.close=function(){this.removeAttribute('open');this.dispatchEvent(new w.Event('close'));};
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/context-links.js'),'utf8'));
 w.SecretaryContextLinks.init({api:async(url,options={})=>{
  calls.push({url,options});
  if(url.startsWith('/context-links/search'))return {items:[{kind:'task',id:'second',title:'Второе синтетическое задание',content:'Описание'}],next_offset:null};
  if(url.endsWith('/merge'))return {task:{id:url.split('/')[2]}};
  if(url.startsWith('/tasks/'))return {task:{id:url.split('/')[2],title:'Синтетическая задача '+url.split('/')[2],status:'NEW',priority:'NORMAL'}};
  return {};
 },refresh:async id=>selected.push(id)});
 w.document.querySelector('#host').innerHTML=w.SecretaryContextLinks.html('task','first',{items:[]});
 // The add button must still work after moving to the task header.
 w.document.querySelector('#toolbar').append(w.document.querySelector('[data-link-add]'));
 return {w,calls,selected};
}
for(const primary of ['first','second'])test('duplicate requires explicit primary: '+primary,async t=>{
 const {w,calls,selected}=fixture(t);
 w.document.querySelector('[data-link-add]').click();await tick();
 const dialog=w.document.querySelector('dialog');
 assert.ok(dialog.querySelector('.context-links-heading [data-close]'));
 assert.equal(dialog.querySelector('form [data-close]'),null);
 w.document.querySelector('[data-duplicate-id]').click();await tick();
 const form=dialog.querySelector('form'),submit=form.querySelector('[data-merge-submit]');
 assert.equal(form.querySelector('input:checked'),null);
 assert.equal(submit.disabled,true);
 form.dispatchEvent(new w.Event('submit',{cancelable:true}));await tick();
 assert.equal(calls.filter(x=>x.url.endsWith('/merge')).length,0);
 const choice=form.querySelector(`input[value="${primary}"]`);choice.checked=true;choice.dispatchEvent(new w.Event('change',{bubbles:true}));
 assert.equal(submit.disabled,false);
 form.dispatchEvent(new w.Event('submit',{cancelable:true}));await tick();
 const merge=calls.find(x=>x.url.endsWith('/merge'));
 assert.equal(merge.url,`/tasks/${primary}/merge`);
 assert.equal(JSON.parse(merge.options.body).duplicate_id,primary==='first'?'second':'first');
 assert.equal(calls.filter(x=>x.url==='/context-links').length,0);
 assert.deepEqual(selected,[primary]);
});
test('link without a reason creates context without merging tasks',async t=>{
 const {w,calls}=fixture(t);w.document.querySelector('[data-link-add]').click();await tick();
 w.document.querySelector('[data-pick-id]').click();await tick();
 assert.equal(calls.filter(x=>x.url.endsWith('/merge')).length,0);
 const link=calls.find(x=>x.url==='/context-links');
 assert.equal(JSON.parse(link.options.body).target_id,'second');
 assert.equal(JSON.parse(link.options.body).reason,'');
});
