const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require('jsdom');
function fixture(t){
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost/app/',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.getElementById('host'),calls=[],errors=[];
 let data={preview_id:'draft-1',context_ref:{id:'context-1',revision:2},title:'Synthetic presentation',pages:[{page_key:'first',position:0,title:'Первый <слайд>',notes:'Заметки',image_url:'/api/v1/chat/sessions/test/previews/draft/pages/first'},{page_key:'second',position:1,title:'Второй слайд',image_url:'/api/v1/chat/sessions/test/previews/draft/pages/second'}]};
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const controller=w.SecretaryChatPreviews.create({host,onError:e=>errors.push(e),api:async(url,options={})=>{calls.push({url,options});return {items:[data]};}});
 t.after(()=>controller.destroy());return {w,host,controller,calls,errors,get data(){return data;},set data(value){data=value;}};
}
test('chat shows raster pages and notes without deciding approval or starting assembly',async t=>{
 const f=fixture(t);await f.controller.refresh('session-a');
 assert.equal(f.host.querySelector('figcaption').textContent,'Первый <слайд>');assert.equal(f.host.querySelector('слайд'),null);assert.match(f.host.textContent,/Версия 2/);
 assert.equal(f.host.querySelector('details p').textContent,'Заметки');assert.equal(f.host.querySelector('[data-preview-action]'),null);
 f.host.querySelector('[data-preview-page="1"]').click();assert.equal(f.host.querySelector('figcaption').textContent,'Второй слайд');
 assert.equal(f.calls.length,1);assert.ok(f.calls.every(c=>!c.options.method));assert.doesNotMatch(f.host.textContent,/Утвердить|Создать PPTX/);
});
test('refresh preserves selected page and switching session clears previous previews',async t=>{
 const f=fixture(t);await f.controller.refresh('session-a');f.host.querySelector('[data-preview-page="1"]').click();await f.controller.refresh();assert.equal(f.host.querySelector('figcaption').textContent,'Второй слайд');
 f.controller.selectSession('session-b');assert.equal(f.host.hidden,true);f.data={...f.data,preview_id:'draft-2',title:'Other session'};await f.controller.refresh();assert.match(f.host.textContent,/Other session/);assert.equal(f.host.querySelector('[data-preview-id="draft-1"]'),null);
});
test('late response cannot replace previews from another session',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost',runScripts:'outside-only'});t.after(()=>dom.window.close());const host=dom.window.document.querySelector('div');dom.window.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));let resolve;
 const c=dom.window.SecretaryChatPreviews.create({host,api:()=>new Promise(r=>resolve=r)});t.after(()=>c.destroy());const pending=c.refresh('a');c.selectSession('b');resolve({items:[{preview_id:'old',title:'Old session',pages:[]}]});await pending;assert.equal(host.hidden,true);assert.doesNotMatch(host.textContent,/Old session/);
});
