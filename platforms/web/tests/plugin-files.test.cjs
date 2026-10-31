const test=require('node:test');
const assert=require('node:assert/strict');
const {JSDOM}=require('jsdom');
const fs=require('node:fs');
const source=fs.readFileSync(require.resolve('../public/assets/plugin-files.js'),'utf8');
const tick=()=>new Promise(resolve=>setTimeout(resolve,0));
test('plugin files UI grants folders explicitly and escapes filenames',async()=>{
 const dom=new JSDOM('<!doctype html><body></body>',{runScripts:'outside-only',url:'https://example.test/admin/'});
 const w=dom.window;
 w.HTMLDialogElement.prototype.showModal=function(){this.open=true;};
 w.HTMLDialogElement.prototype.close=function(){this.dispatchEvent(new w.Event('close'));};
 w.confirm=()=>true;w.eval(source);
 const calls=[],project='11111111-1111-4111-8111-111111111111';
 let policy={project_ids:[],default_project_id:null};
 const request=async(url,options)=>{
  calls.push({url,options});
  if(options?.method==='PUT'){policy=JSON.parse(options.body);return policy;}
  return {items:[{id:'22222222-2222-4222-8222-222222222222',filename:'<img src=x onerror=alert(1)>.docx',size_bytes:1024,storage_kind:'temporary'}],next_offset:null,projects:[{id:project,name:'Synthetic project'}],storage:policy};
 };
 const escapeText=value=>String(value).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 const dialog=await w.SecretaryPluginFiles.open({id:'synthetic',request,tr:s=>s,escapeText});
 assert.equal(dialog.querySelectorAll('img').length,0);
 assert.equal(dialog.querySelector('a').textContent,'<img src=x onerror=alert(1)>.docx');
 assert.match(dialog.querySelector('a').href,/\/api\/v1\/files\/2222.*\/download$/);
 dialog.querySelector('[name=destination]').value=project;
 dialog.querySelector('form').dispatchEvent(new w.Event('submit',{cancelable:true}));await tick();
 assert.match(dialog.querySelector('[data-error]').textContent,/Сначала разрешите/);
 assert.equal(calls.filter(c=>c.options?.method==='PUT').length,0);
 dialog.querySelector('[name=projects]').options[0].selected=true;
 dialog.querySelector('form').dispatchEvent(new w.Event('submit',{cancelable:true}));await tick();
 assert.deepEqual(policy,{project_ids:[project],default_project_id:project});
 dialog.querySelector('[data-close]').click();assert.equal(w.document.querySelector('dialog'),null);
 dom.window.close();
});
