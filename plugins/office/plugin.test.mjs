import {test} from 'node:test';
import {randomUUID} from 'node:crypto';
import assert from 'node:assert/strict';
import {handlers} from './plugin.mjs';
import {createSignedTransport} from '../../plugin-sdk/index.mjs';
import {runToolWorker,ToolInputError} from '../../plugin-sdk/tools.mjs';
import {mkdtemp,mkdir,readFile,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {Readable} from 'node:stream';

test('worker exposes opted-in input diagnostics and conceals unexpected exceptions',async()=>{
 for(const error of [new ToolInputError('/items/2: text does not fit; enlarge the box'),new Error('sensitive-library-details')]){
  const stop=new AbortController();let completion;
  await runToolWorker({signal:stop.signal,pollMs:1,transport:{baseUrl:'http://localhost',pluginId:'synthetic',secret:'a'.repeat(64),fetchImpl:async(url,options)=>{
   if(url.endsWith('component-claim'))return {status:200,json:async()=>({step:{id:'step',lease_token:'lease',component:'synthetic:validate',mode:'live',parameters:{},file_transport:'binary'}})};
   completion=JSON.parse(options.body);stop.abort();return {status:200,json:async()=>({accepted:true})};
  }},handlers:{validate:async()=>{throw error;}}});
  if(error instanceof ToolInputError){assert.match(completion.error,/\/items\/2: text does not fit; enlarge the box/);assert.equal(completion.outcome_unknown,false);}
  else {assert.doesNotMatch(completion.error,/sensitive-library-details/);assert.equal(completion.outcome_unknown,true);}
 }
 assert.equal(new ToolInputError('x'.repeat(900)+'\n').message.length,800);
 assert.doesNotMatch(new ToolInputError('bad\ninput\u0000').message,/[\x00-\x1f]/);
});

test('Office slide inspection returns fit diagnostics with their field and correction',async t=>{
 const stop=new AbortController();let completion;
 const parameters={theme:{min_font_size:18},slides:[{notes:'',blocks:[{type:'text',text:'Учебная строка, которая не помещается',box:[.5,.5,.3,.1],font_size:18}]}]};
 const root=await mkdtemp(path.join(tmpdir(),'office-fit-'));t.after(()=>rm(root,{recursive:true,force:true}));
 const api=handlers(),{resource_id}=await api.create_presentation(parameters,{stepId:randomUUID(),workspace:{scopeDirectory:path.join(root,'scope')}});
 const workspace={root,cache_directory:'cache',scope_directory:'scope',output_directory:'out'};
 await runToolWorker({signal:stop.signal,pollMs:1,transport:{baseUrl:'http://localhost',pluginId:'synthetic',secret:'a'.repeat(64),fetchImpl:async(url,options)=>{
  if(url.endsWith('component-claim'))return {status:200,json:async()=>({step:{id:'step',lease_token:'lease',component:'synthetic:inspect_presentation_slide',mode:'live',parameters:{resource_id,slide_number:1},workspace,file_transport:'binary'}})};
  completion=JSON.parse(options.body);stop.abort();return {status:200,json:async()=>({accepted:true})};
 }},handlers:handlers()});
 assert.equal(completion.error,undefined);
 assert.equal(completion.result.ok,false);
 const [failure]=completion.result.errors;
 assert.equal(failure.path,'/slides/0/blocks/0');
 assert.match(failure.message,/minimum 18pt/);assert.match(failure.message,/h=0\.10 in/);assert.match(failure.message,/h >= [0-9.]+ in/);
 assert.equal(completion.preview_output,undefined);
});

test('workspace result streams to a file and sends only a path to the core',async t=>{
 const root=await mkdtemp(path.join(tmpdir(),'synthetic-office-workspace-'));t.after(()=>rm(root,{recursive:true,force:true}));
 await mkdir(path.join(root,'cache'));let completion;const stop=new AbortController();
 const workspace={root,inputs:{},output_directory:'calls/synthetic/outputs',cache_directory:'cache',max_file_bytes:2**31};
 await runToolWorker({signal:stop.signal,pollMs:1,transport:{baseUrl:'http://localhost',pluginId:'synthetic',secret:'a'.repeat(64),fetchImpl:async(url,options)=>{
  if(url.endsWith('component-claim'))return {status:200,json:async()=>({step:{id:'synthetic',lease_token:'lease',component:'synthetic:create',mode:'live',parameters:{},file_transport:'binary',workspace}})};
  completion=JSON.parse(options.body);assert.ok(Buffer.byteLength(options.body)<1000);stop.abort();return {status:200,json:async()=>({accepted:true})};
 }},handlers:{create:async(args,{workspace})=>({format:'pptx',file_output:await workspace.writeOutput(Readable.from((function*(){for(let i=0;i<24;i++)yield Buffer.alloc(1024*1024,31);})()))})}});
 assert.equal(completion.binary_output,undefined);assert.equal(completion.result.format,'pptx');
 const output=await readFile(path.join(root,completion.file_output.path));assert.equal(output.length,24*1024*1024);assert.equal(output.at(-1),31);
});

test('permanent result rejection is reported to the chat without rerunning generation',async()=>{
 const stop=new AbortController(),bodies=[];let executions=0;
 await runToolWorker({signal:stop.signal,pollMs:1,transport:{baseUrl:'http://localhost',pluginId:'synthetic',secret:'a'.repeat(64),fetchImpl:async(url,options)=>{
  if(url.endsWith('component-claim'))return {status:200,json:async()=>({step:{id:'step',lease_token:'lease',component:'synthetic:create',mode:'live',parameters:{},file_transport:'binary'}})};
  bodies.push(JSON.parse(options.body));if(bodies.length===1)return {status:422,json:async()=>({detail:'Synthetic incompatible result'})};
  stop.abort();return {status:200,json:async()=>({accepted:true})};
 }},handlers:{create:async()=>{executions++;return {binary_output:{data_base64:'eA=='}};}}});
 assert.equal(executions,1);assert.equal(bodies.length,2);assert.match(bodies[1].error,/HTTP 422/);assert.equal(bodies[1].outcome_unknown,false);
});

test('transport failure across polling iterations retries the same completion',async()=>{
 const stop=new AbortController();let executions=0,claims=0,completions=0;
 await runToolWorker({signal:stop.signal,pollMs:1,transport:{baseUrl:'http://localhost',pluginId:'synthetic',secret:'a'.repeat(64),sleep:async()=>{},fetchImpl:async(url)=>{
  if(url.endsWith('component-claim')){claims++;return {status:200,json:async()=>({step:{id:'step',lease_token:'lease',component:'synthetic:create',mode:'live',parameters:{},file_transport:'binary'}})};}
  completions++;if(completions<=4)return {status:503,json:async()=>({detail:'Temporary transport failure'})};stop.abort();return {status:200,json:async()=>({accepted:true})};
 }},handlers:{create:async()=>{executions++;return {format:'pptx',binary_output:{data_base64:'eA=='}};}}});
 assert.equal(executions,1);assert.equal(claims,1);assert.equal(completions,5);
});

for (const [format,args] of Object.entries({docx:{blocks:[{type:'paragraph',text:'Synthetic document'}]},xlsx:{sheets:[{name:'Sheet',rows:[['Synthetic document']]}]},pptx:{slides:[{title:'Synthetic document',notes:'',blocks:[]}]}})) {
 test(`${format} handler returns bytes and reads only host supplied bytes`,async t=>{
  const tools=handlers(),filename='sample.'+format;
  let output;
  if(format==='pptx'){
   const scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-round-trip-'));
   t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
   const execution={stepId:randomUUID(),workspace:{scopeDirectory}};
   const {resource_id,draft_revision}=await tools.create_presentation(args,execution);
   await tools.inspect_presentation_slide({resource_id,slide_number:1},execution);
   output=await tools.save_presentation({resource_id,draft_revision,filename},execution);
  } else output=await tools[format==='docx'?'create_document':'create_sheet']({filename,...args});
  const data_base64=output.binary_output.data_base64||output.binary_output.bytes.toString('base64');
  assert.ok(data_base64.length>0);
  assert.equal(output.download_url,undefined);
  const input={binaryInputs:{sample:{data_base64}}};
  const result=await tools.extract_text({file_id:'sample'},input);
  assert.match(result.text,/Synthetic document/);
  assert.equal(result.truncated,false);
  await assert.rejects(tools.extract_text({file_id:'other'},input),/not supplied/);
 });
}

test('source extraction polls without retransmitting document bytes',async()=>{
 const requests=[],nonces=[];
 const transport=createSignedTransport({baseUrl:'http://localhost:18000',pluginId:'synthetic',secret:'a'.repeat(64),resource:'documentExtract',sleep:async()=>{},fetchImpl:async(url,options)=>{
  requests.push(JSON.parse(options.body));nonces.push(options.headers['X-Plugin-Nonce']);
  return {status:requests.length<3?202:200,json:async()=>requests.length<3?{pending:true,request_id:'synthetic-job'}:{text:'Synthetic text',truncated:false}};
 }});
 assert.equal((await transport({filename:'sample.docx',data_base64:'Ynl0ZXM='})).text,'Synthetic text');
 assert.deepEqual(requests.slice(1),[{request_id:'synthetic-job'},{request_id:'synthetic-job'}]);
 assert.equal(new Set(nonces).size,3);
});
test('source extraction stops polling when cancelled',async()=>{
 const controller=new AbortController();let calls=0;
 const transport=createSignedTransport({baseUrl:'http://localhost:18000',pluginId:'synthetic',secret:'a'.repeat(64),resource:'documentExtract',sleep:async()=>controller.abort(new Error('Cancelled')),fetchImpl:async()=>{calls++;return {status:202,json:async()=>({pending:true,request_id:'synthetic-job'})}}});
 await assert.rejects(transport({filename:'sample.docx',data_base64:'Ynl0ZXM='},{signal:controller.signal}),/Cancelled/);
 assert.equal(calls,1);
});

test('PPTX reports the actual font requirement as plugin-owned output',async t=>{
 const api=handlers(),scopeDirectory=await mkdtemp(path.join(tmpdir(),'office-font-'));
 t.after(()=>rm(scopeDirectory,{recursive:true,force:true}));
 const execution={stepId:randomUUID(),workspace:{scopeDirectory}};
 const {resource_id,draft_revision}=await api.create_presentation({theme:{font:'MTS Sans'},slides:[{id:'neutral',notes:'',blocks:[]}]},execution);
 await api.inspect_presentation_slide({resource_id,slide_number:1},execution);
 const result=await api.save_presentation({resource_id,draft_revision,filename:'neutral.pptx'},execution);
 assert.ok(result.viewing_requirements.some(value=>value.includes('MTS Sans')&&value.includes('не встроены')));
 assert.ok(result.binary_output);
});
