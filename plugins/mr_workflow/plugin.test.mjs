import test from 'node:test';
import assert from 'node:assert/strict';
import {parseDecision,reviewRun} from './plugin.mjs';
import {workflowData,requestReview} from '../gitlab/workflow.mjs';
import {GitLabAPI} from '../gitlab/gitlab.mjs';

test('workflow obtains implementation and verifies findings with the returned evidence',async()=>{
 const saved=[], calls=[], data=[];
 const run={id:'run',lease_token:'lease',revision:'revision-a',input:{content:'+calculate_total(order)',complete:true},checkpoint:{}};
 const api={save:async b=>saved.push(structuredClone(b.checkpoint)),
  llm:async b=>{calls.push(b);return {answer:calls.length===1 ? JSON.stringify({tool:'read_file',arguments:{path:'src/calculate.py'}}) : calls.length===2 ? JSON.stringify({review:'Candidate: wrong total'}) : 'Confirmed: src/calculate.py:2 returns an incorrect total'};},
  data:async b=>{data.push(b);return {result:{status:'available',content:'def calculate_total(order): return -1',revision:'revision-a',complete:true}};}};
 const result=await reviewRun(run,api,async()=>{});
 assert.equal(data[0].operation,'read_file');
 assert.match(calls[2].input,/return -1/);
 assert.match(result.summary,/Confirmed/);
 assert.equal(result.revision,'revision-a');
 assert.equal(saved.at(-1).phase,'done');
 const count=calls.length;
 await reviewRun({...run,checkpoint:saved.at(-1)},api,async()=>{});
 assert.equal(calls.length,count,'completed checkpoints do not repeat LM calls');
});

test('unknown tools and incomplete snapshots never pass as a clean review',async()=>{
 assert.throws(()=>parseDecision('{"tool":"shell","arguments":{"command":"anything"}}'));
 await assert.rejects(reviewRun({input:{content:'diff',complete:false}},{}),/complete/);
});

test('data provider fixes repository and revision and reports unavailable and truncated data',async()=>{
 const calls=[];
 const api={rawFile:async(...args)=>{calls.push(args);return 'x'.repeat(64001);}};
 const result=await workflowData(api,'42','sha-a',{operation:'read_file',arguments:{path:'src/a.py',revision:'evil',repository:'99'}});
 assert.deepEqual(calls,[['42','src/a.py','sha-a']]);
 assert.equal(result.complete,false);
 assert.equal(result.content.length,64000);
 await assert.rejects(workflowData(api,'42','sha-a',{operation:'read_file',arguments:{path:'../secret'}}));
 const unavailable=await workflowData({rawFile:async()=>{throw Object.assign(new Error('denied'),{status:403});}},'42','sha-a',{operation:'read_file',arguments:{path:'a.py'}});
 assert.equal(unavailable.status,'forbidden');
});

test('source refuses to publish a review when the MR changed',async()=>{
 const client={workflowSubmit:async()=>({id:'run'}),workflowPoll:async()=>({state:'COMPLETED',result:{summary:'old'}})};
 await assert.rejects(requestReview(client,{get:async()=>({data:{sha:'new'}})},
  {externalId:'mr',project:'42',mr:{sha:'old',iid:1,title:'Synthetic'},material:{unchecked:[],content:'diff'}},async()=>{}),/changed/);
});

test('restart during verification reuses the saved decision and identical verification input',async()=>{
 let checkpoint, fail=true;
 const calls=[];
 const run={id:'run',lease_token:'lease',revision:'sha-a',input:{content:'synthetic diff',complete:true}};
 const api={save:async b=>{checkpoint=structuredClone(b.checkpoint);},llm:async b=>{
  calls.push(b);
  if(b.step.startsWith('review')) return {answer:JSON.stringify({review:'Synthetic candidate'})};
  if(fail) throw new Error('Temporary model failure');
  return {answer:'Verified finding'};
 }};
 await assert.rejects(reviewRun(run,api),/Temporary/);
 assert.equal(checkpoint.decision.review,'Synthetic candidate');
 fail=false;
 const result=await reviewRun({...run,checkpoint},api);
 assert.equal(calls.filter(c=>c.step.startsWith('review')).length,1);
 assert.equal(calls[1].input,calls[2].input);
 assert.equal(result.summary,'Verified finding');
});

test('restart while waiting for data reuses the same tool and records incomplete coverage',async()=>{
 let checkpoint, failed=true;
 const calls=[], requests=[];
 const run={id:'run',lease_token:'lease',revision:'sha-a',input:{content:'synthetic diff',complete:true}};
 const api={save:async b=>{checkpoint=structuredClone(b.checkpoint);},llm:async b=>{
  calls.push(b);
  if(b.step==='review_0_0') return {answer:JSON.stringify({tool:'read_file',arguments:{path:'src/sample.py'}})};
  return {answer:b.step.startsWith('review')?JSON.stringify({review:'No proven defect'}):'No proven defect'};
 },data:async b=>{
  requests.push(b);
  if(failed) throw new Error('Connection lost');
  return {result:{status:'forbidden',complete:false,revision:'sha-a',source_id:'source-a',adapter_id:'adapter-a'}};
 }};
 await assert.rejects(reviewRun(run,api),/Connection lost/);
 failed=false;
 const result=await reviewRun({...run,checkpoint},api);
 assert.deepEqual(requests[0],requests[1]);
 assert.equal(calls.filter(c=>c.step==='review_0_0').length,1);
 assert.equal(result.coverage,'partial');
 assert.equal(result.sources[0].adapter_id,'adapter-a');
 assert.equal(result.limitations[0].status,'forbidden');
 assert.match(result.summary,/ревью неполное/);
});

test('workflow rejects data from a different revision',async()=>{
 const run={id:'run',lease_token:'lease',revision:'sha-a',input:{content:'diff',complete:true}};
 const api={save:async()=>{},llm:async()=>({answer:'{"tool":"read_file","arguments":{"path":"a.py"}}'}),
  data:async()=>({result:{status:'available',complete:true,revision:'sha-b',content:'other revision'}})};
 await assert.rejects(reviewRun(run,api),/revision/);
});

test('real GitLab transport preserves access and missing-file errors for workflow',async()=>{
 for(const [httpStatus,status] of [[403,'forbidden'],[404,'not_found'],[503,'unavailable']]) {
  const api=new GitLabAPI({base_url:'https://gitlab.example.org',api_token:'synthetic-token'},
   async()=>new Response('',{status:httpStatus}));
  const result=await workflowData(api,'42','sha-a',{operation:'read_file',arguments:{path:'src/sample.py'}});
  assert.equal(result.status,status);
 }
});

test('truncated files do not advertise a nonexistent next page',async()=>{
 const result=await workflowData({rawFile:async()=> 'x'.repeat(64001)},'42','sha-a',
  {operation:'read_file',arguments:{path:'sample.txt'}});
 assert.equal(result.complete,false);
 assert.equal(result.next_page,null);
});
