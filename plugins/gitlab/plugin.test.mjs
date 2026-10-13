import assert from 'node:assert/strict';
import test from 'node:test';
import {analyzeWithCheckpoint, syncGitLab} from './plugin.mjs';
import {assignmentDate, GitLabAPI, mrActive} from './gitlab.mjs';

const now = new Date().toISOString();
const daysAgo = count => new Date(Date.now() - count * 86400000).toISOString();

function fixture() {
  const events = new Map(), states = new Map(), context = new Map();
  const batches = [], deletions = [], results = [], llm = [];
  const client = {
    taskList: async ({after = '', limit = 500, pending_only = false}) => ({items: [...events.keys()]
      .filter(id => id > after && (!pending_only || events.get(id).manual_requested_at))
      .sort().slice(0, limit).map(id => ({external_id: id, ...events.get(id)}))}),
    taskState: async ({external_id, value}) => {
      if (value !== undefined) states.set(external_id, structuredClone(value));
      return {found: states.has(external_id), value: structuredClone(states.get(external_id))};
    },
    taskBatch: async body => {
      batches.push(body);
      for (const task of body.tasks) events.set(task.external_id, {assignment_active: true});
      if (body.close_missing) for (const id of events.keys())
        if (!body.active_external_ids.includes(id)) events.set(id, {assignment_active: false});
      return {items: body.tasks.map(task => ({external_id: task.external_id}))};
    },
    taskDelete: async ({external_ids}) => {
      deletions.push(...external_ids);
      external_ids.forEach(id => {events.delete(id); states.delete(id);});
    },
    taskAnalysisResult: async value => {
      results.push(value);
      events.set(value.external_id, {assignment_active: events.get(value.external_id)?.assignment_active,
        manual_requested_at: undefined});
    },
    getContext: async key => ({found: context.has(key), value: context.get(key)}),
    setContext: async (key, value) => {context.set(key, value);},
    analyze: async request => {llm.push(request); return `Вывод ${llm.length}`;},
    documentExtract: async () => ({text: 'Fictional PDF details', truncated: false}),
  };
  return {client, events, states, context, batches, deletions, results, llm};
}

function apiFixture() {
  const issue = {iid: 7, title: 'Нейтральная задача', web_url: 'https://gitlab.example.test/team/demo/-/issues/7',
    state: 'opened', assignees: [{id: 11}], description: 'Уточнить критерии',
    created_at: now, updated_at: now};
  const mr = {iid: 3, title: 'Изменение модуля', web_url: 'https://gitlab.example.test/team/demo/-/merge_requests/3',
    state: 'opened', assignees: [{id: 11}], reviewers: [{id: 11}], sha: 'a'.repeat(40),
    description: 'Обновлён алгоритм', created_at: now, updated_at: now};
  const api = {
    user: async () => ({id: 11, username: 'fictional'}),
    assignedIssues: async () => [issue],
    assignedMRs: async (_project, _user, role) => role === 'assignee' ? [mr] : [mr],
    notes: async () => [], issueLinks: async () => [], relatedMRs: async () => [],
    mrDiffs: async () => [{old_path: 'module.txt', new_path: 'module.txt', diff: '+changed'}],
    rawFile: async () => 'example content',
    approvals: async () => ({approved_by: []}), pipelines: async () => [{status: 'success'}],
    compare: async () => ({diffs: [{old_path: 'module.txt', new_path: 'module.txt', diff: '+next'}]}),
  };
  return {api, issue, mr};
}

const config = {base_url: 'https://gitlab.example.test', api_token: 'test-token',
  project_ids: '["42"]', initial_sync_days: '30', poll_interval_seconds: '300'};

test('direct issue and dual-role MR create one card each, without repeat LLM calls', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  assert.deepEqual([...f.events.keys()].sort(), ['gitlab:42:issue:7', 'gitlab:42:mr:3']);
  assert.equal(f.llm.length, 2);
  assert.equal(f.batches.at(-1).mode, 'assigned_snapshot');
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 2);
  g.mr.updated_at = new Date(Date.now() + 1000).toISOString();
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 2, 'CI/discussion changes alone do not reanalyze MR');
  f.events.set('gitlab:42:mr:3', {manual_requested_at: now});
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 2);
  assert.equal(f.results.at(-1).result, 'no_changes');
});

test('old assignment is skipped even when updated recently; created date is fallback', async () => {
  const f = fixture(), g = apiFixture();
  g.issue.created_at = daysAgo(100);
  g.api.notes = async (_project, kind) => kind === 'issues'
    ? [{system: true, body: 'assigned to @fictional', created_at: daysAgo(80)}] : [];
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.has('gitlab:42:issue:7'), false);
  assert.equal(f.events.has('gitlab:42:mr:3'), true);
  assert.equal(assignmentDate([], 'fictional', now, 'issue'), now);
});

test('directly assigned Task work items are imported without duplicating Issues', async () => {
  const f = fixture(), g = apiFixture();
  g.api.assignedWorkItems = async () => [
    {...g.issue, iid: 7, type: 'ISSUE'},
    {...g.issue, iid: 12, type: 'TASK', title: 'Вымышленная подзадача',
      web_url: 'https://gitlab.example.test/team/demo/-/work_items/12'},
  ];
  g.api.workItemNotes = async () => [];
  g.api.workItemLinks = async () => [];
  g.api.workItemRelatedMRs = async () => [];
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.has('gitlab:42:issue:7'), true);
  assert.equal(f.events.has('gitlab:42:work_item:12'), true);
  assert.equal(f.llm.length, 3);
});

test('access failure keeps existing cards and does not close assignments', async () => {
  const f = fixture(), g = apiFixture();
  f.events.set('gitlab:42:issue:7', {});
  g.api.assignedIssues = async () => {throw new Error('GitLab HTTP 503');};
  await assert.rejects(syncGitLab(config, f.client, g.api), /503/);
  assert.equal(f.events.has('gitlab:42:issue:7'), true);
  assert.equal(f.batches.some(batch => batch.close_missing), false);
});

test('interrupted multi-project sync resumes at the failed project before reconciling cards', async () => {
  const f = fixture(), g = apiFixture();
  const multi = {...config, project_ids: '["41","42"]'};
  let firstProjectReads = 0, failing = true;
  g.api.assignedIssues = async project => {
    if (project === '41') { firstProjectReads++; return [{...g.issue, iid: 9}]; }
    if (failing) throw new Error('temporary project failure');
    return [g.issue];
  };
  await assert.rejects(syncGitLab(multi, f.client, g.api), /temporary project failure/);
  assert.equal(f.context.get('gitlab_sync').in_progress.next_index, 1);
  assert.equal(f.batches.some(batch => batch.close_missing), false);
  failing = false;
  await syncGitLab(multi, f.client, g.api);
  assert.equal(firstProjectReads, 1);
  assert.deepEqual(f.batches.at(-1).active_external_ids.sort(),
    ['gitlab:41:issue:9', 'gitlab:41:mr:3', 'gitlab:42:issue:7', 'gitlab:42:mr:3']);
  assert.equal(f.context.get('gitlab_sync').in_progress, undefined);
});

test('deselected project deletes only its source cards', async () => {
  const f = fixture(), g = apiFixture();
  f.events.set('gitlab:41:issue:1', {});
  f.events.set('gitlab:42:issue:7', {});
  f.context.set('gitlab_sync', {projects: ['41', '42']});
  await syncGitLab(config, f.client, g.api);
  assert.deepEqual(f.deletions, ['gitlab:41:issue:1']);
  assert.equal(f.events.has('gitlab:42:issue:7'), true);
});

test('analysis resumes from saved chunk after model failure', async () => {
  const f = fixture();
  const id = 'gitlab:42:issue:7', state = {};
  const original = f.client.analyze;
  let calls = 0;
  f.client.analyze = async request => {
    calls++;
    if (calls === 2) throw new Error('timeout');
    return original(request);
  };
  await assert.rejects(analyzeWithCheckpoint(f.client, id, 'issue', 'Нейтральная задача', 'A'.repeat(25000), '', state), /timeout/);
  assert.equal(f.states.get(id).progress.index, 1);
  f.client.analyze = original;
  await analyzeWithCheckpoint(f.client, id, 'issue', 'Нейтральная задача', 'A'.repeat(25000), '', f.states.get(id));
  assert.equal(f.llm.length, 3, 'the first successful chunk is not repeated');
});

test('MR reviewer approval closes reviewer role but preserves assignee role', () => {
  assert.equal(mrActive({state: 'opened', assignees: [], reviewers: [{id: 11}]}, 11, true), false);
  assert.equal(mrActive({state: 'opened', assignees: [{id: 11}], reviewers: [{id: 11}]}, 11, true), true);
});

test('GitLab client sends PAT only to configured HTTPS origin and paginates', async () => {
  const seen = [];
  const client = new GitLabAPI({base_url: 'https://gitlab.example.test/gitlab', api_token: 'fictional-token'},
    async (url, options) => {
      seen.push({url: String(url), token: options.headers['PRIVATE-TOKEN']});
      const page = Number(url.searchParams.get('page'));
      return new Response(JSON.stringify([{id: page, name: `Demo ${page}`}]),
        {status: 200, headers: {'content-type': 'application/json', 'x-next-page': page === 1 ? '2' : ''}});
    });
  const projects = await client.projects();
  assert.deepEqual(projects.map(project => project.id), [1, 2]);
  assert.ok(seen.every(item => item.url.startsWith('https://gitlab.example.test/gitlab/api/v4/projects?')));
  assert.ok(seen.every(item => item.token === 'fictional-token'));
});

test('work item catalog keeps Task types and excludes Issues already read from Issues API', async () => {
  const api = new GitLabAPI(config, async () => new Response(JSON.stringify([
    {iid: 7, type: 'ISSUE'}, {iid: 12, type: 'TASK'},
  ]), {status: 200}));
  const items = await api.assignedWorkItems('42', 11);
  assert.deepEqual(items.map(item => item.iid), [12]);
});

test('closed GitLab items reactivate the same cards without unnecessary LLM calls', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  g.issue.state = 'closed';
  g.mr.state = 'closed';
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.get('gitlab:42:issue:7').assignment_active, false);
  assert.equal(f.events.get('gitlab:42:mr:3').assignment_active, false);
  g.issue.state = 'opened';
  g.mr.state = 'opened';
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.get('gitlab:42:issue:7').assignment_active, true);
  assert.equal(f.events.get('gitlab:42:mr:3').assignment_active, true);
  assert.equal(f.llm.length, 2);
});

test('new issue comment and new MR commit each trigger incremental analysis', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  g.api.notes = async (_project, kind) => kind === 'issues'
    ? [{id: 90, system: false, body: 'Дополнительное условие', created_at: now,
      author: {username: 'fictional'}}] : [];
  g.issue.updated_at = new Date(Date.now() + 1000).toISOString();
  g.mr.sha = 'b'.repeat(40);
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 4);
  assert.match(f.llm[3].input, /\+next/);
});

test('issue analysis includes text extracted from a downloaded PDF', async () => {
  const f = fixture(), g = apiFixture();
  g.issue.description += '\n[attachment](/uploads/0123456789abcdef0123456789abcdef/sample.pdf)';
  g.api.downloadUpload = async () => ({data: Buffer.from('%PDF-test'), contentType: 'application/pdf'});
  await syncGitLab(config, f.client, g.api);
  assert.match(f.llm[0].input, /Fictional PDF details/);
});
