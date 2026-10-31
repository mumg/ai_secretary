import { randomUUID } from 'node:crypto';
import { htmlText } from './plugin.mjs';

const TEXT_LIMIT = 2 * 1024 * 1024;
const FILE_LIMIT = 16 * 1024 * 1024;
const format = 'confluence-index-v1:';

// Never send the adapter's authorization to a pagination/download URL outside
// the configured server and context, including redirects supplied by that server.
export function localPath(provider, reference) {
  const context = provider.base.pathname.replace(/\/$/, '');
  if (reference.startsWith("/rest/api/") || reference.startsWith("/download/attachments/")) reference = context + reference;
  const url = new URL(reference, provider.base.origin);
  if (url.origin !== provider.base.origin || url.username || url.password || url.hash ||
      context && !url.pathname.startsWith(context + '/')) throw new Error('Confluence returned an external URL');
  return url.pathname.slice(context.length) + url.search;
}

export async function* catalogPages(provider, initial, {signal} = {}) {
  let path = initial;
  const seen = new Set();
  while (path) {
    if (seen.has(path)) throw new Error('Confluence repeated a catalog page');
    seen.add(path);
    const response = await provider.request(path, {signal});
    if (response.status !== 'available' || !Array.isArray(response.data?.results)) throw new Error('Confluence catalog unavailable: ' + response.status);
    const data = response.data;
    for (const item of data.results) yield item;
    const next = data._links?.next;
    if (next) {
      path = localPath(provider, next);
      if (!path.startsWith('/rest/api/')) throw new Error('Invalid Confluence pagination path');
    } else {
      // Servers can omit next while reporting a numeric page size and offset.
      const count = data.results.length, limit = Number(data.limit);
      if (count && limit > 0 && count >= limit) {
        const url = new URL(path, 'https://pagination.invalid');
        const offset = Number(url.searchParams.get('start') || 0);
        if (url.searchParams.has('cursor')) throw new Error('Confluence pagination is incomplete');
        url.searchParams.set('start', String(offset + count));
        path = url.pathname + url.search;
      } else path = '';
    }
  }
}

export function selectedSpaces(config) {
  let spaces;
  try { spaces = JSON.parse(config.space_keys); } catch { throw new Error('Выберите разделы Confluence'); }
  if (!Array.isArray(spaces) || !spaces.length || spaces.some(key => typeof key !== 'string' || !/^[~a-zA-Z0-9_-]{1,100}$/.test(key))) throw new Error('Выберите разделы Confluence');
  if (config.root_page_id && !/^\d+$/.test(config.root_page_id)) throw new Error('Укажите числовой ID корневой страницы');
  return [...new Set(spaces)];
}

function metadata(provider, item, id, content) {
  // PostgreSQL text cannot contain NUL; PDF extraction can preserve this separator.
  content = content.replace(/\u0000/g, ' ');
  if (!item.title || !item.version?.number || !item.version.when) throw new Error('Incomplete Confluence document');
  if (Buffer.byteLength(content) > TEXT_LIMIT) throw new Error('Confluence document exceeds the indexing text limit');
  return {id, title:item.title, content:content || item.title, version:format + item.version.number,
    updated_at:item.version.when,
    url:`${provider.base.origin}${provider.base.pathname.replace(/\/$/,'')}/pages/viewpage.action?pageId=${item.id}`};
}

async function download(provider, attachment, signal) {
  if (!attachment._links?.download) throw new Error('Missing Confluence attachment download');
  const path = localPath(provider, attachment._links.download);
  const response = await provider.fetch(`${provider.base.origin}${provider.base.pathname.replace(/\/$/,'')}${path}`, {
    headers:provider.headers(), redirect:'manual', signal:signal ? AbortSignal.any([signal,AbortSignal.timeout(60000)]) : AbortSignal.timeout(60000),
  });
  if (!response.ok) throw new Error('Confluence attachment unavailable: ' + response.status);
  if (Number(response.headers.get('content-length') || 0) > FILE_LIMIT) throw new Error('Confluence attachment exceeds 16 MiB');
  const reader = response.body.getReader(), chunks = []; let size = 0;
  try {
    for (;;) { const {done,value} = await reader.read(); if (done) break; size += value.length;
      if (size > FILE_LIMIT) throw new Error('Confluence attachment exceeds 16 MiB'); chunks.push(Buffer.from(value)); }
  } finally { await reader.cancel().catch(()=>{}); }
  return Buffer.concat(chunks);
}

export function configuredScopes(config) {
 if (config.tracking_scopes !== undefined) {
  let rows;try{rows=JSON.parse(config.tracking_scopes);}catch{throw Error('Некорректная таблица страниц и разделов');}
  if(!Array.isArray(rows) || rows.some(row=>!row || !['page','space'].includes(row.type) || typeof row.id!=='string' || !(row.type==='page' ? /^[1-9]\d{0,19}$/.test(row.id) : /^[~a-zA-Z0-9_-]{1,100}$/.test(row.id))))throw Error('Выберите страницы и разделы Confluence');
  return [...new Map(rows.map(row=>[row.type+':'+row.id,row])).values()];
 }
 if(config.scope_type==='page' || config.root_page_id && config.scope_type!=='space') {
  if(!/^[1-9]\d{0,19}$/.test(config.root_page_id||''))throw Error('Укажите числовой ID корневой страницы');
  return [{type:'page',id:config.root_page_id,...(config.scope_type!=='page' && config.space_keys ? {allowedSpaces:selectedSpaces(config)} : {})}];
 }
 return selectedSpaces(config).map(id=>({type:'space',id}));
}

export async function syncKnowledge(provider, transport, extract, {signal, progress = async()=>{}} = {}) {
 const scopes=configuredScopes(provider.config),scan_id=randomUUID();
 const send=(action,document)=>transport({action,scan_id,...(document?{document}:{})},{signal});
 await send('begin');
 const pages=new Map();
 for(const scope of scopes) {
  let space=scope.id,root='';
  if(scope.type==='page') {
   root=scope.id;const check=await provider.request(`/rest/api/content/${root}?expand=space`,{signal});
   if(check.status!=='available' || !check.data?.space?.key)throw Error('Корневая страница недоступна');
   space=check.data.space.key;
   if(scope.allowedSpaces && !scope.allowedSpaces.includes(space))throw Error('Корневая страница недоступна в выбранных разделах');
  }
  const available=await provider.request(`/rest/api/space/${encodeURIComponent(space)}`,{signal});
  if(available.status!=='available')throw Error('Раздел Confluence недоступен: '+available.status);
  const cql=`${root?'type=page':'type in (page,blogpost)'} and space="${space}"${root?` and (id=${root} or ancestor=${root})`:''}`;
  for await(const item of catalogPages(provider,`/rest/api/content/search?${new URLSearchParams({cql,limit:'100',expand:'version,space,ancestors'})}`,{signal})) {
   if(!/^\d+$/.test(item.id||'') || !['page','blogpost'].includes(item.type) || item.space?.key!==space || !item.version?.number)throw Error('Confluence returned a page outside the selected scope');
   const previous=pages.get(item.id);
   if(previous)previous.scopes.push(scope);
   else pages.set(item.id,{item,space,scopes:[scope]});
  }
 }
 let documents=0,skipped_attachments=0;
 for(const {item,space,scopes:matching} of pages.values()) {
  const belongs=(scope,page)=>scope.type==='space' || String(page.id)===scope.id || page.ancestors?.some(a=>String(a.id)===scope.id);
  let full=null,scopePage=item;
  if(matching.some(scope=>scope.type==='page' && scope.id!==String(item.id)) && !Array.isArray(item.ancestors)) {
   full=await provider.request(`/rest/api/content/${item.id}?expand=body.storage,version,space,ancestors`,{signal});
   if(full.status==='not_found' || full.status==='forbidden'){await send('remove',{id:`${item.type}:${item.id}`});continue;}
   if(full.status!=='available' || full.data.space?.key!==space)throw Error('Confluence page unavailable');
   scopePage=full.data;
  }
  let scope_ids=matching.filter(scope=>belongs(scope,scopePage)).map(scope=>scope.type+':'+scope.id);
  if(!scope_ids.length)throw Error('Confluence page moved outside the selected scope');
  const id=`${item.type}:${item.id}`,version=format+(full?.data.version?.number || item.version.number);
  if(!(await send('touch',{id,version,scope_ids})).unchanged) {
   full ||= await provider.request(`/rest/api/content/${item.id}?expand=body.storage,version,space,ancestors`,{signal});
   if(full.status==='not_found' || full.status==='forbidden'){await send('remove',{id});continue;}
   if(full.status!=='available' || full.data.space?.key!==space)throw Error('Confluence page unavailable or moved outside the selected scope');
   scope_ids=matching.filter(scope=>belongs(scope,full.data)).map(scope=>scope.type+':'+scope.id);
   if(!scope_ids.length)throw Error('Confluence page moved outside the selected scope');
   if(typeof full.data.body?.storage?.value!=='string')throw Error('Confluence page body is missing');
   await send('put',{...metadata(provider,full.data,id,htmlText(full.data.body.storage.value)),scope_ids});
  }
  documents++;
  for await(const attachment of catalogPages(provider,`/rest/api/content/${item.id}/child/attachment?limit=100&expand=version`,{signal})) {
   const suffix=attachment.title?.split('.').pop().toLowerCase(),parsed=['pdf','docx','xlsx','pptx'].includes(suffix),text=['txt','md','csv','json','yaml','yml'].includes(suffix);
   if(!parsed && !text){skipped_attachments++;continue;}
   if(!/^\d+$/.test(attachment.id||'') || !attachment.version?.number)throw Error('Incomplete Confluence attachment');
   const id=`attachment:${attachment.id}`,version=format+attachment.version.number;
   if(!(await send('touch',{id,version,scope_ids})).unchanged) {
    const data=await download(provider,attachment,signal);let content;
    if(parsed){const result=await extract({filename:attachment.title,data_base64:data.toString('base64')},{signal});if(result.truncated)throw Error('Confluence attachment text was truncated');content=result.text;}
    else content=new TextDecoder('utf-8',{fatal:true}).decode(data);
    const document={...metadata(provider,attachment,id,content),scope_ids};
    document.url=`${provider.base.origin}${provider.base.pathname.replace(/\/$/,'')}/pages/viewpage.action?pageId=${item.id}`;
    await send('put',document);
   }
   documents++;
  }
  await progress({documents,skipped_attachments});
 }
 await send('finish');return {documents,skipped_attachments};
}
