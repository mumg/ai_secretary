const MAX_RESPONSE = 2 * 1024 * 1024;
export async function jiraRequest(provider, path, {signal, method='GET', body, multipart=false}={}) {
  if(!/^\/rest\/api\/[23]\//.test(path)||!['GET','POST','PUT','DELETE'].includes(method))throw Error('Invalid Jira route');
  const config=provider.config, context=provider.base.pathname.replace(/\/$/,''), url=new URL(context+path,provider.base.origin);
  const headers={Accept:'application/json',Authorization:config.api_email
    ? `Basic ${Buffer.from(`${config.api_email}:${config.api_token}`).toString('base64')}` : `Bearer ${config.api_token}`};
  if(multipart)headers['X-Atlassian-Token']='no-check';
  else if(body!==undefined)headers['Content-Type']='application/json';
  const write=method!=='GET';let sent=false;
  try{
    const deadline=AbortSignal.timeout(multipart?60000:20000), combined=signal?AbortSignal.any([signal,deadline]):deadline;
    combined.throwIfAborted();sent=true;
    const response=await provider.fetch(url,{method,headers,body:body===undefined?undefined:multipart?body:JSON.stringify(body),redirect:'manual',signal:combined});
    const code=response.status;
    const status=!write&&[502,503,504].includes(code)?'not_reachable':code===401||code>=300&&code<400?'auth_required':code===403?'forbidden':code===404?'not_found':code===429?'rate_limited':code===409?'conflict':code>=400&&code<500?'invalid_request':response.ok?'available':'unavailable';
    const base={status,http_status:code,...(write&&code>=500?{outcome_unknown:true}:{})};
    if(code===204)return {...base,data:{}};
    if(Number(response.headers.get('content-length')||0)>MAX_RESPONSE){await response.body?.cancel();return {...base,status:'unavailable',outcome_unknown:write,detail:'Ответ Jira превышает 2 МиБ'};}
    const chunks=[];let size=0;
    if(response.body){for await(const chunk of response.body){size+=chunk.byteLength;if(size>MAX_RESPONSE)throw Error('Response limit');chunks.push(Buffer.from(chunk));}}
    const raw=Buffer.concat(chunks).toString('utf8');let data;
    try{data=raw?JSON.parse(raw):{};}catch{return {...base,status:response.ok?'unavailable':status,outcome_unknown:write&&response.ok,detail:'Jira вернула ответ не в формате JSON'};}
    if(!response.ok){
      const redact=value=>String(value).split(config.api_token||'\0').join('[REDACTED]').slice(0,1500);
      const messages=[...(Array.isArray(data?.errorMessages)?data.errorMessages:[]),...Object.entries(data?.errors||{}).map(([k,v])=>`${k}: ${v}`)];
      return {...base,detail:messages.slice(0,10).map(redact).join('; ').slice(0,4000),retry_after:response.headers.get('retry-after')||undefined};
    }
    return {...base,data};
  }catch(error){
    const timeout=error?.name==='TimeoutError';
    const unreachable=timeout||['ENOTFOUND','EAI_AGAIN','ECONNREFUSED','EHOSTUNREACH','ENETUNREACH','UND_ERR_CONNECT_TIMEOUT'].includes(error?.cause?.code);
    return {status:signal?.aborted?'cancelled':!write&&unreachable?'not_reachable':'unavailable',outcome_unknown:write&&sent,detail:timeout?'Истекло время ожидания Jira':'Не удалось получить ответ Jira'};
  }
}
