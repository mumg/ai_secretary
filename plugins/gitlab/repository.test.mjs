import assert from 'node:assert/strict';
import test from 'node:test';
import {readFile} from 'node:fs/promises';
import {repositoryHandlers} from './repository.mjs';

const revision='a'.repeat(40),repository='https://gitlab.example.test/team/methods';
function fixture(){
 const calls=[];
 const handlers=repositoryHandlers({base_url:'https://gitlab.example.test',api_token:'synthetic-private-token'},async(url,options)=>{
  url=new URL(url);calls.push({url,options});assert.equal(url.origin,'https://gitlab.example.test');assert.equal(options.headers['PRIVATE-TOKEN'],'synthetic-private-token');assert.equal(options.redirect,'manual');
  if(url.pathname.endsWith('/commits/HEAD'))return Response.json({id:revision});
  if(url.pathname.endsWith('/repository/tree'))return Response.json([{path:'safe/SKILL.md',type:'blob',mode:'100644'},{path:'safe/run.py',type:'blob',mode:'100755'},{path:'safe/link',type:'blob',mode:'120000'}],{headers:{'x-next-page':'2'}});
  if(url.pathname.endsWith('/raw'))return new Response(url.pathname.includes('binary')?Buffer.from([0,255,1,2,3]):Buffer.from('Учебный пример'));
  throw Error('Unexpected API path');
 });return {handlers,calls};
}
test('repository tree fixes commit revision, handles pagination and reports file kinds',async()=>{
 const {handlers,calls}=fixture();const result=await handlers.repository_tree({repository});
 assert.equal(result.revision,revision);assert.equal(result.next_cursor,'2');assert.equal(result.entries[1].executable,true);assert.equal(result.entries[2].kind,'symlink');
 assert.ok(calls[0].url.pathname.includes('/team%2Fmethods/'));assert.equal(calls[1].url.searchParams.get('ref'),revision);
 const next=await handlers.repository_tree({repository,revision,cursor:'2'});assert.equal(next.revision,revision);assert.equal(calls.at(-1).url.searchParams.get('page'),'2');
});
test('text and binary repository reads paginate using explicit encoding and immutable revision',async()=>{
 const {handlers,calls}=fixture();
 const text=await handlers.repository_read_file({repository,revision,path:'safe/SKILL.md',offset:0,limit:3});assert.equal(text.content,'Уче');assert.equal(text.next_offset,3);assert.equal(text.encoding,'utf8');
 const bytes=await handlers.repository_read_file({repository,revision,path:'safe/binary.png',encoding:'base64',offset:1,limit:2});assert.deepEqual(Buffer.from(bytes.content,'base64'),Buffer.from([255,1]));assert.equal(bytes.next_offset,3);assert.equal(bytes.sha256.length,64);
 assert.ok(calls.every(call=>call.url.pathname.startsWith('/api/v4/projects/')),'No doubled slash or path outside the API');
});
test('URL routing is bound to the configured GitLab and selected repository subtree',async()=>{
 const {handlers,calls}=fixture();
 await assert.rejects(handlers.repository_tree({repository:'https://another.example/team/methods'}),error=>error.outcomeUnknown===false);
 await assert.rejects(handlers.repository_read_file({repository,revision,path:'../private'}));
 await assert.rejects(handlers.repository_read_file({repository:repository+'/-/tree/main/safe',revision,path:'outside/SKILL.md'}));
 assert.equal(calls.length,0,'Rejected addresses must not send the PAT anywhere');
});
test('repository tools advertise the universal read-only interface to the ordinary tool catalog',async()=>{
 const tools=JSON.parse(await readFile(new URL('repository-tools.json',import.meta.url)));
 assert.deepEqual(tools.map(tool=>tool.input_schema['x-repository'].operation),['list','read_file']);
 for(const tool of tools){assert.equal(tool.side_effects,false);assert.equal(tool.idempotent,true);assert.equal(tool.input_schema['x-repository'].version,1);assert.equal(tool.input_schema['x-repository'].handler,'repository.mjs');}
});
