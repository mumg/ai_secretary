import test from 'node:test';
import assert from 'node:assert/strict';
import {lookupCatalog,runCatalog} from './catalog.mjs';
const fixture=()=>({base:new URL('https://wiki.example.test/wiki'),calls:[],async request(path){this.calls.push(path);return {status:'available',data:{id:'12345',title:'Synthetic page',type:'page',space:{key:'DOC'},results:[{id:'12345',title:'Synthetic page'}],_links:{next:'/rest/api/content/search?start=20'}}};}});
test('blank lookup never enumerates pages or spaces',async()=>{
 const p=fixture();assert.deepEqual(await lookupCatalog(p,'root_page_id',''),{items:[]});assert.deepEqual(await lookupCatalog(p,'space_keys',''),{items:[]});assert.equal(p.calls.length,0);
});
test('page title search is bounded and does not fetch pagination or bodies',async()=>{
 const p=fixture();const r=await lookupCatalog(p,'root_page_id','Synthetic "page"');assert.equal(r.items[0].id,'12345');assert.equal(p.calls.length,1);
 const url=new URL(p.calls[0],'https://wiki.example.test');assert.equal(url.pathname,'/rest/api/content/search');assert.equal(url.searchParams.get('limit'),'20');assert.equal(url.searchParams.get('expand'),'space');assert.equal(url.searchParams.get('cql'),'type=page AND title~"Synthetic \\"page\\""');
});
test('numeric ID and same-connection page URLs use one direct lookup',async()=>{
 for(const q of ['12345','https://wiki.example.test/wiki/pages/viewpage.action?pageId=12345','https://wiki.example.test/wiki/spaces/DOC/pages/12345/Synthetic']) {
  const p=fixture();const r=await lookupCatalog(p,'root_page_id',q);assert.equal(r.items[0].id,'12345');assert.deepEqual(p.calls,['/rest/api/content/12345?expand=space']);
 }
});
test('foreign and out-of-context URLs never receive connection credentials',async()=>{
 for(const q of ['https://other.example.test/wiki/pages/12345','https://wiki.example.test/outside/pages/12345']) {
  const p=fixture();await assert.rejects(lookupCatalog(p,'root_page_id',q),/настроенного подключения/);assert.equal(p.calls.length,0);
 }
});
test('missing page is a normal empty result; denied access stays visible',async()=>{
 const p=fixture();p.request=async()=>({status:'not_found'});assert.deepEqual((await lookupCatalog(p,'root_page_id','12345')).items,[]);
 p.request=async()=>({status:'forbidden'});await assert.rejects(lookupCatalog(p,'root_page_id','12345'),/Нет доступа/);
});
test('space key lookup does not download the complete space list',async()=>{
 const p=fixture();p.request=async function(path){this.calls.push(path);return {status:'available',data:{key:'DOC',name:'Synthetic docs'}}};
 assert.equal((await lookupCatalog(p,'space_keys','DOC')).items[0].id,'DOC');assert.deepEqual(p.calls,['/rest/api/space/DOC']);
});

for(const [name,response,status] of [
 ['authenticated account',{status:'available',data:{type:'known'}},'authorized'],
 ['anonymous HTTP success',{status:'available',data:{type:'anonymous'}},'auth_required'],
 ['expired credentials',{status:'auth_required'},'auth_required'],
 ['access forbidden',{status:'forbidden'},'unavailable'],
 ['service failure',{status:'unavailable'},'unavailable'],
 ['unexpected JSON',{status:'available',data:{type:'page'}},'unavailable']
]) test('connection check: '+name,async()=>{
 const calls=[];const provider={async request(path){calls.push(path);return response;}};
 assert.deepEqual(await runCatalog({action:'check_connection'},provider),{status});
 assert.deepEqual(calls,['/rest/api/user/current']);
});
test('connection timeout is unavailable and does not expose credentials',async()=>{
 assert.deepEqual(await runCatalog({action:'check_connection'},{request:async()=>{throw Error('synthetic secret');}}),{status:'unavailable'});
});
