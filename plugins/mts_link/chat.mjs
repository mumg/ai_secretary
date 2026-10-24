import { createHash, randomUUID } from 'node:crypto';

const chatID = value => typeof value === 'string' && /^[a-f0-9-]{16,64}$/i.test(value);
const items = result => result?.value?.items || [];
const messages = result => result?.value?.messages || [];
const shortID = id => createHash('sha256').update(id).digest('hex').slice(0, 16);
const cursorKey = id => `mts_chat_cursors_${shortID(id)[0]}`;
const timestamp = value => {
  const ms = Number(value);
  if (!Number.isFinite(ms) || ms <= 0) return null;
  const when = new Date(ms);
  // Сервер хранит occurred_at как RFC3339 с четырёхзначным годом. Значение в
  // микросекундах (или другой испорченный порядок) даёт "+05775…" или Invalid
  // Date, и одно такое сообщение роняло всю синхронизацию чата.
  return Number.isFinite(when.getTime()) && when.getUTCFullYear() <= 9999 ? when : null;
};

// Current Chats responses use createdAt in milliseconds; older responses used
// seconds or the explicitly millisecond-named field. Never multiply an already
// millisecond value, and still reject malformed micro/nanosecond timestamps.
const messageTimestamp = message => {
  if (message.createdAtMs != null) return timestamp(message.createdAtMs);
  const value = Number(message.createdAt);
  return timestamp(value < 100000000000 ? value * 1000 : value);
};
const cursorVersion = 2;

export function selectedChannelIDs(value) {
  let parsed;
  try { parsed = JSON.parse(value || '[]'); } catch { throw new Error('Некорректный список каналов МТС Линк'); }
  if (!Array.isArray(parsed) || parsed.length > 50 || parsed.some(id => !chatID(id)) ||
      new Set(parsed).size !== parsed.length) throw new Error('Выберите не более 50 уникальных каналов МТС Линк');
  return parsed;
}

export async function listChannels(socket) {
  const result = await socket.call('Chat.GetMyChannelsV3', {});
  if (!Array.isArray(result?.value?.items)) throw new Error('МТС Линк не вернул список каналов');
  const catalog = result.value.items.filter(item => chatID(item.chatId)).map(item =>
    ({ id: item.chatId, name: String(item.name || item.chatId).slice(0, 200) }));
  if (catalog.length > 5000) throw new Error('Каталог каналов МТС Линк превышает 5000 записей');
  return catalog;
}

export function selectedChatProjects(value) {
  let parsed;
  try { parsed = JSON.parse(value || '{}'); } catch { throw new Error('Некорректные проекты чатов МТС Линк'); }
  if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object' || Object.keys(parsed).length > 50 ||
      Object.entries(parsed).some(([id, project]) => !chatID(id) || typeof project !== 'string' ||
        project !== 'root' && !/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(project)))
    throw new Error('Выберите проекты не более чем для 50 чатов МТС Линк');
  return parsed;
}

export async function listChats(socket) {
  const catalog = (await listChannels(socket)).map(item => ({ ...item, kind: 'channel' }));
  const dialogs = await socket.call('Chat.GetMyDialogsAndGroupChatsV3', {});
  if (!Array.isArray(dialogs?.value?.items)) throw new Error('МТС Линк не вернул список чатов');
  const profiles = new Map((dialogs.value.memberProfiles || []).map(profile => [profile.userId, profile]));
  const seen = new Set(catalog.map(item => item.id));
  for (const item of items(dialogs)) {
    if (!chatID(item.value?.chatId) || seen.has(item.value.chatId)) continue;
    const person = profiles.get(item.value.interlocutorId);
    const personal = item.type === 'DialogListItem';
    const name = personal ? personalChatTitle(person, item.value.name) : item.value.name;
    const peer = personal && item.value.interlocutorId ? chatPersonRecord({ ...person, userId:item.value.interlocutorId }) : null;
    if (peer && !peer.login && /^[a-zA-Z][a-zA-Z0-9._@-]+$/.test(item.value.name || '')) peer.login = item.value.name;
    catalog.push({ id: item.value.chatId, name: String(name || 'Переписка МТС Линк').slice(0, 200), kind: personal ? 'personal' : 'group',
      ...(peer ? {interlocutor:peer} : {}) });
    seen.add(item.value.chatId);
  }
  if (catalog.length > 5000) throw new Error('Каталог чатов МТС Линк превышает 5000 записей');
  return catalog;
}

// First-party MTS Link Chats protocol. The same SSO access token is attached
// to the gateway WebSocket, so no organization UserAPI key is needed.
export class MTSChatSocket {
  constructor(url, token, factory = target => new WebSocket(target)) {
    this.url = url;
    this.token = token;
    this.factory = factory;
    this.seq = 0;
    this.ack = 0;
    this.pending = new Map();
  }

  async connect() {
    const socket = this.factory(this.url);
    this.socket = socket;
    await new Promise((resolve, reject) => {
      let authenticated = false;
      const timer = setTimeout(() => reject(new Error('Таймаут подключения к чатам МТС Линк')), 30000);
      socket.addEventListener('open', () => {
        this.send({ control: { name: 'token', param: { token: this.token } }, seq: 0, ack: 0 });
      });
      socket.addEventListener('message', event => {
        let frame;
        try { frame = JSON.parse(String(event.data)); } catch { return; }
        if (frame.control?.name === 'setTokenResp') {
          clearTimeout(timer);
          if (frame.control.param?.status === 'ok') { authenticated = true; resolve(); }
          else reject(new Error('SSO-токен отклонён сервисом чатов МТС Линк'));
        }
        if (frame.control?.name === 'ping') this.send({ control: { name: 'pong' }, seq: this.seq, ack: this.ack });
        for (const message of frame.messages || []) {
          if (Number.isInteger(message.seq)) this.ack = Math.max(this.ack, message.seq);
          const pending = this.pending.get(message.id);
          if (pending) {
            this.pending.delete(message.id);
            clearTimeout(pending.timer);
            if (message.type === 'response') pending.resolve(message.result);
            else pending.reject(new Error(`Ошибка ответа МТС Линк: ${message.type || 'unknown'}`));
          }
        }
      });
      socket.addEventListener('error', () => { clearTimeout(timer); reject(new Error('WebSocket МТС Линк недоступен')); });
      socket.addEventListener('close', () => {
        clearTimeout(timer);
        if (!authenticated) reject(new Error('Соединение с чатами МТС Линк закрыто до авторизации'));
        for (const pending of this.pending.values()) { clearTimeout(pending.timer); pending.reject(new Error('Соединение с чатами МТС Линк закрыто')); }
        this.pending.clear();
      });
    });
  }

  send(frame) { this.socket.send(JSON.stringify(frame)); }

  call(method, param) {
    const id = randomUUID();
    const seq = ++this.seq;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => { this.pending.delete(id); reject(new Error(`Таймаут ${method}`)); }, 45000);
      this.pending.set(id, { resolve, reject, timer });
      this.send({ messages: [{ id, dst: 'chat', method, param, kind: 'command', seq }], seq, ack: this.ack });
    }).then(result => {
      if (!result || !['DialogAndGroupChatsList', 'ChannelList', 'MessagesV2'].includes(result.type)) {
        const details = Array.isArray(result?.value?.errors)
          ? result.value.errors.map(item => [item.field, item.code, item.message].filter(Boolean).join(': ')).join('; ').slice(0, 500)
          : String(result?.value?.message || '').slice(0, 500);
        throw new Error(`${method}: ${result?.type || 'некорректный ответ'} ${details}`.trim());
      }
      return result;
    });
  }

  close() { this.socket?.close(); }
}

function profileName(profile) {
  return [profile?.firstName, profile?.lastName].filter(Boolean).join(" ").trim() || profile?.displayName || "";
}

// Source-specific naming belongs to this plugin; the host receives a ready
// title. Account identifiers remain in participant metadata, never in a title.
export function personalChatTitle(profile, fallback = '') {
  const name = String(profileName(profile) || fallback).trim();
  if (!/^[\p{L}\p{M}][\p{L}\p{M} .’'-]*$/u.test(name) ||
      /^[a-zA-Z][a-zA-Z0-9._@-]*$/.test(name) || name === 'Участник') return 'Личный чат МТС Линк';
  const irregular = {Павел:'Павлом',Лев:'Львом',Петр:'Петром',Пётр:'Петром',Яков:'Яковом',Илья:'Ильёй',Любовь:'Любовью',Нинель:'Нинелью'};
  const rules = [['ская','ской'],['цкая','цкой'],['ский','ским'],['цкий','цким'],['стой','стым'],['ова','овой'],['ева','евой'],['ина','иной'],['ына','ыной'],['ов','овым'],['ев','евым'],['ин','иным'],['ын','ыным'],['ая','ой'],['ый','ым'],['ия','ией'],['ья','ьей'],['ий','ием'],['ей','еем'],['ич','ичем'],['а','ой'],['я','ей'],['ь','ем'],['й','ем']];
  const inflect = word => {
    if (irregular[word]) return irregular[word];
    if (!/^[А-Яа-яЁё]+$/.test(word)) return word;
    for (const [ending,replacement] of rules) if (word.toLowerCase().endsWith(ending)) return word.slice(0,-ending.length)+replacement;
    return /[бвгджзклмнпрстфхцчшщ]$/i.test(word) ? word+'ом' : word;
  };
  return ('Чат с '+name.split(/\s+/).map(part=>part.split('-').map(inflect).join('-')).join(' ')).slice(0,2000);
}

export function chatPersonRecord(profile) {
  const login = String(profile.login || profile.username || profile.userName || profile.email || '');
  const name = String(profileName(profile) || login || profile.userId || 'Участник');
  const sourceLogin = String(profile.displayName || '');
  const inferredLogin = login || (/^[a-zA-Z][a-zA-Z0-9._@-]+$/.test(sourceLogin) ? sourceLogin : /^[a-zA-Z][a-zA-Z0-9._@-]+$/.test(name) ? name : '');
  return { name: name.slice(0,512), ...(profile.userId ? {external_id:String(profile.userId).slice(0,200)} : {}),
    ...(inferredLogin ? {login:inferredLogin.slice(0,320)} : {}),
    ...(profile.email ? {address:String(profile.email).slice(0,320)} : {}) };
}

export function chatMessageRecord(chat, message, profiles, selfID = '') {
  if (!chatID(message?.id) || !chatID(chat?.chatId) || message.isDeleted) return null;
  const body = String(message.text || '').trim();
  const when = messageTimestamp(message);
  if (!body || !when) return null;
  const author = profiles.get(message.authorId);
  const authorName = String(profileName(author) || message.authorId || 'Участник');
  return {
    external_id: `mts-chat:${message.id}`, thread_external_id: `mts-chat:${chat.chatId}`,
    subject: String(chat.name || (['dialog', 'personal'].includes(chat.kind) ? 'Личная переписка МТС Линк' : 'Канал МТС Линк')).slice(0, 2000),
    author: authorName.slice(0, 512), sender:chatPersonRecord(author || {userId:message.authorId,displayName:authorName}), participants: [...profiles.values()].map(profile => ({...chatPersonRecord(profile), ...(profile.userId===message.authorId ? {role:'from'} : {})})), body: body.slice(0, 8 << 20), occurred_at: when.toISOString(),
    direction: selfID ? (message.authorId === selfID ? 'OUTGOING' : 'INCOMING') : 'INTERNAL',
    source_url: `https://my.mts-link.ru/chats/${chat.kind === 'channel' ? 'channel' : 'dialog'}/${chat.chatId}`,
  };
}

async function syncChat(socket, context, send, chat, cutoff, selfID) {
  const key = cursorKey(chat.chatId);
  const saved = await context.get(key);
  const bucket = saved.found && saved.value && typeof saved.value === 'object' ? saved.value : {};
  const slot = shortID(chat.chatId);
  // Old cursors may have advanced past every message rejected by the date bug.
  // Replay the configured history once per chat; ingestion is idempotent.
  const previous = bucket[slot]?.version === cursorVersion && chatID(bucket[slot].id) ? bucket[slot].id : '';
  const pages = [];
  let before = '', reached = false;
  for (let page = 0; page < 1000; page++) {
    const result = await socket.call('Chat.GetMessagesV2', { chatId: chat.chatId, limit: 50,
      ...(before ? { from: before, direction: 'Before' } : {}) });
    const batch = messages(result);
    if (!Array.isArray(batch)) throw new Error('Некорректный список сообщений МТС Линк');
    batch.sort((a, b) => (messageTimestamp(b)?.getTime() || 0) - (messageTimestamp(a)?.getTime() || 0) ||
      String(b.id).localeCompare(String(a.id)));
    const fresh = [];
    for (const message of batch) {
      const when = messageTimestamp(message);
      if (message.id === previous || !previous && when && when < cutoff) { reached = true; break; }
      if (message.id === before) continue;
      fresh.push(message);
    }
    pages.push({ fresh, profiles: result.value.memberProfiles || [] });
    if (reached || batch.length < 50) break;
    const next = batch.at(-1)?.id;
    if (!chatID(next) || next === before || page === 999) throw new Error('Не удалось завершить пагинацию чата МТС Линк');
    before = next;
  }
  let count = 0, newest = previous, skipped = 0;
  for (const page of pages.reverse()) {
    const profiles = new Map(page.profiles.map(profile => [profile.userId, profile]));
    const peer = chat.interlocutor;
    if (peer?.external_id && !profiles.has(peer.external_id)) profiles.set(peer.external_id, {userId:peer.external_id,displayName:peer.name,login:peer.login,email:peer.address});
    const ordered = [...page.fresh].reverse();
    for (let i = 0; i < ordered.length; i += 100) {
      const slice = ordered.slice(i, i + 100);
      const records = slice.map(message => chatMessageRecord(chat, message, profiles, selfID)).filter(Boolean);
      skipped += slice.length - records.length;
      if (records.length) {
        const result = await send({ messages: records });
        count += Number(result.created || 0);
      }
      newest = slice.at(-1).id;
      bucket[slot] = { id: newest, version: cursorVersion };
      await context.put(key, bucket);
    }
  }
  if (skipped) console.log(JSON.stringify({ event: 'mts chat messages skipped', level: 'WARN',
    chat_id: chat.chatId, count: skipped }));
  return count;
}

export async function syncChats(socket, context, send, config, now = new Date()) {
  const catalog = await listChats(socket);
  for (let i = 0; i < catalog.length; i += 50)
    await context.put(`mts_channel_catalog_${i / 50}`, catalog.slice(i, i + 50));
  await context.put('mts_channel_catalog_count', Math.ceil(catalog.length / 50));
  const selected = config.chatProjects || {};
  const chats = catalog.filter(item => item.kind === 'personal' ? config.monitorPersonal : selected[item.id]).map(item => ({ chatId: item.id, name: item.name, kind: item.kind, interlocutor: item.interlocutor }));
  // Refresh existing host titles without replaying messages or resetting the
  // cursor. The generic host API only stores the labels supplied here.
  const titles = chats.filter(chat=>chat.kind==='personal').map(chat=>({thread_external_id:`mts-chat:${chat.chatId}`,title:chat.name}));
  for (let i=0;i<titles.length;i+=100) await send({messages:[],titles:titles.slice(i,i+100)});
  let created = 0;
  const cutoff = new Date(now.getTime() - config.days * 86400000);
  for (const chat of chats) created += await syncChat(socket, context, send, chat, cutoff, config.chatUserID);
  return { created, chats: chats.length, availableChannels: catalog.length };
}
