import test from 'node:test';
import assert from 'node:assert/strict';
import {managementHandlers,activity} from './management.mjs';
import {JiraProvider} from './plugin.mjs';
import {subscriptionHandlers,pollSubscriptions} from './subscriptions.mjs';
const config={base_url:'https://jira.example.test/jira',api_token:'synthetic-token',project_mappings:'{"TEAM":"root"}'};
const response=(data,status=200)=>new Response(status===204?null:JSON.stringify(data),{status});
const issue={id:'42',key:'TEAM-42',fields:{summary:'Synthetic task',updated:'2026-01-01T12:00:00Z',status:{id:'1',name:'Open'}}};
test('issue read separates creator from reporter and returns named business fields in Cloud and DC',async()=>{
 for(const cloud of [true,false]){
  let seen;const identity=id=>cloud?{accountId:id,displayName:id}:{name:id,displayName:id};
  const sample={...issue,names:{customfield_24567:'Work type',customfield_24568:'Rank'},fields:{...issue.fields,creator:identity('original-creator'),reporter:identity('different-reporter'),assignee:identity('current-assignee'),customfield_24567:{value:'Architecture'},customfield_24568:'1|rank:'}};
  const h=managementHandlers(async()=>({...config,...(cloud?{api_email:'person@example.test'}:{})}),{fetchImpl:async(url,opt)=>{seen={url:new URL(url),opt};return response(sample);}});
  const r=await h.jira_issue_get({issue:'TEAM-42'});assert.equal(r.ok,true);
  assert.equal(r.issue.creator.id,'original-creator');assert.equal(r.issue.reporter.id,'different-reporter');assert.equal(r.issue.assignee.id,'current-assignee');
  assert.deepEqual(r.issue.custom_fields,[{id:'customfield_24567',name:'Work type',value:'Architecture',value_truncated:false}]);
  assert.equal(seen.url.searchParams.get('fields'),'*all,-comment,-worklog');assert.equal(seen.url.searchParams.get('expand'),'names,schema');assert.equal(seen.opt.method,'GET');
  delete sample.fields.creator;
  assert.equal((await h.jira_issue_get({issue:'TEAM-42'})).issue.creator,null);
 }
});
test('issue read marks truncated description, field values and field lists',async()=>{
 const fields={...issue.fields,description:'x'.repeat(33000)},names={};
 for(let n=0;n<101;n++){fields['customfield_'+(20000+n)]='value';names['customfield_'+(20000+n)]='Business '+n;}
 fields.customfield_20000='x'.repeat(5000);
 const h=managementHandlers(async()=>config,{fetchImpl:async()=>response({...issue,fields,names})});
 const r=(await h.jira_issue_get({issue:'TEAM-42'})).issue;
 assert.equal(r.description_truncated,true);assert.equal(r.description.length,32768);
 assert.equal(r.custom_fields_truncated,true);assert.equal(r.custom_fields.length,100);
 assert.equal(r.custom_fields[0].value_truncated,true);assert.equal(r.custom_fields[0].value.length,4000);
});
test('Cloud comment uses ADF, context path and preserves Unicode; DC uses text',async()=>{
 for(const cloud of [true,false]){
  let seen;const h=managementHandlers(async()=>({...config,...(cloud?{api_email:'person@example.test'}:{})}),{fetchImpl:async(url,opt)=>{seen={url:String(url),opt};return response({id:'7'});}});
  assert.equal((await h.jira_issue_comment({issue:'TEAM-42',body:'Первая строка\nВторая строка'})).ok,true);
  assert.match(seen.url,new RegExp(`/jira/rest/api/${cloud?'3':'2'}/issue/TEAM-42/comment`));
  const body=JSON.parse(seen.opt.body).body;assert.equal(cloud?body.content[1].content[0].text:body.split('\n')[1],'Вторая строка');
  assert.equal(seen.opt.redirect,'manual');
 }
});
test('scope rejects foreign projects and hosts before any request',async()=>{
 let calls=0;const h=managementHandlers(async()=>config,{fetchImpl:async()=>{calls++;return response({});}});
 await assert.rejects(h.jira_issue_get({issue:'OTHER-1'}),/Проект/);
 await assert.rejects(h.jira_issue_comment({issue:'https://other.example.test/browse/TEAM-1',body:'text'}),/URL/);
 assert.equal(calls,0);
});
test('transition requires an offered transition ID and required fields; 204 succeeds',async()=>{
 const calls=[];const h=managementHandlers(async()=>config,{fetchImpl:async(url,opt)=>{calls.push(opt);return opt.method==='GET'?response({transitions:[{id:'21',name:'Resolve',to:{id:'99',name:'Done'},fields:{resolution:{required:true,operations:['set']}}}]}):response(null,204);}});
 await assert.rejects(h.jira_issue_transition({issue:'TEAM-42',transition_id:'99'}),/недоступен/);
 await assert.rejects(h.jira_issue_transition({issue:'TEAM-42',transition_id:'21'}),/resolution/);
 const r=await h.jira_issue_transition({issue:'TEAM-42',transition_id:'21',fields:{resolution:{id:'1'}}});assert.equal(r.ok,true);assert.equal(calls.filter(c=>c.method==='POST').length,1);
});
test('write timeout is uncertain and never retried; HTTP 400 is a known rejection',async()=>{
 let count=0;const h=managementHandlers(async()=>config,{fetchImpl:async()=>{count++;throw Error('connection reset');}});
 const result=await h.jira_issue_comment({issue:'TEAM-42',body:'Synthetic text'});assert.equal(result.error.outcome_unknown,true);assert.equal(count,1);
 const h2=managementHandlers(async()=>config,{fetchImpl:async()=>response({errors:{body:'Required'}},400)});
 const rejected=await h2.jira_issue_comment({issue:'TEAM-42',body:'text'});assert.equal(rejected.error.outcome_unknown,false);assert.match(rejected.error.message,/Required/);
});
test('attachment is an actual multipart file, never a local path or returned base64',async()=>{
 let uploaded;const bytes=Buffer.from('Синтетический файл');
 const h=managementHandlers(async()=>config,{readFile:async(id,exec)=>{assert.equal(id,'file-id');assert.equal(exec.leaseToken,'lease');return {file:{filename:'пример.txt'},data_base64:bytes.toString('base64')};},fetchImpl:async(url,opt)=>{
  if(String(url).endsWith('/attachment/meta'))return response({enabled:true,uploadLimit:1024});
  if(opt.method==='POST'){uploaded=opt;return response([{id:'1',filename:'пример.txt',size:bytes.length}]);}return response(issue);
 }});
 const result=await h.jira_issue_attach({issue:'TEAM-42',file_id:'file-id'},{leaseToken:'lease'});assert.equal(result.ok,true);assert.equal(uploaded.headers['X-Atlassian-Token'],'no-check');assert.equal(uploaded.headers['Content-Type'],undefined);assert.equal(uploaded.body.get('file').name,'пример.txt');assert.deepEqual(Buffer.from(await uploaded.body.get('file').arrayBuffer()),bytes);assert.equal(JSON.stringify(result).includes(bytes.toString('base64')),false);
});
test('attachment upload can set the delivered filename without regenerating or changing bytes',async()=>{
 const bytes=Buffer.from('Synthetic saved diagram');let uploaded;
 const h=managementHandlers(async()=>config,{readFile:async()=>({file:{filename:'working-diagram.drawio'},data_base64:bytes.toString('base64')}),fetchImpl:async(url,opt)=>{
  if(String(url).endsWith('/attachment/meta'))return response({enabled:true,uploadLimit:1024});
  if(opt.method==='POST'){uploaded=opt.body.get('file');return response([{id:'9',filename:uploaded.name,size:bytes.length}]);}
  return response(issue);
 }});
 assert.equal((await h.jira_issue_attach({issue:'TEAM-42',file_id:'source',filename:'TEAM-42.drawio'})).ok,true);
 assert.equal(uploaded.name,'TEAM-42.drawio');assert.deepEqual(Buffer.from(await uploaded.arrayBuffer()),bytes);
 for(const filename of ['../TEAM-42.drawio','C:\\file.drawio','bad\nname.drawio','..'])await assert.rejects(h.jira_issue_attach({issue:'TEAM-42',file_id:'source',filename}),/Имя/);
});
test('Data Center truncated expand is explicitly incomplete',async()=>{
 const p=new JiraProvider(config,async url=>String(url).includes('/comment?')?response({comments:[],total:0}):String(url).includes('/changelog?')?response({},404):response({changelog:{histories:[{id:'1',items:[]}],startAt:0,total:10}}));
 const r=await activity(p,'TEAM-42');assert.equal(r.ok,true);assert.equal(r.history_page.incomplete,true);assert.equal(r.history_page.next_start_at,null);
});
test('subscriptions retain checkpoint after delivery failure, deduplicate retries and stop polling',async()=>{
 const context=new Map(),client={getContext:async key=>({found:context.has(key),value:structuredClone(context.get(key))}),setContext:async(key,value)=>context.set(key,structuredClone(value)),deleteContext:async key=>context.delete(key)};
 let clock=new Date('2026-01-01T12:00:00Z'),comment=false,queries=0;const fetchImpl=async url=>{queries++;if(String(url).includes('/comment?'))return response({comments:comment?[{id:'7',created:'2026-01-01T12:01:00Z',updated:'2026-01-01T12:01:00Z',body:'Synthetic update'}]:[],total:comment?1:0});if(String(url).includes('/changelog?'))return response({values:[],total:0,isLast:true});return response({...issue,fields:{...issue.fields,updated:comment?'2026-01-01T12:01:00Z':issue.fields.updated}});};
 const h=subscriptionHandlers(async()=>config,client,{fetchImpl,now:()=>clock}),p=new JiraProvider(config,fetchImpl);
 await h.jira_issue_watch({issue:'TEAM-42',action:'start'});comment=true;clock=new Date('2026-01-01T12:02:00Z');
 const ids=new Set();let fail=true;const notify=async v=>{ids.add(v.external_id);if(fail){fail=false;throw Error('lost acknowledgement');}};
 assert.equal((await pollSubscriptions(p,client,notify,{now:()=>clock})).failed,1);
 assert.equal((await pollSubscriptions(p,client,notify,{now:()=>clock})).failed,0);assert.equal(ids.size,1);
 await h.jira_issue_watch({issue:'TEAM-42',action:'stop'});const before=queries;await pollSubscriptions(p,client,notify,{now:()=>clock});assert.equal(queries,before);
});

test('epic reference normalizes localized names and schema without field IDs',async()=>{
 for(const [name,schema] of [['Ссылка на эпик',{}],['Epic Link',{}],['Configured label',{custom:'com.pyxis.greenhopper.jira:gh-epic-link'}]]){
  const sample={...issue,names:{customfield_35791:name},schema:{customfield_35791:schema},fields:{...issue.fields,customfield_35791:'TEAM-7'}};
  const h=managementHandlers(async()=>config,{fetchImpl:async()=>response(sample)});
  const result=await h.jira_issue_get({issue:'TEAM-42'});
  assert.deepEqual(result.issue.epic,{key:'TEAM-7',url:'https://jira.example.test/jira/browse/TEAM-7',field_id:'customfield_35791'});
 }
});
