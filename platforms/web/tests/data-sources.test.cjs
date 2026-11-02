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
 const items=[{id:'confluence_resources',package_id:'confluence_resources',label:'Confluence',is_template:true,source_capabilities:[
  {id:'pages',label:'Страницы и разделы Confluence',permissions:['documents.write','documents.extract','resources.read','workflow.execute']}]},
  {id:'sample_wiki',package_id:'sample_wiki',label:'Synthetic Wiki',is_template:true,source_capabilities:[{id:'links',label:'Linked resources',permissions:['resources.read']}]}];
 const writes=[],opened=[];
 w.openPluginSourceWizard=async(id,options)=>opened.push({id,options});
 w.fetch=async(url,options={})=>{
  if(options.method==='POST'&&url.endsWith('/confluence_resources/sources')){writes.push(JSON.parse(options.body));return {ok:true,json:async()=>({id:'created_source'})};}
  return {ok:true,json:async()=>url.endsWith('/plugins')?{items}:url.endsWith('/sources')?[]:url.endsWith('/tags')?[{id:'project_a',name:'Synthetic project'}]:{}};
 };
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));w.eval(fs.readFileSync(path.join(root,'assets/folder-sources.js'),'utf8'));
 await settle();await w.loadTags();return {w,$,items,writes,opened};
}
test('Connections has one creation flow for folders, native sources and all plugin capabilities',async t=>{
 const {w,$}=await setup(t);$('addSource').click();
 assert.equal(w.document.querySelector('[data-panel="sources"]').textContent,'Подключения');
 assert.equal(w.document.querySelector('#sources h2').textContent,'Подключения');
 assert.equal($('addFolderSources'),null);assert.equal($('dataSourceDialog'),null);
 assert.equal($('addSource').textContent,'+ Подключить');assert.ok($('addSource').classList.contains('primary'));
 const options=[...$('sourceType').options].map(o=>o.value);
 for(const type of ['folder','imap','exchange','mcp','plugin:confluence_resources:pages','plugin:sample_wiki:links'])assert.ok(options.includes(type),type);
 assert.equal(options.filter(type=>type.startsWith('plugin:confluence_resources:')).length,1);
 $('sourceType').value='plugin:confluence_resources:pages';$('sourceType').dispatchEvent(new w.Event('change'));
 assert.equal($('nativeSourceFields').hidden,true);assert.match($('pluginSourceHint').textContent,/индексации страниц и разделов и публикации/);
});
test('unified Confluence connection preserves the project and opens one source wizard',async t=>{
 const {w,$,writes,opened}=await setup(t);$('addSource').click();$('sourceType').value='plugin:confluence_resources:pages';$('sourceType').dispatchEvent(new w.Event('change'));
 $('pluginSourceLabel').value='Synthetic section';$('pluginSourceProject').value='project_a';
 $('sourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.deepEqual(writes,[{capability_id:'pages',label:'Synthetic section',tag_ids:['project_a']}]);
 assert.equal(opened.length,1);assert.equal(opened[0].id,'created_source');assert.equal(opened[0].options.defaultProject,'project_a');assert.equal($('sourceDialog').open,false);
 assert.equal($('dataSourceAdapter'),null);assert.equal($('adapterDialog'),null);
});
test('folders use the same dropdown and existing picker without required mail or token fields',async t=>{
 const {w,$,writes}=await setup(t);let folders=0;w.FolderSources.open=async()=>folders++;
 $('addSource').click();$('sourceType').value='folder';$('sourceType').dispatchEvent(new w.Event('change'));
 assert.equal($('nativeSourceFields').hidden,true);assert.equal($('pluginSourceFields').hidden,true);assert.equal($('folderSourceHint').hidden,false);
 for(const id of ['sourceId','sourceLabel','sourceCredential','sourceAssignmentDays','pluginSourceLabel','pluginSourceProject'])assert.equal($(id).disabled,true,id);
 assert.equal($('sourceForm').reportValidity(),true);assert.equal($('sourceSubmit').textContent,'Выбрать папки');
 $('sourceForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await settle();assert.equal(folders,1);assert.equal(writes.length,0);assert.equal($('sourceDialog').open,false);
 $('addSource').click();$('sourceType').value='folder';$('sourceType').dispatchEvent(new w.Event('change'));
 $('sourceType').value='imap';$('sourceType').dispatchEvent(new w.Event('change'));
 assert.equal($('nativeSourceFields').hidden,false);assert.equal($('sourceId').disabled,false);assert.ok(w.document.querySelector('[data-setting="host"]'));assert.equal($('folderSourceHint').hidden,true);
});
