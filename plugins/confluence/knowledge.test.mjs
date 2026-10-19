import test from 'node:test';
import assert from 'node:assert/strict';
import {ConfluenceProvider} from './plugin.mjs';
import {catalogPages,localPath,selectedSpaces,syncKnowledge} from './knowledge.mjs';
const base='https://wiki.example.test/confluence';
const page=(id,number=1)=>({id,type:'page',title:'Synthetic guide '+id,space:{key:'TEAM'},version:{number,when:'2026-01-01T00:00:00Z'},body:{storage:{value:'<p>Full synthetic content</p>'}},ancestors:[]});
function fixture(){
 const requests=[],calls=[],documents=new Map();let fail=false,version=1;
 const provider=new ConfluenceProvider({base_url:base,auth_type:'pat',personal_token:'synthetic-token',space_keys:'["TEAM"]'},async(url,options)=>{
  requests.push({url:String(url),options});const u=new URL(url);let body;
  if(u.pathname.endsWith('/space/TEAM')) body={key:'TEAM'};
  else if(u.pathname.endsWith('/content/search')) {
   assert.match(u.searchParams.get('cql'),/space="TEAM"/);
   if(u.searchParams.get('start')) {if(fail)return new Response('',{status:503});body={results:[page('2')]};}
   else body={results:[page('1',version)],_links:{next:'/rest/api/content/search?cql=type%3Dpage%20and%20space%3D%22TEAM%22&start=1'}};
  } else if(u.pathname.endsWith('/child/attachment'))body={results:[]};
  else if(u.pathname.endsWith('/content/1'))body=page('1',version);
  else if(u.pathname.endsWith('/content/2'))body=page('2');
  else throw Error('Unexpected URL '+url);
  return new Response(JSON.stringify(body),{headers:{'content-type':'application/json'}});
 });
 const transport=async body=>{
  calls.push(body);const d=body.document;
  if(body.action==='put')documents.set(d.id,{...d,scan:body.scan_id});
  if(body.action==='touch'){const saved=documents.get(d.id);const unchanged=saved?.version===d.version;if(unchanged)saved.scan=body.scan_id;return {unchanged};}
  if(body.action==='remove')documents.delete(d.id);
  if(body.action==='finish')for(const [id,value]of documents)if(value.scan!==body.scan_id)documents.delete(id);
  return {};
 };
 return {provider,transport,requests,calls,documents,setFailure:()=>{fail=true;},update:()=>{version++;}};
}
test('indexes every catalog page, reuses unchanged versions and rereads updates',async()=>{
 const f=fixture();
 assert.deepEqual(await syncKnowledge(f.provider,f.transport),{documents:2,skipped_attachments:0});
 assert.equal(f.documents.size,2);assert.match(f.documents.get('page:2').content,/Full synthetic/);
 const reads=()=>f.requests.filter(r=>/\/content\/[12]\?/.test(r.url)).length;
 assert.equal(reads(),2);
 await syncKnowledge(f.provider,f.transport);assert.equal(reads(),2);
 f.update();await syncKnowledge(f.provider,f.transport);assert.equal(reads(),3);
 assert.equal(f.documents.get('page:1').version,'confluence-index-v1:2');
 assert.equal(f.calls.filter(c=>c.action==='finish').length,3);
});
test('a pagination failure preserves unseen documents and never finishes the snapshot',async()=>{
 const f=fixture();await syncKnowledge(f.provider,f.transport);f.calls.length=0;f.setFailure();
 await assert.rejects(syncKnowledge(f.provider,f.transport),/unavailable/);
 assert.equal(f.calls.some(c=>c.action==='finish'),false);assert.equal(f.documents.size,2);
});
test('catalog and download URLs cannot forward credentials to another host',async()=>{
 const f=fixture();
 assert.equal(localPath(f.provider,'/rest/api/space?start=100'),'/rest/api/space?start=100');
 assert.equal(localPath(f.provider,base+'/download/attachments/1/sample.txt'),'/download/attachments/1/sample.txt');
 for(const url of ['https://other.example.test/rest/api/space','//other.example.test/file','https://wiki.example.test/other/file'])assert.throws(()=>localPath(f.provider,url));
 f.provider.fetch=async()=>new Response(JSON.stringify({results:[{id:'1'}],_links:{next:'https://other.example.test/rest/api/space'}}));
 await assert.rejects(async()=>{for await(const value of catalogPages(f.provider,'/rest/api/space'))void value;},/external URL/);
});
test('root pages and selected spaces are validated before indexing',async()=>{
 assert.throws(()=>selectedSpaces({space_keys:'[]'}));
 assert.throws(()=>selectedSpaces({space_keys:'["TEAM"]',root_page_id:'1 or type=page'}));
 const f=fixture();f.provider.config.root_page_id='9';
 f.provider.fetch=async()=>new Response(JSON.stringify({space:{key:'OTHER'}}));
 await assert.rejects(syncKnowledge(f.provider,f.transport),/Корневая страница/);
 assert.equal(f.calls.some(c=>c.action==='finish'),false);
});
test('indexes text and parsed attachments and reports unsupported formats',async()=>{
 const f=fixture(),original=f.provider.fetch;
 f.provider.fetch=async(url,options)=>{
  const value=String(url);
  if(value.includes('/content/1/child/attachment'))return new Response(JSON.stringify({results:[
   {id:'10',title:'sample.txt',version:page('1').version,_links:{download:'/download/attachments/1/sample.txt'}},
   {id:'11',title:'sample.pdf',version:page('1').version,_links:{download:'/download/attachments/1/sample.pdf'}},
   {id:'12',title:'sample.png'}]}));
  if(value.includes('/download/attachments/')){assert.equal(options.redirect,'manual');assert.equal(options.headers.Authorization,'Bearer synthetic-token');return new Response('Synthetic attachment');}
  return original(url,options);
 };
 const extract=async body=>{assert.equal(body.filename,'sample.pdf');return {text:'Extracted synthetic PDF',truncated:false};};
 assert.deepEqual(await syncKnowledge(f.provider,f.transport,extract),{documents:4,skipped_attachments:1});
 assert.equal(f.documents.get('attachment:10').content,'Synthetic attachment');
 assert.equal(f.documents.get('attachment:11').content,'Extracted synthetic PDF');
 assert.match(f.documents.get('attachment:11').url,/pageId=1$/);
 f.update();f.calls.length=0;f.documents.delete('attachment:11');
 await assert.rejects(syncKnowledge(f.provider,f.transport,async()=>({text:'partial',truncated:true})),/truncated/);
 assert.equal(f.calls.some(c=>c.action==='finish'),false);
});

test('page scope derives its space from the root and uses the same connection as space scope',async()=>{
 const f=fixture(),original=f.provider.fetch;
 f.provider.config.scope_type='page';f.provider.config.root_page_id='1';delete f.provider.config.space_keys;
 f.provider.fetch=async(url,options)=>{
  const u=new URL(url);
  if(u.pathname.endsWith('/content/search')) {
   assert.match(u.searchParams.get('cql'),/id=1 or ancestor=1/);
   return new Response(JSON.stringify({results:[page('1')]}));
  }
  return original(url,options);
 };
 await syncKnowledge(f.provider,f.transport);
 assert.deepEqual([...f.documents.keys()],['page:1']);
 f.provider.config.scope_type='space';f.provider.config.space_keys='["TEAM"]';
 f.provider.fetch=async(url,options)=>{
  const u=new URL(url);
  if(u.pathname.endsWith('/content/search')) assert.doesNotMatch(u.searchParams.get('cql'),/ancestor/);
  return original(url,options);
 };
 await syncKnowledge(f.provider,f.transport);
 assert.deepEqual([...f.documents.keys()],['page:1','page:2']);
});

test('mixed page and space scopes index overlapping pages once and retain every project mapping scope',async()=>{
 const f=fixture(),original=f.provider.fetch;
 f.provider.config.tracking_scopes=JSON.stringify([{type:'page',id:'1',project_id:'root'},{type:'space',id:'TEAM',project_id:'synthetic-project'},{type:'page',id:'1',project_id:'synthetic-project'}]);
 f.provider.fetch=async(url,options)=>String(url).includes('/content/1?expand=space') ? new Response(JSON.stringify({id:'1',space:{key:'TEAM'}})) : original(url,options);
 const result=await syncKnowledge(f.provider,f.transport);
 assert.equal(result.documents,2);
 assert.equal(f.calls.filter(c=>c.action==='put' && c.document.id==='page:1').length,1);
 assert.deepEqual(f.documents.get('page:1').scope_ids,['page:1','space:TEAM']);
 assert.deepEqual(f.documents.get('page:2').scope_ids,['space:TEAM']);
 const next=f.calls.filter(c=>c.action==='touch');assert.ok(next.every(c=>c.document.scope_ids.length));
});

test('PDF extraction NUL separators are normalized before document sync',async()=>{
 const f=fixture(),original=f.provider.fetch;
 f.provider.fetch=async(url,options)=>{
  const path=new URL(url).pathname;
  if(path.endsWith('/content/1/child/attachment'))return Response.json({results:[{id:'77',title:'synthetic.pdf',version:page('1').version,_links:{download:'/download/attachments/1/synthetic.pdf'}}]});
  if(path.endsWith('/synthetic.pdf'))return new Response('Synthetic PDF bytes');
  return original(url,options);
 };
 const extract=async()=>({text:'Synthetic\u0000PDF\u0000text',truncated:false});
 await syncKnowledge(f.provider,async body=>{
  if(body.action==='put')assert.ok(!body.document.content.includes('\u0000'),'Invalid document reached server');
  return f.transport(body);
 },extract);
 assert.equal(f.documents.get('attachment:77').content,'Synthetic PDF text');
 assert.equal(f.calls.at(-1).action,'finish');
});
