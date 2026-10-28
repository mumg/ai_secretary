import test from 'node:test';
import assert from 'node:assert/strict';
import { MTSLink, errorDetail, loadConfig, preciseJSON, sync, transcriptRecord } from './plugin.mjs';
import { MTSChatSocket, chatMessageRecord, selectedChannelIDs, syncChats } from './chat.mjs';

function memoryContext() {
  const values = new Map();
  return {
    values,
    get: async key => ({ found: values.has(key), value: values.get(key) }),
    put: async (key, value) => { values.set(key, value); },
    delete: async key => { values.delete(key); },
  };
}

test('large MTS Link IDs retain decimal precision', () => {
  assert.equal(preciseJSON('{"id":9223372036854775807,"text":"12345678901234567890"}').id, '9223372036854775807');
});

test('transcript conversion rejects incomplete meetings and preserves utterance order', () => {
  const session = { id: '9223372036854775807', startsAt: '2026-01-01T10:00:00Z', endsAt: '2026-01-01T11:00:00Z', name: 'Sample planning' };
  const state = { transcriptId: '123', isPublished: true };
  const record = transcriptRecord(session, state, {}, [
    { nickname: 'Person A', dateTime: '2026-01-01T10:01:00Z', text: 'First point' },
    { nickname: 'Person B', dateTime: '2026-01-01T10:02:00Z', text: 'Second point' },
  ]);
  assert.equal(record.event_session_id, session.id);
  assert.match(record.body, /First point[\s\S]*Second point/);
  assert.equal(record.participants.length, 2);
  assert.deepEqual(record.utterances.map(item => item.text), ['First point', 'Second point']);
  assert.equal(record.utterances[0].speaker_name, 'Person A');
  assert.equal(record.utterances[0].spoken_at, '2026-01-01T10:01:00.000Z');
  assert.equal(transcriptRecord(session, state, {}, []), null);
});

test('transport failures keep the underlying cause in reports and refresh logs', async t => {
  assert.equal(errorDetail(new TypeError('fetch failed')), 'fetch failed');
  const failure = new TypeError('fetch failed');
  failure.cause = new Error('unable to verify the first certificate');
  assert.equal(errorDetail(failure), 'fetch failed: unable to verify the first certificate');

  const original = console.log;
  const lines = [];
  console.log = line => lines.push(line);
  t.after(() => { console.log = original; });
  const config = loadConfig(JSON.stringify({ base_url: 'https://gateway.example.test', access_token: 'expired', refresh_token: 'refresh' }));
  const provider = new MTSLink(config, memoryContext(), async url => {
    if (String(url).endsWith('/AccountUcaas.Refresh')) throw failure;
    return new Response('{}', { status: 401 });
  });
  await assert.rejects(() => provider.probe(), /fetch failed/);
  const logged = lines.map(line => JSON.parse(line));
  assert.ok(logged.some(item => item.event === 'MTS Link request failed' && item.level === 'ERROR' &&
    item.path === '/accountUcaas/AccountUcaas.Refresh' && item.cause === 'unable to verify the first certificate'),
    'refresh transport failure is logged with its cause');
});

test('token refresh is saved in plugin context and reused after restart', async () => {
  const context = memoryContext();
  const config = loadConfig(JSON.stringify({ base_url: 'https://gateway.example.test', access_token: 'expired', refresh_token: 'refresh' }));
  const requests = [];
  const fetchImpl = async (url, options) => {
    requests.push({ url: String(url), auth: options.headers?.Authorization });
    if (String(url).endsWith('/accountUcaas/AccountUcaas.Refresh'))
      return new Response(JSON.stringify({ type: 'Tokens', value: { accessToken: 'new-access', refreshToken: 'new-refresh' } }), { status: 200 });
    return new Response(options.headers.Authorization === 'Bearer new-access' ? '{}' : '{}',
      { status: options.headers.Authorization === 'Bearer new-access' ? 200 : 401 });
  };
  const provider = new MTSLink(config, context, fetchImpl);
  await provider.init();
  await provider.probe();
  assert.equal(context.values.get('mts_tokens').refresh, 'new-refresh');
  const restarted = new MTSLink(config, context, fetchImpl);
  await restarted.init();
  await restarted.probe();
  assert.equal(requests.filter(item => item.url.endsWith('/AccountUcaas.Refresh')).length, 1);
});

test('interrupted sync resumes at saved page and ingests a transcript once', async () => {
  const context = memoryContext();
  const config = loadConfig(JSON.stringify({ base_url: 'https://gateway.example.test', access_token: 'test' }));
  const provider = { config, get: async (path, query) => {
    if (path === '/api/eventsessions/schedule') return { data: { items: [{ id: '123', eventId: '456',
      name: 'Sample planning', startsAt: '2026-01-01T10:00:00Z', endsAt: '2026-01-01T11:00:00Z', activitySessionId: '789' }] } };
    if (path === '/api/eventsessions/endless') return { data: { items: [] } };
    if (path === '/api/event-sessions/activity-sessions/transcript-states') return { data: { items: [{ eventSessionId: '123', activitySessionId: '789', transcriptId: '111', isPublished: true }] } };
    if (path === '/api/transcript/111/details') return { data: { transcriptName: 'Sample planning' } };
    if (path === '/api/transcript/111') return { data: { items: [{ nickname: 'Person A', dateTime: '2026-01-01T10:30:00Z', text: 'A sample point' }] } };
    throw new Error(`unexpected ${path} ${JSON.stringify(query)}`);
  } };
  let calls = 0;
  const send = async payload => {
    calls++;
    assert.equal(payload.transcripts[0].transcript_id, '111');
    if (calls === 1) throw new Error('interrupted delivery');
    return { created: 1, unchanged: 0 };
  };
  await assert.rejects(sync(provider, context, send, new Date('2026-01-02T00:00:00Z')), /interrupted delivery/);
  assert.equal(context.values.get('mts_progress').page, 1);
  assert.equal(await sync(provider, context, send, new Date('2026-01-02T00:01:00Z')), 1);
  assert.equal(context.values.has('mts_progress'), false);
  assert.equal(calls, 2);
});

test('personal dialogs and selected channels sync oldest messages first and resume after interruption', async () => {
  const context = memoryContext();
  const dialog = '11111111-1111-4111-8111-111111111111';
  const channel = '22222222-2222-4222-8222-222222222222';
  const ignored = '33333333-3333-4333-8333-333333333333';
  const first = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
  const second = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
  const calls = [];
  const socket = { call: async (method, params) => {
    calls.push([method, params]);
    if (method === 'Chat.GetMyChannelsV3') return { type: 'ChannelList', value: { items: [
      { chatId: channel, name: 'Project channel' }, { chatId: ignored, name: 'Other channel' },
    ] } };
    if (method === 'Chat.GetMyDialogsAndGroupChatsV3') return { type: 'DialogAndGroupChatsList', value: {
      items: [{ type: 'DialogListItem', value: { chatId: dialog, interlocutorId: 'person-b' } },
        { type: 'GroupChatListItem', value: { chatId: ignored, name: 'Group chat' } }],
      memberProfiles: [{ userId: 'person-b', displayName: 'Person B' }],
    } };
    if (method === 'Chat.GetMessagesV2') return { type: 'MessagesV2', value: {
      messages: params.chatId === channel ? [] : [
        { id: second, chatId: dialog, authorId: 'person-b', text: 'Second point', createdAtMs: Date.parse('2026-01-02T11:00:00Z') },
        { id: first, chatId: dialog, authorId: 'person-a', text: 'First point', createdAtMs: Date.parse('2026-01-02T10:00:00Z') },
      ], memberProfiles: [{ userId: 'person-a', displayName: 'Person A' }, { userId: 'person-b', displayName: 'Person B' }],
    } };
    throw new Error(method);
  } };
  let sent = 0;
  const send = async payload => {
    if(payload.titles) return {renamed:0};
    sent++;
    assert.equal(payload.messages.length, 2);
    assert.match(payload.messages[0].body, /First point/);
    assert.match(payload.messages[1].body, /Second point/);
    if (sent === 1) throw new Error('delivery interrupted');
    return { created: 2 };
  };
  const config = { monitorPersonal: true, chatProjects: {[channel]: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", [dialog]: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}, chatUserID: 'person-a', days: 90 };
  await assert.rejects(syncChats(socket, context, send, config, new Date('2026-01-03')), /delivery interrupted/);
  const result = await syncChats(socket, context, send, config, new Date('2026-01-03'));
  assert.equal(result.created, 2);
  assert.equal(result.chats, 2);
  assert.equal(context.values.get('mts_channel_catalog_count'), 1);
  assert.equal(context.values.get('mts_channel_catalog_0').length, 3);
  assert.ok(calls.filter(([method]) => method === 'Chat.GetMyChannelsV3' || method === 'Chat.GetMyDialogsAndGroupChatsV3')
    .every(([, params]) => Object.keys(params).length === 0));
  assert.equal(calls.filter(([method, params]) => method === 'Chat.GetMessagesV2' && params.chatId === ignored).length, 0);
  const afterSuccess = await syncChats(socket, context, async payload => { if(payload.messages.length) throw new Error('duplicate delivery'); return {}; },
    config, new Date('2026-01-03'));
  assert.equal(afterSuccess.created, 0);
  assert.equal(chatMessageRecord({ chatId: dialog, kind: 'dialog' }, {
    id: first, authorId: 'person-a', text: 'Neutral update', createdAtMs: Date.parse('2026-01-02T10:00:00Z'),
  }, new Map()).direction, 'INTERNAL');
  assert.deepEqual(selectedChannelIDs(JSON.stringify([channel])), [channel]);
});

test('chat WebSocket authenticates with SSO token and correlates replies', async () => {
  class FakeSocket extends EventTarget {
    sent = [];
    send(raw) {
      const frame = JSON.parse(raw);
      this.sent.push(frame);
      if (frame.control?.name === 'token') queueMicrotask(() => this.dispatchEvent(new MessageEvent('message', {
        data: JSON.stringify({ control: { name: 'setTokenResp', param: { status: 'ok' } } }),
      })));
      if (frame.messages?.length) queueMicrotask(() => this.dispatchEvent(new MessageEvent('message', {
        data: JSON.stringify({ messages: [{ id: frame.messages[0].id, seq: 1, type: 'response',
          result: { type: 'ChannelList', value: { items: [] } } }] }),
      })));
    }
    close() { this.dispatchEvent(new Event('close')); }
  }
  const fake = new FakeSocket();
  const socket = new MTSChatSocket('wss://chat.example.test/v1', 'sample-token', () => fake);
  const connected = socket.connect();
  fake.dispatchEvent(new Event('open'));
  await connected;
  assert.equal((await socket.call('Chat.GetMyChannelsV3', { limit: 50 })).type, 'ChannelList');
  assert.equal(fake.sent[0].control.param.token, 'sample-token');
  assert.equal(fake.sent[1].messages[0].method, 'Chat.GetMyChannelsV3');
  socket.close();
});
