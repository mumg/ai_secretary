// The MTS Link web API is owned exclusively by this plugin. The core only knows
// the published conference contract and never receives authentication tokens.
function encodeForm(value, prefix = '', out = new URLSearchParams()) {
  for (const [key, item] of Object.entries(value)) {
    const name = prefix ? `${prefix}[${key}]` : key;
    if (item && typeof item === 'object') encodeForm(item, name, out);
    else if (item !== undefined && item !== null) out.append(name, typeof item === 'boolean' ? String(Number(item)) : String(item));
  }
  return out;
}
function dateParts(value) {
  const d = new Date(value);
  return { date: { year: d.getUTCFullYear(), month: d.getUTCMonth()+1, day: d.getUTCDate() }, time: { hour: d.getUTCHours(), minute: d.getUTCMinutes() } };
}
function validID(value) { return /^\d{1,30}$/.test(String(value ?? '')); }
function responseValue(value) { return value?.data ?? value?.value ?? value; }
export function conferenceLink(session, event) {
  for (const raw of [session?.link,session?.url,event?.link]) {
    if (!raw) continue;
    try { const u=new URL(raw);if(u.protocol==='https:'&&!u.username&&!u.password&&!u.search&&(/(^|\.)mts-link\.ru$|(^|\.)webinar\.ru$/.test(u.hostname)))return u.href; } catch {}
  }
  const owner=session?.createUser?.id ?? event?.createUser?.id;
  const eventId=session?.event?.id ?? event?.id;
  if(!validID(owner)||!validID(eventId)||!validID(session?.id))throw new Error('Provider did not return a usable conference link or server identities');
  // Same join route as the published MTS Link client, using server-owned IDs.
  return `https://my.mts-link.ru/j/${owner}/${eventId}/stream-new/${session.id}`;
}
export function conferenceTools(provider, parseJSON) {
  async function request(method,path,payload) {
    const run=async()=>{
      const response=await provider.fetch(new URL(provider.config.base_url+path),{method,headers:{Accept:'application/json','Content-Type':'application/x-www-form-urlencoded',Authorization:`Bearer ${provider.tokens.access}`,Cookie:`access=${provider.tokens.access}`},body:payload?encodeForm(payload):undefined,redirect:'manual',signal:AbortSignal.timeout(45000)});
      if(!response.ok){const error=new Error(`MTS Link tool HTTP ${response.status}`);error.status=response.status;throw error;}
      const raw=await response.text();if(raw.length>4<<20)throw new Error('MTS Link tool response too large');return responseValue(parseJSON(raw));
    };
    try{return await run();}catch(error){if(error.status!==401&&error.status!==403)throw error;await provider.refresh();return run();}
  }
  return {
    async conference_create(args,{operationId}) {
      const start=new Date(args.start),end=new Date(args.end);
      if(!args.subject?.trim()||!Number.isFinite(start.getTime())||!Number.isFinite(end.getTime())||end<=start||end-start>86400000||start.getUTCSeconds()||end.getUTCSeconds()||start.getUTCMilliseconds()||end.getUTCMilliseconds()){const e=new Error('Invalid conference parameters');e.outcomeUnknown=false;throw e;}
      // A persisted receipt also protects an explicitly reconciled/reclaimed call.
      const key=`tool-conference:${operationId}`;
      const saved=await provider.context.get(key);const receipt=saved?.value;
      if(receipt?.status==='created')return receipt;
      if(receipt?.status==='started')throw new Error('Previous conference outcome needs reconciliation');
      const zones=await provider.get('/api/timezones');
      const timezone=(Array.isArray(zones)?zones:zones?.data||[]).find(z=>z.name==='Atlantic/Reykjavik'&&!z.isDeleted);
      if(!timezone){const e=new Error('UTC timezone is unavailable');e.outcomeUnknown=false;throw e;}
      await provider.context.put(key,{status:'started'});
      // POST reserves a fresh event; GET could reuse a browser's existing draft.
      const reserved=await request('POST','/api/reserved/event',{type:'meeting',isEndless:0});
      if(!validID(reserved.id))throw new Error('No event identifier');
      await provider.context.put(key,{status:'started',event_id:String(reserved.id)});
      await request('PUT',`/api/event/${reserved.id}`,{name:args.subject,description:args.description||'',type:'meeting',startsAt:dateParts(args.start),endsAt:dateParts(args.end),timezone:timezone.id,accessSettings:{isRegistrationRequired:false,isPasswordRequired:false,isModerationRequired:false},sendEmail:false});
      const event=await provider.get(`/api/event/${reserved.id}`);
      const sessions=Array.isArray(event.eventSessions)?event.eventSessions:[];
      let session=sessions.find(s=>validID(s.id));
      if(!session)session=await request('POST',`/api/event/${reserved.id}/session`,{createMethod:'manual',startsAt:dateParts(args.start),timezone:timezone.id});
      const result={status:'created',event_id:String(reserved.id),session_id:String(session.id),url:conferenceLink(session,{...event,id:reserved.id}),start:start.toISOString(),end:end.toISOString(),invitations_sent:false};
      await provider.context.put(key,result);return result;
    },
    async conference_get(args) {
      if(!validID(args.event_id)){const e=new Error('Invalid event identifier');e.outcomeUnknown=false;throw e;}
      const event=await provider.get(`/api/event/${args.event_id}`);const sessions=Array.isArray(event.eventSessions)?event.eventSessions:[];
      return {event_id:String(args.event_id),sessions:sessions.filter(s=>validID(s.id)).map(s=>({session_id:String(s.id),url:conferenceLink(s,event)}))};
    },
  };
}
