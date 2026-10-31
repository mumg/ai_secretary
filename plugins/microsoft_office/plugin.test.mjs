import {test} from 'node:test';
import assert from 'node:assert/strict';
import {handlers} from './plugin.mjs';
import {createSignedTransport} from '../../plugin-sdk/index.mjs';

for (const [format,args] of Object.entries({docx:{blocks:[{type:'paragraph',text:'Synthetic document'}]},xlsx:{sheets:[{name:'Sheet',rows:[['Synthetic document']]}]},pptx:{slides:[{title:'Synthetic document',blocks:[]}]}})) {
 test(`${format} handler returns bytes and reads only host supplied bytes`,async()=>{
  const tools=handlers();
  const output=await tools['create_'+format]({filename:'sample.'+format,...args});
  assert.ok(output.binary_output.data_base64.length>0);
  assert.equal(output.download_url,undefined);
  const input={binaryInputs:{sample:{data_base64:output.binary_output.data_base64}}};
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
