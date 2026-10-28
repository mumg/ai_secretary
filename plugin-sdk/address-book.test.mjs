import test from 'node:test';
import assert from 'node:assert/strict';
import {Readable,Writable} from 'node:stream';
import {serveAddressBook} from './index.mjs';
async function invoke(request,search){let response='';await serveAddressBook({search},{input:Readable.from([JSON.stringify(request)]),output:new Writable({write(chunk,encoding,callback){response+=chunk;callback();}})});return JSON.parse(response);}
const request={version:1,action:'search',query:'Synthetic person',limit:20,settings:{token:'synthetic-secret'}};
test('address book SDK receives only the scoped request and returns normalized contacts',async()=>{
 const result=await invoke(request,async args=>{assert.equal(args.query,'Synthetic person');assert.equal(args.settings.token,'synthetic-secret');assert.ok(args.signal);return {items:[{name:'Synthetic Person',email:'SYNTHETIC@EXAMPLE.TEST',phones:[{label:'Business',value:'+10000000001'}]}],truncated:false};});
 assert.equal(result.items[0].email,'synthetic@example.test');assert.equal(result.version,1);assert.equal(result.truncated,false);
});
test('address book SDK rejects invalid contacts and never echoes private errors',async()=>{
 for(const contact of [{name:'Synthetic',email:'invalid'},{name:'Synthetic',email:'test@example.test',unexpected:'private'}]){const result=await invoke(request,async()=>({items:[contact],truncated:false}));assert.deepEqual(result,{version:1,error:'unavailable'});}
 const failed=await invoke(request,async()=>{throw Error('private-query-secret');});assert.deepEqual(failed,{version:1,error:'unavailable'});
 let called=false;const malformed=await invoke({...request,query:''},async()=>{called=true;return {items:[],truncated:false};});assert.equal(called,false);assert.deepEqual(malformed,{version:1,error:'unavailable'});
});
