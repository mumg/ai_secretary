const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {JSDOM}=require('jsdom');

test('readable fallback escapes the full source and copies its exact text',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.querySelector('div'),text='flowchart LR\n A[<script>alert(1)</script>] --> B[Учебный текст]\n';let copied;
 Object.defineProperty(w.navigator,'clipboard',{value:{writeText:async value=>{copied=value;}}});
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const item={preview_id:'text-preview',format:'text',language:'mermaid',text_url:'/api/v1/chat/sessions/s/previews/p/text',source_file:{id:'f',filename:'sample.mmd',download_url:'/api/v1/files/f/download'},pages:[]};
 const c=w.SecretaryChatPreviews.create({host,api:async url=>url.endsWith('/text')?{text}:{items:[item]}});t.after(()=>c.destroy());
 await c.refresh('s');await new Promise(r=>setImmediate(r));
 assert.equal(host.querySelector('pre code').textContent,text);assert.equal(host.querySelector('script'),null);assert.equal(host.querySelector('img'),null);
 host.querySelector('[data-preview-copy]').click();await new Promise(r=>setImmediate(r));
 assert.equal(copied,text);assert.match(host.querySelector('[data-preview-copy]').textContent,/Скопировано/);
 assert.equal(host.querySelector('[download="sample.mmd"]').getAttribute('href'),'/api/v1/files/f/download');
});

test('download fallback offers the saved file without claiming a raster preview',async t=>{
 const f=fixture(t);f.data={preview_id:'file-preview',format:'download',source_file:{id:'f',filename:'sample.drawio',download_url:'/api/v1/files/f/download'},pages:[]};
 await f.controller.refresh('s');assert.match(f.host.querySelector('.preview-file-download').textContent,/Скачать файл.*sample.drawio/);
 assert.equal(f.host.querySelector('img'),null);assert.equal(f.host.querySelector('pre'),null);assert.equal(f.host.querySelector('[data-preview-copy]'),null);assert.equal(f.calls.length,1);
});

test('late text response cannot appear after switching conversations',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.querySelector('div');let resolve;
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const c=w.SecretaryChatPreviews.create({host,api:async url=>url.endsWith('/text')?new Promise(r=>resolve=r):{items:[{preview_id:'p',format:'text',text_url:'/api/v1/chat/sessions/a/previews/p/text',pages:[]}]}});t.after(()=>c.destroy());
 await c.refresh('a');c.selectSession('b');resolve({text:'Содержимое другого учебного чата'});await new Promise(r=>setImmediate(r));
 assert.equal(host.hidden,true);assert.doesNotMatch(host.textContent,/Содержимое другого/);
});

test('clipboard failure stays retryable and reports a safe message',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.querySelector('div'),errors=[];
 Object.defineProperty(w.navigator,'clipboard',{value:{writeText:async()=>{throw Error('private clipboard diagnostic');}}});
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const c=w.SecretaryChatPreviews.create({host,onError:e=>errors.push(e),api:async url=>url.endsWith('/text')?{text:'Учебный текст'}:{items:[{preview_id:'p',format:'text',text_url:'/api/v1/chat/sessions/a/previews/p/text',pages:[]}]}});t.after(()=>c.destroy());
 await c.refresh('a');await new Promise(r=>setImmediate(r));host.querySelector('[data-preview-copy]').click();await new Promise(r=>setImmediate(r));
 assert.deepEqual(errors,['Не удалось скопировать текст']);assert.equal(host.querySelector('[data-preview-copy]').disabled,false);
});
function fixture(t){
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost/app/',runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.getElementById('host'),calls=[],errors=[];
 let data={preview_id:'draft-1',context_ref:{id:'context-1',revision:2},title:'Synthetic presentation',pages:[{page_key:'first',position:0,title:'Первый <слайд>',notes:'Заметки',image_url:'/api/v1/chat/sessions/test/previews/draft/pages/first'},{page_key:'second',position:1,title:'Второй слайд',image_url:'/api/v1/chat/sessions/test/previews/draft/pages/second'}]};
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const controller=w.SecretaryChatPreviews.create({host,onError:e=>errors.push(e),api:async(url,options={})=>{calls.push({url,options});return {items:[data]};}});
 t.after(()=>controller.destroy());return {w,host,controller,calls,errors,get data(){return data;},set data(value){data=value;}};
}
test('editor save refreshes the main chat preview, revision and download; render failure never shows the old PNG as current', async t => {
 const f=fixture(t), file={id:'current-file',download_url:'/api/v1/files/current-file/download',filename:'sample.example',editor:{document_id:'doc'}};
 f.data={...f.data,source_file:file,display_revision:1,pages:[{position:0,title:'Before',image_url:'/old.png'}]};
 await f.controller.refresh('session-a');
 f.data={...f.data,display_revision:2,preview_pending:true,pages:[]};
 f.w.dispatchEvent(new f.w.CustomEvent('secretary-editor-saved',{detail:{file}}));
 await new Promise(resolve=>setImmediate(resolve));
 assert.match(f.host.textContent,/Версия 2/);assert.equal(f.host.querySelector('[data-preview-image]'),null);
 assert.equal(f.host.querySelector('[data-preview-regenerate]'),null);
 assert.ok(f.host.querySelector('.preview-hourglass'));
 f.w.dispatchEvent(new f.w.CustomEvent('secretary-editor-preview',{detail:{file,error:'Invalid editor response'}}));
 await new Promise(resolve=>setImmediate(resolve));
 assert.ok(f.host.querySelector('.preview-render-error'));
 assert.match(f.host.querySelector('[role="status"]').title,/Invalid editor response/);
 assert.equal(f.host.querySelector('.preview-hourglass'),null);
 assert.equal(f.host.querySelector('[data-preview-image]'),null);
 f.data={...f.data,preview_pending:false,pages:[{position:0,title:'After',image_url:'/new.png'}]};
 f.w.dispatchEvent(new f.w.CustomEvent('secretary-editor-preview',{detail:{file}}));
 await new Promise(resolve=>setImmediate(resolve));
 assert.equal(f.host.querySelector('[data-preview-image]').getAttribute('src'),'/new.png');
 assert.equal(f.host.querySelector('.preview-save-image').getAttribute('href'),'/new.png');
 await f.controller.refresh();assert.equal(f.host.querySelector('img').getAttribute('src'),'/new.png');
});
test('missing preview is generated automatically without duplicate polling requests or a refresh button',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.querySelector('div'),posts=[];let finish;
 let item={preview_id:'p',source_file:{id:'f',filename:'hidden.example',download_url:'/source',editor:{document_id:'doc'}},preview_pending:true,pages:[]};
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const c=w.SecretaryChatPreviews.create({host,api:async(url,options)=>{
  if(options?.method==='POST'){posts.push(url);await new Promise(r=>finish=r);item={...item,preview_pending:false,pages:[{position:0,title:'Page',image_url:'/new.png'}]};return {};}
  return {items:[item]};
 }});t.after(()=>c.destroy());
 await c.refresh('s');await c.refresh();
 assert.equal(posts.length,1);assert.ok(host.querySelector('.preview-hourglass'));
 assert.equal(host.querySelector('[data-preview-regenerate]'),null);assert.equal(host.querySelector('h3'),null);
 assert.doesNotMatch(host.textContent,/hidden.example|Исходник изменён|Обновить предпросмотр/);
 finish();await new Promise(r=>setImmediate(r));await new Promise(r=>setImmediate(r));
 assert.equal(host.querySelector('img').getAttribute('src'),'/new.png');assert.equal(host.querySelector('.preview-hourglass'),null);
 let opened;w.SecretaryPluginEditors={open:id=>opened=id};host.querySelector('[data-preview-edit]').click();assert.equal(opened,'f');
 assert.equal(host.querySelector('[download="hidden.example"]').getAttribute('href'),'/source');
 assert.equal(host.querySelector('.preview-save-image').getAttribute('href'),'/new.png');
});
test('chat shows raster pages and notes without deciding approval or starting assembly',async t=>{
 const f=fixture(t);await f.controller.refresh('session-a');
 assert.equal(f.host.querySelector('figcaption span').textContent,'Первый <слайд>');assert.equal(f.host.querySelector('слайд'),null);assert.match(f.host.textContent,/Версия 2/);
 assert.equal(f.host.querySelector('.preview-save-image').getAttribute('href'),f.host.querySelector('img').getAttribute('src'));assert.equal(f.host.querySelector('.preview-save-image').getAttribute('download'),'Первый _слайд_.png');
 assert.equal(f.host.querySelector('.preview-render-note'),null);assert.doesNotMatch(f.host.textContent,/Отображение шрифтов и диаграмм в PowerPoint/);
 assert.equal(f.host.querySelector('details p').textContent,'Заметки');assert.equal(f.host.querySelector('[data-preview-action]'),null);
 f.host.querySelector('[data-preview-step="1"]').click();assert.equal(f.host.querySelector('figcaption span').textContent,'Второй слайд');
 assert.equal(f.calls.length,1);assert.ok(f.calls.every(c=>!c.options.method));assert.doesNotMatch(f.host.textContent,/Утвердить|Создать PPTX/);
});
test('refresh preserves selected page and switching session clears previous previews',async t=>{
 const f=fixture(t);await f.controller.refresh('session-a');f.host.querySelector('[data-preview-step="1"]').click();await f.controller.refresh();assert.equal(f.host.querySelector('figcaption span').textContent,'Второй слайд');
 f.controller.selectSession('session-b');assert.equal(f.host.hidden,true);f.data={...f.data,preview_id:'draft-2',title:'Other session'};await f.controller.refresh();assert.ok(f.host.querySelector('[data-preview-id="draft-2"]'));assert.equal(f.host.querySelector('[data-preview-id="draft-1"]'),null);
});
test('late response cannot replace previews from another session',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{url:'http://localhost',runScripts:'outside-only'});t.after(()=>dom.window.close());const host=dom.window.document.querySelector('div');dom.window.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));let resolve;
 const c=dom.window.SecretaryChatPreviews.create({host,api:()=>new Promise(r=>resolve=r)});t.after(()=>c.destroy());const pending=c.refresh('a');c.selectSession('b');resolve({items:[{preview_id:'old',title:'Old session',pages:[]}]});await pending;assert.equal(host.hidden,true);assert.doesNotMatch(host.textContent,/Old session/);
});
test('previews stay between the earlier and later messages after rerender and reload',async t=>{
 const dom=new JSDOM('<div id="timeline"><article data-request-id="one"><div data-chat-message-at="2026-01-01T10:00:00Z">before</div><div data-chat-message-at="2026-01-01T10:00:02Z">after</div><div class="answer">final</div></article><article data-request-id="two">next question</article></div><div id="host"></div>',{runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.getElementById('host'),timeline=w.document.getElementById('timeline');
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const c=w.SecretaryChatPreviews.create({host,timeline,api:async()=>({items:[{preview_id:'p2',request_id:'one',created_at:'2026-01-01T10:00:01.5Z',pages:[]},{preview_id:'p1',request_id:'one',created_at:'2026-01-01T10:00:01Z',pages:[{position:0,title:'first',image_url:'/image'},{position:1,title:'second',image_url:'/image2'}]}]})});t.after(()=>c.destroy());
 await c.refresh('session');
 const order=()=>[...timeline.querySelector('[data-request-id="one"]').children].map(e=>e.dataset.previewId||e.textContent);
 assert.deepEqual(order(),['before','p1','p2','after','final']);
 timeline.querySelector('[data-preview-id="p1"] [data-preview-step="1"]').click();assert.equal(timeline.querySelector('img').getAttribute('src'),'/image2');
 c.render();assert.deepEqual(order(),['before','p1','p2','after','final']);
 timeline.querySelectorAll('[data-preview-id]').forEach(el=>el.remove());await c.refresh();c.render();assert.deepEqual(order(),['before','p1','p2','after','final']);
 c.selectSession('other');assert.equal(timeline.querySelector('[data-preview-id]'),null);
});

test('one-page preview has no page picker and fifty pages use only two navigation buttons',async t=>{
 const f=fixture(t);f.data={...f.data,pages:[f.data.pages[0]]};await f.controller.refresh('session-a');
 assert.equal(f.host.querySelector('.preview-pages'),null);
 f.data={...f.data,pages:Array.from({length:50},(_,i)=>({page_key:`p${i}`,position:i,title:`Учебная страница ${i+1}`,image_url:`/page/${i+1}`}))};await f.controller.refresh();
 assert.equal(f.host.querySelectorAll('.preview-pages button').length,2);assert.equal(f.host.querySelectorAll('option').length,50);
 assert.equal(f.host.querySelector('[data-preview-step="-1"]').disabled,true);
 const select=f.host.querySelector('[data-preview-select]');select.value='49';select.dispatchEvent(new f.w.Event('change',{bubbles:true}));
 assert.equal(f.host.querySelector('img').getAttribute('src'),'/page/50');assert.equal(f.host.querySelector('.preview-page-count').textContent,'50 / 50');
 assert.equal(f.host.querySelector('[data-preview-step="1"]').disabled,true);assert.equal(f.w.document.activeElement,f.host.querySelector('[data-preview-select]'));
 f.host.querySelector('[data-preview-step="-1"]').click();await f.controller.refresh();
 assert.equal(f.host.querySelector('img').getAttribute('src'),'/page/49');assert.equal(f.host.querySelector('.preview-page-count').textContent,'49 / 50');
 f.data={...f.data,pages:[f.data.pages[0]]};await f.controller.refresh();assert.equal(f.host.querySelector('.preview-pages'),null);assert.equal(f.host.querySelector('img').getAttribute('src'),'/page/1');
});

test('text loading failure hides transport diagnostics',async t=>{
 const dom=new JSDOM('<div id="host"></div>',{runScripts:'outside-only'});t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.querySelector('div');
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 const c=w.SecretaryChatPreviews.create({host,api:async url=>{
  if(url.endsWith('/text'))throw Error('SQL 42703 secret diagnostic');
  return {items:[{preview_id:'p',format:'text',text_url:'/api/v1/chat/sessions/s/previews/p/text',pages:[]}]};
 }});t.after(()=>c.destroy());
 await c.refresh('s');await new Promise(r=>setImmediate(r));
 assert.equal(host.querySelector('[role="alert"]').textContent,'Не удалось загрузить текст');
 assert.doesNotMatch(host.textContent,/SQL|secret|42703/);
 assert.equal(host.querySelector('[data-preview-copy]').disabled,true);
});

test('saved slide images appear once when the same turn has a gallery',async t=>{
 const dom=new JSDOM('<div id="timeline"><article data-request-id="one"><div class="answer"></div></article></div><div id="host"></div>',{runScripts:'outside-only'});
 t.after(()=>dom.window.close());
 const w=dom.window,host=w.document.getElementById('host'),timeline=w.document.getElementById('timeline'),answer=timeline.querySelector('.answer');
 const image=n=>`<span class="chat-inline-image"><img alt="Слайд ${n}" src="/${n}.png"></span>`;
 answer.innerHTML=`<p>${image(1)}</p><p>${image(2)}</p><p>Комментарий ${image(2)}</p><p>${image(3)}</p>`;
 const item={preview_id:'p',request_id:'one',pages:[1,2].map(n=>({position:n-1,image_url:'/preview/'+n,download_url:'/'+n+'.png'}))};
 w.eval(fs.readFileSync(path.join(__dirname,'../public/assets/chat-previews.js'),'utf8'));
 let items=[item];
 const c=w.SecretaryChatPreviews.create({host,timeline,api:async()=>({items})});t.after(()=>c.destroy());
 await c.refresh('s');
 const visible=()=>[...answer.children].map(p=>!p.hidden);
 assert.deepEqual(visible(),[false,false,true,true]);
 timeline.querySelector('[data-preview-step="1"]').click();
 assert.deepEqual(visible(),[false,false,true,true]);
 items=[];await c.refresh();
 assert.deepEqual(visible(),[true,true,true,true]);
});
