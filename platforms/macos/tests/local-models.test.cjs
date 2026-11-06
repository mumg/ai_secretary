'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const { LocalModels } = require('../../../embedding-service/local-models.cjs');
const { serve } = require('../../../embedding-service/desktop.cjs');
const { AccelerationMonitor } = require('../../../embedding-service/llama-runtime.cjs');
const { LocalMaintenance } = require('../../../embedding-service/local-maintenance.cjs');
const base = require('../../../embedding-service/llm-models.json');
const id = base.default_model;
const digest = text => crypto.createHash('sha256').update(text).digest('hex');
const deferred = () => { let resolve; const promise = new Promise(r => { resolve = r; }); return {promise,resolve}; };
test('manual repair drains active generation and resumes queued requests on replacement engine', { timeout: 5000 }, async t => {
  const { manager } = await fixture(t);
  manager.download(id); await manager.pending;
  manager.engineFactory = () => ({ running: false,
    async start() { this.running = true; }, async stop() { this.running = false; },
    diagnostics() { return { running: this.running, acceleration: { backend: 'cuda', gpu_layers: 12 } }; },
  });
  const entered = deferred(), release = deferred();
  const first = manager.run({ model: id }, async () => { entered.resolve(); await release.promise; });
  await entered.promise;
  const old = manager.engine, maintenance = new LocalMaintenance(null, manager);
  const job = maintenance.restart({ target: 'generation', require_gpu: true }, crypto.randomUUID());
  let ran = false;
  const second = manager.run({ model: id }, async engine => {
    ran = true; assert.notEqual(engine, old); assert.equal(old.running, false);
  });
  assert.equal(ran, false); assert.equal(old.running, true);
  await assert.rejects(manager.deactivate(id), /busy/);
  release.resolve(); await first; await maintenance.pending; await second;
  assert.equal(job.state, 'completed'); assert.equal(ran, true);
});
async function fixture(t, options={}) {
  const data=await fs.mkdtemp(path.join(os.tmpdir(),'qwen-models-'));t.after(()=>fs.rm(data,{recursive:true,force:true}));
  let downloads=0;const engines=[];
  const manager=new LocalModels({bundle:data,data,keyFile:path.join(data,'key'),token:'synthetic-key',
    catalog:{...base,models:base.models.slice(0,2).map(m=>({...m,bytes:3,sha256:digest('new')}))},
    fetchModel:async()=>{downloads++;return new Response('new');},
    engineFactory:()=>{const engine={async start(file,settings){this.settings=settings;},async stop(){this.stopped=true;},acceleration:()=>({backend:'cpu'})};engines.push(engine);return engine;},...options});
  await manager.init();t.after(()=>manager.close());return {manager,data,engines,downloads:()=>downloads};
}
test('local generation watchdog waits for idle and queues requests behind GPU recovery', async t => {
  t.mock.timers.enable({ apis: ['setInterval'] });
  const { manager, engines } = await fixture(t);
  const monitor = new AccelerationMonitor([manager]); monitor.start(); t.after(() => monitor.stop());
  manager.download(id); await manager.pending;
  const active = deferred(), finish = deferred();
  const running = manager.run({ model: id }, async () => { active.resolve(); await finish.promise; });
  await active.promise;
  let due = true, checks = 0;
  const recovering = deferred(), recovered = deferred(), engine = engines[0];
  engine.recoveryDue = () => due;
  engine.recoverGPU = async () => {
    if (!due) return false;
    assert.equal(manager.active, 0); checks++; recovering.resolve(); await recovered.promise; due = false; return true;
  };
  t.mock.timers.tick(30000);
  assert.equal(checks, 0);
  finish.resolve(); await running;
  // Completion callbacks release the active slot asynchronously.
  await new Promise(resolve => setImmediate(resolve));
  t.mock.timers.tick(30000); await recovering.promise;
  const queued = manager.run({ model: id }, async () => { assert.equal(due, false); });
  assert.equal(manager.active, 0);
  await assert.rejects(manager.deactivate(id), /busy/);
  recovered.resolve(); await manager.recovering; await queued;
  assert.equal(checks, 1);
  await manager.close(); due = true;
  t.mock.timers.tick(30000); assert.equal(checks, 1);
});

test('GPU watchdog cannot race manual model activation or deactivation', async t => {
  const { manager } = await fixture(t);
  manager.download(id); await manager.pending;
  const started = deferred(), release = deferred(); let checks = 0;
  manager.engineFactory = () => ({
    async start() { started.resolve(); await release.promise; }, async stop() {},
    recoveryDue: () => true, async recoverGPU() { checks++; return true; }, acceleration: () => ({ backend: 'cpu' }),
  });
  const activating = manager.activate(id); await started.promise;
  assert.equal(await manager.checkAcceleration(), false);
  assert.equal(checks, 0);
  await assert.rejects(manager.deactivate(id), /busy/);
  release.resolve(); await activating;
  await new Promise(resolve => setImmediate(resolve));
  const save = manager.saveRuntime.bind(manager), saving = deferred(), finish = deferred();
  manager.saveRuntime = async () => { saving.resolve(); await finish.promise; await save(); };
  const disabling = manager.deactivate(id); await saving.promise;
  const before = checks;
  assert.equal(await manager.checkAcceleration(), false); assert.equal(checks, before);
  finish.resolve(); await disabling;
  assert.equal(manager.status().loaded_model, null);
});
test('local model HTTP download accepts dotted Qwen version identifiers', async t => {
  const models=base.models.filter(model=>/^qwen3\.(5|6|8)-/.test(model.id));
  const {manager}=await fixture(t,{catalog:{...base,models:models.map(model=>({...model,bytes:3,sha256:digest('new')}))}});
  const server=serve({token:'synthetic-key',initialized:true,status:()=>({ready:true})},0,manager);
  await new Promise(resolve=>server.once('listening',resolve));
  t.after(()=>new Promise(resolve=>server.close(resolve)));
  for(const model of models){
    const response=await fetch(`http://127.0.0.1:${server.address().port}/llm/download/${model.id}`,{
      method:'POST',headers:{Authorization:'Bearer synthetic-key'}});
    assert.equal(response.status,202,model.id);
    await manager.pending;
    assert.equal(manager.status().models.find(item=>item.id===model.id).installed,true);
  }
});
test('inference never downloads; explicit installation verifies weights and persists across restart',async t=>{
  const {manager,data,downloads,engines}=await fixture(t);
  await assert.rejects(manager.run({model:id},()=>{},new AbortController().signal),/not installed/);
  assert.equal(downloads(),0);assert.equal(engines.length,0);
  manager.download(id);await manager.pending;
  assert.equal(downloads(),1);assert.equal(manager.status().models[0].installed,true);assert.equal(engines.length,0);
  await manager.run({model:id,local_context_length:8192,local_parallel:2},async()=>{});
  assert.equal(engines[0].settings.context,8192);assert.equal(engines[0].settings.parallel,2);
  const next=new LocalModels({bundle:data,data,keyFile:'unused',token:'unused',catalog:manager.catalog});await next.init();t.after(()=>next.close());
  assert.equal(next.status().models[0].installed,true);
  await assert.rejects(manager.remove(id),/busy/);
  await manager.deactivate(id);
  await assert.rejects(manager.run({model:id},()=>{}),/deactivated/);
  await manager.remove(id);assert.equal(engines[0].stopped,true);assert.equal(manager.status().models[0].installed,false);
});
test('new Qwen variants are offered and download only their pinned GGUFs after explicit requests',async t=>{
  const models=base.models.filter(entry=>/^qwen3\.(5|6|8)-/.test(entry.id));
  assert.deepEqual(models.map(model=>model.id),[
    'qwen3.5-4b-q4-k-m','qwen3.5-9b-q4-k-m','qwen3.5-27b-q4-k-m',
    'qwen3.6-27b-q4-k-m','qwen3.6-35b-a3b-ud-q4-k-m','qwen3.8-27b-ud-q4-k-m']);
  const data=await fs.mkdtemp(path.join(os.tmpdir(),'qwen-variants-'));
  t.after(()=>fs.rm(data,{recursive:true,force:true}));
  const urls=[];
  const manager=new LocalModels({bundle:data,data,keyFile:'unused',token:'unused',
    catalog:{...base,models:models.map(model=>({...model,bytes:3,sha256:digest('new')}))},
    fetchModel:async url=>{urls.push(url);return new Response('new');}});
  await manager.init();t.after(()=>manager.close());
  assert.ok(manager.status().models.every(model=>!model.installed));
  assert.deepEqual(urls,[]);
  for(const model of models){manager.download(model.id);await manager.pending;}
  assert.ok(manager.status().models.every(model=>model.installed));
  assert.deepEqual(urls,models.map(model=>`https://huggingface.co/${model.repo}/resolve/${model.revision}/${model.filename}`));
});
test('corrupt or cancelled downloads never become installed and remove partial files',async t=>{
  const {manager,data}=await fixture(t,{fetchModel:async()=>new Response('bad')});
  manager.download(id);await manager.pending;
  assert.equal(manager.status().models[0].installed,false);assert.equal(manager.downloadState.state,'failed');
  assert.deepEqual(await fs.readdir(path.join(data,'llm')),[]);
  manager.fetchModel=async(_, {signal})=>new Promise((resolve,reject)=>signal.addEventListener('abort',()=>reject(signal.reason),{once:true}));
  manager.download(id);manager.cancel(id);await manager.pending;
  assert.equal(manager.downloadState.state,'cancelled');assert.deepEqual(await fs.readdir(path.join(data,'llm')),[]);
});
test('interrupted local model downloads resume from a verified partial file after restart',async t=>{
  const {manager,data}=await fixture(t,{fetchModel:async()=>({status:200,body:{
    async *[Symbol.asyncIterator](){yield Buffer.from('ne');throw Error('Network interrupted');},
    async cancel(){}
  }})});
  manager.download(id);await manager.pending;
  assert.equal(manager.downloadState.state,'failed');
  const partial=path.join(data,'llm',id+'.gguf.partial');
  assert.equal((await fs.stat(partial)).size,2);
  const next=new LocalModels({bundle:data,data,keyFile:'unused',token:'unused',catalog:manager.catalog,
    fetchModel:async(_,options)=>{
      assert.equal(options.headers.Range,'bytes=2-');
      assert.equal(next.status().models.find(model=>model.id===id).downloaded,2);
      return new Response('w',{status:206,headers:{'Content-Range':'bytes 2-2/3'}});
    }});
  await next.init();t.after(()=>next.close());
  assert.equal(next.resume.id,id);
  next.resumePending();await next.pending;
  assert.equal(next.status().models.find(model=>model.id===id).installed,true);
  assert.equal(await fs.readFile(next.file(next.model(id)),'utf8'),'new');
  await assert.rejects(fs.stat(partial),{code:'ENOENT'});
});
test('different models wait for active inference; matching requests respect configured parallel slots',async t=>{
  const {manager,engines}=await fixture(t);
  for(const m of manager.catalog.models){manager.download(m.id);await manager.pending;}
  const gate=deferred(),started=deferred();let active=0,peak=0;
  const work=()=>manager.run({model:id,local_parallel:2},async()=>{active++;peak=Math.max(peak,active);if(active===2)started.resolve();await gate.promise;active--;});
  const a=work(),b=work();await started.promise;
  const other=manager.run({model:manager.catalog.models[1].id},async()=>{assert.equal(active,0);});
  await assert.rejects(manager.remove(id),/busy/);
  assert.equal(engines.length,1);gate.resolve();await Promise.all([a,b,other]);
  assert.equal(peak,2);assert.equal(engines[0].stopped,true);assert.equal(engines.length,2);
});
test('cancelled queued model switch does not load a model or interrupt active work',async t=>{
  const {manager,engines}=await fixture(t);
  for(const m of manager.catalog.models){manager.download(m.id);await manager.pending;}
  const gate=deferred(),started=deferred();
  const active=manager.run({model:id},async()=>{started.resolve();await gate.promise;});await started.promise;
  const cancel=new AbortController();const queued=manager.run({model:manager.catalog.models[1].id},()=>{},cancel.signal);
  cancel.abort();await assert.rejects(queued,{name:'AbortError'});gate.resolve();await active;
  assert.equal(engines.length,1);assert.equal(engines[0].stopped,undefined);
});

test('parallel GPU failures drain active requests before the next attempt switches to CPU',async t=>{
  const {manager}=await fixture(t);
  manager.download(id);await manager.pending;
  const settings={model:id,context:16384,parallel:2};await manager.prepare(settings);
  manager.engine.selectedBackend='vulkan';let restarts=0;
  manager.engine.restartCPU=async()=>{assert.equal(manager.active,0);restarts++;manager.engine.selectedBackend='cpu';};
  const original=global.fetch;t.after(()=>{global.fetch=original;});
  const gate=deferred(),started=deferred();let requests=0;
  global.fetch=async()=>{if(++requests===2)started.resolve();await gate.promise;return new Response('{}',{status:500});};
  const body={model:id,local_parallel:2,messages:[{role:'user',content:'Synthetic question'}]};
  const res={writeHead(){throw Error('must fail before sending answer');}};
  const failures=Promise.all([assert.rejects(manager.chat(body,res),/GPU/),assert.rejects(manager.chat(body,res),/GPU/)]);
  await started.promise;
  const next=manager.run(body,async engine=>{assert.equal(engine.selectedBackend,'cpu');});
  gate.resolve();await failures;await next;
  assert.equal(restarts,1);
});

test('exited engines do not retain a loaded model or GPU placement in status',async t=>{
  const {manager}=await fixture(t);manager.download(id);await manager.pending;
  await manager.prepare({model:id,context:4096,parallel:1});
  assert.equal(manager.status().loaded_model,id);
  manager.engine.child={exitCode:1,signalCode:null};
  assert.equal(manager.status().loaded_model,null);assert.equal(manager.status().acceleration,null);
  assert.equal(manager.status().models[0].installed,true);
});
