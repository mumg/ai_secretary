import {readFile} from 'node:fs/promises';
import tls from 'node:tls';
import {PluginClient, createLLMTransport, createSignedTransport} from './sdk/index.mjs';
import {GitLabAPI, assignmentDate, digest, externalID, issueActive, mrActive, projectIDs} from './gitlab.mjs';

if (['darwin', 'win32'].includes(process.platform) &&
    typeof tls.getCACertificates === 'function' && typeof tls.setDefaultCACertificates === 'function') {
  tls.setDefaultCACertificates([...tls.getCACertificates('default'), ...tls.getCACertificates('system')]);
}

const log = (event, level = 'INFO', details = {}) => console.log(JSON.stringify({event, level, ...details}));
const delay = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));
const text = value => String(value ?? '');
const clip = (value, max) => text(value).slice(0, max);
class AnalysisError extends Error {}

export function analysisChunks(content, size = 12000) {
  const parts = [];
  for (let start = 0; start < content.length; start += size) parts.push(content.slice(start, start + size));
  return parts.length ? parts : ['Нет текстового содержимого.'];
}

export async function analyzeWithCheckpoint(client, externalId, kind, title, content, prior, state) {
  const fingerprint = digest(content);
  const chunks = analysisChunks(content);
  let progress = state.progress?.fingerprint === fingerprint ? state.progress :
    {fingerprint, index: 0, summary: clip(prior, 8000)};
  for (let index = progress.index; index < chunks.length; index++) {
    const answer = await client.analyze({
      system: kind === 'issue'
        ? 'Проанализируй назначенную задачу GitLab. Верни краткое резюме, план действий, недостающие требования и вопросы. Сохраняй важные выводы из предыдущих частей. Ответ на русском языке в Markdown.'
        : 'Проведи ревью merge request GitLab. Оцени корректность изменений, объясни изменения и перечисли конкретные замечания с файлами. Сохраняй важные выводы из предыдущих частей. Ответ на русском языке в Markdown.',
      input: `Часть ${index + 1} из ${chunks.length}. Предыдущие выводы:\n${progress.summary || 'нет'}\n\nНовый материал:\n${chunks[index]}`,
      subject: clip(title, 500), request_type: kind === 'issue' ? 'gitlab_issue_review' : 'gitlab_mr_review',
    });
    progress = {fingerprint, index: index + 1, summary: clip(answer, 8000)};
    state.progress = progress;
    await client.taskState({external_id: externalId, value: state});
    log('GitLab analysis checkpoint saved', 'INFO', {external_id: externalId, chunk: index + 1, chunks: chunks.length});
  }
  return progress.summary;
}

function markdownUploadURLs(description) {
  return [...text(description).matchAll(/\/uploads\/([a-f0-9]{32})\/([A-Za-z0-9_.%~-]+)/gi)]
    .map(match => {
      let filename = match[2];
      try { filename = decodeURIComponent(filename); } catch { /* Keep the raw path. */ }
      return {path: match[0], secret: match[1], filename};
    });
}

async function issueMaterial(api, client, project, issue, notes, kind = 'issue') {
  let links = [], related = [];
  try { links = kind === 'work_item' ? await api.workItemLinks(project, issue.iid) :
    await api.issueLinks(project, issue.iid); }
  catch (error) { log('GitLab issue links unavailable', 'WARN', {project, iid: issue.iid, error: String(error)}); }
  try { related = kind === 'work_item' ? await api.workItemRelatedMRs(project, issue.iid) :
    await api.relatedMRs(project, issue.iid); }
  catch (error) { log('GitLab related MRs unavailable', 'WARN', {project, iid: issue.iid, error: String(error)}); }
  const uploads = markdownUploadURLs([issue.description, ...notes.filter(note => !note.system).map(note => note.body)].join('\n'));
  const attachments = [];
  for (const upload of uploads.slice(0, 100)) {
    try {
      const downloaded = await api.downloadUpload(project, upload.secret, upload.filename);
      let content = '';
      if (downloaded && /^(text\/|application\/(json|xml|yaml))/i.test(downloaded.contentType)) {
        content = downloaded.data.toString('utf8');
      } else if (downloaded && /\.(pdf|docx|xlsx)$/i.test(upload.filename)) {
        const result = await client.documentExtract({filename: upload.filename,
          data_base64: downloaded.data.toString('base64')});
        content = result.text || '';
      }
      attachments.push(`${upload.path}${content ? `\n${clip(content, 250000)}` : '\nТекст вложения недоступен'}`);
    } catch (error) {
      log('GitLab attachment unavailable', 'WARN', {project, iid: issue.iid, path: upload.path, error: String(error)});
      attachments.push(`${upload.path}\nНедоступен текстовый предпросмотр`);
    }
  }
  if (uploads.length > 100) attachments.push(`Остальные вложения: ${uploads.length - 100} (превышен лимит обработки)`);
  return [
    `Задача: ${issue.title}`, `URL: ${issue.web_url}`, `Описание:\n${issue.description || 'Нет описания'}`,
    `Комментарии:\n${notes.filter(note => !note.system).map(note => `${note.created_at} ${note.author?.username || ''}: ${note.body}`).join('\n\n') || 'Нет'}`,
    `Вложения:\n${attachments.join('\n\n') || 'Нет'}`,
    `Связанные задачи:\n${links.map(link => `${link.title || ''} ${link.web_url || ''}`).join('\n') || 'Нет'}`,
    `Связанные MR:\n${related.map(mr => `${mr.title || ''} ${mr.web_url || ''}`).join('\n') || 'Нет'}`,
  ].join('\n\n');
}

async function mrMaterial(api, project, mr, priorSha) {
  let diffs, mode = 'полный diff';
  if (priorSha && priorSha !== mr.sha) {
    try {
      const comparison = await api.compare(project, priorSha, mr.sha);
      if (comparison?.compare_timeout || comparison?.compare_same_ref || !Array.isArray(comparison?.diffs) ||
          comparison.diffs.length === 0)
        throw new Error('Incomplete GitLab comparison');
      diffs = comparison.diffs;
      mode = `новые коммиты ${priorSha.slice(0, 12)} → ${mr.sha.slice(0, 12)}`;
    } catch (error) {
      log('GitLab incremental comparison unavailable; using full diff', 'WARN',
        {project, iid: mr.iid, error: String(error)});
    }
  }
  if (!diffs) diffs = await api.mrDiffs(project, mr.iid);
  const notes = await api.notes(project, 'merge_requests', mr.iid);
  let pipelines = [];
  try { pipelines = await api.pipelines(project, mr.iid); }
  catch (error) { log('GitLab MR pipelines unavailable', 'WARN', {project, iid: mr.iid, error: String(error)}); }
  const files = [];
  for (const file of diffs.filter(item => !item.deleted_file && item.new_path).slice(0, 5)) {
    try {
      const content = await api.rawFile(project, file.new_path, mr.sha);
      if (content) files.push(`${file.new_path}\n${clip(content, 64000)}`);
    } catch (error) {
      log('GitLab related file unavailable', 'WARN', {project, iid: mr.iid,
        path: file.new_path, error: String(error)});
    }
  }
  return [
    `MR: ${mr.title}`, `URL: ${mr.web_url}`, `Описание:\n${mr.description || 'Нет описания'}`,
    `Режим: ${mode}`, `CI: ${pipelines[0]?.status || mr.head_pipeline?.status || 'неизвестно'}`,
    `Обсуждения:\n${notes.filter(note => !note.system).map(note => `${note.author?.username || ''}: ${note.body}`).join('\n\n') || 'Нет'}`,
    `Изменённые файлы:\n${diffs.map(file => `${file.old_path || ''} → ${file.new_path || ''}\n${file.diff || ''}`).join('\n\n')}`,
    `Текущий контекст файлов:\n${files.join('\n\n') || 'Недоступен'}`,
  ].join('\n\n');
}

async function listInstalled(client) {
  const result = new Map();
  let after = '';
  for (;;) {
    const reply = await client.taskList({after, limit: 500});
    if (!Array.isArray(reply?.items)) throw new Error('Invalid task list');
    for (const item of reply.items) result.set(item.external_id, item);
    if (reply.items.length < 500) return result;
    after = reply.items.at(-1).external_id;
  }
}

function taskBody(kind, title, summary, url) {
  return clip(`**Источник GitLab:** ${url}\n\n**${kind === 'issue' ? 'Анализ задачи' : 'Ревью merge request'}**\n\n${summary}`, 19500);
}

async function upsert(client, item, summary) {
  return client.taskBatch({mode: 'assigned_delta', tasks: [{external_id: item.id, title: clip(item.title, 500),
    description: taskBody(item.kind, item.title, summary, item.url), status: 'NEW', priority: 'NORMAL',
    source_url: item.url, occurred_at: item.created_at, source_updated_at: item.updated_at}]});
}

async function processIssue(api, client, project, issue, user, existing, manual, depthStart, kind = 'issue') {
  if (!issueActive(issue, user.id)) return null;
  const id = externalID(project, kind, issue.iid);
  const installed = existing.has(id);
  let state = installed ? (await client.taskState({external_id: id})).value || {} : {};
  if (installed && state.last_seen_update === issue.updated_at && !manual &&
      existing.get(id)?.assignment_active !== false) return id;
  const notes = kind === 'work_item' ? await api.workItemNotes(project, issue.iid) :
    await api.notes(project, 'issues', issue.iid);
  if (!installed && Date.parse(assignmentDate(notes, user.username, issue.created_at, 'issue')) < depthStart) return null;
  const content = await issueMaterial(api, client, project, issue, notes, kind);
  const fingerprint = digest({description: issue.description || '',
    comments: notes.filter(note => !note.system).map(note => [note.id, note.body])});
  if (!installed) {
    await upsert(client, {id, kind: 'issue', title: issue.title, url: issue.web_url,
      created_at: issue.created_at, updated_at: issue.updated_at}, 'Анализ ожидается.');
    existing.set(id, {external_id: id});
  }
  if (state.fingerprint === fingerprint) {
    if (existing.get(id)?.assignment_active === false)
      await upsert(client, {id, kind: 'issue', title: issue.title, url: issue.web_url,
        created_at: issue.created_at, updated_at: issue.updated_at}, state.analysis || 'Анализ ожидается.');
    state.last_seen_update = issue.updated_at;
    await client.taskState({external_id: id, value: state});
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'no_changes'});
    return id;
  }
  let summary;
  try {
    summary = await analyzeWithCheckpoint(client, id, 'issue', issue.title, content,
      state.analysis || '', state);
  } catch (error) {
    log('GitLab issue analysis failed', 'WARN', {external_id: id, error: String(error?.stack || error)});
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'failed'}).catch(() => {});
    throw new AnalysisError(String(error?.message || error));
  }
  state = {...state, fingerprint, analysis: summary, last_seen_update: issue.updated_at, progress: null};
  await upsert(client, {id, kind: 'issue', title: issue.title, url: issue.web_url,
    created_at: issue.created_at, updated_at: issue.updated_at}, summary);
  await client.taskState({external_id: id, value: state});
  if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'analyzed'});
  return id;
}

async function processMR(api, client, project, mr, user, existing, manual, depthStart) {
  const id = externalID(project, 'mr', mr.iid);
  const installed = existing.has(id);
  let approved = false;
  if (mr.state === 'opened' && (mr.reviewers || []).some(person => person.id === user.id)) {
    const approvals = await api.approvals(project, mr.iid);
    approved = (approvals.approved_by || []).some(entry => entry.user?.id === user.id);
  }
  if (!mrActive(mr, user.id, approved)) return null;
  let state = installed ? (await client.taskState({external_id: id})).value || {} : {};
  if (installed && state.sha === mr.sha) {
    if (existing.get(id)?.assignment_active === false)
      await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
        created_at: mr.created_at, updated_at: mr.updated_at}, state.analysis || 'Анализ ожидается.');
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'no_changes'});
    return id;
  }
  if (!installed) {
    const notes = await api.notes(project, 'merge_requests', mr.iid);
    if (Date.parse(assignmentDate(notes, user.username, mr.created_at, 'mr')) < depthStart) return null;
    await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
      created_at: mr.created_at, updated_at: mr.updated_at}, 'Анализ ожидается.');
    existing.set(id, {external_id: id});
  }
  const content = await mrMaterial(api, project, mr, state.sha);
  let summary;
  try {
    summary = await analyzeWithCheckpoint(client, id, 'mr', mr.title, content,
      state.analysis || '', state);
  } catch (error) {
    log('GitLab MR analysis failed', 'WARN', {external_id: id, error: String(error?.stack || error)});
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'failed'}).catch(() => {});
    throw new AnalysisError(String(error?.message || error));
  }
  state = {...state, sha: mr.sha, analysis: summary, progress: null};
  await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
    created_at: mr.created_at, updated_at: mr.updated_at}, summary);
  await client.taskState({external_id: id, value: state});
  if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'analyzed'});
  return id;
}

export async function syncGitLab(config, client, api = new GitLabAPI(config), onProgress = async () => {}) {
  const projects = projectIDs(config);
  const depthDays = Number(config.initial_sync_days || 30);
  if (!Number.isInteger(depthDays) || depthDays < 1 || depthDays > 3650) throw new Error('Глубина загрузки: от 1 до 3650 дней');
  const depthStart = Date.now() - depthDays * 86400000;
  const user = await api.user();
  if (!Number.isInteger(user?.id) || !user?.username) throw new Error('GitLab не вернул текущего пользователя');
  const existing = await listInstalled(client);
  const saved = await client.getContext('gitlab_sync');
  const removed = [...new Set([...existing.keys()].map(id => /^gitlab:(\d+):/.exec(id)?.[1])
    .filter(id => id && !projects.includes(id)))];
  for (const project of removed) {
    const ids = [...existing.keys()].filter(id => id.startsWith(`gitlab:${project}:`));
    for (let start = 0; start < ids.length; start += 500)
      await client.taskDelete({external_ids: ids.slice(start, start + 500)});
    ids.forEach(id => existing.delete(id));
    log('GitLab deselected project removed', 'INFO', {project, cards: ids.length});
  }
  const previous = saved.value || {};
  const checkpoint = JSON.stringify(previous.projects) === JSON.stringify(projects) ? previous.in_progress : null;
  let resumeAt = Number.isInteger(checkpoint?.next_index) && checkpoint.next_index >= 0 &&
    checkpoint.next_index <= projects.length && Number.isInteger(checkpoint.chunks) &&
    checkpoint.chunks >= 0 && checkpoint.chunks <= 40 ? checkpoint.next_index : 0;
  const active = [];
  if (resumeAt) {
    let valid = true;
    for (let chunk = 0; chunk < checkpoint.chunks; chunk++) {
      const stored = await client.getContext(`gitlab_active_${chunk}`);
      if (!Array.isArray(stored.value) || stored.value.some(id => typeof id !== 'string' || !existing.has(id))) {
        valid = false;
        break;
      }
      active.push(...stored.value);
    }
    if (valid) log('GitLab sync resumed', 'INFO', {project_index: resumeAt + 1,
      projects: projects.length, active: active.length});
    else {
      log('GitLab checkpoint invalid; restarting full scan', 'WARN');
      resumeAt = 0;
      active.length = 0;
    }
  }
  let issues = resumeAt ? Number(checkpoint.issues || 0) : 0;
  let mergeRequests = resumeAt ? Number(checkpoint.merge_requests || 0) : 0;
  let analysisFailures = resumeAt ? Number(checkpoint.analysis_failures || 0) : 0;
  for (let index = resumeAt; index < projects.length; index++) {
    const project = projects[index];
    log('GitLab project sync started', 'INFO', {project});
    await onProgress({project, index: index + 1, done: index, total: projects.length, issues, mergeRequests});
    const assignedIssues = await api.assignedIssues(project, user.id);
    const workItems = typeof api.assignedWorkItems === 'function' ?
      await api.assignedWorkItems(project, user.id) : [];
    const issueIIDs = new Set(assignedIssues.map(issue => String(issue.iid)));
    const assignedWorkItems = workItems.filter(item => !issueIIDs.has(String(item.iid)));
    const assigneeMRs = await api.assignedMRs(project, user.id, 'assignee');
    const reviewerMRs = await api.assignedMRs(project, user.id, 'reviewer');
    const mrs = new Map([...assigneeMRs, ...reviewerMRs].map(mr => [mr.iid, mr]));
    for (const issue of assignedIssues) {
      const id = externalID(project, 'issue', issue.iid);
      try {
        const accepted = await processIssue(api, client, project, issue, user, existing,
          existing.get(id)?.manual_requested_at, depthStart);
        if (accepted) {active.push(accepted); issues++;}
      } catch (error) {
        if (error instanceof AnalysisError) {analysisFailures++; active.push(id);}
        else throw error;
      }
    }
    for (const item of assignedWorkItems) {
      const id = externalID(project, 'work_item', item.iid);
      try {
        const accepted = await processIssue(api, client, project, item, user, existing,
          existing.get(id)?.manual_requested_at, depthStart, 'work_item');
        if (accepted) {active.push(accepted); issues++;}
      } catch (error) {
        if (error instanceof AnalysisError) {analysisFailures++; active.push(id);}
        else throw error;
      }
    }
    for (const mr of mrs.values()) {
      const id = externalID(project, 'mr', mr.iid);
      try {
        const accepted = await processMR(api, client, project, mr, user, existing,
          existing.get(id)?.manual_requested_at, depthStart);
        if (accepted) {active.push(accepted); mergeRequests++;}
      } catch (error) {
        if (error instanceof AnalysisError) {analysisFailures++; active.push(id);}
        else throw error;
      }
    }
    if (active.length > 20000) throw new Error('Too many active GitLab assignments');
    const chunks = Math.ceil(active.length / 500);
    for (let chunk = 0; chunk < chunks; chunk++)
      await client.setContext(`gitlab_active_${chunk}`, active.slice(chunk * 500, (chunk + 1) * 500));
    await client.setContext('gitlab_sync', {projects, in_progress: {next_index: index + 1, chunks,
      issues, merge_requests: mergeRequests, analysis_failures: analysisFailures},
      last_sync: previous.last_sync || null});
    log('GitLab project sync completed', 'INFO', {project, issues: assignedIssues.length, mrs: mrs.size});
    await onProgress({project, index: index + 1, done: index + 1, total: projects.length, issues, mergeRequests});
  }
  await client.taskBatch({mode: 'assigned_snapshot', tasks: [], close_missing: true, active_external_ids: active});
  await client.setContext('gitlab_sync', {projects, last_sync: new Date().toISOString()});
  return {issues, mergeRequests, analysisFailures};
}

export async function loadConfig(path) {
  const config = JSON.parse(await readFile(path, 'utf8'));
  new GitLabAPI(config);
  projectIDs(config);
  const interval = Number(config.poll_interval_seconds || 300);
  if (!Number.isInteger(interval) || interval < 30 || interval > 86400)
    throw new Error('Интервал опроса: от 30 до 86400 секунд');
  return config;
}

async function main() {
  const {SECRETARY_PLUGIN_ID: pluginId, SECRETARY_PLUGIN_SECRET: secret,
    SECRETARY_PLUGIN_BASE_URL: gateway, SECRETARY_PLUGIN_CONFIG_FILE: configFile} = process.env;
  if (!pluginId || !secret || !gateway || !configFile) return;
  const common = {baseUrl: gateway, pluginId, secret};
  const client = new PluginClient({
    taskTransport: createSignedTransport({...common, resource: 'tasks'}),
    llmTransport: createLLMTransport(common),
    statusTransport: createSignedTransport({...common, resource: 'status'}),
    contextTransport: {
      get: createSignedTransport({...common, resource: 'contextGet'}),
      put: createSignedTransport({...common, resource: 'contextPut'}),
      delete: createSignedTransport({...common, resource: 'contextDelete'}),
    },
  });
  for (const [name, resource] of Object.entries({taskList: 'taskList', taskState: 'taskState',
    taskDelete: 'taskDelete', taskAnalysisResult: 'taskAnalysisResult', documentExtract: 'documentExtract'}))
    client[name] = createSignedTransport({...common, resource});
  for (;;) {
    let interval = 300;
    try {
      const config = await loadConfig(configFile);
      interval = Number(config.poll_interval_seconds || 300);
      log('GitLab sync started');
      const result = await syncGitLab(config, client, new GitLabAPI(config),
        async progress => client.reportStatus('BUSY',
          `GitLab: проект ${progress.index} из ${progress.total}`,
          {metrics: {projects_done: progress.done, projects_total: progress.total,
            assigned_issues: progress.issues, assigned_merge_requests: progress.mergeRequests}}));
      await client.reportStatus(result.analysisFailures ? 'DEGRADED' : 'OK',
        result.analysisFailures ? `${result.analysisFailures} анализов GitLab требуют повтора` : 'Назначения GitLab синхронизированы',
        {metrics: {assigned_issues: result.issues, assigned_merge_requests: result.mergeRequests}});
      log('GitLab sync completed', 'INFO', result);
    } catch (error) {
      log('GitLab sync failed', 'WARN', {error: String(error?.stack || error)});
      await client.reportStatus('DEGRADED', clip(String(error?.message || error), 2000)).catch(() => {});
    }
    for (let elapsed = 0; elapsed < interval; elapsed += 10) {
      await delay(Math.min(10, interval - elapsed) * 1000);
      try {
        const pending = await client.taskList({limit: 1, pending_only: true});
        if (pending.items?.length) break;
      } catch (error) {
        log('GitLab manual analysis check failed', 'WARN', {error: String(error)});
      }
    }
  }
}

if (process.env.SECRETARY_PLUGIN_ID) main().catch(error => {
  log('GitLab plugin exited', 'ERROR', {error: String(error?.stack || error)});
  process.exitCode = 1;
});
