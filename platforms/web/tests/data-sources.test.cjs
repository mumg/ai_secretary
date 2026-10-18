const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {JSDOM}=require('jsdom');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(resolve=>setTimeout(resolve,30));
async function setup(t){
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'https://example.test/admin',runScripts:'outside-only'});
 t.after(()=>dom.window.close());const w=dom.window,$=id=>w.document.getElementById(id);
 w.HTMLDialogElement.prototype.showModal=function(){this.open=true;};w.HTMLDialogElement.prototype.close=function(){this.open=false;};
 const items=[{id:'sample_wiki',package_id:'sample_wiki',label:'Synthetic Wiki',is_template:true,source_capabilities:[
  {id:'pages',adapter_type:'wiki',label:'Indexed sections',permissions:['documents.write']},{id:'links',adapter_type:'wiki',label:'Linked resources',permissions:['resources.read']}]},
  {id:'adapter_a',package_id:'sample_wiki',capability_id:'links',adapter_type:'wiki',is_adapter:true,configuration_complete:true,enabled:true,label:'Synthetic connection'}];
 const writes=[],opened=[];
 w.openPluginSourceWizard=async id=>opened.push(id);
 w.fetch=async(url,options={})=>{
  if(options.method==='POST' && url.endsWith('/sample_wiki/sources')){writes.push(JSON.parse(options.body));return {ok:true,json:async()=>({id:'created_source'})};}
  return {ok:true,json:async()=>url.endsWith('/plugins')?{items}:url.endsWith('/sources')?[]:url.endsWith('/tags')?[{id:'project_a',name:'Synthetic project'}]:{}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));
 w.eval(fs.readFileSync(path.join(root,'assets/folder-sources.js'),'utf8'));
 await settle();return {w,$,items,writes,opened};
}
test('Connect data discovers only indexing plugins and preserves adapter/project selection',async t=>{
 const {w,$,writes,opened}=await setup(t);
 $('addFolderSources').click();
 assert.equal($('dataSourceDialog').open,true);
 assert.match($('addFolderSources').textContent,/Подключить данные/);
 for(const id of ['addFolderSources','addSource'])assert.ok($(id).classList.contains('primary'));
 assert.deepEqual([...$('dataSourceType').options].map(o=>o.value),['folder','sample_wiki:pages']);
 $('dataSourceType').value='sample_wiki:pages';$('dataSourceType').dispatchEvent(new w.Event('change'));
 assert.equal($('dataSourceAdapter').value,'adapter_a');
 $('dataSourceLabel').value='Synthetic section';$('dataSourceProject').value='project_a';
 $('dataSourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.deepEqual(writes,[{capability_id:'pages',adapter_id:'adapter_a',label:'Synthetic section',tag_ids:['project_a']}]);
 assert.deepEqual(opened,['created_source']);assert.equal($('dataSourceDialog').open,false);
});
test('Connect data hands local folders to existing picker and guides missing adapter setup',async t=>{
 const {w,$,items,writes}=await setup(t);let folders=0;
 w.FolderSources.open=async()=>folders++;
 $('addFolderSources').click();$('dataSourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.equal(folders,1);assert.equal(writes.length,0);
 items[1].enabled=false;await w.loadSources();
 $('addFolderSources').click();$('dataSourceType').value='sample_wiki:pages';$('dataSourceType').dispatchEvent(new w.Event('change'));
 assert.equal($('dataSourceSubmit').disabled,true);assert.equal($('dataAdapterHint').hidden,false);
 $('dataAddAdapter').click();assert.equal($('adapterType').options.length,1);assert.equal($('adapterType').options[0].text,'Synthetic Wiki');assert.equal($('adapterDialog').open,true);assert.equal($('adapterType').value,'sample_wiki:pages');
});
