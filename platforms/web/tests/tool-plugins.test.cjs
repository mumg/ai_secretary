const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {JSDOM}=require('jsdom');
const root=path.resolve(__dirname,'../public');
const settle=()=>new Promise(r=>setTimeout(r,30));
for(const binary of [false,true]) test(`tool package ${binary?'without file access':'with file API'} needs no source or setup wizard`,async t=>{
 const dom=new JSDOM(fs.readFileSync(path.join(root,'index.html'),'utf8'),{url:'http://localhost/admin',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window;w.checkMtsExtension=()=>{};
 const tool={id:'synthetic_runtime',package_id:'synthetic_tools',label:'Synthetic tools',kind:'tools',source_id:null,enabled:true,permissions:binary?['workflow.execute']:['workflow.execute','files.read','files.write'],source_capabilities:[]};
 const holder={id:'synthetic_tools',package_id:'synthetic_tools',kind:'tools',is_template:true,source_capabilities:[]};
 const folder={id:'folder',label:'Synthetic folder',source_type:'folder',enabled:true,settings:{root:'/synthetic'},tags:[]};
 const requests=[];
 w.fetch=async(url,opts={})=>{requests.push({url,opts});return {ok:true,status:200,json:async()=>url.endsWith('/plugins')?{items:[holder,tool]}:url.endsWith('/sources')?[folder]:url.endsWith('/tags')?[]:{}}};
 let opened;w.SecretaryPluginFiles={open:async options=>{opened=options.id;}};
 w.eval(fs.readFileSync(path.join(root,'assets/admin.js'),'utf8'));
 await w.loadPlugins();await w.loadSources();await settle();
 const card=w.document.querySelector('#pluginList [data-plugin-id="synthetic_runtime"]');assert.ok(card);
 assert.equal(w.document.querySelectorAll('#pluginList .plugin-card').length,1,'Legacy package holder must remain hidden');
 assert.equal(card.querySelector('[data-plugin-action="configure"]'),null);
 assert.ok(card.querySelector('[data-plugin-action="disable"]'));
 if(binary) assert.equal(card.querySelector('[data-plugin-action="files"]'),null);
 else {card.querySelector('[data-plugin-action="files"]').click();await settle();assert.equal(opened,tool.id);}
 assert.equal(w.document.getElementById('sourceList').textContent.includes('Synthetic tools'),false);
 assert.equal(w.document.getElementById('sourceList').textContent.includes('Synthetic folder'),true);
 assert.equal([...w.document.getElementById('sourceType').options].some(o=>o.value.includes('synthetic_tools')),false);
 assert.equal(requests.some(r=>r.opts.method==='POST'&&r.url.includes('/sources')),false);
});
