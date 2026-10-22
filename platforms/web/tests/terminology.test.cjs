const {test}=require('node:test');
const assert=require('node:assert/strict');
const {JSDOM}=require('jsdom');
const fs=require('node:fs'),path=require('node:path');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(r=>setTimeout(r,25));
function setup(t,initialTerms){
 const dom=new JSDOM(fs.readFileSync(path.join(root,'terminology.html'),'utf8'),{url:'http://localhost/admin/terminology',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window,d=w.document,calls=[];
 let terms=initialTerms||[{id:'synthetic-id',canonical:'<ZephyrDB>',generated_pronunciations:['зефир'],user_pronunciations:['зефир ди би']}];
 const total=terms.length;
 w.HTMLDialogElement.prototype.showModal=function(){this.setAttribute('open','');};
 w.HTMLDialogElement.prototype.close=function(){this.removeAttribute('open');};
 const downloads=[];w.URL.createObjectURL=blob=>{downloads.push(blob);return 'blob:synthetic';};w.URL.revokeObjectURL=()=>{};
 w.HTMLAnchorElement.prototype.click=function(){downloads.push(this.download);};
 w.fetch=async(url,options)=>{
  calls.push({url,options,body:options.body?JSON.parse(options.body):null});let value={};
  if(url.includes('/terms?')){
   const query=new URL(url,'http://localhost').searchParams,offset=Number(query.get('offset')),limit=Number(query.get('limit'));
   const filtered=terms.filter(term=>term.canonical.toLowerCase().includes(query.get('q').toLowerCase()));
   value={items:filtered.slice(offset,offset+limit),total:filtered.length,total_all:terms.length?total:0,has_more:offset+limit<filtered.length};
  }
  if(options.method==='PUT')value={...terms.find(term=>url.endsWith('/'+term.id)),...JSON.parse(options.body)};
  if(url.endsWith('/exclude'))terms=terms.filter(term=>!url.endsWith('/'+term.id+'/exclude'));
  if(url.endsWith('/export'))value={format:'ai-secretary-dictionary',version:1,terms};
  if(url.endsWith('/import'))value={added:1,merged:2};
  if(options.method==='DELETE')terms=[];
  return {ok:true,json:async()=>value};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/terminology.js'),'utf8'));
 return {w,d,calls,downloads};
}
test('compact spreadsheet dictionary edits both pronunciation lists and saves without moving rows',async t=>{
 const {d,w,calls}=setup(t);await settle();
 assert.equal(d.querySelectorAll('thead th').length,2);
 const row=d.querySelector('tbody tr');assert.equal(row.children.length,2);
 assert.equal(row.querySelector('input').value,'<ZephyrDB>');assert.equal(row.querySelector('img'),null);
 const inputs=row.querySelectorAll('input');assert.equal(inputs.length,3);
 assert.equal(inputs[1].getAttribute('aria-label'),'Рассчитанные произношения');
 assert.equal(inputs[1].readOnly,false);assert.equal(inputs[1].value,'зефир');
 inputs[1].value='исправленное чтение; другое чтение';inputs[1].dispatchEvent(new w.Event('input'));
 inputs[2].value='новый вариант; другой вариант';inputs[2].dispatchEvent(new w.Event('input'));
 assert.equal(d.getElementById('dictionary-save').disabled,false);
 d.getElementById('dictionary-save').click();await settle();
 const save=calls.find(c=>c.options.method==='PUT');
 assert.deepEqual(save.body,{canonical:'<ZephyrDB>',generated_pronunciations:['исправленное чтение','другое чтение'],user_pronunciations:['новый вариант','другой вариант']});
 assert.equal(d.querySelector('tbody tr'),row);assert.equal(d.querySelector('tbody tr input'),inputs[0]);
 assert.equal(d.getElementById('dictionary-save').disabled,true);
 assert.equal(d.querySelectorAll('textarea').length,0);
 assert.ok(calls.every(c=>!c.url.includes('/sources')&&!c.url.includes('/documents')));
 const admin=fs.readFileSync(path.join(root,'index.html'),'utf8');
 assert.match(admin,/data-panel="dictionary"/);assert.match(admin,/<section id="dictionary"/);
});

const manyTerms=count=>Array.from({length:count},(_,i)=>({id:'synthetic-'+i,canonical:'Synthetic '+String(i).padStart(4,'0'),generated_pronunciations:[],user_pronunciations:[]}));
function scrollGrid(d,w){
 const grid=d.querySelector('.dictionary-grid-scroll');
 Object.defineProperty(grid,'clientHeight',{configurable:true,value:400});
 Object.defineProperty(grid,'scrollHeight',{configurable:true,get:()=>d.querySelectorAll('tbody tr').length*30+50});
 return {grid,bottom:()=>{grid.scrollTop=grid.scrollHeight-grid.clientHeight;grid.dispatchEvent(new w.Event('scroll'));}};
}
test('scrolling loads pages automatically and deleting beyond row 100 preserves rows, drafts and scroll',async t=>{
 const terms=manyTerms(350),{d,w,calls}=setup(t,terms);await settle();
 assert.equal(d.getElementById('dictionary-more'),null);
 assert.doesNotMatch(fs.readFileSync(path.join(root,'index.html'),'utf8'),/dictionary-more/);
 assert.equal(d.querySelectorAll('tbody tr').length,100);
 const {grid,bottom}=scrollGrid(d,w);bottom();await settle();bottom();await settle();
 assert.equal(d.querySelectorAll('tbody tr').length,300);
 const retained=d.querySelector('[data-term-id="synthetic-210"]'),input=retained.querySelector('[data-field="user_pronunciations"]');
 input.value='сохранить при прокрутке';input.dispatchEvent(new w.Event('input'));
 grid.scrollTop=4500;
 d.querySelector('[data-term-id="synthetic-150"] .dictionary-remove').click();await settle();
 assert.equal(d.querySelectorAll('tbody tr').length,299);
 assert.equal(d.querySelector('[data-term-id="synthetic-210"]'),retained);
 assert.equal(grid.scrollTop,4500);
 assert.equal(d.getElementById('dictionary-count').textContent,'Словосочетаний: 349');
 assert.equal(calls.filter(c=>c.url.includes('/terms?')).length,3,'deletion must not reload the first page');
 input.value='новый несохранённый вариант';input.dispatchEvent(new w.Event('input'));
 bottom();await settle();
 const rows=[...d.querySelectorAll('tbody tr')];
 assert.deepEqual(rows.map(row=>row.dataset.termId),terms.filter(term=>term.id!=='synthetic-150').map(term=>term.id));
 assert.equal(input.value,'новый несохранённый вариант');assert.equal(d.getElementById('dictionary-save').disabled,false);
 assert.equal(calls.filter(c=>c.options.method==='PUT').length,1,'automatic loading must not save drafts');
 assert.equal(new URL(calls.filter(c=>c.url.includes('/terms?')).at(-1).url,'http://localhost').searchParams.get('offset'),'299');
 const requests=calls.length;bottom();await settle();assert.equal(calls.length,requests,'the end of the list must stop loading');
});

test('repeated scroll events and deletion during a pending page do not duplicate or skip entries',async t=>{
 const terms=manyTerms(320),{d,w,calls}=setup(t,terms);await settle();
 const fetch=w.fetch;let release;
 w.fetch=async(url,options)=>{
  const response=await fetch(url,options);
  if(url.includes('offset=100'))await new Promise(resolve=>{release=resolve;});
  return response;
 };
 const {bottom}=scrollGrid(d,w);bottom();bottom();bottom();await settle();
 assert.equal(calls.filter(c=>c.url.includes('offset=100')).length,1);
 d.querySelector('[data-term-id="synthetic-50"] .dictionary-remove').click();await settle();
 assert.equal(calls.filter(c=>c.url.endsWith('/exclude')).length,0,'deletion waits for the old offset request');
 release();await settle();
 assert.equal(d.querySelectorAll('tbody tr').length,199);
 bottom();await settle();bottom();await settle();
 assert.deepEqual([...d.querySelectorAll('tbody tr')].map(row=>row.dataset.termId),terms.filter(term=>term.id!=='synthetic-50').map(term=>term.id));
 assert.equal(new URL(calls.filter(c=>c.url.includes('/terms?'))[2].url,'http://localhost').searchParams.get('offset'),'199');
});

test('a stale page cannot overwrite a new search and a failed page can be retried by scrolling',async t=>{
 const {d,w}=setup(t,manyTerms(230));await settle();
 const fetch=w.fetch;let release;
 w.fetch=async(url,options)=>{
  const response=await fetch(url,options);
  if(url.includes('offset=100'))await new Promise(resolve=>{release=resolve;});
  return response;
 };
 const {grid,bottom}=scrollGrid(d,w);bottom();await settle();
 const search=d.getElementById('dictionary-query');search.value='Synthetic 022';search.dispatchEvent(new w.Event('input'));
 await new Promise(resolve=>setTimeout(resolve,250));
 assert.equal(d.querySelectorAll('tbody tr').length,10);
 release();await settle();assert.equal(d.querySelectorAll('tbody tr').length,10);
 assert.equal(grid.scrollTop,0);
 search.value='';search.dispatchEvent(new w.Event('input'));w.fetch=fetch;
 await new Promise(resolve=>setTimeout(resolve,250));
 w.fetch=async(url,options)=>url.includes('offset=100')?{ok:false,json:async()=>({detail:'Synthetic page failure'})}:fetch(url,options);
 bottom();await settle();assert.equal(d.querySelectorAll('tbody tr').length,100);
 assert.equal(grid.getAttribute('aria-busy'),'false');
 assert.match(d.getElementById('dictionary-message').textContent,/Synthetic page failure/);
 w.fetch=fetch;bottom();await settle();assert.equal(d.querySelectorAll('tbody tr').length,200);
});

test('resizing fills the viewport automatically and a failed deletion leaves the loaded range intact',async t=>{
 const terms=manyTerms(350),{d,w}=setup(t,terms);await settle();
 const {grid,bottom}=scrollGrid(d,w);
 Object.defineProperty(grid,'clientHeight',{configurable:true,value:6000});
 w.dispatchEvent(new w.Event('resize'));await settle();
 assert.equal(d.querySelectorAll('tbody tr').length,300);
 Object.defineProperty(grid,'clientHeight',{configurable:true,value:400});grid.scrollTop=4500;
 const fetch=w.fetch,remove=d.querySelector('[data-term-id="synthetic-150"] .dictionary-remove');
 w.fetch=async(url,options)=>url.endsWith('/exclude')?{ok:false,json:async()=>({detail:'Synthetic deletion failure'})}:fetch(url,options);
 remove.click();await settle();
 assert.equal(d.querySelectorAll('tbody tr').length,300);assert.equal(grid.scrollTop,4500);
 assert.equal(d.getElementById('dictionary-count').textContent,'Словосочетаний: 350');
 assert.equal(remove.disabled,false);
 w.fetch=fetch;remove.click();await settle();bottom();await settle();
 assert.deepEqual([...d.querySelectorAll('tbody tr')].map(row=>row.dataset.termId),terms.filter(term=>term.id!=='synthetic-150').map(term=>term.id));
});
test('dictionary import sends additive JSON and export downloads the complete file',async t=>{
 const {d,calls,downloads}=setup(t);await settle();
 const value={format:'ai-secretary-dictionary',version:1,terms:[{canonical:'ZephyrDB',user_pronunciations:['чтение']}]};
 const input=d.getElementById('dictionary-file');Object.defineProperty(input,'files',{value:[{size:100,text:async()=>JSON.stringify(value)}]});
 input.dispatchEvent(new d.defaultView.Event('change'));await settle();
 assert.deepEqual(calls.find(c=>c.url.endsWith('/import')).body,value);
 assert.match(d.getElementById('dictionary-message').textContent,/Добавлено: 1, объединено: 2/);
 d.getElementById('dictionary-export').click();await settle();
 assert.equal(downloads[1],'dictionary.json');assert.equal(downloads[0].type,'application/json');
 assert.equal(calls.filter(c=>c.options.method==='DELETE').length,0);
});
test('clearing dictionary requires a separate confirmation and cancellation preserves all entries',async t=>{
 const {d,calls}=setup(t);await settle();
 d.getElementById('dictionary-clear').click();
 assert.ok(d.getElementById('dictionary-clear-dialog').open);
 assert.equal(d.getElementById('dictionary-clear-count').textContent,'1');
 assert.equal(calls.filter(c=>c.options.method==='DELETE').length,0);
 d.getElementById('dictionary-clear-cancel').click();
 assert.equal(d.getElementById('dictionary-clear-dialog').open,false);
 assert.equal(calls.filter(c=>c.options.method==='DELETE').length,0);
 d.getElementById('dictionary-clear').click();d.getElementById('dictionary-clear-confirm').click();await settle();
 assert.deepEqual(calls.find(c=>c.options.method==='DELETE').body,{confirm:true});
 assert.equal(d.querySelectorAll('tbody tr').length,0);
 assert.equal(d.getElementById('dictionary-clear').disabled,true);
});

test('spreadsheet save failure preserves typed cells for retry and Escape reverts unsaved input',async t=>{
 const {d,w}=setup(t);await settle();const input=d.querySelector('tbody input[data-field="generated_pronunciations"]');
 input.value='не терять правку';input.dispatchEvent(new w.Event('input'));
 const fetch=w.fetch;w.fetch=async(url,options)=>options.method==='PUT'?{ok:false,json:async()=>({detail:'Synthetic save failure'})}:fetch(url,options);
 d.getElementById('dictionary-save').click();await settle();
 assert.equal(input.value,'не терять правку');assert.equal(d.getElementById('dictionary-save').disabled,false);
 assert.match(d.getElementById('dictionary-message').textContent,/Synthetic save failure/);
 input.dispatchEvent(new w.KeyboardEvent('keydown',{key:'Escape',bubbles:true}));
 assert.equal(input.value,'зефир');assert.equal(d.getElementById('dictionary-save').disabled,true);
 input.value='горячая клавиша';input.dispatchEvent(new w.Event('input'));w.fetch=fetch;
 input.dispatchEvent(new w.KeyboardEvent('keydown',{key:'s',ctrlKey:true,bubbles:true,cancelable:true}));await settle();
 assert.equal(d.getElementById('dictionary-save').disabled,true);
});
