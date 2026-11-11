import test from 'node:test';
import assert from 'node:assert/strict';
import { JiraProvider, assignmentDescription, baseURL, documentText, issueKey, needsFullAssignmentSync, syncAssignments } from './plugin.mjs';

test('Jira assignment metadata reaches task body for Cloud and Data Center', async () => {
  for (const dc of [false, true]) {
    let updated = '2026-01-02T10:00:00Z';
    const sent = [];
    const provider = new JiraProvider({base_url: cloud, ...(dc ? {api_token:'token'} : {api_email:'user@example.test',api_token:'token'}),allowed_statuses:'["In Progress"]'}, async url => {
      const parsed = new URL(url);
      if (parsed.pathname.endsWith('/status')) return Response.json([{id:'10',name:'In Progress'}]);
      if (parsed.pathname.endsWith('/myself')) return Response.json({accountId:'synthetic-user',key:'synthetic-user'});
      assert.equal(parsed.searchParams.get('fields'), '*all,-comment,-worklog');
      assert.equal(parsed.searchParams.get('expand'), 'names,schema');
      return Response.json({total:1,isLast:true,names:{customfield_10001:'Epic Link'},issues:[{
        id:'1001',key:'TEAM-42',fields:{summary:'Synthetic design',updated,created:'2026-01-01T10:00:00Z',
          description:dc?'Synthetic source description':{type:'doc',content:[{type:'paragraph',content:[{type:'text',text:'Synthetic source description'}]}]},
          project:{key:'TEAM',name:'Synthetic project'},issuetype:{name:'Story'},status:{id:'10',name:'In Progress'},
          assignee:{accountId:'synthetic-user',key:'synthetic-user',displayName:'Fictional assignee'},reporter:{displayName:'Fictional reporter'},
          priority:{name:'High'},duedate:'2026-02-01',labels:['synthetic-label'],components:[{name:'Synthetic component'}],
          parent:{key:'TEAM-10',fields:{summary:'Synthetic parent'}},customfield_10001:'TEAM-9',customfield_10002:[],
          issuelinks:[{type:{inward:'is blocked by'},inwardIssue:{key:'TEAM-8',fields:{summary:'Synthetic dependency'}}}],
        }}]});
    });
    // Data Center uses a PAT and REST v2; Cloud uses email/token and REST v3.
    await syncAssignments(provider, body => {sent.push(body);return {};});
    const task = sent.find(b => b.tasks?.length)?.tasks[0];
    assert.ok(task);
    for (const value of ['TEAM-42', 'https://jira.example.test/browse/TEAM-42', 'TEAM — Synthetic project', 'Тип: Story', 'Статус Jira: In Progress', 'Приоритет: High', 'Fictional assignee', 'Fictional reporter', '2026-02-01', 'synthetic-label', 'Synthetic component', 'https://jira.example.test/browse/TEAM-10', 'is blocked by: TEAM-8', 'Epic Link: TEAM-9 — https://jira.example.test/browse/TEAM-9', 'Synthetic source description']) assert.ok(task.description.includes(value),value);
    assert.ok(!task.description.includes('customfield_10002'));
    assert.equal(task.external_id,'jira:1001');
    assert.equal(task.status,'NEW');
    updated='2026-01-03T10:00:00Z';sent.length=0;
    await syncAssignments(provider, body => {sent.push(body);return {};});
    assert.ok(sent.find(b=>b.tasks?.length).tasks[0].description.includes(updated));
  }
});

test('Jira assignment metadata filters technical fields and keeps useful links and checklists', () => {
  const issue={key:'TEAM-42',names:{customfield_91:'Development',customfield_92:'Rank',customfield_93:'Smart Checklist',customfield_94:'Smart Checklist Progress',customfield_95:'Ссылка на эпик',customfield_96:'Useful field',customfield_97:'Deployment notes',customfield_98:'Filled checklist'},fields:{
    customfield_91:'{summaryBean=com.atlassian.example.SummaryBean@abcdef[summary={}]}',
    customfield_92:'1|abc123:',customfield_93:'Checklist(id=12, issueId=42, _items=[])',customfield_94:'0/0 - Done',
    customfield_95:'TEAM-10',customfield_96:'https://wiki.example.test/pages/42',customfield_97:'Development is ready',
    customfield_98:{items:[{text:'Verify synthetic deployment'},{text:'Document synthetic result'}]},
    customfield_99:'com.example.internal.Bean@abc123[value=42]',customfield_100:'1|xyz123:',
    customfield_101:'internal development',customfield_102:'internal ranking',
    description:'Original business text about Rank and Development must remain.',
  },schema:{customfield_101:{custom:'com.atlassian.jira.plugins:devstatus'},customfield_102:{custom:'com.pyxis.greenhopper.jira:gh-lexo-rank'}}};
  const text=assignmentDescription(issue,baseURL(cloud+'/jira'));
  for(const forbidden of ['summaryBean','Smart Checklist','1|abc123:','1|xyz123:','Checklist(id=','0/0','com.example.internal.Bean','internal development','internal ranking','customfield_95']) assert.ok(!text.includes(forbidden),forbidden);
  for(const wanted of ['Ссылка на эпик: TEAM-10 — https://jira.example.test/jira/browse/TEAM-10','https://wiki.example.test/pages/42','Deployment notes: Development is ready','Verify synthetic deployment; Document synthetic result','Original business text about Rank and Development must remain.']) assert.ok(text.includes(wanted),wanted);
  const meaningful=assignmentDescription({key:'TEAM-42',names:{customfield_1:'Smart Checklist Progress',customfield_2:'Smart Checklist'},fields:{customfield_1:'1/2 - In progress',customfield_2:'[x] Synthetic check'}},baseURL(cloud));
  assert.ok(meaningful.includes('1/2 - In progress'));assert.ok(meaningful.includes('[x] Synthetic check'));
});

test('Jira assignment metadata preserves identity within the task body limit', () => {
  const text=assignmentDescription({key:'TEAM-42',names:{customfield_1:'Synthetic field'},fields:{description:'Я'.repeat(30000),customfield_1:'X'.repeat(20000),customfield_2:false,customfield_3:0}},baseURL(cloud));
  assert.ok(text.length<=20000);
  assert.ok(text.includes('Ключ: TEAM-42'));
  assert.ok(text.includes('[поле сокращено]'));
  assert.ok(text.includes('[описание сокращено; полный текст доступен в Jira]'));
  assert.ok(text.includes('customfield_2: false'));
  assert.ok(text.includes('customfield_3: 0'));
});

const cloud = 'https://jira.example.test';
const issue = `${cloud}/browse/TEAM-42`;
const fields = {
  summary: 'Prepare design', updated: '2026-01-02T10:00:00Z', status: { name: 'In Progress' },
  assignee: { displayName: 'Employee' }, parent: { key: 'TEAM-10' },
  description: { type: 'doc', content: [{ type: 'paragraph', content: [
    { type: 'text', text: 'Use requirements ', marks: [{ type: 'link', attrs: { href: 'https://wiki.example.test/pages/55' } }] },
    { type: 'inlineCard', attrs: { url: 'https://wiki.example.test/pages/55' } },
  ] }] },
};

test('issue links belong only to the configured Jira instance', () => {
  const base = baseURL(`${cloud}/jira`);
  assert.equal(issueKey(`${cloud}/jira/browse/TEAM-42`, base), 'TEAM-42');
  assert.equal(issueKey(`${cloud}/jira/jira/software/projects/TEAM/issues/TEAM-42`, base), 'TEAM-42');
  assert.equal(issueKey(`${cloud}/browse/TEAM-42`, base), null);
  assert.equal(issueKey('https://jira.example.test.evil.test/jira/browse/TEAM-42', base), null);
  assert.throws(() => baseURL('http://jira.example.test'));
});

test('Cloud task includes description, parent and referenced requirements', async () => {
  const calls = [];
  const provider = new JiraProvider({ base_url: cloud, api_email: 'user@example.test', api_token: 'token' },
    async (url, options) => {
      calls.push({ url: String(url), options });
      const data = String(url).includes('remotelink') ? [{ object: { url: 'https://wiki.example.test/pages/88' } }]
        : { key: 'TEAM-42', fields };
      return new Response(JSON.stringify(data), { status: 200 });
    });
  const result = await provider.get(issue);
  assert.equal(result.status, 'available');
  assert.match(result.resource.content, /Use requirements/);
  assert.match(result.resource.content, /Статус: In Progress/);
  assert.deepEqual(result.resource.links, [
    { relation: 'parent', reference: `${cloud}/browse/TEAM-10` },
    { relation: 'references', reference: 'https://wiki.example.test/pages/55' },
    { relation: 'references', reference: 'https://wiki.example.test/pages/88' },
  ]);
  assert.match(calls[0].url, /\/rest\/api\/3\/issue\/TEAM-42/);
  assert.match(calls[0].options.headers.Authorization, /^Basic /);
  assert.equal(calls[0].options.redirect, 'manual');
  assert.equal(documentText(fields.description).includes('Use requirements'), true);
});

test('Data Center uses bearer token, searches and detects SSO redirect', async () => {
  const calls = [];
  const provider = new JiraProvider({ base_url: `${cloud}/jira`, api_token: 'pat' },
    async (url, options) => {
      calls.push({ url: String(url), options });
      if (String(url).includes('/myself')) return new Response('', { status: 302 });
      return new Response(JSON.stringify({ issues: [{ key: 'TEAM-42', fields: {
        summary: 'Check design', updated: '2026-01-02T10:00:00Z', description: 'Plain text' } }] }),
      { status: 200 });
    });
  assert.equal(await provider.probe(), false);
  const result = await provider.search('design');
  assert.equal(result.status, 'available');
  assert.equal(result.results[0].content.includes('Plain text'), true);
  assert.match(calls[1].url, /\/jira\/rest\/api\/2\/search\?/);
  assert.equal(calls[1].options.headers.Authorization, 'Bearer pat');
});

test('Data Center timestamps are normalized for the task API', async () => {
  const sent = [];
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat', allowed_statuses: '["Open"]' },
    async url => new Response(JSON.stringify(String(url).endsWith('/status') ? [{ id: '10', name: 'Open' }] :
      String(url).includes('/myself') ? { key: 'user-1' } :
      { issues: [{ id: '1001', key: 'TEAM-1', fields: { ...fields,
        updated: '2026-10-06T10:30:00.000+0300', status: { id: '10', name: 'Open' },
        assignee: { key: 'user-1' } } }], total: 1 }), { status: 200 }));
  await syncAssignments(provider, body => { sent.push(body); return {}; });
  assert.equal(sent[0].tasks[0].source_updated_at, '2026-10-06T07:30:00.000Z');
});

test('unavailable Jira does not turn into a failed analysis', async () => {
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat' },
    async () => { throw new Error('VPN disconnected'); });
  assert.deepEqual(await provider.availability(issue), { status: 'unavailable' });
  assert.deepEqual(await provider.get('https://elsewhere.test/browse/TEAM-42'), { status: 'not_found' });
});

test('assignment snapshot includes only selected statuses and the authenticated assignee', async () => {
  const sent = [];
  const issues = [
    { id: '1001', key: 'TEAM-1', fields: { ...fields, status: { id: '10', name: 'In Progress' }, assignee: { accountId: 'user-1' } } },
    { id: '1002', key: 'TEAM-2', fields: { ...fields, status: { id: '20', name: 'Done' }, assignee: { accountId: 'user-1' } } },
    { id: '1003', key: 'TEAM-3', fields: { ...fields, status: { id: '10', name: 'In Progress' }, assignee: { accountId: 'user-2' } } },
  ];
  const provider = new JiraProvider({ base_url: cloud, api_email: 'user@example.test', api_token: 'token',
    allowed_statuses: '["In Progress"]' }, async url => {
    const parsed = new URL(url);
    if (parsed.pathname.endsWith('/status')) return new Response(JSON.stringify([
      { id: '10', name: 'In Progress' }, { id: '20', name: 'Done' }]), { status: 200 });
    if (parsed.pathname.endsWith('/myself')) return new Response(JSON.stringify({ accountId: 'user-1' }), { status: 200 });
    assert.match(parsed.searchParams.get('jql'), /assignee = currentUser\(\).*status in \(10\)/);
    return new Response(JSON.stringify({ issues, isLast: true }), { status: 200 });
  });
  assert.equal((await syncAssignments(provider, body => { sent.push(body); return {}; })).count, 1);
  assert.equal(sent[0].tasks[0].external_id, 'jira:1001');
  assert.deepEqual(sent[1].active_external_ids, ['jira:1001']);
  assert.equal(sent[1].close_missing, true);
});

test('failed pagination does not close previously assigned tasks', async () => {
  const sent = [];
  let searches = 0;
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat', allowed_statuses: '["Open"]' },
    async url => new Response(JSON.stringify(String(url).endsWith('/status') ? [{ id: '10', name: 'Open' }] :
      String(url).includes('/myself') ? { key: 'user-1' } :
      { issues: ++searches === 1 ? [{ id: '1001', key: 'TEAM-1', fields: { ...fields, status: { id: '10', name: 'Open' },
        assignee: { key: 'user-1' } } }] : [], total: 2 }), { status: 200 }));
  await assert.rejects(syncAssignments(provider, body => { sent.push(body); return {}; }), /Incomplete Jira assignment page/);
  assert.equal(sent.length, 1);
  assert.equal(sent[0].close_missing, undefined);
});

test('assignment sync resumes at the last acknowledged page', async () => {
  const sent = [];
  let firstPageRequests = 0;
  let secondPageRequests = 0;
  let checkpoint;
  const issues = Array.from({ length: 101 }, (_, index) => ({
    id: String(1000 + index), key: `TEAM-${index + 1}`,
    fields: { ...fields, status: { id: '10', name: 'Open' }, assignee: { key: 'user-1' } },
  }));
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat', allowed_statuses: '["Open"]' },
    async url => {
      if (String(url).endsWith('/status')) return new Response(JSON.stringify([{ id: '10', name: 'Open' }]), { status: 200 });
      if (String(url).includes('/myself')) return new Response(JSON.stringify({ key: 'user-1' }), { status: 200 });
      const startAt = Number(new URL(url).searchParams.get('startAt'));
      if (startAt === 0) {
        firstPageRequests++;
        return new Response(JSON.stringify({ issues: issues.slice(0, 100), total: 101 }), { status: 200 });
      }
      secondPageRequests++;
      if (secondPageRequests === 1) throw new Error('Connection interrupted');
      return new Response(JSON.stringify({ issues: issues.slice(100), total: 101 }), { status: 200 });
    });
  const options = { onCheckpoint: value => { checkpoint = structuredClone(value); } };
  await assert.rejects(syncAssignments(provider, body => { sent.push(body); return {}; }, options), /Jira assignment search is unavailable/);
  assert.equal(checkpoint.startAt, 100);
  assert.equal(sent.length, 1);
  const result = await syncAssignments(provider, body => { sent.push(body); return {}; },
    { ...options, resume: checkpoint });
  assert.equal(firstPageRequests, 1);
  assert.equal(result.count, 101);
  assert.equal(sent.at(-1).active_external_ids.length, 101);
});

test('empty status table removes existing assignments without querying Jira', async () => {
  const sent = [];
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat', allowed_statuses: '[]' },
    async () => { throw new Error('Jira should not be queried'); });
  assert.equal((await syncAssignments(provider, body => { sent.push(body); return {}; })).count, 0);
  assert.deepEqual(sent[0].active_external_ids, []);
});

test('incremental sync sends changed allowed and disallowed tasks once', async () => {
  const sent = [];
  const now = new Date('2026-10-06T12:00:00Z');
  const current = { id: '1001', key: 'TEAM-1', fields: { ...fields,
    updated: '2026-10-06T11:59:00Z', status: { id: '10', name: 'In Progress' }, assignee: { key: 'user-1' } } };
  const finished = { id: '1002', key: 'TEAM-2', fields: { ...fields,
    updated: '2026-10-06T11:58:00Z', status: { id: '20', name: 'Done' }, assignee: { key: 'user-1' } } };
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat',
    allowed_statuses: '["In Progress"]' }, async url => {
    if (String(url).includes('/myself')) return new Response(JSON.stringify({ key: 'user-1' }), { status: 200 });
    assert.match(new URL(url).searchParams.get('jql'), /updated >= "-\d+m"/);
    return new Response(JSON.stringify({ issues: [current, finished], total: 2 }), { status: 200 });
  });
  const result = await syncAssignments(provider, body => { sent.push(body); return {}; },
    { since: '2026-10-06T11:57:00Z', recent: { 'jira:1001': '2026-10-06T11:59:00.000Z' }, allowedIDs: ['10'], now });
  assert.equal(result.count, 1);
  assert.equal(sent.length, 1);
  assert.equal(sent[0].mode, 'assigned_delta');
  assert.equal(sent[0].tasks[0].external_id, 'jira:1002');
  assert.equal(sent[0].tasks[0].status, 'COMPLETED');
});

test('recent full reconciliation closes a task whose status change also removed its assignee', async () => {
  const now = new Date('2026-10-10T12:06:00Z');
  const signature = '["open"]';
  const state = { signature, last_sync: '2026-10-10T12:05:30Z', last_full_sync: '2026-10-10T12:00:00Z' };
  assert.equal(needsFullAssignmentSync(state, signature, new Date('2026-10-10T12:04:59Z')), false);
  assert.equal(needsFullAssignmentSync(state, signature, now), true);
  const sent = [];
  const provider = new JiraProvider({ base_url: cloud, api_token: 'pat', allowed_statuses: '["Open"]' }, async url => {
    if (String(url).endsWith('/status')) return new Response(JSON.stringify([{ id: '10', name: 'Open' }]), { status: 200 });
    if (String(url).includes('/myself')) return new Response(JSON.stringify({ key: 'user-1' }), { status: 200 });
    assert.match(new URL(url).searchParams.get('jql'), /assignee = currentUser\(\).*status in \(10\)/);
    return new Response(JSON.stringify({ issues: [], total: 0 }), { status: 200 });
  });
  await syncAssignments(provider, body => { sent.push(body); return {}; }, { now });
  assert.deepEqual(sent.at(-1), { mode: 'assigned_snapshot', tasks: [], close_missing: true, active_external_ids: [] });
});
