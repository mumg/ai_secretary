const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {JSDOM} = require('jsdom');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(resolve=>setTimeout(resolve,20));
function setup(t){
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'https://example.test/admin',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window;
 w.HTMLDialogElement.prototype.showModal=function(){this.open=true;};
 w.HTMLDialogElement.prototype.close=function(){this.open=false;};
 return w;
}
test('folder selection creates separate sources and retries only unsaved folders',async t=>{
 const w=setup(t),$=id=>w.document.getElementById(id),writes=[];
 w.loadSources=w.loadTags=async()=>{};
 let failSecond=true;
 w.fetch=async(url,options={})=>{
  if(options.method==='POST'){
   const body=JSON.parse(options.body);writes.push(body);
   if(body.settings.root==='/sample/b' && failSecond){failSecond=false;return {ok:false,json:async()=>({detail:'Sample failure'})};}
   return {ok:true,json:async()=>body};
  }
  return {ok:true,json:async()=>url.endsWith('/tags')?[{id:'child',name:'Child',path:'Root / Child'}]:{path:'/sample',parent:'/',items:[{name:'a',path:'/sample/a'},{name:'b',path:'/sample/b'}]}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/folder-sources.js'),'utf8'));
 await w.FolderSources.open();await settle();
 assert.equal($('folderSourceDialog').open,true);
 assert.equal($('folderSourceAnalyzeDocuments').checked,true);
 for(const input of w.document.querySelectorAll('[data-select-folder]')){input.checked=true;input.dispatchEvent(new w.Event('change',{bubbles:true}));}
 $('folderSourceProject').value='child';$('folderSourceExcludes').value='*.tmp';
 await $('folderSourceForm').onsubmit({preventDefault(){}});
 assert.equal(writes.length,2);assert.equal($('folderSourceDialog').open,true);
 assert.equal($('folderSourceError').textContent,'Sample failure');
 assert.equal(w.document.querySelectorAll('[data-remove-folder]').length,1);
 await $('folderSourceForm').onsubmit({preventDefault(){}});
 assert.equal(writes.length,3);assert.equal(writes[1].id,writes[2].id);
 assert.equal(writes.filter(x=>x.settings.root==='/sample/a').length,1);
 assert.equal(writes[0].settings.analyze_documents,true);
 assert.deepEqual(writes[0].tag_ids,['child']);assert.deepEqual(writes[0].settings.excludes,['*.tmp']);
 assert.equal($('folderSourceDialog').open,false);
 assert.equal(w.document.querySelector('#knowledge #rag-folder-form'),null);
 assert.equal($('rag-embedding').closest('.panel').id,'analysisConfig');
});
test('compact space tree uses icon actions, creates children and renames without changing parents',async t=>{
 const w=setup(t),writes=[];
 const projects=[{id:'root',name:'Root',path:'Root',parent_id:null,depth:0,source_count:0},{id:'child',name:'Child',path:'Root / Child',parent_id:'root',depth:1,source_count:0},{id:'leaf',name:'Leaf',path:'Root / Child / Leaf',parent_id:'child',depth:2,source_count:0},{id:'other',name:'Other',path:'Other',parent_id:null,depth:0,source_count:0}];
 w.fetch=async(url,options={})=>{
  if(options.method)writes.push({url,body:options.body&&JSON.parse(options.body)});
  return {ok:true,json:async()=>url.endsWith('/tags')?projects:url.endsWith('/sources')?[]:{}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));await settle();
 await w.loadTags();
 const row=w.document.querySelector('[data-tag-id="child"]');
 assert.equal(row.querySelector(".tag-name").title,"Root / Child");
 assert.equal(row.querySelector(".tag-parent"),null);
 assert.deepEqual([...row.querySelectorAll(".card-actions button")].map(b=>b.textContent),["+","💾","−"]);
 row.querySelector("[data-space-drag]").click();
 assert.deepEqual([...w.document.getElementById('spaceMoveParent').options].map(x=>x.value),['','root','other']);
 w.document.getElementById('spaceMoveCancel').click();
 row.querySelector('[data-tag-action="child"]').click();
 assert.equal(w.document.getElementById('newTagParent').value,'child');
 w.document.getElementById('newTagName').value='New example';
 await w.createTag({preventDefault(){}});
 assert.deepEqual(writes.at(-1).body,{name:'New example',parent_id:'child'});
 const edited=w.document.querySelector('[data-tag-id="child"]');edited.querySelector('.tag-name').value='Renamed child';
 assert.equal(edited.querySelector('[data-tag-action="save"]').disabled,true);
 edited.querySelector('.tag-name').dispatchEvent(new w.Event('input',{bubbles:true}));
 assert.equal(edited.querySelector('[data-tag-action="save"]').disabled,false);
 edited.querySelector('[data-tag-action="save"]').click();await settle();
 assert.deepEqual(writes.at(-1).body,{name:'Renamed child'});
 w.document.querySelector('[data-tag-id="root"] [data-tag-action="toggle"]').click();
 assert.equal(w.document.querySelector('[data-tag-id="leaf"]'),null);
 assert.ok(w.document.querySelector('[data-tag-id="other"]'));
});

test('spaces move by dialog and drag, preserve descendants and reject cycles and unsaved edits',async t=>{
 const w=setup(t),$=id=>w.document.getElementById(id),writes=[];
 const spaces=[{id:'a',name:'Alpha',parent_id:null},{id:'b',name:'Beta',parent_id:'a'},{id:'c',name:'Child',parent_id:'b'},{id:'d',name:'Delta',parent_id:null}];
 function rows(){return spaces.map(space=>{let path=space.name,depth=0,parent=space.parent_id;while(parent){const p=spaces.find(x=>x.id===parent);path=p.name+' / '+path;depth++;parent=p.parent_id;}return {...space,path,depth,source_count:0};});}
 w.fetch=async(url,options={})=>{
  if(options.method==='PUT'){
   const body=JSON.parse(options.body);writes.push({url,body});Object.assign(spaces.find(x=>url.endsWith('/'+x.id)),body);
  }
  return {ok:true,json:async()=>url.endsWith('/tags')?rows():url.endsWith('/sources')?[]:{}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));await settle();await w.loadTags();
 const row=id=>w.document.querySelector(`[data-tag-id="${id}"]`);
 assert.equal(w.document.querySelector('[data-panel="tags"]').textContent,'Пространства');
 row('b').querySelector('[data-space-drag]').click();
 assert.equal($('spaceMoveDialog').open,true);
 assert.deepEqual([...$('spaceMoveParent').options].map(x=>x.value),['','a','d']);
 $('spaceMoveCancel').click();assert.equal(writes.length,0);assert.equal($('spaceMoveDialog').open,false);
 row('b').querySelector('[data-space-drag]').click();$('spaceMoveParent').value='d';
 $('spaceMoveForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.equal($('spaceMoveDialog').open,false);
 assert.deepEqual(writes.at(-1),{url:'/api/v1/admin/tags/b',body:{name:'Beta',parent_id:'d'}});
 assert.equal(spaces.find(x=>x.id==='c').parent_id,'b');assert.match(row('c').querySelector('.tag-name').title,/Delta \/ Beta \/ Child/);
 const transfer={setData(){},effectAllowed:'',dropEffect:''};
 function dragEvent(type,target){const e=new w.Event(type,{bubbles:true,cancelable:true});Object.defineProperty(e,'dataTransfer',{value:transfer});target.dispatchEvent(e);return e;}
 dragEvent('dragstart',row('b').querySelector('[data-space-drag]'));
 assert.equal(dragEvent('dragover',row('c')).defaultPrevented,false);
 dragEvent('drop',row('c'));await settle();assert.equal(writes.length,1);
 dragEvent('dragstart',row('b').querySelector('[data-space-drag]'));
 assert.equal(dragEvent('dragover',$('spaceRootDrop')).defaultPrevented,true);
 dragEvent('drop',$('spaceRootDrop'));await settle();
 assert.equal(writes.at(-1).body.parent_id,null);assert.match(row('c').querySelector('.tag-name').title,/Beta \/ Child/);
 row('b').querySelector('.tag-name').value='Unsaved name';
 row('b').querySelector('[data-space-drag]').click();
 assert.equal($('spaceMoveDialog').open,false);assert.equal(writes.length,2);
 assert.match($('toast').textContent,/Сначала сохраните/);
});

test('failed space move leaves the branch in place and prevents duplicate submissions',async t=>{
 const w=setup(t),$=id=>w.document.getElementById(id),writes=[];
 const spaces=[{id:'a',name:'Alpha',path:'Alpha',parent_id:null,depth:0,source_count:0},{id:'b',name:'Beta',path:'Alpha / Beta',parent_id:'a',depth:1,source_count:0}];
 let finish;
 w.fetch=async(url,options={})=>{
  if(options.method==='PUT'){writes.push(JSON.parse(options.body));return await new Promise(resolve=>{finish=resolve;});}
  return {ok:true,json:async()=>url.endsWith('/tags')?spaces:url.endsWith('/sources')?[]:{}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));await settle();await w.loadTags();
 w.document.querySelector('[data-tag-id="b"] [data-space-drag]').click();$('spaceMoveParent').value='';
 const submit=()=>$('spaceMoveForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
 submit();submit();await settle();assert.equal(writes.length,1);assert.equal($('spaceMoveSave').disabled,true);
 finish({ok:false,json:async()=>({detail:'Пространство с таким названием уже существует в этой ветке'})});await settle();
 assert.equal($('spaceMoveDialog').open,true);assert.equal($('spaceMoveSave').disabled,false);
 assert.match($('spaceMoveError').textContent,/уже существует/);assert.equal($('spaceMoveError').hidden,false);
 assert.match(w.document.querySelector('[data-tag-id="b"] .tag-name').title,/Alpha \/ Beta/);
});
