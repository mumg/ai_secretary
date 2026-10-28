import { test } from 'node:test';
import assert from 'node:assert/strict';
import { conferenceTools, conferenceLink } from './tools.mjs';
import { runToolWorker } from './sdk/tools.mjs';

function fixture({ loseResponse=false }={}) {
  const saved=new Map(),requests=[];
  const provider={config:{base_url:'https://synthetic.example.test'},tokens:{access:'synthetic-token'},context:{get:async key=>({value:saved.get(key)}),put:async(key,value)=>saved.set(key,value)},refresh:async()=>{},
    get:async path=>path==='/api/timezones'?[{id:126,name:'Atlantic/Reykjavik',isDeleted:false}]:{id:'40001',createUser:{id:'30001'},eventSessions:[{id:'50001',createUser:{id:'30001'},event:{id:'40001'}}]},
    fetch:async(url,options)=>{requests.push({path:url.pathname,...options});if(loseResponse&&options.method==='POST')throw new Error('Lost response');return new Response(JSON.stringify(url.pathname==='/api/reserved/event'?{id:'40001'}:{}),{status:200});}};
  return {provider,requests,saved,tools:conferenceTools(provider,JSON.parse)};
}
const args={subject:'Synthetic meeting',start:'2026-01-02T12:00:00+03:00',end:'2026-01-02T13:00:00+03:00'};
test('conference creates no invitations, uses UTC and retains a stable receipt',async()=>{
 const f=fixture();const result=await f.tools.conference_create(args,{operationId:'synthetic-operation'});
 assert.equal(result.invitations_sent,false);assert.equal(result.url,'https://my.mts-link.ru/j/30001/40001/stream-new/50001');
 assert.equal(f.requests.length,2);assert.equal(f.requests[0].method,'POST');
 assert.equal(f.requests[1].body.get('startsAt[time][hour]'),'9');assert.equal(f.requests[1].body.get('timezone'),'126');assert.equal(f.requests[1].body.get('sendEmail'),'0');
 assert.deepEqual(await f.tools.conference_create(args,{operationId:'synthetic-operation'}),result);assert.equal(f.requests.length,2);
});
test('lost creation response does not repeat reservation or invent success',async()=>{
 const f=fixture({loseResponse:true});await assert.rejects(f.tools.conference_create(args,{operationId:'synthetic-operation'}));
 await assert.rejects(f.tools.conference_create(args,{operationId:'synthetic-operation'}),/reconciliation/);assert.equal(f.requests.length,1);
});
test('conference links cannot expose bearer query strings or untrusted URLs',()=>{
 assert.throws(()=>conferenceLink({link:'https://untrusted.example.test/?token=synthetic'},{}));
 assert.throws(()=>conferenceLink({link:'https://my.mts-link.ru/?access=synthetic'},{}));
 assert.equal(conferenceLink({link:'https://my.mts-link.ru/j/30001/40001/stream-new/50001'},{}),'https://my.mts-link.ru/j/30001/40001/stream-new/50001');
});
test('tool worker retries completion without executing the handler again',async()=>{
 const stop=new AbortController();let executions=0,completions=0;
 const step={id:'synthetic-step',operation_id:'synthetic-operation',lease_token:'synthetic-lease',component:'synthetic:test',parameters:{value:'input'},mode:'live',input:{context:{preserved:1}}};
 const fetchImpl=async(url,options)=>{
  if(String(url).endsWith('component-claim'))return new Response(JSON.stringify({step}));
  completions++;const body=JSON.parse(options.body);assert.equal(body.output.context.tool_result.value,'input');assert.equal(body.output.context.preserved,1);
  if(completions===1)return new Response('{}',{status:503});stop.abort();return new Response('{}');
 };
 await runToolWorker({transport:{baseUrl:'https://synthetic.example.test',pluginId:'synthetic',secret:'a'.repeat(64),fetchImpl},handlers:{test:async args=>{executions++;return args}},signal:stop.signal,pollMs:1});
 assert.equal(executions,1);assert.equal(completions,2);
});
