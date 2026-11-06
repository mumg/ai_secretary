const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {JSDOM} = require('jsdom');

function render(metrics, live = true) {
  const source = fs.readFileSync(path.join(__dirname, '../public/assets/app.js'), 'utf8');
  const context = vm.createContext({state:{statusLive:live}, tr:(s,...args)=>s.replace(/\{(\d+)\}/g,(_,i)=>args[i]), Intl});
  vm.runInContext(source.slice(source.indexOf('  function queueHTML(metrics) {'), source.indexOf('  function llmMetricsHTML(metrics) {')),context);
  return new JSDOM(context.queueHTML(metrics));
}

test('status shows indexing even with an empty mail queue and separates file reading', t => {
  const dom=render({events_total:0,rag_total:12,rag_pending:4,rag_processing:1,rag_ready:5,rag_failed:2,rag_retry_waiting:1,rag_files_pending:3,rag_files_processing:1,rag_files_failed:2});
  t.after(()=>dom.window.close());
  const panel=dom.window.document.querySelector('.indexing-queue');
  assert.ok(panel);
  assert.deepEqual([...panel.querySelectorAll('.queue-card strong')].map(n=>n.textContent),['4','1','5','2','3','1','2']);
  assert.equal(panel.querySelector('progress').value,5);
  assert.equal(panel.querySelector('progress').max,12);
  assert.match(panel.textContent,/В реальном времени/);
});

test('empty indexing queue remains visible and stale connections are labelled', t => {
  const dom=render({events_total:0,rag_total:0},false);
  t.after(()=>dom.window.close());
  const panel=dom.window.document.querySelector('.indexing-queue');
  assert.match(panel.textContent,/Очередь индексации пуста/);
  assert.match(panel.textContent,/Нет связи · данные устарели/);
  assert.equal(panel.querySelector('progress').value,0);
});
