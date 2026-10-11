import test from 'node:test';
import assert from 'node:assert/strict';
import { MTSLink, loadConfig, preciseJSON, sync, transcriptRecord } from './plugin.mjs';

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
  assert.equal(transcriptRecord(session, state, {}, []), null);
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
