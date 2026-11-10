const {test}=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),{JSDOM}=require('jsdom');
const script=fs.readFileSync(path.join(__dirname,'../public/assets/object-chat.js'),'utf8');
const wait=()=>new Promise(r=>setTimeout(r,30));
function setup(t,handler){const dom=new JSDOM('<main id="detail"></main><div id="execution" data-execution-request="turn"></div>',{url:'http://localhost/app/',runScripts:'outside-only'});t.after(()=>dom.window.close());const w=dom.window;w.setInterval=()=>0;w.fetch=async(url,options={})=>({ok:true,json:async()=>handler(String(url),options)});w.eval(script);return w;}
for (const kind of ['task','thread']) test(`${kind} chat is collapsed at the bottom and keeps its draft on rerender and object switches`,async t=>{
 const calls=[];const w=setup(t,(url,o)=>{calls.push([url,o]);if(url.includes('/chat/sessions'))return o.method?{id:'session'}:[];return [];});const d=w.document,host=d.getElementById('detail'),api=w.SecretaryObjectChat;
 host.innerHTML='<article>Object details</article>';api.attach(host,{kind,id:'first'});assert.equal(host.lastElementChild.className,'object-chat');assert.equal(host.querySelector('details').open,false);assert.match(host.querySelector('summary').textContent,/Чат с AI/);
 const panel=host.querySelector('.object-chat'),input=panel.querySelector('textarea');input.value='Synthetic draft';panel.querySelector('details').open=true;await wait();host.innerHTML='<article>Updated object</article>';api.attach(host,{kind,id:'first'});assert.equal(host.lastElementChild,panel);assert.equal(input.value,'Synthetic draft');
 host.replaceChildren();api.attach(host,{kind,id:'second'});host.replaceChildren();api.attach(host,{kind,id:'first'});assert.equal(host.lastElementChild,panel);assert.equal(input.value,'Synthetic draft');assert.ok(calls.some(([u])=>u.includes(`context_type=${kind}&context_id=first`)));
});
test('object conversation has one composer and shows ordinary dialogue and progress',async t=>{
 let sent;const rows=[{id:'turn',query:'Synthetic request',status:'PROCESSING',messages:[{role:'assistant',content:'Choose a variant: <img src=x onerror=bad()>'},{role:'user',content:'Second variant'}],live:{message:'Waiting for a reply',steps:[]}}];
 const w=setup(t,(url,o)=>{if(url.includes('/chat/sessions'))return [{id:'session'}];if(o.method){sent=JSON.parse(o.body);return rows[0];}return rows;});
 const d=w.document,host=d.getElementById('detail');w.SecretaryObjectChat.attach(host,{kind:'thread',id:'thread'});host.querySelector('details').open=true;await wait();
 assert.equal(host.querySelectorAll('textarea').length,1);assert.equal(host.querySelectorAll('form').length,1);assert.equal(host.querySelector('[data-execution-control],[data-execution-update],[data-execution-review],.execution-panel'),null);assert.equal(host.querySelector('img'),null);assert.match(host.textContent,/Second variant/);assert.match(host.querySelector('.chat-progress').textContent,/Waiting for a reply/);
 const form=host.querySelector('form');form.elements.query.value='Pause this process';form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await wait();assert.deepEqual(sent,{session_id:'session',query:'Pause this process'});
});

test('reply suggestions send ordinary messages and disappear after any answer',async t=>{
 const sent=[],rows=[{id:'turn',query:'Synthetic request',status:'PROCESSING',messages:[],suggestions:[{label:'09:00',text:'Synthetic time — 09:00'}]}];
 const w=setup(t,(url,o)=>{if(url.includes('/chat/sessions'))return [{id:'session'}];if(o.method){sent.push(JSON.parse(o.body));rows[0].suggestions=[];return rows[0];}return rows;});
 const host=w.document.getElementById('detail');w.SecretaryObjectChat.attach(host,{kind:'thread',id:'thread'});const panel=host.querySelector('details');panel.open=true;await wait();
 assert.equal(host.querySelectorAll('[data-quick-reply]').length,1);host.querySelector('[data-quick-reply]').click();await wait();assert.equal(sent[0].query,'Synthetic time — 09:00');assert.equal(host.querySelector('[data-quick-reply]'),null);
 rows[0].suggestions=[{label:'10:00',text:'Synthetic time — 10:00'}];panel.open=false;await wait();panel.open=true;await wait();assert.equal(host.querySelector('[data-quick-reply]').textContent,'10:00');
 const form=host.querySelector('form');form.elements.query.value='Another day, please';form.dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));await wait();assert.equal(sent[1].query,'Another day, please');assert.equal(host.querySelector('[data-quick-reply]'),null);
 panel.open=false;await wait();panel.open=true;await wait();assert.equal(host.querySelector('[data-quick-reply]'),null);
});

test('work indicator ticks from request creation without replacing the composer or resetting on render',t=>{
 const calls=[],w=setup(t,(url)=>{calls.push(url);return [];});
 Object.defineProperty(w.document,'hidden',{value:false,configurable:true});
 const start=Date.parse('2026-11-05T09:00:00Z');let now=start+61000;w.Date.now=()=>now;
 const row={status:'PROCESSING',control_state:'RUNNING',work_state:'working',created_at:'2026-11-05T12:00:00+03:00'};
 const host=w.document.getElementById('detail');host.innerHTML=w.SecretaryObjectChat.workStateHTML(row)+'<textarea>Synthetic draft</textarea>';
 const clock=host.querySelector('time'),input=host.querySelector('textarea');input.focus();input.setSelectionRange(3,3);
 assert.match(host.textContent,/Работаю…/);assert.equal(clock.textContent,'01:01');
 now+=65000;w.SecretaryObjectChat.tickElapsed();
 assert.equal(clock.textContent,'02:06');assert.equal(host.querySelector('time'),clock);assert.equal(w.document.activeElement,input);assert.equal(input.selectionStart,3);assert.equal(input.value,'Synthetic draft');assert.equal(calls.length,0);
 host.innerHTML=w.SecretaryObjectChat.workStateHTML(row);assert.equal(host.querySelector('time').textContent,'02:06');
 now=start+3601000;w.SecretaryObjectChat.tickElapsed();assert.equal(host.querySelector('time').textContent,'01:00:01');
});

test('work state distinguishes pause, queue and human waiting and handles missing timestamps',t=>{
 const w=setup(t,()=>[]),render=row=>{const host=w.document.getElementById('detail');host.innerHTML=w.SecretaryObjectChat.workStateHTML(row);return host;};
 let host=render({status:'PROCESSING',work_state:'working',control_state:'PAUSED'});
 assert.match(host.textContent,/Приостановлено/);assert.equal(host.querySelector('[data-chat-work-state]').dataset.chatWorkState,'paused');assert.doesNotMatch(host.textContent,/Работаю/);
 host=render({status:'PROCESSING',work_state:'waiting_user'});assert.match(host.textContent,/Ожидаю вашего ответа/);assert.doesNotMatch(host.textContent,/Работаю/);
 host=render({status:'PENDING'});assert.match(host.textContent,/В очереди/);
 host=render({status:'PROCESSING',created_at:'invalid'});assert.match(host.textContent,/Работаю/);assert.equal(host.querySelector('time'),null);assert.doesNotMatch(host.textContent,/NaN/);
 assert.equal(w.SecretaryObjectChat.workStateHTML({status:'COMPLETED'}),'');
 assert.equal(w.SecretaryObjectChat.workStateHTML({status:'FAILED'}),'');
});

test('current operation follows the clock, replaces its predecessor and uses first person',t=>{
 const w=setup(t,()=>[]),host=w.document.getElementById('detail');
 const row={id:'operation-turn',status:'PROCESSING',work_state:'working',created_at:new Date().toISOString(),live:{message:'Выполняю: Создать презентацию PowerPoint',steps:[]}};
 const render=()=>{host.innerHTML=w.SecretaryObjectChat.composerStatusHTML(row);return host.querySelector('.chat-current-operation');};
 let operation=render();
 assert.equal(operation.textContent,'Создаю презентацию PowerPoint');
 assert.ok(host.querySelector('time').compareDocumentPosition(operation)&w.Node.DOCUMENT_POSITION_FOLLOWING);
 for(const [message,expected] of [
  ['Получен результат: Прочитать ресурс навыка','Читаю ресурс навыка'],
  ['Шаг остановлен: Подобрать время встречи','Подбираю время встречи'],
  ['Готовлю вызов: Проверить календарь','Проверяю календарь'],
  ['Готовлю действие: Сохраняю файл','Сохраняю файл'],
  ['Создать файл <img src=x onerror=bad()>','Создаю файл <img src=x onerror=bad()>']
 ]){
  row.live.message=message;operation=render();
  assert.equal(operation.textContent,expected);assert.equal(host.querySelectorAll('.chat-current-operation').length,1);
  assert.doesNotMatch(host.querySelector('[role="status"]').textContent,/Создаю презентацию PowerPoint|Выполняю:|Получен результат:|Шаг остановлен:/);
  assert.equal(host.querySelector('img'),null);
 }
 const text=w.SecretaryObjectChat.dialogueHTML([{role:'assistant',content:'Вспомогательный статус',is_operation:true},{role:'assistant',content:'Обычный ответ модели'},{role:'user',content:'Учебное уточнение'}]);
 host.innerHTML=text;assert.doesNotMatch(host.textContent,/Вспомогательный статус/);assert.match(host.textContent,/Обычный ответ модели/);assert.match(host.textContent,/Учебное уточнение/);
});

test('progress stays compact with long history and preserves expanded details on updates',async t=>{
 const w=setup(t,()=>[]),host=w.document.getElementById('detail');
 const full='Received calendar results\nChecking the full synthetic meeting goal with all conditions';
 const row={id:'compact-turn',status:'PROCESSING',work_state:'working',created_at:new Date().toISOString(),live:{message:full,steps:[{message:'Reading calendars'},{message:'Reading calendars'},{message:full}],sources:[{title:'Synthetic source <img src=x>'}]}};
 host.innerHTML=w.SecretaryObjectChat.progressHTML(row);
 const status=host.querySelector('[role="status"]'),panel=host.querySelector('details');
 assert.equal(status.querySelector('.chat-progress-title').textContent,'Received calendar results');
 assert.doesNotMatch(status.textContent,/synthetic meeting goal|Reading calendars|Synthetic source/);
 assert.ok(status.querySelector('time'));assert.equal(panel.open,false);
 assert.equal(panel.querySelectorAll('.chat-progress-steps > div').length,2);
 assert.match(panel.textContent,/full synthetic meeting goal|Synthetic source/);assert.equal(host.querySelector('img'),null);
 panel.open=true;await wait();
 row.live.message='Preparing the next action';
 host.innerHTML=w.SecretaryObjectChat.progressHTML(row);
 assert.equal(host.querySelector('details').open,true);
 host.querySelector('details').open=false;await wait();
 host.innerHTML=w.SecretaryObjectChat.progressHTML(row);assert.equal(host.querySelector('details').open,false);
 row.live={message:'Synthetic action '.repeat(30),steps:[]};
 host.innerHTML=w.SecretaryObjectChat.progressHTML(row);
 assert.ok(host.querySelector('.chat-progress-title').textContent.length<=160);
 assert.equal(host.querySelector('details').open,false);
 assert.match(host.querySelector('details').textContent,/Synthetic action/);
});

test('object reset clears conversation and draft, ignores stale polls and sends into the fresh session',async t=>{
 const sent=[],resets=[];let session='old-session',poll=0,finishPoll,freshRows=[];
 const oldRows=[{id:'old-turn',query:'Synthetic old request',answer:'Synthetic old answer',status:'PROCESSING',suggestions:[{label:'Old variant',text:'Synthetic old variant'}]}];
 const w=setup(t,(url,o)=>{
  if(url.endsWith('/chat/sessions/reset')){resets.push(JSON.parse(o.body));session='fresh-session';return {id:session};}
  if(url.includes('/chat/sessions'))return [{id:session}];
  if(o.method){sent.push(JSON.parse(o.body));freshRows=[{id:'new-turn',status:'COMPLETED',query:'Synthetic fresh request',answer:'Synthetic fresh answer'}];return {id:'new-turn'};}
  if(url.includes('old-session')){if(++poll===2)return new Promise(resolve=>{finishPoll=resolve});return oldRows;}
  return freshRows;
 });
 const host=w.document.getElementById('detail');w.SecretaryObjectChat.attach(host,{kind:'task',id:'synthetic-object'});
 const outer=host.querySelector('details');outer.open=true;await wait();
 const input=host.querySelector('textarea');input.value='Synthetic draft';
 outer.open=false;await wait();outer.open=true;await wait();assert.ok(finishPoll);
 host.querySelector('[data-object-chat-reset]').click();await wait();
 assert.deepEqual(resets,[{context_type:'task',context_id:'synthetic-object'}]);
 assert.equal(input.value,'');assert.equal(host.querySelector('.object-chat-messages').textContent,'');assert.equal(host.querySelector('[data-quick-reply]'),null);assert.equal(outer.open,true);
 input.value='Synthetic fresh request';host.querySelector('form').dispatchEvent(new w.Event('submit',{cancelable:true}));await wait();
 assert.deepEqual(sent,[{session_id:'fresh-session',query:'Synthetic fresh request'}]);
 assert.match(host.textContent,/Synthetic fresh answer/);
 finishPoll(oldRows);await wait();assert.doesNotMatch(host.textContent,/Synthetic old/);assert.match(host.textContent,/Synthetic fresh answer/);
});

test('failed reset preserves the conversation and draft and prevents duplicate reset requests',async t=>{
 let rejectReset,calls=0;
 const w=setup(t,(url,o)=>{
  if(url.endsWith('/chat/sessions/reset')){calls++;return new Promise((resolve,reject)=>{rejectReset=reject});}
  if(url.includes('/chat/sessions'))return [{id:'session'}];
  return [{id:'turn',status:'COMPLETED',query:'Synthetic retained question',answer:'Synthetic retained answer'}];
 });
 const host=w.document.getElementById('detail');w.SecretaryObjectChat.attach(host,{kind:'thread',id:'synthetic-thread'});host.querySelector('details').open=true;await wait();
 const input=host.querySelector('textarea'),button=host.querySelector('[data-object-chat-reset]');input.value='Synthetic retained draft';
 button.click();button.click();await wait();assert.equal(calls,1);assert.equal(button.disabled,true);assert.equal(host.querySelector('[type="submit"]').disabled,true);
 rejectReset(Error('Synthetic reset error'));await wait();
 assert.match(host.textContent,/Synthetic retained answer/);assert.equal(input.value,'Synthetic retained draft');assert.match(host.querySelector('.object-chat-error').textContent,/Synthetic reset error/);assert.equal(button.disabled,false);
});

test('paused request clock freezes across ticks and rerenders and resumes on continuation',t=>{
 const w=setup(t,()=>[]),host=w.document.getElementById('detail');
 Object.defineProperty(w.document,'hidden',{value:false,configurable:true});
 const start=Date.parse('2026-11-05T09:00:00Z');let now=start+120000;w.Date.now=()=>now;
 const row={id:'synthetic-paused-turn',status:'PROCESSING',control_state:'PAUSED',created_at:'2026-11-05T09:00:00Z',updated_at:'2026-11-05T09:01:15Z'};
 host.innerHTML=w.SecretaryObjectChat.workStateHTML(row);assert.equal(host.querySelector('time').textContent,'01:15');
 now+=300000;w.SecretaryObjectChat.tickElapsed();assert.equal(host.querySelector('time').textContent,'01:15');
 host.innerHTML=w.SecretaryObjectChat.workStateHTML(row);assert.equal(host.querySelector('time').textContent,'01:15');
 assert.equal(host.querySelector('[data-chat-elapsed-start]'),null);
 row.control_state='RUNNING';host.innerHTML=w.SecretaryObjectChat.workStateHTML(row);assert.equal(host.querySelector('time').textContent,'07:00');
 now+=1000;w.SecretaryObjectChat.tickElapsed();assert.equal(host.querySelector('time').textContent,'07:01');
});

test('plan stepper shows done, current and pending steps with the result flag',t=>{
 const w=setup(t,()=>[]),api=w.SecretaryObjectChat,host=w.document.getElementById('detail');
 assert.equal(api.planProgressHTML(null),'');assert.equal(api.planProgressHTML({steps:[]}),'');
 host.innerHTML=api.planProgressHTML({steps:[{title:'Collect synthetic data',state:'done'},{title:'Build <b>layout</b>',state:'current'},{title:'Export file',state:'pending'}],result:'pending'});
 const states=[...host.querySelectorAll('.chat-plan-step')].map(item=>item.dataset.state);
 assert.deepEqual(states,['done','current','pending','result-pending']);
 assert.equal(host.querySelector('b'),null);assert.match(host.querySelector('.chat-plan-caption').textContent,/Build <b>layout<\/b>/);
 assert.equal(host.querySelector('.chat-plan-count').textContent,'1/3');
 assert.match(host.querySelectorAll('.chat-plan-step')[1].getAttribute('aria-label'),/2.*3.*Build/);
 host.innerHTML=api.planProgressHTML({steps:[{title:'One',state:'done'}],result:'done'});
 assert.equal(host.querySelector('[data-state="result-done"]')!==null,true);assert.match(host.querySelector('.chat-plan-caption').textContent,/Все шаги выполнены/);
});

test('composer status shows the plan stepper instead of the step label',t=>{
 const w=setup(t,()=>[]),api=w.SecretaryObjectChat,host=w.document.getElementById('detail');
 const row={id:'turn',status:'PROCESSING',control_state:'RUNNING',work_state:'working',created_at:'2026-11-10T20:25:00+03:00',
  live:{message:'Готовлю шаг: Найти инструменты презентации',steps:[],plan_progress:{steps:[{title:'Найти инструменты презентации',state:'current'},{title:'Собрать файл',state:'pending'}],result:'pending'}}};
 host.innerHTML=api.composerStatusHTML(row);
 assert.equal(host.querySelectorAll('.chat-plan-compact .chat-plan-step').length,3);
 assert.equal(host.querySelector('.chat-current-operation').textContent,'Найти инструменты презентации');
 assert.doesNotMatch(host.querySelector('[role="status"]').textContent,/Готовлю шаг/);
 row.live.plan_progress=null;host.innerHTML=api.composerStatusHTML(row);
 assert.equal(host.querySelector('.chat-plan'),null);assert.match(host.textContent,/Готовлю шаг: Найти/);
});
