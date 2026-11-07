const test = require('node:test'), assert = require('node:assert/strict'), fs = require('node:fs'), path = require('node:path');
const {JSDOM} = require('jsdom');
const tick = () => new Promise(resolve => setImmediate(resolve));
function fixture(t, api) {
  const dom = new JSDOM('<button id="skills"></button>', {url:'http://localhost/app/',runScripts:'outside-only'});
  const w = dom.window;
  w.HTMLDialogElement.prototype.showModal = function(){this.open=true;};
  w.HTMLDialogElement.prototype.close = function(){this.open=false;};
  w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-skills.js'),'utf8'));
  let session = 'chat-a';
  const button=w.document.querySelector('button'),controller=w.SecretaryChatSkills.create({button,api,getSession:()=>session,ensureSession:async()=>session});
  t.after(()=>{controller.destroy();w.close();});
  return {w,button,controller,setSession(id){session=id;controller.selectSession(id);}};
}
const row=(id,active=false)=>({id,active,available:true,description:'Synthetic method'});
test('active checkboxes toggle only their conversation and roll back failed writes',async t=>{
  const calls=[];let items=[row('my-one',true),row('my-two')],fail=false;
  const f=fixture(t,async(url,opt={})=>{
    calls.push({url,opt});
    if(opt.method==='PUT'){
      if(fail)throw Error('Synthetic rejection');
      const id=url.split('/').at(-1),{active}=JSON.parse(opt.body);
      items=items.map(item=>item.id===id?{...item,active}:item);
    }
    return {items};
  });
  await f.controller.open();await tick();
  const input=id=>f.w.document.querySelector(`[data-skill-id="${id}"]`);
  assert.equal(input('my-one').checked,true);assert.equal(input('my-two').checked,false);
  input('my-two').click();await tick();
  assert.equal(input('my-two').checked,true);assert.equal(calls.at(-1).url,'/chat/sessions/chat-a/skills/my-two');
  assert.deepEqual(JSON.parse(calls.at(-1).opt.body),{active:true});
  fail=true;input('my-one').click();await tick();
  assert.equal(input('my-one').checked,true);assert.match(f.w.document.querySelector('[role=alert]').textContent,/Synthetic rejection/);
  f.setSession('chat-b');assert.equal(f.w.document.querySelector('dialog'),null);
});
test('unavailable skills explain why; markup stays text and late responses do not reopen closed dialogs',async t=>{
  let resolve;const f=fixture(t,()=>new Promise(r=>{resolve=r;}));
  await f.controller.open();
  resolve({items:[{...row('<img src=x onerror=bad>'),available:false,reason:'Missing tool'}]});await tick();
  assert.equal(f.w.document.querySelector('img'),null);assert.equal(f.w.document.querySelector('input').disabled,true);
  assert.match(f.w.document.querySelector('dialog').textContent,/Missing tool/);
  f.controller.close();assert.equal(f.button.getAttribute('aria-expanded'),'false');
  await f.controller.open();f.controller.close();resolve({items:[row('late')]});await tick();
  assert.equal(f.w.document.querySelector('dialog'),null);
});
test('a selected method with a missing dependency can be deselected to release its slot',async t=>{
  let items=[{...row('my-unavailable'),available:false,selected:true,reason:'Missing tool'}],write;
  const f=fixture(t,async(url,opt={})=>{
    if(opt.method==='PUT'){write=JSON.parse(opt.body);items=items.map(item=>({...item,selected:false}));}
    return {items};
  });
  await f.controller.open();await tick();
  f.w.document.querySelector('[aria-label="Снять выбор: my-unavailable"]').click();await tick();
  assert.deepEqual(write,{active:false});assert.equal(f.w.document.querySelector('[aria-label="Снять выбор: my-unavailable"]'),null);
});
