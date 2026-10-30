const test=require('node:test');
const assert=require('node:assert/strict');
const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const source=fs.readFileSync(require.resolve('../public/assets/skills.js'),'utf8');
const tick=()=>new Promise(resolve=>setTimeout(resolve,0));
function setup(api){
 const dom=new JSDOM('<!doctype html><body><section id="panel"></section></body>',{runScripts:'outside-only',url:'https://example.test/admin/'});
 dom.window.markdownit=require('markdown-it');dom.window.eval(source);
 const panel=dom.window.document.getElementById('panel');
 dom.window.SecretarySkills.mount(panel,{api,confirm:()=>true,tr:(s,...v)=>s.replace(/\{(\d+)\}/g,(_,n)=>v[n])});
 return {dom,panel,w:dom.window};
}
function upload(w,panel,name='sample.secretary-skill'){
 const input=panel.querySelector('input');
 Object.defineProperty(input,'files',{value:[new w.File(['synthetic'],name)],configurable:true});
 input.dispatchEvent(new w.Event('change'));
 panel.querySelector('form').dispatchEvent(new w.Event('submit',{cancelable:true}));
}
test('skills preview, update, resources, toggle and deletion',async()=>{
 const id='synthetic-style',fileID='11111111-1111-4111-8111-111111111111';
 const skill={id,description:'<img src=x onerror=alert(1)>',enabled:true,digest:'old',requirements:{tools:[]},dependencies:{missing_tools:[]},instructions:'# Style\n\n[Theme](assets/theme.json)\n\n[Bad](../../elsewhere)\n\n![Remote](https://example.test/tracker.png)\n\n<script>alert(1)</script>',files:[{id:fileID,path:'assets/theme.json',size_bytes:23}]};
 const calls=[];let items=[skill];
 const {dom,panel,w}=setup(async(url,options={})=>{
  calls.push({url,options});
  if(url==='/skills/packages?preview=true')return {...skill,existing:{digest:'old'},files:[{path:'assets/theme.json',size_bytes:23}]};
  if(url==='/skills/packages?replace_digest=old')return {...skill,digest:'new'};
  if(options.method==='PATCH'){skill.enabled=JSON.parse(options.body).enabled;return skill;}
  if(options.method==='DELETE'){items=[];return null;}
  if(url==='/skills/'+id)return skill;
  if(url==='/skills')return {items};
  throw Error('Unexpected request '+url);
 });
 await tick();
 assert.equal(panel.querySelectorAll('img,script').length,0);
 upload(w,panel);await tick();
 assert.equal(calls.filter(c=>c.options.method==='POST').length,1,'Preview must not install');
 assert.equal(panel.querySelector('[data-skill-preview] h1').textContent,'Style');
 assert.equal(panel.querySelector('[data-skill-preview] a').hasAttribute('href'),false,'Uninstalled resources must not navigate');
 panel.querySelector('[data-skill-install]').click();await tick();
 assert.equal(calls.at(-2).url,'/skills/packages?replace_digest=old');
 assert.match(panel.querySelector('[data-skill-message]').textContent,/сохранён/);
 panel.querySelector('[data-skill-open]').click();await tick();
 const details=panel.querySelector('[data-skill-details]');
 assert.equal(details.hidden,false);
 assert.equal(details.querySelectorAll('img,script').length,0,'Untrusted HTML/images must not execute or fetch');
 assert.match(details.querySelector('.skill-instructions a').href,/\/api\/v1\/admin\/skill-files\/11111111/);
 assert.equal(details.querySelectorAll('.skill-instructions a')[1].hasAttribute('href'),false);
 details.querySelector('button').click();assert.equal(details.hidden,true);
 panel.querySelector('[data-skill-toggle]').click();await tick();assert.equal(skill.enabled,false);
 panel.querySelector('[data-skill-delete]').click();await tick();assert.equal(items.length,0);
 assert.match(panel.querySelector('[data-skill-list]').textContent,/пока не установлены/);
 dom.window.close();
});
test('changing the selected package discards an older pending preview',async()=>{
 let resolve;
 const {dom,panel,w}=setup(async url=>url==='/skills'?{items:[]}:new Promise(r=>resolve=r));
 await tick();upload(w,panel);
 panel.querySelector('input').dispatchEvent(new w.Event('change'));
 resolve({id:'obsolete',requirements:{tools:[]}});await tick();
 assert.equal(panel.querySelector('[data-skill-preview]').hidden,true);
 assert.equal(panel.querySelector('[data-skill-install]'),null);
 dom.window.close();
});
