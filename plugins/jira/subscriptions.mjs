import {createHash,randomUUID} from 'node:crypto';
import {JiraProvider} from './plugin.mjs';
import {keyOf,getIssue,activity,failure,issueURL} from './management.mjs';
import {ToolInputError} from './sdk/tools.mjs';
const LIST='jira_watches';
const digest=v=>createHash('sha256').update(JSON.stringify(v)).digest('hex');
const stateKey=key=>'jira_watch_'+digest(key).slice(0,32);
let locked=Promise.resolve();
function lock(fn){const next=locked.then(fn);locked=next.catch(()=>{});return next;}
async function watches(client){const r=await client.getContext(LIST);return r.found&&r.value&&typeof r.value==='object'?r.value:{};}
function identity(p){return digest([p.base.href,p.api,p.config.api_email||'',p.config.api_token]);}
export function subscriptionHandlers(loadConfig,client,{fetchImpl=fetch,now=()=>new Date()}={}){
 return {jira_issue_watch:async(a,execution={})=>{
  const p=new JiraProvider(await loadConfig(),fetchImpl);
  if(a.action==='list'){const entries=await watches(client),subscriptions=[];for(const v of Object.values(entries)){const s=(await client.getContext(stateKey(v.key))).value||{};subscriptions.push({key:v.key,url:issueURL(p,v.key),started_at:v.started_at,connection_matches:v.identity===identity(p),checked_at:s.checked_at||null,last_error:s.last_error||null});}return {ok:true,subscriptions};}
  const key=keyOf(p,a.issue);
  if(!['start','stop'].includes(a.action))throw new ToolInputError('action: start, stop или list');
  if(a.action==='stop')return lock(async()=>{const entries=await watches(client);delete entries[key];await client.setContext(LIST,entries);await client.deleteContext(stateKey(key));return {ok:true,key,watching:false};});
  const baseline=now().toISOString(),issue=await getIssue(p,key,{signal:execution.signal});if(issue.status!=='available')return failure(issue);
  return lock(async()=>{
   const entries=await watches(client);if(entries[key]?.identity===identity(p))return {ok:true,key,watching:true,started_at:entries[key].started_at};
   if(!entries[key]&&Object.keys(entries).length>=50)throw new ToolInputError('Можно наблюдать не более 50 задач на подключение');
   const watch={key,id:randomUUID(),identity:identity(p),started_at:baseline};
   // Store the baseline first: the poller cannot see a subscription without it.
   await client.setContext(stateKey(key),{id:watch.id,since:baseline,history_start:0});entries[key]=watch;await client.setContext(LIST,entries);
   return {ok:true,key,watching:true,started_at:baseline};
  });
 }};
}
export async function pollSubscriptions(provider,client,notify,{signal,now=()=>new Date(),maxPages=2}={}){
 const entries=await watches(client);let delivered=0,failed=0;
 for(const watch of Object.values(entries)){
  if(signal?.aborted)break;
  try{
   keyOf(provider,watch.key);
   if(watch.identity!==identity(provider))throw Error('Connection changed; renew the subscription');
   const saved=await client.getContext(stateKey(watch.key));let state=saved.value;
   if(!saved.found||state?.id!==watch.id)throw Error('Watch checkpoint unavailable');
   const issue=await getIssue(provider,watch.key,{signal});if(issue.status!=='available')throw Error('Issue unavailable');
   if(!state.scan&&state.issue_updated===issue.data.fields?.updated&&Date.parse(state.checked_at||'')>now().getTime()-300000)continue;
   state={...state,scan:state.scan||{until:now().toISOString(),comments_start:0,history_start:state.history_start||0,comments_done:false,history_done:false,issue_updated:issue.data.fields?.updated}};
   for(let page=0;page<maxPages;page++){
    const scan=state.scan;
    const result=await activity(provider,watch.key,{comments_start_at:scan.comments_start,history_start_at:scan.history_start,limit:100},{signal});
    if(!result.ok||result.comments_page.incomplete)throw Error('Activity history unavailable or incomplete');
    const since=Date.parse(state.since),until=Date.parse(scan.until),events=[];
    const include=date=>Number.isFinite(Date.parse(date))&&Date.parse(date)>since&&Date.parse(date)<=until;
    if(!scan.comments_done)for(const c of result.comments)if(include(c.updated||c.created))events.push({id:`comment:${c.id}:${c.updated||c.created}`,body:`Комментарий ${c.author?.name||''} (${c.updated||c.created}):\n\n${c.body}`});
    if(!scan.history_done)for(const h of result.history)if(include(h.created))events.push({id:`history:${h.id}`,body:`Изменения ${h.author?.name||''} (${h.created}):\n\n`+h.changes.map(v=>`${v.field}: ${v.from||'—'} → ${v.to||'—'}`).join('\n')});
    if(result.history_page.incomplete)events.push({id:'history-coverage:'+watch.id,body:'Jira предоставляет только часть истории этой задачи. Комментарии и доступные изменения отслеживаются; полнота истории не гарантируется. Полную историю можно посмотреть в Jira.'});
    for(const a of issue.data.fields?.attachment||[])if(include(a.created))events.push({id:`attachment:${a.id}`,body:`Добавлен файл: ${a.filename} (${a.size||0} байт).`});
    const kept=await lock(async()=>{
     if((await watches(client))[watch.key]?.id!==watch.id)return false;
     for(const event of events){await notify({stream_key:'jira:'+digest(provider.base.href).slice(0,12)+':'+watch.key,external_id:'jira:'+digest([provider.base.href,watch.key,event.id]),title:`Jira: ${watch.key}`,body:event.body.slice(0,30000),source_url:issueURL(provider,watch.key)},{signal});delivered++;}
     if(!scan.comments_done){scan.comments_start=result.comments_page.next_start_at??scan.comments_start+result.comments.length;scan.comments_done=result.comments_page.next_start_at===null;}
     if(!scan.history_done){
      // Do not consume entries newer than the scan boundary. They belong to the next scan.
      const future=result.history.findIndex(h=>Date.parse(h.created)>until);
      scan.history_start=future>=0?scan.history_start+future:result.history_page.next_start_at??scan.history_start+result.history.length;
      scan.history_done=future>=0||result.history_page.next_start_at===null;
      if(result.history_page.incomplete){scan.history_start=0;scan.history_done=true;}
     }
     if(scan.comments_done&&scan.history_done)state={id:watch.id,since:scan.until,history_start:scan.history_start,issue_updated:scan.issue_updated,checked_at:now().toISOString()};
     await client.setContext(stateKey(watch.key),state);return true;
    });
    if(!kept||!state.scan)break;
   }
  }catch(error){failed++;try{await lock(async()=>{if((await watches(client))[watch.key]?.id!==watch.id)return;const saved=await client.getContext(stateKey(watch.key));if(saved.value?.id===watch.id)await client.setContext(stateKey(watch.key),{...saved.value,last_error:String(error.message||'Activity unavailable').slice(0,500)});});}catch{}console.log(JSON.stringify({event:'Jira activity poll failed',level:'WARN',issue:watch.key,error_type:error.name}));}
 }
 return {watched:Object.keys(entries).length,delivered,failed};
}
