const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {JSDOM} = require('jsdom');
const root=path.resolve(__dirname,'../../backend/web');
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
 $('addFolderSources').click();await settle();
 assert.equal($('folderSourceDialog').open,true);
 for(const input of w.document.querySelectorAll('[data-select-folder]')){input.checked=true;input.dispatchEvent(new w.Event('change',{bubbles:true}));}
 $('folderSourceProject').value='child';$('folderSourceExcludes').value='*.tmp';
 await $('folderSourceForm').onsubmit({preventDefault(){}});
 assert.equal(writes.length,2);assert.equal($('folderSourceDialog').open,true);
 assert.equal($('folderSourceError').textContent,'Sample failure');
 assert.equal(w.document.querySelectorAll('[data-remove-folder]').length,1);
 await $('folderSourceForm').onsubmit({preventDefault(){}});
 assert.equal(writes.length,3);assert.equal(writes[1].id,writes[2].id);
 assert.equal(writes.filter(x=>x.settings.root==='/sample/a').length,1);
 assert.deepEqual(writes[0].tag_ids,['child']);assert.deepEqual(writes[0].settings.excludes,['*.tmp']);
 assert.equal($('folderSourceDialog').open,false);
 assert.equal(w.document.querySelector('#knowledge #rag-folder-form'),null);
 assert.equal($('rag-embedding').closest('section').id,'knowledge');
});
test('project editor displays paths, creates children, excludes descendants from parent choices',async t=>{
 const w=setup(t),writes=[];
 const projects=[{id:'root',name:'Root',path:'Root',parent_id:null,depth:0,source_count:0},{id:'child',name:'Child',path:'Root / Child',parent_id:'root',depth:1,source_count:0},{id:'leaf',name:'Leaf',path:'Root / Child / Leaf',parent_id:'child',depth:2,source_count:0},{id:'other',name:'Other',path:'Other',parent_id:null,depth:0,source_count:0}];
 w.fetch=async(url,options={})=>{
  if(options.method)writes.push({url,body:options.body&&JSON.parse(options.body)});
  return {ok:true,json:async()=>url.endsWith('/tags')?projects:url.endsWith('/sources')?[]:{}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));await settle();
 await w.loadTags();
 const row=w.document.querySelector('[data-tag-id="child"]');
 assert.match(row.textContent,/Root \/ Child/);
 assert.deepEqual([...row.querySelector('.tag-parent').options].map(x=>x.value),['','root','other']);
 row.querySelector('[data-tag-action="child"]').click();
 assert.equal(w.document.getElementById('newTagParent').value,'child');
 w.document.getElementById('newTagName').value='New example';
 await w.createTag({preventDefault(){}});
 assert.deepEqual(writes.at(-1).body,{name:'New example',parent_id:'child'});
 const edited=w.document.querySelector('[data-tag-id="child"]');edited.querySelector('.tag-parent').value='other';
 await w.tagAction({target:edited.querySelector('[data-tag-action="save"]')});
 assert.deepEqual(writes.at(-1).body,{name:'Child',parent_id:'other'});
 w.document.querySelector('[data-tag-id="root"] [data-tag-action="toggle"]').click();
 assert.equal(w.document.querySelector('[data-tag-id="leaf"]'),null);
 assert.ok(w.document.querySelector('[data-tag-id="other"]'));
});
