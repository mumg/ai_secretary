const test=require('node:test');
const assert=require('node:assert/strict');
const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const source=fs.readFileSync(require.resolve('../public/assets/skills.js'),'utf8');
const tick=()=>new Promise(resolve=>setTimeout(resolve,0));
const settle=async()=>{await tick();await tick();};
function setup(handler,confirm=()=>true){
 const dom=new JSDOM('<!doctype html><body><section id="panel"></section></body>',{runScripts:'outside-only',url:'https://example.test/admin/'});
 dom.window.markdownit=require('markdown-it');dom.window.eval(source);
 const panel=dom.window.document.getElementById('panel'),calls=[];
 const api=async(url,options={})=>{calls.push({url,options});const result=await handler(url,options);if(result!==undefined)return result;
  if(['/skills','/skill-catalogs','/skill-catalog-providers'].includes(url))return {items:[]};throw Error('Unexpected request '+url);};
 dom.window.SecretarySkills.mount(panel,{api,confirm,tr:(s,...v)=>s.replace(/\{(\d+)\}/g,(_,n)=>v[n])});
 return {dom,panel,w:dom.window,calls};
}
function upload(w,panel,name='sample.zip'){
 panel.querySelector('[data-skill-tab="install"]').click();
 const input=panel.querySelector('[data-skill-upload]');
 Object.defineProperty(input,'files',{value:[new w.File(['synthetic'],name)],configurable:true});input.dispatchEvent(new w.Event('change'));
 panel.querySelector('[data-skill-package-form]').dispatchEvent(new w.Event('submit',{cancelable:true}));
}
test('tabs separate installed skills from installation and preserve existing actions and safe resource links',async()=>{
 const id='synthetic-style',fileID='11111111-1111-4111-8111-111111111111';
 const skill={id,description:'<img src=x onerror=alert(1)>',enabled:true,instructions:'# Style\n\n[Theme](assets/theme.json)\n\n[Bad](../../elsewhere)\n\n![Remote](https://example.test/tracker.png)\n\n<script>alert(1)</script>',files:[{id:fileID,path:'assets/theme.json',size_bytes:23}]};let items=[skill];
 const {dom,panel,w}=setup(async(url,options)=>{
  if(url==='/skills')return {items};if(url==='/skills/'+id){if(options.method==='PATCH'){skill.enabled=JSON.parse(options.body).enabled;return skill;}if(options.method==='DELETE'){items=[];return null;}return skill;}
 });await settle();
 const skills=panel.querySelector('[data-skill-page="skills"]'),install=panel.querySelector('[data-skill-page="install"]');
 assert.equal(skills.hidden,false);assert.equal(install.hidden,true);assert.equal(skills.querySelectorAll('form,[data-skill-catalogs]').length,0);
 assert.equal(skills.querySelectorAll('button').length,3);assert.equal(panel.querySelectorAll('img,script').length,0);
 const tab=panel.querySelector('[data-skill-tab="skills"]');tab.dispatchEvent(new w.KeyboardEvent('keydown',{key:'ArrowRight',bubbles:true}));
 assert.equal(install.hidden,false);assert.equal(skills.hidden,true);assert.equal(panel.querySelector('[data-skill-tab="install"]').getAttribute('aria-selected'),'true');
 panel.querySelector('[data-skill-tab="skills"]').click();panel.querySelector('[data-skill-open]').click();await settle();
 const details=panel.querySelector('[data-skill-details]');assert.equal(details.hidden,false);assert.equal(details.querySelectorAll('img,script').length,0);
 assert.match(details.querySelector('.skill-instructions a').href,/\/api\/v1\/admin\/skill-files\/11111111/);
 assert.equal(details.querySelectorAll('.skill-instructions a')[1].hasAttribute('href'),false);
 details.querySelector('button').click();assert.equal(details.hidden,true);
 panel.querySelector('[data-skill-toggle]').click();await settle();assert.equal(skill.enabled,false);
 panel.querySelector('[data-skill-delete]').click();await settle();assert.match(skills.textContent,/пока не установлены/);dom.window.close();
});
test('one upload action checks and installs the selected snapshot, guarding replacement',async()=>{
 let installed=false;const confirmations=[];
 const {dom,panel,w,calls}=setup(async(url)=>{
  if(url==='/skills')return {items:installed?[{id:'file-style',enabled:true,description:'Neutral method'}]:[]};
  if(url==='/skills/packages?preview=true')return {id:'file-style',digest:'new',existing:{digest:'old'},compatibility:{installable:true}};
  if(url==='/skills/packages?replace_digest=old'){installed=true;return {id:'file-style'};}
 },message=>{confirmations.push(message);return true;});await settle();
 const form=panel.querySelector('[data-skill-package-form]');assert.equal(form.children.length,2);assert.equal(form.querySelector('button').textContent,'Установить пакет');
 upload(w,panel);await settle();assert.equal(installed,true);assert.equal(calls.filter(c=>c.options.method==='POST').length,2);assert.match(confirmations[0],/file-style/);
 assert.equal(panel.querySelector('[data-skill-open]').dataset.skillOpen,'file-style');assert.match(panel.querySelector('[data-skill-upload-message]').textContent,/сохранён/);dom.window.close();
});
test('incompatible uploads and obsolete file checks cannot install',async()=>{
 let resolve;const {dom,panel,w,calls}=setup(async url=>url==='/skills/packages?preview=true'?new Promise(r=>resolve=r):undefined);await settle();
 upload(w,panel);panel.querySelector('[data-skill-upload]').dispatchEvent(new w.Event('change'));resolve({id:'obsolete',digest:'old',compatibility:{installable:true}});await settle();
 assert.equal(calls.some(c=>c.url==='/skills/packages'),false);
 upload(w,panel);resolve({compatibility:{installable:false,issues:['Scripts forbidden']}});await settle();assert.match(panel.querySelector('[data-skill-upload-message]').textContent,/Scripts forbidden/);
 assert.equal(calls.some(c=>c.url==='/skills/packages'),false);assert.equal(panel.querySelector('[data-skill-install]').disabled,false);dom.window.close();
});
test('catalog modal accepts GitHub shorthand and retains proxy controls without requesting a PAT',async()=>{
 let catalogs=[];const {dom,panel,w,calls}=setup(async(url,options)=>{
  if(url==='/skill-catalogs'&&options.method==='POST'){const body=JSON.parse(options.body);catalogs=[{id:'shared',name:body.name,url:body.url,status:'ready',proxy:body.proxy}];return catalogs[0];}
  if(url==='/skill-catalogs')return {items:catalogs};
  if(url.endsWith('/items'))return {catalog:catalogs[0],items:[]};
 });await settle();panel.querySelector('[data-skill-tab="install"]').click();
 const dialog=panel.querySelector('[data-catalog-dialog]');assert.equal(dialog.hasAttribute('open'),false);
 panel.querySelector('[data-catalog-add]').click();assert.equal(dialog.hasAttribute('open'),true);
 const form=panel.querySelector('[data-catalog-form]');assert.equal(form.querySelector('[name="access_token"]'),null);assert.equal(form.querySelector('[name="plugin_id"]'),null);
 form.elements.url.value='not-a-url';form.dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
 assert.equal(calls.some(c=>c.url==='/skill-catalogs'&&c.options.method==='POST'),false);assert.match(form.querySelector('[role="alert"]').textContent,/Укажите URL/);
 form.elements.url.value='example/skills';form.elements.proxy_mode.value='custom';form.elements.proxy_mode.dispatchEvent(new w.Event('change'));
 form.elements.proxy_url.value='http://proxy.example.test:8080';form.elements.proxy_auth_mode.value='basic';form.elements.proxy_username.value='synthetic';form.elements.proxy_password.value='secret';
 form.dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
 const body=JSON.parse(calls.find(c=>c.url==='/skill-catalogs'&&c.options.method==='POST').options.body);
 assert.equal(body.url,'https://github.com/example/skills');assert.equal(body.name,'example/skills');assert.equal(body.access_token,undefined);assert.equal(body.proxy.password,'secret');assert.equal(dialog.hasAttribute('open'),false);
 panel.querySelector('[data-catalog-back]').click();panel.querySelector('[data-catalog-action="edit"]').click();assert.equal(form.elements.url.value,'https://github.com/example/skills');dom.window.close();
});
test('GitLab URL reuses the configured source and missing access stays an inline modal error',async()=>{
 const {dom,panel,w,calls}=setup(async(url,options)=>{
  if(url==='/skill-catalog-providers')return {items:[{id:'existing-source',label:'Configured GitLab',origin:'https://gitlab.example.test'}]};
  if(url==='/skill-catalogs'&&options.method==='POST')throw Error('Подключите источник GitLab');
 });await settle();panel.querySelector('[data-skill-tab="install"]').click();panel.querySelector('[data-catalog-add]').click();
 const form=panel.querySelector('[data-catalog-form]');form.elements.url.value='https://gitlab.example.test/team/methods';form.elements.url.dispatchEvent(new w.Event('input'));
 assert.match(panel.querySelector('[data-catalog-provider]').textContent,/Configured GitLab/);
 form.dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();assert.equal(panel.querySelector('[data-catalog-dialog]').hasAttribute('open'),true);assert.match(form.querySelector('[role="alert"]').textContent,/источник GitLab/);
 assert.equal(form.querySelector('[name="access_token"]'),null);const body=JSON.parse(calls.find(c=>c.options.method==='POST').options.body);assert.equal(body.plugin_id,undefined);assert.equal(body.access_token,undefined);dom.window.close();
});
test('catalog tables install and remove shared skills, mark installed rows and retain incompatible deletion',async()=>{
 const catalog={id:'shared',name:'Shared methods',url:'https://github.com/example/methods',status:'ready'};let installed=[];
 const {dom,panel,calls}=setup(async(url,options)=>{
  if(url==='/skills')return {items:installed};if(url==='/skill-catalogs')return {items:[catalog]};
  if(url.endsWith('/items'))return {catalog,items:[{item_key:'safe',name:'catalog-style',description:'Neutral method',digest:'new',installed:installed.find(s=>s.id==='catalog-style'),compatibility:{installable:true,ready:true}},{item_key:'blocked',name:'blocked-script',description:'Needs adaptation',installed:installed.find(s=>s.id==='blocked-script'),compatibility:{installable:false,issues:['Scripts forbidden']}}]};
  if(url.endsWith('/preview'))return {id:'catalog-style',digest:'new',compatibility:{installable:true}};
  if(url.endsWith('/install')){installed=[{id:'catalog-style',description:'Neutral method',enabled:true,digest:'new'}];return installed[0];}
  if(url==='/skills/catalog-style'&&options.method==='DELETE'){installed=[];return null;}
  if(url==='/skills/catalog-style')return {...installed[0],instructions:'# Installed method',files:[]};
  if(url==='/skills/blocked-script'&&options.method==='DELETE'){installed=[];return null;}
 });await settle();panel.querySelector('[data-skill-tab="install"]').click();panel.querySelector('[data-catalog-action="view"]').click();await settle();
 assert.equal(panel.querySelectorAll('tbody tr').length,2);assert.equal(panel.querySelector('[data-catalog-item="blocked"]').disabled,true);
 panel.querySelector('[data-catalog-item="safe"]').click();await settle();await settle();
 assert.deepEqual(JSON.parse(calls.find(c=>c.url.endsWith('/install')).options.body),{digest:'new'});
 assert.equal(panel.querySelector('[data-catalog-row="safe"]').classList.contains('is-installed'),true);
 assert.equal(panel.querySelector('[data-catalog-item="safe"]').textContent,'Удалить');assert.ok(panel.querySelector('[data-skill-open="catalog-style"]'));
 panel.querySelector('[data-skill-tab="skills"]').click();panel.querySelector('[data-skill-open="catalog-style"]').click();await settle();
 assert.equal(panel.querySelector('[data-skill-details]').hidden,false);panel.querySelector('[data-skill-tab="install"]').click();
 panel.querySelector('[data-catalog-item="safe"]').click();await settle();assert.equal(panel.querySelector('[data-catalog-row="safe"]').classList.contains('is-installed'),false);assert.equal(panel.querySelector('[data-catalog-item="safe"]').textContent,'Установить');assert.equal(panel.querySelector('[data-skill-open]'),null);
 assert.equal(panel.querySelector('[data-skill-details]').hidden,true);assert.equal(panel.querySelector('[data-skill-list]').hidden,false);
 installed=[{id:'blocked-script',description:'Previously imported',enabled:true}];panel.querySelector('[data-catalog-back]').click();panel.querySelector('[data-catalog-action="view"]').click();await settle();
 assert.equal(panel.querySelector('[data-catalog-item="blocked"]').disabled,false);assert.equal(panel.querySelector('[data-catalog-item="blocked"]').textContent,'Удалить');
 panel.querySelector('[data-catalog-item="blocked"]').click();await settle();assert.equal(installed.length,0);dom.window.close();
});
test('a late catalog response cannot replace a newer selection',async()=>{
 const catalogs=[{id:'first',name:'First',status:'ready'},{id:'second',name:'Second',status:'ready'}];let resolve;
 const {dom,panel}=setup(async url=>{
  if(url==='/skill-catalogs')return {items:catalogs};
  if(url==='/skill-catalogs/first/items')return new Promise(r=>resolve=r);
  if(url==='/skill-catalogs/second/items')return {catalog:catalogs[1],items:[]};
 });await settle();panel.querySelector('[data-skill-tab="install"]').click();panel.querySelector('[data-catalog-action="view"][data-catalog-id="first"]').click();panel.querySelector('[data-catalog-action="view"][data-catalog-id="second"]').click();await settle();
 resolve({catalog:catalogs[0],items:[]});await settle();assert.equal(panel.querySelector('[data-catalog-items] h4').textContent,'Second');dom.window.close();
});

test('a newly added catalog fills its table after the automatic scan finishes',async()=>{
 let catalog,ready=false,poll;
 const {dom,panel,w}=setup(async(url,options)=>{
  if(url==='/skill-catalogs'&&options.method==='POST'){catalog={id:'automatic',name:'Shared methods',url:'https://github.com/example/methods',status:'pending'};return catalog;}
  if(url==='/skill-catalogs')return {items:catalog?[{...catalog,status:ready?'ready':'pending'}]:[]};
  if(url.endsWith('/items'))return {catalog:{...catalog,status:ready?'ready':'pending'},items:ready?[{item_key:'safe',name:'neutral-method',description:'Neutral summary',compatibility:{installable:true,ready:true}}]:[]};
 });await settle();w.setTimeout=callback=>{poll=callback;return 1;};
 panel.querySelector('[data-skill-tab="install"]').click();panel.querySelector('[data-catalog-add]').click();
 const form=panel.querySelector('[data-catalog-form]');form.elements.url.value='example/methods';form.dispatchEvent(new w.Event('submit',{cancelable:true}));await settle();
 assert.equal(panel.querySelectorAll('tbody tr').length,0);assert.equal((panel.querySelector('[data-catalog-items]').textContent.match(/Сканирование каталога…/g)||[]).length,1);
 ready=true;poll();await settle();assert.equal(panel.querySelectorAll('tbody tr').length,1);assert.equal(panel.querySelector('[data-catalog-item="safe"]').disabled,false);dom.window.close();
});
