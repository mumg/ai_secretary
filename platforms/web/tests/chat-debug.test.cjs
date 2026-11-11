const { test } = require('node:test');
const assert = require('node:assert/strict');
const { JSDOM } = require('jsdom');
const fs = require('node:fs');
const path = require('node:path');
const root = path.resolve(__dirname, '../public');
test('autoscrolling follows the latest received text across interleaved calls and respects the window toggle', t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'chat-debug.html'), 'utf8'), { url: 'http://localhost/app/chat-debug', runScripts: 'outside-only' });
  const w = dom.window, d = w.document, scrolls = [];
  t.after(() => w.close());
  w.HTMLElement.prototype.scrollIntoView = function(options) { scrolls.push({node:this, options}); };
  let stream;
  w.EventSource = class {
    constructor() { stream = this; }
    close() {}
    message(value) { this.onmessage({data:JSON.stringify(value)}); }
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/chat-debug.js'), 'utf8'));
  const toggle = d.getElementById('debug-auto-scroll');
  assert.equal(toggle.checked, true);
  assert.match(toggle.closest('label').textContent, /Автоскроллинг/);
  const send = (id, event, extra={}) => stream.message({type:'llm_debug', event, call:{id,...extra}});
  const followed = selector => {
    assert.equal(scrolls.at(-1)?.node, d.querySelector(selector));
    assert.equal(scrolls.at(-1)?.options.block, 'end');
    assert.equal(scrolls.at(-1)?.options.behavior, 'instant');
  };
  send('first', 'request', {request:{prompt:'Тестовый запрос'}});
  followed('.debug-request');
  send('first', 'reasoning', {text:'Тестовое рассуждение'});
  followed('.debug-reasoning');
  send('second', 'delta', {text:'Ответ второго вызова'});
  followed('[data-call-id="second"] .debug-response');
  send('first', 'delta', {text:'Последний полученный текст первого вызова'});
  followed('[data-call-id="first"] .debug-response');
  assert.deepEqual([...d.querySelectorAll('.debug-call')].map(node=>node.dataset.callId), ['first','second']);
  toggle.checked=false;toggle.dispatchEvent(new w.Event('change'));
  const count=scrolls.length;
  d.documentElement.scrollTop=120;
  send('second', 'delta', {text:' Новый фрагмент'});
  assert.equal(scrolls.length,count);assert.equal(d.documentElement.scrollTop,120);
  toggle.checked=true;toggle.dispatchEvent(new w.Event('change'));
  followed('[data-call-id="second"] .debug-response');
  send('first','finished',{status:'FAILED',error:'Тестовая ошибка'});
  followed('[data-call-id="first"] .debug-error');
  d.getElementById('debug-clear').click();
  const cleared=scrolls.length;toggle.dispatchEvent(new w.Event('change'));
  assert.equal(scrolls.length,cleared,'cleared nodes must not be scrolled');
  toggle.checked=false;toggle.dispatchEvent(new w.Event('change'));
  stream.message({type:'connected'});
  assert.equal(toggle.checked,false,'reconnect must preserve the preference');
  send('third','delta',{text:'После переподключения'});
  assert.equal(scrolls.length,cleared);
  assert.equal(w.localStorage.length,0);assert.equal(w.sessionStorage.length,0);
});

test('one live-only viewer receives multiple model calls without fetching or replaying history', t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'chat-debug.html'), 'utf8'), { url: 'http://localhost/app/chat-debug', runScripts: 'outside-only' });
  const w = dom.window, d = w.document, streams = [], closeNative = w.close.bind(w);
  t.after(closeNative);
  let closed = 0; w.close = () => { closed++; };
  w.fetch = () => { throw Error('live debugger must not request history'); };
  w.EventSource = class {
    constructor(url) { this.url = url; streams.push(this); }
    close() { this.closed = true; }
    message(value) { this.onmessage({ data: JSON.stringify(value) }); }
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/chat-debug.js'), 'utf8'));
  assert.equal(streams.length, 1); assert.equal(streams[0].url, '/api/v1/chat/debug/live');
  const stream = streams[0]; stream.message({ type: 'connected' });
  const request = { model: 'synthetic', stream: true, messages: [{ role: 'system', content: 'Synthetic prompt' }, { role: 'user', content: '<img src=x onerror=alert(1)>' }] };
  for (const id of ['first', 'second']) {
    const call = { id, purpose: 'synthetic', model: 'synthetic', status: 'RUNNING' };
    for (const [event, extra] of [['started', {}], ['request', { request }], ['delta', { text: 'Part ' }], ['delta', { text: 'two' }], ['finished', { status: 'COMPLETED' }]]) stream.message({ type: 'llm_debug', event, call: { ...call, ...extra } });
  }
  assert.equal(d.querySelectorAll('.debug-call').length, 2);
  assert.deepEqual(JSON.parse(d.querySelector('.debug-request').textContent), request);
  assert.equal(d.querySelector('.debug-request img'), null);
  assert.ok([...d.querySelectorAll('.debug-response')].every(node => node.textContent === 'Part two'));
  assert.equal(stream.closed, undefined, 'finishing a call must keep the shared window subscribed');
  d.querySelector('#debug-clear').click(); assert.equal(d.querySelectorAll('.debug-call').length, 0);
  stream.message({ type: 'llm_debug', event: 'delta', call: { id: 'mid-call', text: 'Only a new fragment' } });
  assert.match(d.querySelector('.debug-request').textContent, /до открытия/);
  stream.message({ type: 'connected' }); assert.equal(d.querySelectorAll('.debug-call').length, 0, 'reconnect must not replay old calls');
  d.querySelector('#debug-close').click(); assert.equal(stream.closed, true); assert.equal(closed, 1);
});

test('saved errors load on demand without starting live debug and render response safely', async t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root,'chat-debug.html'),'utf8'),{url:'http://localhost/app/chat-debug?errors=1&request_id=42',runScripts:'outside-only'});
  const w=dom.window,d=w.document,requests=[];
  t.after(()=>w.close());
  w.EventSource=class {constructor(){throw Error('error history must not subscribe to live traffic');}};
  w.fetch=async url=>{
    requests.push(String(url));
    return {ok:true,json:async()=>String(url).includes('/llm-errors/7')
      ? {id:7,exchange:{request_sent:true,request:{messages:[{content:'Synthetic source <script>alert(1)</script>'}]},response:'Synthetic partial <img src=x onerror=alert(1)>',output:'Synthetic reply',http_status:200,http_attempt:1,app_version:'0.0.0-test',generation_complete:false,response_complete:true}}
      : {items:[{id:7,model:'synthetic-model',request_type:'message_analysis',created_at:'2026-01-01T00:00:00Z',error:'Synthetic format error'}],has_more:false}};
  };
  w.eval(fs.readFileSync(path.join(root,'assets/chat-debug.js'),'utf8'));
  await new Promise(resolve=>setTimeout(resolve,10));
  assert.equal(requests.length,1);assert.match(requests[0],/request_id=42/);
  assert.equal(d.querySelector('pre'),null,'large exchange is not fetched with the list');
  [...d.querySelectorAll('button')].find(b=>b.textContent==='Открыть запрос и ответ').click();
  await new Promise(resolve=>setTimeout(resolve,10));
  assert.equal(requests.length,2);
  assert.match(d.querySelector('pre').textContent,/Synthetic source/);
  assert.match(d.getElementById('debug-calls').textContent,/Получен фрагмент ответа/);
  assert.equal(d.querySelector('pre script,pre img'),null);
  assert.equal(d.getElementById('debug-clear').textContent,'Обновить');
});

test('live reasoning appears before the answer and stays separate, including a viewer opened mid-call', t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'chat-debug.html'), 'utf8'), { url: 'http://localhost/app/chat-debug', runScripts: 'outside-only' });
  const w = dom.window, d = w.document;
  t.after(() => w.close());
  let stream;
  w.EventSource = class {
    constructor() { stream = this; }
    close() {}
    message(event, text) { this.onmessage({ data: JSON.stringify({ type: 'llm_debug', event, call: { id: 'synthetic-live', model: 'synthetic-model', text } }) }); }
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/chat-debug.js'), 'utf8'));
  stream.message('reasoning', 'Synthetic reasoning ');
  assert.equal(d.querySelector('.debug-reasoning').hidden, false);
  assert.equal(d.querySelector('.debug-reasoning-title').hidden, false);
  assert.equal(d.querySelector('.debug-reasoning').textContent, 'Synthetic reasoning ');
  assert.equal(d.querySelector('.debug-response').textContent, '');
  assert.match(d.querySelector('.debug-request').textContent, /до открытия/);
  stream.message('reasoning', '<img src=x onerror=alert(1)>');
  assert.equal(d.querySelector('.debug-reasoning').textContent, 'Synthetic reasoning <img src=x onerror=alert(1)>');
  assert.equal(d.querySelector('.debug-reasoning img'), null);
  stream.message('delta', '{"reference_ids":[]}');
  assert.equal(d.querySelector('.debug-response').textContent, '{"reference_ids":[]}');
  assert.equal(d.querySelector('.debug-call').querySelectorAll('.debug-reasoning').length, 1);
  d.querySelector('#debug-clear').click();
  assert.equal(d.querySelector('.debug-call'), null);
});

test('request and tool filters act independently and keep hidden data flowing', t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'chat-debug.html'), 'utf8'), { url: 'http://localhost/app/chat-debug', runScripts: 'outside-only' });
  const w = dom.window, d = w.document;
  t.after(() => w.close());
  let stream;
  w.EventSource = class {
    constructor() { stream = this; }
    close() {}
    message(value) { this.onmessage({ data: JSON.stringify(value) }); }
  };
  w.eval(fs.readFileSync(path.join(root, 'assets/chat-debug.js'), 'utf8'));
  const showRequests = d.getElementById('debug-show-requests'), showTools = d.getElementById('debug-show-tools');
  assert.equal(showRequests.checked, true, 'requests filter is on by default');
  assert.equal(showTools.checked, true, 'tools filter is on by default');
  assert.equal(d.getElementById('debug-show-scripts'), null, 'the removed script filter is gone');
  const send = (id, event, extra = {}) => stream.message({ type: 'llm_debug', event, call: { id, ...extra } });
  send('plain', 'delta', { text: '{"action":"batch","calls":[]}' });
  send('tool', 'tool_result', { status: 'COMPLETED', tool_id: 'synthetic:read', result: { ok: true } });
  const plain = d.querySelector('[data-call-id="plain"]'), tool = d.querySelector('[data-call-id="tool"]');
  assert.equal(plain.querySelector('.debug-execution'), null, 'a model answer is not rendered as code');
  assert.equal(tool.querySelector('.debug-exchange'), null, 'tool execution is not an LLM call');
  showRequests.checked = false; showRequests.dispatchEvent(new w.Event('change'));
  assert.equal(plain.hidden, true);
  assert.equal(tool.hidden, false, 'a tools-only view keeps tool results');
  showTools.checked = false; showTools.dispatchEvent(new w.Event('change'));
  assert.equal(tool.hidden, true, 'both filters off hide everything');
  send('plain', 'delta', { text: ' tail' });
  assert.equal(plain.querySelector('.debug-response').textContent, '{"action":"batch","calls":[]} tail', 'hidden calls keep receiving data');
  showRequests.checked = true; showRequests.dispatchEvent(new w.Event('change'));
  assert.equal(plain.hidden, false, 're-enabling requests restores the hidden call');
  assert.equal(tool.hidden, true, 'requests only: tool results stay hidden');
  showTools.checked = true; showTools.dispatchEvent(new w.Event('change'));
  assert.equal(tool.hidden, false);
});

test('tool results and rejected decisions have outcome colors, render as text and follow the tools filter', t => {
  const dom = new JSDOM(fs.readFileSync(path.join(root, 'chat-debug.html'), 'utf8'), {url: 'http://localhost/app/chat-debug', runScripts: 'outside-only'});
  const w = dom.window, d = w.document, scrolls = [];
  t.after(() => w.close());
  w.HTMLElement.prototype.scrollIntoView = function() { scrolls.push(this); };
  let stream;
  w.EventSource = class { constructor() { stream = this; } close() {} };
  w.eval(fs.readFileSync(path.join(root, 'assets/chat-debug.js'), 'utf8'));
  const send = (id, event, extra) => stream.onmessage({data: JSON.stringify({type: 'llm_debug', event, call: {id, request_id: 'synthetic', ...extra}})});
  const result = {xml: '<script>unsafe()</script>', rows: [1, null]};
  send('tool', 'tool_result', {status: 'COMPLETED', tool_id: 'synthetic:read', execution_step_id: 'research', result});
  const tool = d.querySelector('[data-call-id="tool"]');
  assert.equal(tool.dataset.outcome, 'success');
  assert.deepEqual(JSON.parse(tool.querySelector('.debug-execution-data').textContent), result);
  assert.equal(tool.querySelector('script'), null, 'results must be rendered as text');
  assert.match(tool.querySelector('.debug-meta').textContent, /synthetic.*research/);
  assert.equal(scrolls.at(-1), tool.querySelector('.debug-execution-data'));
  send('tool', 'tool_result', {status: 'FAILED', tool_id: 'synthetic:read', errors: [{error: 'Synthetic tool failure'}], result: false});
  assert.equal(d.querySelectorAll('.debug-call').length, 1, 'same run updates the existing entry');
  assert.equal(tool.dataset.outcome, 'error');
  assert.match(tool.textContent, /Synthetic tool failure/);
  send('rejected', 'decision_rejected', {status: 'REJECTED', error: {message: 'Synthetic rejection'}, decision: {action: 'batch', calls: []}});
  const rejected = d.querySelector('[data-call-id="rejected"]');
  assert.match(rejected.querySelector('h2').textContent, /до исполнения/);
  assert.equal(rejected.dataset.outcome, 'error');
  assert.match(rejected.textContent, /Synthetic rejection/);
  const tools = d.getElementById('debug-show-tools');
  tools.checked = false; tools.dispatchEvent(new w.Event('change'));
  assert.ok([...d.querySelectorAll('.debug-call')].every(article => article.hidden));
  tools.checked = true; tools.dispatchEvent(new w.Event('change'));
  assert.ok([...d.querySelectorAll('.debug-call')].every(article => !article.hidden));
  const css = fs.readFileSync(path.join(root, 'assets/chat-debug.css'), 'utf8');
  assert.match(css, /data-outcome="success"[^}]+background:[^}]+#22a55a/);
  assert.match(css, /data-outcome="error"[^}]+background:[^}]+#e5484d/);
  send('model', 'finished', {status: 'FAILED', error: 'Synthetic model error'});
  assert.equal(d.querySelector('[data-call-id="model"]').dataset.outcome, 'error');
  d.getElementById('debug-clear').click();
  assert.equal(d.querySelector('.debug-call'), null);
});
