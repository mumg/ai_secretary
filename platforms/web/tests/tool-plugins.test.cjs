const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {JSDOM}=require('jsdom');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(r=>setTimeout(r,30));
for(const binary of [false,true]) for(const enabled of [false,true]) test(`tool package ${binary?'without file access':'with file API'}, legacy enabled=${enabled}, has no setup or activation controls`,async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window;w.checkMtsExtension=()=>{};
 const tool={id:'synthetic_runtime',package_id:'synthetic_tools',label:'Synthetic tools',kind:'tools',source_id:null,enabled,permissions:binary?['workflow.execute']:['workflow.execute','files.read','files.write'],source_capabilities:[]};
 const holder={id:'synthetic_tools',package_id:'synthetic_tools',kind:'tools',is_template:true,source_capabilities:[]};
 const folder={id:'folder',label:'Synthetic folder',source_type:'folder',enabled:true,settings:{root:'/synthetic'},tags:[]};
 const requests=[];
 w.fetch=async(url,opts={})=>{requests.push({url,opts});return {ok:true,status:200,json:async()=>url.endsWith('/plugins')?{items:[holder,tool]}:url.endsWith('/sources')?[folder]:url.endsWith('/tags')?[]:{}}};
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));
 await w.loadPlugins();await w.loadSources();await settle();
 const card=w.document.querySelector('#pluginList [data-plugin-id="synthetic_runtime"]');assert.ok(card);
 assert.equal(w.document.querySelectorAll('#pluginList .plugin-card').length,1,'Legacy package holder must remain hidden');
 assert.deepEqual([...card.querySelectorAll('[data-plugin-action]')].map(n=>n.dataset.pluginAction),['delete']);
 assert.doesNotMatch(card.textContent,/Инструменты доступны после установки|Выполнение запускается по требованию|ВКЛЮЧЁН|ВЫКЛЮЧЕН/);
 // A stale package control cannot toggle the package or open a settings dialog.
 for(const action of ['enable','disable','configure','files']){
  const stale=w.document.createElement('button');stale.dataset.pluginAction=action;stale.dataset.id=tool.id;card.append(stale);stale.click();stale.remove();
 }
 await settle();
 assert.equal(requests.some(r=>r.opts.method==='POST'&&/plugins\/synthetic_runtime\//.test(r.url)),false);
 assert.equal(w.document.getElementById('sourceList').textContent.includes('Synthetic tools'),false);
 assert.equal(w.document.getElementById('sourceList').textContent.includes('Synthetic folder'),true);
 assert.equal([...w.document.getElementById('sourceType').options].some(o=>o.value.includes('synthetic_tools')),false);
 assert.equal(requests.some(r=>r.opts.method==='POST'&&r.url.includes('/sources')),false);
});
