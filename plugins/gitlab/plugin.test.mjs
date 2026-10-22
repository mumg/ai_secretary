import assert from 'node:assert/strict';
import test from 'node:test';
import {analyzeWithCheckpoint, createGitLabClient, syncGitLab} from './plugin.mjs';
import {assignmentDate, GitLabAPI, groupIDs, mrActive} from './gitlab.mjs';

const now = new Date().toISOString();
const daysAgo = count => new Date(Date.now() - count * 86400000).toISOString();

function fixture() {
  const events = new Map(), states = new Map(), context = new Map();
  const batches = [], deletions = [], results = [], llm = [], workflows = [];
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
      for (const task of body.tasks) events.set(task.external_id,
        {assignment_active: task.status !== 'COMPLETED'});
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
    workflowSubmit: async request => {workflows.push(request);llm.push({input:request.input.content,workflow:true});return {id:String(workflows.length)};},
    workflowPoll: async () => ({state:'COMPLETED',result:{summary:'Проверено workflow'}}),
    workflowDataComplete: async () => ({accepted:true}),
    documentExtract: async () => ({text: 'Fictional PDF details', truncated: false}),
  };
  return {client, events, states, context, batches, deletions, results, llm, workflows};
}

function apiFixture() {
  const issue = {iid: 7, title: 'Нейтральная задача', web_url: 'https://gitlab.example.test/team/demo/-/issues/7',
    state: 'opened', assignees: [{id: 11}], description: 'Уточнить критерии',
    created_at: now, updated_at: now};
  const mr = {iid: 3, title: 'Изменение модуля', web_url: 'https://gitlab.example.test/team/demo/-/merge_requests/3',
    state: 'opened', assignees: [{id: 11}], reviewers: [{id: 11}], sha: 'a'.repeat(40),
    description: 'Обновлён алгоритм', created_at: now, updated_at: now};
  const api = {
    get: async () => ({data:mr}),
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

test('runtime client exposes the signed task batch transport used for reconciliation', async () => {
  const calls = [];
  const client = createGitLabClient({}, ({resource}) => async payload => {
    calls.push({resource, payload});
    return {items: []};
  }, () => async () => ({answer: 'Вывод'}));
  assert.equal(typeof client.taskBatch, 'function');
  await client.taskBatch({mode: 'assigned_snapshot', tasks: [], close_missing: true,
    active_external_ids: []});
  assert.deepEqual(calls, [{resource: 'tasks', payload: {mode: 'assigned_snapshot',
    tasks: [], close_missing: true, active_external_ids: []}}]);
});

test('selected groups include subgroup projects without duplicate cards', async () => {
  const f = fixture(), g = apiFixture();
  const seen = [];
  g.api.groupProjects = async group => {
    assert.equal(group, '17');
    return [{id: 42}, {id: 43}];
  };
  g.api.assignedIssues = async project => {seen.push(project); return [g.issue];};
  await syncGitLab({...config, group_ids: '["17"]'}, f.client, g.api);
  assert.deepEqual(seen, ['42', '43']);
  assert.deepEqual([...f.events.keys()].sort(),
    ['gitlab:42:issue:7', 'gitlab:42:mr:3', 'gitlab:43:issue:7', 'gitlab:43:mr:3']);
  assert.deepEqual(groupIDs({...config, group_ids: '["17"]'}), ['17']);
});

test('group-only source can synchronize and removing its group deletes its cards', async () => {
  const f = fixture(), g = apiFixture();
  let projects = [{id: 42}];
  g.api.groupProjects = async () => projects;
  const grouped = {...config, project_ids: '[]', group_ids: '["17"]'};
  await syncGitLab(grouped, f.client, g.api);
  assert.equal(f.events.has('gitlab:42:issue:7'), true);
  projects = [{id: 43}];
  await syncGitLab(grouped, f.client, g.api);
  assert.ok(f.deletions.includes('gitlab:42:issue:7'));
  assert.equal(f.events.has('gitlab:43:issue:7'), true);
});

test('direct issue and dual-role MR create one card each, without repeat LLM calls', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  assert.deepEqual([...f.events.keys()].sort(), ['gitlab:42:issue:7', 'gitlab:42:mr:3']);
  assert.equal(f.llm.length, 2);
  assert.equal(f.workflows.length,1);
  assert.equal(f.llm.filter(item=>!item.workflow).length,1,'Only issue analysis calls LM inside GitLab');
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

test('group discovery includes subgroup projects and keeps PAT on the configured origin', async () => {
  const seen = [];
  const api = new GitLabAPI(config, async (url, options) => {
    seen.push({url: String(url), token: options.headers['PRIVATE-TOKEN']});
    const data = url.pathname.endsWith('/groups')
      ? [{id: 17, full_name: 'Example / Team'}]
      : [{id: 42, name_with_namespace: 'Example / Team / Demo'}];
    return new Response(JSON.stringify(data), {status: 200});
  });
  assert.equal((await api.groups())[0].full_name, 'Example / Team');
  assert.equal((await api.groupProjects('17'))[0].id, 42);
  assert.ok(seen[0].url.startsWith('https://gitlab.example.test/api/v4/groups?'));
  assert.match(seen[1].url, /\/api\/v4\/groups\/17\/projects\?/);
  assert.match(seen[1].url, /include_subgroups=true/);
  assert.ok(seen.every(item => item.token === 'test-token'));
});

test('work item catalog keeps Task types and excludes Issues already read from Issues API', async () => {
  const api = new GitLabAPI(config, async () => new Response(JSON.stringify([
    {iid: 7, type: 'ISSUE'}, {iid: 12, type: 'TASK'},
  ]), {status: 200}));
  const items = await api.assignedWorkItems('42', 11);
  assert.deepEqual(items.map(item => item.iid), [12]);
});

test('older GitLab reads Task work items through the Issues API after optional 404', async () => {
  const paths = [];
  const api = new GitLabAPI(config, async url => {
    paths.push(`${url.pathname}?${url.searchParams}`);
    if (url.pathname.includes('/-/work_items')) return new Response('{}', {status: 404});
    return new Response(JSON.stringify(url.searchParams.get('issue_type') === 'task' ?
      [{iid: 12, issue_type: 'task', title: 'Вымышленная подзадача'}] : []), {status: 200});
  });
  const first = await api.assignedWorkItems('42', 11);
  assert.deepEqual(first.map(item => item.iid), [12]);
  assert.equal(first[0].legacy_issue_api, true);
  await api.assignedWorkItems('43', 11);
  assert.equal(paths.filter(path => path.includes('/-/work_items')).length, 1);
  assert.equal(paths.filter(path => path.includes('issue_type=')).length, 6);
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

test('new comment sends only the delta and does not download an unchanged attachment', async () => {
  const f = fixture(), g = apiFixture();
  g.issue.description = 'Первичное описание [file](/uploads/0123456789abcdef0123456789abcdef/demo.pdf)';
  let downloads = 0;
  g.api.downloadUpload = async () => {downloads++; return {data: Buffer.from('%PDF-demo'), contentType: 'application/pdf'};};
  await syncGitLab(config, f.client, g.api);
  assert.equal(downloads, 1);
  g.api.notes = async (_project, kind) => kind === 'issues' ?
    [{id: 99, system: false, body: 'Новое вымышленное условие', created_at: now,
      author: {username: 'fictional'}}] : [];
  g.issue.updated_at = new Date(Date.now() + 1000).toISOString();
  await syncGitLab(config, f.client, g.api);
  assert.equal(downloads, 1);
  assert.match(f.llm.at(-1).input, /Новое вымышленное условие/);
  assert.doesNotMatch(f.llm.at(-1).input, /Первичное описание|Fictional PDF details/);
  assert.match(f.llm.at(-1).input, /Предыдущие выводы:\nВывод/);
});

test('ordinary poll reads updated pages and completes a removed assignment without a full snapshot', async () => {
  const f = fixture(), g = apiFixture();
  let changed = [], pageReads = [];
  g.api.issuePage = async (_project, _user, page, options) => {
    pageReads.push({kind: 'issue', page, ...options});
    return {items: options.full ? [g.issue] : changed, next: null};
  };
  g.api.mrPage = async (_project, _user, role, page, options) => {
    pageReads.push({kind: 'mr', role, page, ...options});
    return {items: options.full && role === 'assignee' ? [g.mr] : [], next: null};
  };
  await syncGitLab(config, f.client, g.api);
  const firstSnapshots = f.batches.filter(batch => batch.close_missing).length;
  pageReads = [];
  await syncGitLab(config, f.client, g.api);
  assert.ok(pageReads.filter(read => read.role !== 'reviewer').every(read => !read.full && read.since));
  assert.ok(pageReads.some(read => read.role === 'reviewer' && read.full && read.openOnly));
  assert.equal(f.batches.filter(batch => batch.close_missing).length, firstSnapshots);
  assert.equal(f.llm.length, 2);
  g.issue.assignees = [];
  g.issue.updated_at = new Date(Date.now() + 1000).toISOString();
  changed = [g.issue];
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.get('gitlab:42:issue:7').assignment_active, false);
});

test('full scan resumes on the next page of an interrupted project', async () => {
  const f = fixture(), g = apiFixture();
  let fail = true;
  const reads = [];
  g.api.issuePage = async (_project, _user, page) => {
    reads.push(page);
    if (page === 2 && fail) throw new Error('temporary page failure');
    return page === 1 ? {items: [g.issue], next: 2} :
      {items: [{...g.issue, iid: 8, title: 'Другая вымышленная задача'}], next: null};
  };
  g.api.mrPage = async (_project, _user, role) =>
    ({items: role === 'assignee' ? [g.mr] : [], next: null});
  await assert.rejects(syncGitLab(config, f.client, g.api), /temporary page failure/);
  assert.equal(f.context.get('gitlab_sync').in_progress.page, 2);
  assert.equal(f.batches.some(batch => batch.close_missing), false);
  fail = false;
  await syncGitLab(config, f.client, g.api);
  assert.deepEqual(reads, [1, 2, 2]);
  assert.equal(f.llm.length, 3);
  assert.deepEqual(f.batches.at(-1).active_external_ids.sort(),
    ['gitlab:42:issue:7', 'gitlab:42:issue:8', 'gitlab:42:mr:3']);
});

test('truncated MR diff is shown as incomplete and retried when available', async () => {
  const f = fixture(), g = apiFixture();
  g.api.mrDiffs = async () => [{old_path: 'large.txt', new_path: 'large.txt',
    too_large: true, diff: ''}];
  const first = await syncGitLab(config, f.client, g.api);
  assert.equal(first.analysisFailures, 1);
  assert.equal(f.llm.length, 1);
  assert.ok(f.batches.some(batch => batch.tasks.some(task => /large\.txt/.test(task.description))));
  assert.equal(f.states.get('gitlab:42:mr:3').sha, undefined);
  g.api.mrDiffs = async () => [{old_path: 'large.txt', new_path: 'large.txt', diff: '+новый текст'}];
  const second = await syncGitLab(config, f.client, g.api);
  assert.equal(second.analysisFailures, 0);
  assert.equal(f.llm.length, 2);
  assert.equal(f.states.get('gitlab:42:mr:3').sha, g.mr.sha);
});

test('title changes refresh existing cards without another LLM analysis', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  g.issue.title = 'Обновлённая вымышленная задача';
  g.mr.title = 'Обновлённый вымышленный MR';
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 2);
  assert.ok(f.batches.some(batch => batch.tasks.some(task => task.title === g.issue.title)));
  assert.ok(f.batches.some(batch => batch.tasks.some(task => task.title === g.mr.title)));
});

test('incremental scan resumes on the failed page without a full reconciliation', async () => {
  const f = fixture(), g = apiFixture();
  let fail = false;
  const reads = [];
  g.api.issuePage = async (_project, _user, page, options) => {
    if (options.full) return {items: [g.issue], next: null};
    reads.push(page);
    if (page === 2 && fail) throw new Error('temporary incremental failure');
    return page === 1 ? {items: [], next: 2} : {items: [], next: null};
  };
  g.api.mrPage = async (_project, _user, role, _page, options) =>
    ({items: options.full && role === 'assignee' ? [g.mr] : [], next: null});
  await syncGitLab(config, f.client, g.api);
  fail = true;
  await assert.rejects(syncGitLab(config, f.client, g.api), /temporary incremental failure/);
  assert.equal(f.context.get('gitlab_sync').in_progress.mode, 'incremental');
  assert.equal(f.context.get('gitlab_sync').in_progress.page, 2);
  f.context.get('gitlab_sync').last_full_sync = new Date(Date.now() - 7 * 3600000).toISOString();
  fail = false;
  await syncGitLab(config, f.client, g.api);
  assert.deepEqual(reads, [1, 2, 2]);
  assert.equal(f.batches.filter(batch => batch.close_missing).length, 1);
  assert.equal(f.llm.length, 2);
});

test('failed group discovery preserves cards, analyses and selected projects', async () => {
  const f = fixture(), g = apiFixture();
  g.api.groupProjects = async () => [{id: 42}];
  const grouped = {...config, project_ids: '[]', group_ids: '["17"]'};
  await syncGitLab(grouped, f.client, g.api);
  const saved = structuredClone([...f.states]);
  g.api.groupProjects = async () => {throw new Error('GitLab HTTP 403');};
  await assert.rejects(syncGitLab(grouped, f.client, g.api), /403/);
  assert.deepEqual([...f.states], saved);
  assert.equal(f.deletions.length, 0);
  assert.deepEqual(f.context.get('gitlab_sync').projects, ['42']);
});

test('manual issue analysis with new material acknowledges the requested analysis', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  g.issue.description = 'Изменённые вымышленные требования';
  f.events.set('gitlab:42:issue:7', {assignment_active: true, manual_requested_at: now});
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 3);
  assert.match(f.llm.at(-1).input, /Изменённые вымышленные требования/);
  assert.deepEqual(f.results.at(-1), {external_id: 'gitlab:42:issue:7',
    requested_at: now, result: 'analyzed'});
});

test('edited issue comments are reanalyzed even when their IDs do not change', async () => {
  const f = fixture(), g = apiFixture();
  let body = 'Первое вымышленное условие';
  g.api.notes = async (_project, kind) => kind === 'issues' ?
    [{id: 21, body, system: false, created_at: now}] : [];
  await syncGitLab(config, f.client, g.api);
  body = 'Исправленное вымышленное условие';
  g.issue.updated_at = new Date(Date.now() + 1000).toISOString();
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 3);
  assert.match(f.llm.at(-1).input, /Исправленное вымышленное условие/);
  assert.doesNotMatch(f.llm.at(-1).input, /Первое вымышленное условие/);
});

test('rewritten MR history falls back to a full current diff', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  g.mr.sha = 'c'.repeat(40);
  g.api.compare = async () => {throw new Error('GitLab HTTP 404');};
  g.api.mrDiffs = async () => [{old_path: 'module.txt', new_path: 'module.txt', diff: '+rewritten'}];
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 3);
  assert.match(f.llm.at(-1).input, /полный diff/);
  assert.match(f.llm.at(-1).input, /\+rewritten/);
  assert.equal(f.states.get('gitlab:42:mr:3').sha, g.mr.sha);
});

test('incomplete MR comparison falls back to a full diff before advancing SHA', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  g.mr.sha = 'd'.repeat(40);
  g.api.compare = async () => ({compare_timeout: true, diffs: []});
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.llm.length, 3);
  assert.match(f.llm.at(-1).input, /полный diff/);
  assert.equal(f.states.get('gitlab:42:mr:3').sha, g.mr.sha);
});

test('merged MR completes its existing card without another analysis', async () => {
  const f = fixture(), g = apiFixture();
  await syncGitLab(config, f.client, g.api);
  const saved = structuredClone(f.states.get('gitlab:42:mr:3'));
  g.mr.state = 'merged';
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.get('gitlab:42:mr:3').assignment_active, false);
  assert.deepEqual(f.states.get('gitlab:42:mr:3'), saved);
  assert.equal(f.llm.length, 2);
});

test('work item access errors are not treated as an unavailable optional API', async () => {
  const api = new GitLabAPI(config, async () => new Response('{}', {status: 403}));
  await assert.rejects(api.assignedWorkItems('42', 11), /403/);
  assert.equal(api.workItemsREST, null);
});

test('GitLab redirects are rejected without forwarding the PAT', async () => {
  let calls = 0;
  const api = new GitLabAPI(config, async (_url, options) => {
    calls++;
    assert.equal(options.redirect, 'manual');
    return new Response('', {status: 302, headers: {location: 'https://other.example.test/'}});
  });
  await assert.rejects(api.user(), /302/);
  assert.equal(calls, 1);
});

test('reviewer approval changes are reconciled even without a new MR updated_at', async () => {
  const f = fixture(), g = apiFixture();
  g.mr.assignees = [];
  let approved = false;
  g.api.approvals = async () => ({approved_by: approved ? [{user: {id: 11}}] : []});
  g.api.issuePage = async (_project, _user, _page, options) =>
    ({items: options.full ? [g.issue] : [], next: null});
  g.api.mrPage = async (_project, _user, role, _page, options) =>
    ({items: options.full && role === 'reviewer' ? [g.mr] : [], next: null});
  await syncGitLab(config, f.client, g.api);
  approved = true;
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.get('gitlab:42:mr:3').assignment_active, false);
  approved = false;
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.events.get('gitlab:42:mr:3').assignment_active, true);
  assert.equal(f.llm.length, 2);
});

test('group mappings inherit, direct repositories override and conflicts require an explicit choice', async () => {
 const {resolveProjectScopes, selectionScopes} = await import('./gitlab.mjs');
 const project='11111111-1111-4111-8111-111111111111';
 const api={groupProjects:async()=>[{id:42},{id:43}]};
 assert.deepEqual(await resolveProjectScopes({group_ids:JSON.stringify({17:project}),project_ids:'{"42":"root"}'},api),{'42':'root','43':project});
 await assert.rejects(resolveProjectScopes({group_ids:JSON.stringify({17:project,18:'root'})},api),/разные проекты/);
 assert.deepEqual(selectionScopes({project_ids:'["42"]'},'project_ids'),{'42':'root'});
 assert.throws(()=>selectionScopes({project_ids:'{"42":"invalid"}'},'project_ids'),/Некорректный/);
});

test('scope snapshot precedes import and legacy selections keep source scope', async () => {
 const f=fixture(),g=apiFixture();
 await syncGitLab(config,f.client,g.api);
 assert.equal(f.context.has('gitlab_project_scopes'),false);
 const original=f.client.taskBatch;
 f.client.taskBatch=async body=>{assert.deepEqual(f.context.get('gitlab_project_scopes'),{'42':'root'});return original(body);};
 await syncGitLab({...config,project_ids:'{"42":"root"}'},f.client,g.api);
 assert.deepEqual(f.context.get('gitlab_project_scopes'),{'42':'root'});
});


test('missing optional MR workflow preserves assignments and can retry after installation', async () => {
  const f = fixture(), g = apiFixture();
  f.client.workflowPoll = async () => ({state: 'SKIPPED'});
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.workflows.length, 1);
  assert.equal(f.workflows[0].optional, true);
  const mrID = [...f.events.keys()].find(id => id.includes(':mr:'));
  assert.ok(mrID);
  assert.notEqual(f.events.get(mrID).assignment_active, false);
  assert.ok(!f.states.get(mrID)?.sha);
  f.client.workflowPoll = async () => ({state: 'COMPLETED', result: {summary: 'Synthetic resumed review'}});
  await syncGitLab(config, f.client, g.api);
  assert.equal(f.workflows.length, 2);
  assert.equal(f.states.get(mrID).sha, g.mr.sha);
  assert.equal(f.states.get(mrID).analysis, 'Synthetic resumed review');
});
