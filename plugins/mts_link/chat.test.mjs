import test from 'node:test';
import assert from 'node:assert/strict';
import { chatMessageRecord, selectedChatProjects, syncChats } from './chat.mjs';

const SERVER_ACCEPTED = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;
const CHAT = { chatId: '5f0a1b2c3d4e5f60718293a4b5c6d7e8', name: 'Канал тестовый', kind: 'channel' };
const PROFILES = new Map([['u1', { userId: 'u1', displayName: 'Тестовый участник' }]]);

// Mirrors the server-side rule from backend dateField: RFC3339 with a
// four-digit year. JavaScript's toISOString emits "+05837…" for years past
// 9999, which the API rejects.
test('chatMessageRecord отбрасывает сообщения с датой вне RFC3339', () => {
  assert.ok(chatMessageRecord(CHAT, { id: 'aaaa1b2c3d4e5f60718293a4b5c6d7e8', authorId: 'u1',
    text: 'нормальное сообщение', createdAtMs: 1760520000000 }, PROFILES, 'u1'));
  // Микросекунды вместо миллисекунд: год уходит за 9999, toISOString даёт "+05775…",
  // и сервер отвечает 422 «occurred_at must be an RFC3339 timestamp».
  assert.equal(chatMessageRecord(CHAT, { id: 'bbbb1b2c3d4e5f60718293a4b5c6d7e8', authorId: 'u1',
    text: 'битое время', createdAtMs: 1760520000000000 }, PROFILES, 'u1'), null);
  // Ещё больший порядок (наносекунды) — Invalid Date, toISOString бросает RangeError.
  assert.equal(chatMessageRecord(CHAT, { id: 'cccc1b2c3d4e5f60718293a4b5c6d7e8', authorId: 'u1',
    text: 'ещё более битое время', createdAtMs: 1760520000000000000 }, PROFILES, 'u1'), null);
});

test('syncChats не падает от сообщения с микросекундным createdAtMs', async () => {
  const now = new Date('2026-10-15T12:00:00.000Z');
  const recentMs = now.getTime() - 60 * 60 * 1000;
  const socket = {
    call: async method => {
      if (method === 'Chat.GetMyChannelsV3') return { value: { items: [CHAT] } };
      if (method === 'Chat.GetMyDialogsAndGroupChatsV3') return { value: { items: [] } };
      if (method === 'Chat.GetMessagesV2') return { value: {
        messages: [
          { id: 'bbbb1b2c3d4e5f60718293a4b5c6d7e8', authorId: 'u1', text: 'битое время', createdAtMs: recentMs * 1000 },
          { id: 'aaaa1b2c3d4e5f60718293a4b5c6d7e8', authorId: 'u1', text: 'нормальное сообщение', createdAtMs: recentMs },
        ],
        memberProfiles: [{ userId: 'u1', displayName: 'Тестовый участник' }] } };
      throw new Error(`неожиданный метод ${method}`);
    },
    close() {},
  };
  const store = new Map();
  const context = { get: async k => (store.has(k) ? { found: true, value: store.get(k) } : { found: false }),
    put: async (k, v) => { store.set(k, v); } };
  const sent = [];
  const warnings = [];
  const originalLog = console.log;
  console.log = value => { try { warnings.push(JSON.parse(value)); } catch { warnings.push(String(value)); } };
  try {
    const send = async payload => {
      for (const message of payload.messages || []) {
        assert.match(message.occurred_at, SERVER_ACCEPTED, 'сервер отверг бы occurred_at');
        sent.push(message);
      }
      return { created: (payload.messages || []).length };
    };
    const result = await syncChats(socket, context, send,
      { chatProjects: {[CHAT.chatId]: "root"}, days: 7, chatUserID: 'u1' }, now);
    assert.equal(result.chats, 1);
    assert.deepEqual(sent.map(message => message.external_id), ['mts-chat:aaaa1b2c3d4e5f60718293a4b5c6d7e8']);
    assert.ok(warnings.some(entry => entry?.event === 'mts chat messages skipped' && entry.count === 1),
      'пропущенное сообщение должно попасть в журнал');
  } finally {
    console.log = originalLog;
  }
});

test('chats without project assignments never fetch or submit messages', async () => {
 const calls=[];
 const socket={call:async method=>{
  calls.push(method);
  if(method==='Chat.GetMyChannelsV3') return {value:{items:[CHAT]}};
  if(method==='Chat.GetMyDialogsAndGroupChatsV3') return {value:{items:[{type:'DialogListItem',value:{chatId:'11111111-1111-4111-8111-111111111111'}}]}};
  throw Error('Unassigned chat was fetched');
 }};
 const context={put:async()=>{}};
 const result=await syncChats(socket,context,async()=>{throw Error('Unassigned chat was imported');},{chatProjects:{},days:7});
 assert.equal(result.chats,0);
 assert.equal(calls.includes('Chat.GetMessagesV2'),false);
});

test('personal dialogs use one switch independently of projects', async () => {
 const personal='11111111-1111-4111-8111-111111111111', group='22222222-2222-4222-8222-222222222222';
 const fetched=[];
 const socket={call:async(method,args)=>{
  if(method==='Chat.GetMyChannelsV3')return {value:{items:[]}};
  if(method==='Chat.GetMyDialogsAndGroupChatsV3')return {value:{items:[{type:'DialogListItem',value:{chatId:personal}},{type:'GroupChatListItem',value:{chatId:group}}]}};
  fetched.push(args.chatId);return {value:{messages:[]}};
 }};
 const context={put:async()=>{},get:async()=>({found:false})};
 await syncChats(socket,context,async()=>({}),{monitorPersonal:true,chatProjects:{},days:7});
 assert.deepEqual(fetched,[personal]);fetched.length=0;
 await syncChats(socket,context,async()=>({}),{monitorPersonal:false,chatProjects:{[personal]:'old-project',[group]:'sample-project'},days:7});
 assert.deepEqual(fetched,[group]);
});

test('common space is a tracked selection, distinct from an empty map', () => {
 assert.deepEqual(selectedChatProjects(JSON.stringify({[CHAT.chatId]:'root'})),{[CHAT.chatId]:'root'});
 assert.deepEqual(selectedChatProjects('{}'),{});
 assert.throws(()=>selectedChatProjects(JSON.stringify({[CHAT.chatId]:'unknown'})));
});

test('current createdAt milliseconds and legacy seconds produce the same valid date', () => {
  const base = { id: 'aaaa1b2c3d4e5f60718293a4b5c6d7e8', authorId: 'u1', text: 'Synthetic update' };
  const expected = '2026-10-15T11:00:00.000Z';
  for (const date of [{createdAt: Date.parse(expected)}, {createdAt: Date.parse(expected) / 1000}, {createdAtMs: Date.parse(expected)}]) {
    assert.equal(chatMessageRecord(CHAT, {...base,...date}, PROFILES).occurred_at, expected);
  }
  assert.equal(chatMessageRecord(CHAT, {...base,createdAt: Date.parse(expected)*1000}, PROFILES), null);
});

test('createdAt recovery replays legacy cursors once, respects cutoff and keeps chronology across pages', async () => {
  const {createHash} = await import('node:crypto');
  const slot = createHash('sha256').update(CHAT.chatId).digest('hex').slice(0,16);
  const key = `mts_chat_cursors_${slot[0]}`;
  const now = new Date('2026-10-15T12:00:00Z');
  const ids = Array.from({length:52}, (_,i)=>i.toString(16).padStart(32,'0'));
  const recent = ids.map((id,i)=>({id,text:'Synthetic update',authorId:'u1',createdAt:now.getTime()-(i+1)*60000}));
  const old = {id:'f'.repeat(32),text:'Outside requested history',createdAt:now.getTime()-10*86400000};
  const cursors = new Map([[key,{[slot]:ids[0],other_slot:'unrelated-cursor'}]]);
  const context = {get:async k=>({found:cursors.has(k),value:structuredClone(cursors.get(k))}),put:async(k,v)=>cursors.set(k,structuredClone(v))};
  const socket = {call:async(method,p)=>{
    if(method==='Chat.GetMyChannelsV3')return {value:{items:[CHAT]}};
    if(method==='Chat.GetMyDialogsAndGroupChatsV3')return {value:{items:[]}};
    if(method==='Chat.GetMessagesV2')return {value:{messages:p.from?[old,...recent.slice(50).reverse()]:recent.slice(0,50).reverse(),memberProfiles:[...PROFILES.values()]}};
    throw Error('Unexpected method');
  }};
  const config={days:7,chatProjects:{[CHAT.chatId]:'root'}};
  const accepted=[];
  let fail=true;
  const send=async ({messages})=>{
    if(fail){fail=false;throw Error('Synthetic delivery failure');}
    accepted.push(...messages);return {created:messages.length};
  };
  await assert.rejects(syncChats(socket,context,send,config,now),/Synthetic delivery failure/);
  assert.equal(cursors.get(key)[slot],ids[0],'failed delivery must not commit a recovery cursor');
  const recovered=await syncChats(socket,context,send,config,now);
  assert.equal(recovered.created,52);
  assert.deepEqual(accepted.map(m=>m.external_id),ids.toReversed().map(id=>`mts-chat:${id}`));
  assert.equal(cursors.get(key).other_slot,'unrelated-cursor');
  assert.equal(cursors.get(key)[slot].id,ids[0]);
  const resumed=await syncChats(socket,context,async()=>{throw Error('Duplicate replay');},config,now);
  assert.equal(resumed.created,0);
});

test('person directory receives original account login and source-scoped ID', () => {
  const profiles = new Map([['u1', {userId:'u1',displayName:'synthetic.login',login:'synthetic.login'}]]);
  const record = chatMessageRecord(CHAT, {id:'aaaa1b2c3d4e5f60718293a4b5c6d7e8',authorId:'u1',text:'Synthetic update',createdAt:1792062000000}, profiles);
  assert.equal(record.participants[0].external_id,'u1');
  assert.equal(record.participants[0].login,'synthetic.login');
  assert.equal(record.participants[0].role,'from');
  assert.equal(record.participants[0].address,undefined,'No fabricated email domain');
});
