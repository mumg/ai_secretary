import {createHash} from 'node:crypto';
import {JiraProvider, configuredProjects, issueKey, documentText, businessCustomFields} from './plugin.mjs';
import {ToolInputError} from './sdk/tools.mjs';
const KEY=/^[A-Z][A-Z0-9_]*-\d+$/, PROJECT=/^[A-Z][A-Z0-9_]*$/;
export const MAX_ATTACHMENT=16*1024*1024;
const clip=(v,n=2000)=>String(v??'').slice(0,n);
const bad=message=>{throw new ToolInputError(message);};
export const object=v=>v!==null&&typeof v==='object'&&!Array.isArray(v);
export function text(v,label,max=32768){if(typeof v!=='string'||!v.trim()||v.length>max)bad(`Некорректное поле ${label}`);return v.trim();}
export function projectScope(provider,project){
 project=text(project,'project',100).toUpperCase();if(!PROJECT.test(project))bad('Нужен ключ проекта Jira');
 const mappings=configuredProjects(provider.config);
 if(mappings!==null&&!Object.hasOwn(mappings,project))bad('Проект не выбран в настройках этого подключения Jira');
 return project;
}
export function keyOf(provider,reference){
 const key=typeof reference==='string'&&KEY.test(reference.toUpperCase())?reference.toUpperCase():issueKey(reference,provider.base);
 if(!key)bad('Нужен ключ задачи или URL задачи из этого подключения Jira');
 projectScope(provider,key.replace(/-\d+$/,''));return key;
}
export const issueURL=(p,key)=>`${p.base.href.replace(/\/$/,'')}/browse/${key}`;
export function checked(reply){
 if(reply.status==='available')return reply.data;
 return null;
}
export function failure(reply){return {ok:false,error:{code:reply.status,http_status:reply.http_status||0,message:reply.detail||({forbidden:'Нет разрешения Jira',not_found:'Задача или API не найдены',auth_required:'Проверьте авторизацию Jira',rate_limited:'Jira ограничила частоту запросов'}[reply.status]||'Jira недоступна'),outcome_unknown:!!reply.outcome_unknown,...(reply.retry_after?{retry_after:reply.retry_after}:{})}};}
export function adf(value){return {type:'doc',version:1,content:value.split(/\r?\n/).map(line=>({type:'paragraph',content:line?[{type:'text',text:line}]:[]}))};}
export const bodyText=(p,value)=>p.api==='3'?adf(value):value;
export function person(v){return v?{id:clip(v.accountId||v.name||v.key,320),name:clip(v.displayName,512)}:null;}
export function epicReference(p,issue){
 const fields=issue.fields||{};
 for(const [id,raw] of Object.entries(fields)){
  const name=String(issue.names?.[id]||'').toLowerCase();
  const type=String(issue.schema?.[id]?.custom||'').toLowerCase();
  if(!/gh-epic-link/.test(type)&&!/epic.*link|ссылка.*эпик|^эпик$/i.test(name))continue;
  const value=typeof raw==='string'?raw:raw?.key;
  const key=typeof value==='string'?(KEY.test(value.toUpperCase())?value.toUpperCase():issueKey(value,p.base)):null;
  if(key)return {key,url:issueURL(p,key),field_id:id};
 }
 return null;
}
export function publicIssue(p,issue){
 const f=issue.fields||{},custom=businessCustomFields(issue,p.base);
 return {id:String(issue.id||''),key:issue.key,epic:epicReference(p,issue),url:issueURL(p,issue.key),summary:clip(f.summary,500),description:clip(documentText(f.description),32768),
  description_truncated:documentText(f.description).length>32768,
  status:f.status?{id:String(f.status.id||''),name:clip(f.status.name)}:null,assignee:person(f.assignee),creator:person(f.creator),reporter:person(f.reporter),
  project:f.project?{key:f.project.key,name:clip(f.project.name)}:null,issue_type:f.issuetype?{id:String(f.issuetype.id||''),name:clip(f.issuetype.name)}:null,
  custom_fields:custom.slice(0,100).map(v=>({...v,value:clip(v.value,4000),value_truncated:v.value.length>4000})),custom_fields_truncated:custom.length>100,
  priority:f.priority?{id:String(f.priority.id),name:clip(f.priority.name)}:null,due_date:f.duedate||null,updated:f.updated||null,labels:(f.labels||[]).slice(0,100),
  attachments:(f.attachment||[]).slice(0,100).map(a=>({id:String(a.id),filename:clip(a.filename,255),size:a.size,mime_type:a.mimeType,created:a.created})),attachments_truncated:(f.attachment||[]).length>100};
}
export const issueFields='*all,-comment,-worklog';
export async function getIssue(p,key,options={}){return p.request(`/rest/api/${p.api}/issue/${key}?fields=${issueFields}&expand=names,schema`,options);}
const pageNumber=(v=0)=>{if(!Number.isInteger(v)||v<0||v>1000000)bad('Некорректная позиция страницы');return v;};
function pagination(data,items,startAt,limit){
 const next=startAt+items.length,total=Number.isSafeInteger(data.total)?data.total:null;
 const more=data.isLast===false||total!==null&&next<total||total===null&&data.isLast!==true&&items.length===limit;
 return {start_at:startAt,total,next_start_at:more&&items.length?next:null,incomplete:more&&!items.length};
}
export async function activity(p,key,args={},options={}){
 const limit=args.limit||50;if(!Number.isInteger(limit)||limit<1||limit>100)bad('limit должен быть от 1 до 100');
 const cs=pageNumber(args.comments_start_at),hs=pageNumber(args.history_start_at);
 const comments=await p.request(`/rest/api/${p.api}/issue/${key}/comment?startAt=${cs}&maxResults=${limit}&orderBy=created`,options);
 if(comments.status!=='available')return failure(comments);
 let history=await p.request(`/rest/api/${p.api}/issue/${key}/changelog?startAt=${hs}&maxResults=${limit}`,options),fallback=false;
 if(p.api==='2'&&history.status==='not_found'){
  const expanded=await p.request(`/rest/api/2/issue/${key}?fields=summary&expand=changelog`,options);
  if(expanded.status!=='available')return failure(expanded);
  history={status:'available',data:expanded.data.changelog};fallback=true;
 }
 if(history.status!=='available')return failure(history);
 const cd=comments.data,hd=history.data;
 if(!Array.isArray(cd?.comments)||!hd||!Array.isArray(hd.values||hd.histories))return {ok:false,error:{code:'invalid_response',message:'Jira не вернула полную структуру активности',outcome_unknown:false}};
 const all=hd.values||hd.histories,base=Number(hd.startAt)||0;
 let histories=fallback?all.slice(Math.max(0,hs-base),Math.max(0,hs-base)+limit):all;
 const historyPage=pagination(hd,histories,hs,limit);
 if(fallback&&(hs<base||base+all.length<(hd.total||0))){historyPage.incomplete=true;historyPage.next_start_at=null;histories=all.slice(-limit);}
 return {ok:true,key,url:issueURL(p,key),comments:cd.comments.map(c=>({id:String(c.id),author:person(c.author),created:c.created,updated:c.updated,body:clip(documentText(c.body),16000)})),history:histories.map(h=>({id:String(h.id),author:person(h.author),created:h.created,changes:(h.items||[]).slice(0,100).map(i=>({field:clip(i.field,100),from:clip(i.fromString,4000),to:clip(i.toString,4000)}))})),comments_page:pagination(cd,cd.comments,cs,limit),history_page:historyPage};
}
function values(fields){return Object.fromEntries(Object.entries(fields||{}).map(([id,f])=>[id,{name:f.name,required:!!f.required,hasDefaultValue:!!f.hasDefaultValue,schema:f.schema,operations:f.operations,allowed_values:Array.isArray(f.allowedValues)?f.allowedValues.slice(0,100).map(v=>({id:v.id,value:v.value,name:v.name})):undefined,allowed_values_truncated:(f.allowedValues?.length||0)>100}]));}
async function transitions(p,key,options){const r=await p.request(`/rest/api/${p.api}/issue/${key}/transitions?expand=transitions.fields`,options);return r.status==='available'?{ok:true,key,transitions:(r.data.transitions||[]).map(t=>({id:String(t.id),name:t.name,to:t.to?{id:String(t.to.id),name:t.to.name}:null,fields:values(t.fields)}))}:failure(r);}
function normalizeFields(p,raw,meta,{create=false}={}){
 if(!object(raw)||!Object.keys(raw).length||Buffer.byteLength(JSON.stringify(raw))>64000)bad('Нужен непустой объект fields до 64 КБ');
 const out={};
 for(const [key,value]of Object.entries(raw)){
  if(['status','project','issuetype'].includes(key)||!Object.hasOwn(meta,key))bad(`Поле ${key} нельзя изменить: получите метаданные Jira`);
  if(meta[key].operations&&!meta[key].operations.includes('set'))bad(`Поле ${key} не поддерживает set`);
  if(key==='description'&&typeof value==='string')out[key]=bodyText(p,value);
  else if(key==='assignee'){
   if(value===null)out[key]=null;
   else if(typeof value==='string')out[key]=p.api==='3'?{accountId:text(value,'assignee',320)}:{name:text(value,'assignee',320)};
   else bad('Исполнитель — ID из jira_assignees или null');
  }else out[key]=value;
 }
 if(create)for(const [key,field]of Object.entries(meta))if(field.required&&!field.hasDefaultValue&&!['project','issuetype'].includes(key)&&(out[key]===undefined||out[key]===null||out[key]===''))bad(`Jira требует поле ${key}`);
 return out;
}
async function createMeta(p,project,type,options){
 const root=`/rest/api/${p.api}/issue/createmeta/${project}/issuetypes`;
 const r=await p.request(type?`${root}/${encodeURIComponent(type)}?maxResults=100&startAt=${options.startAt||0}`:`${root}?maxResults=100&startAt=${options.startAt||0}`,options);
 if(r.status!=='not_found'||p.api!=='2')return r;
 const old=await p.request(`/rest/api/2/issue/createmeta?projectKeys=${project}&expand=projects.issuetypes.fields${type?'&issuetypeIds='+encodeURIComponent(type):''}`,options);
 if(old.status!=='available')return old;
 const types=old.data.projects?.find(v=>v.key===project)?.issuetypes;
 if(!types)return {status:'forbidden',detail:'Нет доступных типов задач для проекта'};
 if(!type)return {status:'available',data:{values:types.map(t=>({id:t.id,name:t.name,subtask:t.subtask})),isLast:true,total:types.length}};
 const fields=types.find(t=>String(t.id)===type)?.fields;
 return fields?{status:'available',data:{values:Object.entries(fields).map(([fieldId,f])=>({fieldId,...f})),isLast:true,total:Object.keys(fields).length}}:{status:'not_found',detail:'Тип задачи не найден'};
}
export function managementHandlers(loadConfig,{fetchImpl=fetch,readFile}={}){
 const wrap=fn=>async(args,execution={})=>{const p=new JiraProvider(await loadConfig(),fetchImpl);return fn(p,args,{signal:execution.signal},execution);};
 return {
  jira_issue_get:wrap(async(p,a,o)=>{const key=keyOf(p,a.issue),r=await getIssue(p,key,o);return r.status==='available'?{ok:true,issue:publicIssue(p,r.data)}:failure(r);}),
  jira_issue_search:wrap(async(p,a,o)=>{
   const projects=a.project?[projectScope(p,a.project)]:Object.keys(configuredProjects(p.config)||{});
   if(configuredProjects(p.config)!==null&&!projects.length)bad('Выберите проекты в настройках Jira');
   const clauses=[];if(projects.length)clauses.push(`project in (${projects.map(v=>JSON.stringify(v)).join(',')})`);
   if(a.query)clauses.push(`text ~ ${JSON.stringify(text(a.query,'query',200))}`);
   if(a.assignee)clauses.push(`assignee = ${JSON.stringify(text(a.assignee,'assignee',320))}`);
   const params=new URLSearchParams({jql:(clauses.join(' AND ')||'updated IS NOT EMPTY')+' ORDER BY updated DESC',fields:issueFields,maxResults:'50'});
   if(p.api==='3'&&a.next_page_token)params.set('nextPageToken',text(a.next_page_token,'next_page_token',2048));
   if(p.api==='2')params.set('startAt',String(pageNumber(a.start_at)));
   const r=await p.request(`/rest/api/${p.api}/search${p.api==='3'?'/jql':''}?${params}`,o);
   return r.status==='available'?{ok:true,issues:(r.data.issues||[]).map(i=>publicIssue(p,i)),next_page_token:r.data.nextPageToken||null,...(p.api==='2'?pagination(r.data,r.data.issues||[],a.start_at||0,50):{is_last:r.data.isLast===true})}:failure(r);
  }),
  jira_issue_metadata:wrap(async(p,a,o)=>{
   if(a.issue){const key=keyOf(p,a.issue),r=await p.request(`/rest/api/${p.api}/issue/${key}/editmeta`,o);return r.status==='available'?{ok:true,fields:values(r.data.fields)}:failure(r);}
   const project=projectScope(p,a.project),r=await createMeta(p,project,a.issue_type_id,{...o,startAt:pageNumber(a.start_at)});
   if(r.status!=='available')return failure(r);
   const entries=r.data.values||r.data.fields||r.data.issueTypes||[];
   return {ok:true,project,...(a.issue_type_id?{fields:values(Object.fromEntries(entries.map(f=>[f.fieldId||f.key,f])))}:{issue_types:entries.map(t=>({id:String(t.id),name:t.name,subtask:!!t.subtask}))}),...pagination(r.data,entries,a.start_at||0,100)};
  }),
  jira_assignees:wrap(async(p,a,o)=>{
   const selector=a.issue?'issueKey='+keyOf(p,a.issue):'project='+projectScope(p,a.project);
   const params=new URLSearchParams({[p.api==='3'?'query':'username']:text(a.query,'query',200),maxResults:'50',startAt:String(pageNumber(a.start_at))});
   const r=await p.request(`/rest/api/${p.api}/user/assignable/search?${selector}&${params}`,o);
   return r.status==='available'?{ok:true,users:r.data.map(person),next_start_at:r.data.length===50?(a.start_at||0)+50:null}:failure(r);
  }),
  jira_issue_create:wrap(async(p,a,o)=>{
   const project=projectScope(p,a.project),type=text(a.issue_type_id,'issue_type_id',100),meta={};
   for(let start=0;start<10000;){const r=await createMeta(p,project,type,{...o,startAt:start});if(r.status!=='available')return failure(r);const entries=r.data.values||r.data.fields||[];for(const f of entries)meta[f.fieldId||f.key]=f;const page=pagination(r.data,entries,start,100);if(page.incomplete)bad('Jira вернула неполные метаданные');if(page.next_start_at===null)break;start=page.next_start_at;if(start>=10000)bad('Слишком много полей Jira');}
   const fields=normalizeFields(p,a.fields,meta,{create:true});fields.project={key:project};fields.issuetype={id:type};
   const r=await p.request(`/rest/api/${p.api}/issue`,{...o,method:'POST',body:{fields}});
   return r.status==='available'?{ok:true,key:r.data.key,id:r.data.id,url:issueURL(p,r.data.key)}:failure(r);
  }),
  jira_issue_update:wrap(async(p,a,o)=>{
   const key=keyOf(p,a.issue),meta=await p.request(`/rest/api/${p.api}/issue/${key}/editmeta`,o);if(meta.status!=='available')return failure(meta);
   const fields=normalizeFields(p,a.fields,meta.data.fields||{});
   if(a.expected_updated){const r=await getIssue(p,key,o);if(r.status!=='available')return failure(r);if(r.data.fields.updated!==a.expected_updated)return {ok:false,error:{code:'conflict',message:'Задача изменена. Прочитайте актуальную версию перед записью.',outcome_unknown:false}};}
   const r=await p.request(`/rest/api/${p.api}/issue/${key}`,{...o,method:'PUT',body:{fields}});return r.status==='available'?{ok:true,key,url:issueURL(p,key),updated_fields:Object.keys(fields)}:failure(r);
  }),
  jira_issue_activity:wrap((p,a,o)=>activity(p,keyOf(p,a.issue),a,o)),
  jira_issue_comment:wrap(async(p,a,o)=>{const key=keyOf(p,a.issue),body=bodyText(p,text(a.body,'body'));const r=await p.request(`/rest/api/${p.api}/issue/${key}/comment`,{...o,method:'POST',body:{body}});return r.status==='available'?{ok:true,key,comment_id:String(r.data.id),url:issueURL(p,key)}:failure(r);}),
  jira_issue_transitions:wrap((p,a,o)=>transitions(p,keyOf(p,a.issue),o)),
  jira_issue_transition:wrap(async(p,a,o)=>{
   const key=keyOf(p,a.issue),r=await transitions(p,key,o);if(!r.ok)return r;
   const transition=r.transitions.find(t=>t.id===a.transition_id);if(!transition)bad('Переход недоступен: получите jira_issue_transitions');
   const fields=a.fields?normalizeFields(p,a.fields,transition.fields):{};
   for(const [id,f]of Object.entries(transition.fields))if(f.required&&!f.hasDefaultValue&&(fields[id]===undefined||fields[id]===null||fields[id]===''))bad(`Переход требует поле ${id}`);
   const reply=await p.request(`/rest/api/${p.api}/issue/${key}/transitions`,{...o,method:'POST',body:{transition:{id:transition.id},...(Object.keys(fields).length?{fields}:{})}});
   return reply.status==='available'?{ok:true,key,transition_id:transition.id,target_status:transition.to,url:issueURL(p,key)}:failure(reply);
  }),
  jira_issue_attach:wrap(async(p,a,o,execution)=>{
   const override=a.filename===undefined?null:text(a.filename,'filename',255);
   if(override&&(/[\\/\x00-\x1f\x7f]/.test(override)||override==='.'||override==='..'))bad('Имя вложения должно быть именем файла без пути');
   const key=keyOf(p,a.issue),existing=await getIssue(p,key,o);if(existing.status!=='available')return failure(existing);
   const limits=await p.request(`/rest/api/${p.api}/attachment/meta`,o);if(limits.status!=='available')return failure(limits);if(!limits.data.enabled)bad('Вложения отключены в Jira');
   if(!readFile)bad('Хост не предоставляет чтение файлов');
   const file=await readFile(a.file_id,execution);const bytes=Buffer.from(file.data_base64||'','base64'),name=override||file.file?.filename;
   if(!name||/[\\/\x00-\x1f]/.test(name)||!bytes.length||bytes.length>MAX_ATTACHMENT||bytes.length>Number(limits.data.uploadLimit||MAX_ATTACHMENT))bad('Файл пуст, имя недопустимо или превышен лимит вложения Jira (максимум 16 МиБ)');
   if(file.file.sha256&&createHash('sha256').update(bytes).digest('hex')!==file.file.sha256)bad('Контрольная сумма файла не совпадает');
   const form=new FormData();form.append('file',new Blob([bytes],{type:file.file.media_type||'application/octet-stream'}),name);
   const r=await p.request(`/rest/api/${p.api}/issue/${key}/attachments`,{...o,method:'POST',body:form,multipart:true});
   return r.status==='available'?{ok:true,key,attachments:r.data.map(v=>({id:String(v.id),filename:v.filename,size:v.size})),url:issueURL(p,key)}:failure(r);
  }),
 };
}
