import {ConfluenceProvider,trustSystemCAs,pageID,displayPage} from './plugin.mjs';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';

const quote = value => JSON.stringify(String(value));
const errors={auth_required:'Выполните вход в Confluence.',forbidden:'Нет доступа к странице или разделу Confluence.',unavailable:'Confluence недоступен. Повторите поиск.'};
function available(result) {
 if(result.status==='not_found') return null;
 if(result.status!=='available') throw Error(errors[result.status] || 'Не удалось выполнить поиск в Confluence.');
 return result.data;
}
const pageItem = p => ({id:String(p.id),name:`${p.title || p.id}${p.space?.key ? ` · ${p.space.key}` : ''} · ${p.id}`.slice(0,200)});
export async function lookupCatalog(provider,field,query='',ids=[]) {
 query=String(query).trim();
 if(query.length>500) throw Error('Поисковый запрос слишком длинный');
 if(field==='root_page_id') {
  if(!query && ids.length===1) query=String(ids[0]);
  if(!query) return {items:[]};
  let id=/^[1-9]\d{0,19}$/.test(query) ? query : null, display=null;
  if(/^https?:\/\//i.test(query)) {
   id=pageID(query,provider.base); display=displayPage(query,provider.base);
   if(!id && !display) throw Error('Вставьте URL страницы настроенного подключения Confluence.');
  }
  if(id) {
   const data=available(await provider.request(`/rest/api/content/${id}?expand=space`));
   return {items:data ? [pageItem(data)] : [],exact:true};
  }
  if(display) {
   const data=available(await provider.page(query,{expand:'space'}));
   return {items:data ? [pageItem(data)] : [],exact:true};
  }
  const cql=`type=page AND title~${quote(query)}`;
  const data=available(await provider.request(`/rest/api/content/search?cql=${encodeURIComponent(cql)}&limit=20&expand=space`));
  if(!data || !Array.isArray(data.results)) throw Error('Не удалось получить результаты поиска Confluence.');
  return {items:data.results.slice(0,20).map(pageItem)};
 }
 if(field==='space_keys') {
  const keys=query ? [query] : ids.slice(0,20);
  const items=[];
  for(const key of keys) {
   if(!/^[~a-zA-Z0-9_-]{1,100}$/.test(key)) throw Error('Укажите ключ раздела Confluence или выберите поиск страницы.');
   const data=available(await provider.request(`/rest/api/space/${encodeURIComponent(key)}`));
   if(data) items.push({id:String(data.key),name:`${data.name} (${data.key})`.slice(0,200)});
  }
  return {items};
 }
 throw Error('Неизвестная область поиска Confluence.');
}
export async function checkConnection(provider) {
 try {
  const result=await provider.request('/rest/api/user/current');
  if(result.status==='auth_required' || result.status==='available' && result.data?.type==='anonymous') return {status:'auth_required'};
  if(result.status!=='available') return {status:'unavailable'};
  return {status:result.data?.type==='known' ? 'authorized' : 'unavailable'};
 } catch { return {status:'unavailable'}; }
}
export async function runCatalog(input,provider=new ConfluenceProvider(input.settings || {})) {
 if(input.action==='check_connection') return checkConnection(provider);
 return lookupCatalog(provider,input.field === 'tracking_scopes' ? (input.scope_type === 'space' ? 'space_keys' : 'root_page_id') : input.field,input.query,input.ids);
}
if(process.argv[1] && fileURLToPath(import.meta.url)===resolve(process.argv[1])) {
 try {
  trustSystemCAs();let raw='';
  for await(const chunk of process.stdin){raw+=chunk;if(raw.length>1<<20)throw Error('Request too large');}
  process.stdout.write(JSON.stringify(await runCatalog(JSON.parse(raw))));
 } catch(error) {
  const timeout=['TimeoutError','AbortError'].includes(error.name) || /timeout|timed out/i.test(error.message);
  process.stdout.write(JSON.stringify({error:timeout ? 'Confluence не ответил вовремя. Повторите поиск.' : String(error.message || error)}));
 }
}
