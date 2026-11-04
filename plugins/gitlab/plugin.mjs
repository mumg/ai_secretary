import {readFile} from 'node:fs/promises';
import tls from 'node:tls';
import {gzipSync, gunzipSync} from 'node:zlib';
import {requestReview} from './workflow.mjs';
import {PluginClient, createLLMTransport, createSignedTransport} from './sdk/index.mjs';
import {GitLabAPI, assignmentDate, digest, externalID, groupIDs, resolveProjectScopes, issueActive, mrActive, projectIDs} from './gitlab.mjs';
import {runToolWorker} from './sdk/tools.mjs';
import {repositoryHandlers} from './repository.mjs';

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
    {fingerprint, index: 0, summary: text(prior)};
  for (let index = progress.index; index < chunks.length; index++) {
    const answer = await client.analyze({
      system: 'Проанализируй назначенную задачу GitLab. Верни краткое резюме, план действий, недостающие требования и вопросы. Сохраняй только существенные выводы из предыдущих частей. Ответ — только итоговый Markdown на русском языке, до 3000 знаков. Не описывай ход рассуждений, не пересказывай инструкцию и переданный контекст.',
      input: `Часть ${index + 1} из ${chunks.length}. Предыдущие выводы:\n${progress.summary || 'нет'}\n\nНовый материал:\n${chunks[index]}\n\n/no_think`,
      subject: clip(title, 500), request_type: 'gitlab_issue_review',
    });
    progress = {fingerprint, index: index + 1, summary: text(answer)};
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

function noteCheckpoint(notes) {
  return {max_note_id: notes.reduce((max, note) => Math.max(max, Number(note.id) || 0), 0),
    note_hashes: Object.fromEntries(notes.slice(-400)
      .map(note => [String(note.id), digest(note.body || '')]))};
}

async function issueMaterial(api, client, project, issue, notes, kind = 'issue',
    {includeDescription = true, includeLinks = true} = {}) {
  let links = [], related = [];
  try { if (includeLinks) links = kind === 'work_item' && !issue.legacy_issue_api ? await api.workItemLinks(project, issue.iid) :
    await api.issueLinks(project, issue.iid); }
  catch (error) { log('GitLab issue links unavailable', 'WARN', {project, iid: issue.iid, error: String(error)}); }
  try { if (includeLinks) related = kind === 'work_item' && !issue.legacy_issue_api ? await api.workItemRelatedMRs(project, issue.iid) :
    await api.relatedMRs(project, issue.iid); }
  catch (error) { log('GitLab related MRs unavailable', 'WARN', {project, iid: issue.iid, error: String(error)}); }
  const uploads = markdownUploadURLs([includeDescription ? issue.description : '',
    ...notes.filter(note => !note.system).map(note => note.body)].join('\n'));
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
    `Задача: ${issue.title}`, `URL: ${issue.web_url}`,
    includeDescription ? `Описание:\n${issue.description || 'Нет описания'}` : 'Описание не изменилось.',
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
          comparison.diffs.length === 0 || comparison.diffs.some(file =>
            file.too_large || file.collapsed || typeof file.diff !== 'string' || !file.diff.trim()))
        throw new Error('Incomplete GitLab comparison');
      diffs = comparison.diffs;
      mode = `новые коммиты ${priorSha.slice(0, 12)} → ${mr.sha.slice(0, 12)}`;
    } catch (error) {
      log('GitLab incremental comparison unavailable; using full diff', 'WARN',
        {project, iid: mr.iid, error: String(error)});
    }
  }
  if (!diffs) diffs = await api.mrDiffs(project, mr.iid);
  const unchecked = diffs.filter(file => file.too_large || file.collapsed ||
    typeof file.diff !== 'string' || !file.diff.trim())
    .map(file => file.new_path || file.old_path || '(имя файла недоступно)');
  if (!diffs.length) unchecked.push('(список файлов пуст)');
  const notes = await api.notes(project, 'merge_requests', mr.iid);
  let pipelines = [];
  try { pipelines = await api.pipelines(project, mr.iid); }
  catch (error) { log('GitLab MR pipelines unavailable', 'WARN', {project, iid: mr.iid, error: String(error)}); }
  const pipeline = pipelines.find(item => item.sha === mr.sha) ||
    (mr.head_pipeline?.sha === mr.sha ? mr.head_pipeline : null);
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
  return {unchecked, content: [
    `MR: ${mr.title}`, `URL: ${mr.web_url}`, `Описание:\n${mr.description || 'Нет описания'}`,
    `Режим: ${mode}`, `CI текущей ревизии ${mr.sha}: ${pipeline?.status || 'неизвестно (нет результата для проверяемого SHA)'}`,
    `Обсуждения:\n${notes.filter(note => !note.system).map(note => `${note.author?.username || ''}: ${note.body}`).join('\n\n') || 'Нет'}`,
    `Изменённые файлы:\n${diffs.map(file => `${file.old_path || ''} → ${file.new_path || ''}\n${file.diff || ''}`).join('\n\n')}`,
    `Текущий контекст файлов:\n${files.join('\n\n') || 'Недоступен'}`,
  ].join('\n\n')};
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
  const body = `**Источник GitLab:** ${url}\n\n**${kind === 'issue' ? 'Анализ задачи' : 'Ревью merge request'}**\n\n${summary}`;
  if (body.length <= 19500) return body;
  const limitation = '\n\n**Анализ неполный:** ответ превышает лимит отображения карточки; часть текста не показана.';
  return body.slice(0, 19500 - limitation.length) + limitation;
}

async function upsert(client, item, summary) {
  return client.taskBatch({mode: 'assigned_delta', tasks: [{external_id: item.id, title: clip(item.title, 500),
    description: taskBody(item.kind, item.title, summary, item.url), status: 'NEW', priority: 'NORMAL',
    source_url: item.url, occurred_at: item.created_at, source_updated_at: item.updated_at,
    ...(item.kind === 'mr' ? {defer_task: true, object_type: 'merge_request', ...(item.workflow_input ? {workflow_input:item.workflow_input, revision:item.workflow_input.revision} : {})} : {})}]});
}

async function processIssue(api, client, project, issue, user, existing, manual, depthStart, kind = 'issue') {
  if (!issueActive(issue, user.id)) return null;
  const id = externalID(project, kind, issue.iid);
  const installed = existing.has(id);
  let state = installed ? (await client.taskState({external_id: id})).value || {} : {};
  const notes = kind === 'work_item' && !issue.legacy_issue_api ? await api.workItemNotes(project, issue.iid) :
    await api.notes(project, 'issues', issue.iid);
  if (!installed && Date.parse(assignmentDate(notes, user.username, issue.created_at, 'issue')) < depthStart) return null;
  const descriptionHash = digest(issue.description || '');
  const comments = notes.filter(note => !note.system);
  const previousNotes = state.note_hashes || {};
  const changedNotes = comments.filter(note => !state.note_hashes ||
    Number(note.id) > Number(state.max_note_id || 0) ||
    previousNotes[String(note.id)] && previousNotes[String(note.id)] !== digest(note.body || ''));
  const descriptionChanged = !installed || state.description_hash !== descriptionHash;
  const fingerprint = digest({description: issue.description || '',
    comments: comments.map(note => [note.id, note.body])});
  if (state.fingerprint === fingerprint && !state.note_hashes) {
    state.description_hash = descriptionHash;
    Object.assign(state, noteCheckpoint(comments));
  }
  if (!installed) {
    await upsert(client, {id, kind: 'issue', title: issue.title, url: issue.web_url,
      created_at: issue.created_at, updated_at: issue.updated_at}, 'Анализ ожидается.');
    existing.set(id, {external_id: id});
  }
  if (state.fingerprint === fingerprint) {
    if (existing.get(id)?.assignment_active === false || state.title !== issue.title ||
        state.url !== issue.web_url)
      await upsert(client, {id, kind: 'issue', title: issue.title, url: issue.web_url,
        created_at: issue.created_at, updated_at: issue.updated_at}, state.analysis || 'Анализ ожидается.');
    state.last_seen_update = issue.updated_at;
    state.title = issue.title;
    state.url = issue.web_url;
    await client.taskState({external_id: id, value: state});
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'no_changes'});
    return id;
  }
  const content = await issueMaterial(api, client, project, issue,
    installed ? changedNotes : notes, kind,
    {includeDescription: descriptionChanged, includeLinks: !installed});
  let summary;
  try {
    summary = await analyzeWithCheckpoint(client, id, 'issue', issue.title, content,
      state.analysis || '', state);
  } catch (error) {
    log('GitLab issue analysis failed', 'WARN', {external_id: id, error: String(error?.stack || error)});
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'failed'}).catch(() => {});
    throw new AnalysisError(String(error?.message || error));
  }
  state = {...state, fingerprint, analysis: summary, last_seen_update: issue.updated_at,
    description_hash: descriptionHash, title: issue.title, url: issue.web_url,
    ...noteCheckpoint(comments),
    progress: null};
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
    if (existing.get(id)?.assignment_active === false || state.title !== mr.title ||
        state.url !== mr.web_url)
      await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
        created_at: mr.created_at, updated_at: mr.updated_at}, state.analysis || 'Анализ ожидается.');
    if (state.title !== mr.title || state.url !== mr.web_url) {
      state.title = mr.title;
      state.url = mr.web_url;
      await client.taskState({external_id: id, value: state});
    }
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'no_changes'});
    return id;
  }
  if (!installed) {
    const notes = await api.notes(project, 'merge_requests', mr.iid);
    if (Date.parse(assignmentDate(notes, user.username, mr.created_at, 'mr')) < depthStart) return null;
    existing.set(id, {external_id: id});
  }
  const material = await mrMaterial(api, project, mr, state.sha);
  // Creating the typed MR object emits its processing event on the server.
  await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
    created_at: mr.created_at, updated_at: mr.updated_at,
    workflow_input:{title:mr.title,content:material.content,complete:material.unchecked.length===0,
      previous_review:state.analysis||'',repository:String(project),revision:mr.sha}}, 'Анализ ожидается.');
  if (material.unchecked.length) {
    const visible = material.unchecked.slice(0, 100);
    const warning = `Ревью ожидает полного diff. Не проверены файлы:\n${visible.map(path => `- ${path}`).join('\n')}` +
      (material.unchecked.length > visible.length ? `\n- Ещё ${material.unchecked.length - visible.length} файлов` : '');
    await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
      created_at: mr.created_at, updated_at: mr.updated_at},
      `${warning}${state.analysis ? `\n\nПредыдущий анализ:\n${state.analysis}` : ''}`);
    state.incomplete_diff = visible;
    state.incomplete_diff_count = material.unchecked.length;
    await client.taskState({external_id: id, value: state});
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'failed'});
    log('GitLab MR diff incomplete', 'WARN', {external_id: id, unchecked: visible,
      unchecked_count: material.unchecked.length});
    throw new AnalysisError('GitLab MR diff incomplete');
  }
  let summary;
  try {
    summary = await requestReview(client, api, {externalId:id,project,mr,material,previous:state.analysis || '',manual});
  } catch (error) {
    log('GitLab MR analysis failed', 'WARN', {external_id: id, error: String(error?.stack || error)});
    await upsert(client, {id, kind:'mr', title:mr.title, url:mr.web_url,
      created_at:mr.created_at, updated_at:mr.updated_at},
      `Ревью не завершено: ошибка обработки текущей ревизии. Повторите анализ вручную.${state.analysis ? `\n\nПредыдущий подтверждённый анализ:\n${state.analysis}` : ''}`);
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'failed'}).catch(() => {});
    throw new AnalysisError(String(error?.message || error));
  }
  if (summary === null) {
    if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'no_changes'});
    return id;
  }
  state = {...state, sha: mr.sha, analysis: summary, progress: null,
    incomplete_diff: null, incomplete_diff_count: 0, title: mr.title, url: mr.web_url};
  await upsert(client, {id, kind: 'mr', title: mr.title, url: mr.web_url,
    created_at: mr.created_at, updated_at: mr.updated_at}, summary);
  await client.taskState({external_id: id, value: state});
  if (manual) await client.taskAnalysisResult({external_id: id, requested_at: manual, result: 'analyzed'});
  return id;
}

function issueKind(issue) {
  return ['task', 'incident', 'test_case', 'requirement'].includes(
    String(issue.issue_type || issue.type?.name || issue.type || issue.work_item_type?.name || '').toLowerCase())
    ? 'work_item' : 'issue';
}

async function closeChanged(client, id, item, existing) {
  if (!existing.has(id) || existing.get(id)?.assignment_active === false) return;
  await client.taskBatch({mode: 'assigned_delta', tasks: [{external_id: id,
    title: clip(item.title, 500), status: 'COMPLETED',
    source_updated_at: item.updated_at || new Date().toISOString()}]});
  existing.set(id, {...existing.get(id), assignment_active: false});
}

function activeAssignmentCounts(existing) {
  let issues = 0, mergeRequests = 0;
  for (const [id, task] of existing) {
    if (task.assignment_active === false) continue;
    if (/^gitlab:\d+:mr:\d+$/.test(id)) mergeRequests++;
    else if (/^gitlab:\d+:(issue|work_item):\d+$/.test(id)) issues++;
  }
  return {issues, mergeRequests};
}

async function incrementalSync(api, client, projects, user, existing, previous, depthStart, onProgress) {
  const resume = previous.in_progress?.mode === 'incremental' ? previous.in_progress : null;
  const cutoff = resume?.cutoff || new Date().toISOString();
  const since = resume?.since || new Date(Date.parse(previous.last_sync) - 120000).toISOString();
  let {issues, mergeRequests} = activeAssignmentCounts(existing);
  const processed = new Set();
  // GitLab note edits need not update the parent Issue timestamp. Probe a
  // bounded rotating set without rescanning or reanalyzing unchanged material.
  const candidates = [...existing.keys()].filter(id => existing.get(id).assignment_active !== false &&
    (/^gitlab:\d+:issue:\d+$/.test(id) || previous.work_items_rest !== true && /^gitlab:\d+:work_item:\d+$/.test(id))).sort();
  let probes = candidates.filter(id => id > (previous.note_probe_after || '')).slice(0, 20);
  if (!probes.length) probes = candidates.slice(0, 20);
  const probeIDs = new Set(probes);
  const saveProgress = async (nextIndex, phase, page, offset) =>
    client.setContext('gitlab_sync', {...previous, projects,
      in_progress: {mode: 'incremental', cutoff, since, next_index: nextIndex,
        phase, page, offset}});
  let analysisFailures = 0;
  const processChanged = async (project, item, mr = false, fromIssuesAPI = false) => {
    const kind = mr ? 'mr' : issueKind(item);
    if (kind === 'work_item' && fromIssuesAPI) item.legacy_issue_api = true;
    const id = externalID(project, kind, item.iid);
    if (processed.has(id)) return;
    processed.add(id);
    try {
      if (mr) {
        const accepted = await processMR(api, client, project, item, user, existing,
          existing.get(id)?.manual_requested_at, depthStart);
        if (accepted) existing.set(id, {...existing.get(id), external_id: id, assignment_active: true});
        else await closeChanged(client, id, item, existing);
      } else {
        const accepted = await processIssue(api, client, project, item, user, existing,
          existing.get(id)?.manual_requested_at, depthStart, kind);
        if (accepted) existing.set(id, {...existing.get(id), external_id: id, assignment_active: true});
        else await closeChanged(client, id, item, existing);
      }
    } catch (error) {
      if (!(error instanceof AnalysisError)) throw error;
      analysisFailures++;
      existing.set(id, {...existing.get(id), external_id:id, assignment_active:true});
    }
    ({issues, mergeRequests} = activeAssignmentCounts(existing));
  };
  for (let index = resume?.next_index || 0; index < projects.length; index++) {
    const project = projects[index];
    await onProgress({project, index: index + 1, done: index, total: projects.length, issues, mergeRequests});
    const startPhase = index === resume?.next_index ? resume.phase || 0 : 0;
    // Approvals can change without updating the MR timestamp. Recheck open
    // reviewer assignments separately from the incremental change feed.
    for (let phase = startPhase; phase < 4; phase++) {
      if (phase === 2 && previous.work_items_rest !== true) {
        await saveProgress(index, phase + 1, 1, 0);
        continue;
      }
      for (let page = phase === startPhase && index === resume?.next_index ? resume.page || 1 : 1;
        page <= 100;) {
        if (phase === 2) {
          const items = await api.assignedWorkItems(project, user.id, {since, before: cutoff});
          const offset = phase === startPhase && index === resume?.next_index ? resume.offset || 0 : 0;
          for (let position = offset; position < items.length; position++) {
            await processChanged(project, items[position]);
            await saveProgress(index, phase, 1, position + 1);
          }
          break;
        }
        const type = phase === 0 ? 'issue' : 'mr';
        const result = type === 'issue' ? await api.issuePage(project, user.id, page, {since, before: cutoff}) :
          await api.mrPage(project, user.id, phase === 3 ? 'reviewer' : 'assignee', page,
            phase === 3 ? {full: true, openOnly: true} : {since, before: cutoff});
        const offset = phase === startPhase && page === resume?.page && index === resume?.next_index ?
          resume.offset || 0 : 0;
        if (offset > result.items.length) throw new Error('GitLab incremental checkpoint offset exceeds page length');
        for (let position = offset; position < result.items.length; position++) {
          await processChanged(project, result.items[position], type === 'mr', type === 'issue');
          await saveProgress(index, phase, page, position + 1);
        }
        if (!result.next) break;
        page = result.next;
        await saveProgress(index, phase, page, 0);
      }
      await saveProgress(index, phase + 1, 1, 0);
    }
    // A manual request can target an object that has not changed since the checkpoint.
    for (const [id, task] of existing) {
      if ((!task.manual_requested_at && !probeIDs.has(id)) || processed.has(id) || !id.startsWith(`gitlab:${project}:`)) continue;
      const parts = /^gitlab:\d+:(issue|work_item|mr):(\d+)$/.exec(id);
      if (!parts) continue;
      const path = parts[1] === 'mr' ? `merge_requests/${parts[2]}` : `issues/${parts[2]}`;
      try {
        const item = (await api.get(`/projects/${project}/${path}`)).data;
        if (parts[1] === 'work_item') item.legacy_issue_api = true;
        await processChanged(project, item, parts[1] === 'mr', parts[1] === 'work_item');
      } catch (error) {
        if (error.status !== 404) throw error;
        await closeChanged(client, id, {title: id}, existing);
      }
    }
    await saveProgress(index + 1, 0, 1, 0);
    ({issues, mergeRequests} = activeAssignmentCounts(existing));
    await onProgress({project, index: index + 1, done: index + 1, total: projects.length, issues, mergeRequests});
  }
  await client.setContext('gitlab_sync', {...previous, projects, in_progress: undefined,
    last_sync: cutoff, note_probe_after: probes.at(-1) || ''});
  return {issues, mergeRequests, analysisFailures};
}

export async function syncGitLab(config, client, api = new GitLabAPI(config), onProgress = async () => {}) {
  const groups = groupIDs(config);
  const selectedProjects = projectIDs(config);
  if (!groups.length && !selectedProjects.length) throw new Error('Выберите проекты или группы GitLab');
  const projectScopes=await resolveProjectScopes(config,api);
  const projects=Object.keys(projectScopes);
  // Legacy arrays keep their source-level scope until the user saves mappings.
  if ([config.project_ids,config.group_ids].some(value=>value?.trim().startsWith('{')))
    await client.setContext('gitlab_project_scopes',projectScopes);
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
  if (previous.last_sync && previous.last_full_sync &&
      (!previous.in_progress || previous.in_progress.mode === 'incremental') && !previous.retry_full &&
      JSON.stringify(previous.projects) === JSON.stringify(projects) &&
      (previous.in_progress?.mode === 'incremental' ||
        Date.now() - Date.parse(previous.last_full_sync) < 6 * 3600000) &&
      typeof api.issuePage === 'function' && typeof api.mrPage === 'function') {
    return incrementalSync(api, client, projects, user, existing, previous, depthStart, onProgress);
  }
  const checkpoint = JSON.stringify(previous.projects) === JSON.stringify(projects) ? previous.in_progress : null;
  let resumeAt = Number.isInteger(checkpoint?.next_index) && checkpoint.next_index >= 0 &&
    checkpoint.next_index <= projects.length && Number.isInteger(checkpoint.chunks) &&
    checkpoint.chunks >= 0 && checkpoint.chunks <= 40 ? checkpoint.next_index : 0;
  let resumePhase = resumeAt === checkpoint?.next_index ? Number(checkpoint?.phase || 0) : 0;
  let resumePage = resumeAt === checkpoint?.next_index ? Number(checkpoint?.page || 1) : 1;
  let resumeOffset = resumeAt === checkpoint?.next_index ? Number(checkpoint?.offset || 0) : 0;
  const active = [];
  if (checkpoint && resumeAt === checkpoint.next_index) {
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
      resumePhase = 0;
      resumePage = 1;
      resumeOffset = 0;
      active.length = 0;
    }
  }
  let issues = checkpoint && resumeAt === checkpoint.next_index ? Number(checkpoint.issues || 0) : 0;
  let mergeRequests = checkpoint && resumeAt === checkpoint.next_index ? Number(checkpoint.merge_requests || 0) : 0;
  let analysisFailures = checkpoint && resumeAt === checkpoint.next_index ? Number(checkpoint.analysis_failures || 0) : 0;
  const activeSet = new Set(active);
  const saveProgress = async (nextIndex, phase, page, offset) => {
    const chunks = Math.ceil(active.length / 500);
    if (chunks) {
      const chunk = chunks - 1;
      await client.setContext(`gitlab_active_${chunk}`, active.slice(chunk * 500, (chunk + 1) * 500));
    }
    await client.setContext('gitlab_sync', {projects, in_progress: {
      next_index: nextIndex, phase, page, offset, chunks,
      issues, merge_requests: mergeRequests, analysis_failures: analysisFailures},
      last_sync: previous.last_sync || null, last_full_sync: previous.last_full_sync || null});
  };
  const remember = (id, kind) => {
    if (!id || activeSet.has(id)) return;
    activeSet.add(id);
    active.push(id);
    if (kind === 'mr') mergeRequests++;
    else issues++;
  };
  for (let index = resumeAt; index < projects.length; index++) {
    const project = projects[index];
    log('GitLab project sync started', 'INFO', {project});
    await onProgress({project, index: index + 1, done: index, total: projects.length, issues, mergeRequests});
    const startPhase = index === resumeAt ? resumePhase : 0;
    for (let phase = startPhase; phase < 4; phase++) {
      let page = phase === startPhase && index === resumeAt ? resumePage : 1;
      for (;;) {
        const response = phase === 0 ?
          (typeof api.issuePage === 'function' ? await api.issuePage(project, user.id, page, {full: true}) :
            {items: await api.assignedIssues(project, user.id), next: null}) :
          phase === 1 ? {items: typeof api.assignedWorkItems === 'function' ?
            await api.assignedWorkItems(project, user.id) : [], next: null} :
          (typeof api.mrPage === 'function' ? await api.mrPage(project, user.id,
            phase === 2 ? 'assignee' : 'reviewer', page, {full: true}) :
            {items: await api.assignedMRs(project, user.id,
              phase === 2 ? 'assignee' : 'reviewer'), next: null});
        const offset = phase === startPhase && page === resumePage && index === resumeAt ? resumeOffset : 0;
        if (offset > response.items.length) throw new Error('GitLab checkpoint offset exceeds page length');
        for (let position = offset; position < response.items.length; position++) {
          const item = response.items[position];
          const kind = phase >= 2 ? 'mr' : issueKind(item);
          if (phase === 0 && kind === 'work_item') item.legacy_issue_api = true;
          const id = externalID(project, kind, item.iid);
          if (!activeSet.has(id)) try {
            const accepted = kind === 'mr' ?
              await processMR(api, client, project, item, user, existing,
                existing.get(id)?.manual_requested_at, depthStart) :
              await processIssue(api, client, project, item, user, existing,
                existing.get(id)?.manual_requested_at, depthStart, kind);
            remember(accepted, kind);
          } catch (error) {
            if (error instanceof AnalysisError) {analysisFailures++; remember(id, kind);}
            else throw error;
          }
          if (active.length > 20000) throw new Error('Too many active GitLab assignments');
          await saveProgress(index, phase, page, position + 1);
        }
        if (!response.next) break;
        page = response.next;
        await saveProgress(index, phase, page, 0);
      }
      await saveProgress(index, phase + 1, 1, 0);
    }
    await saveProgress(index + 1, 0, 1, 0);
    log('GitLab project sync completed', 'INFO', {project});
    await onProgress({project, index: index + 1, done: index + 1, total: projects.length, issues, mergeRequests});
  }
  await client.taskBatch({mode: 'assigned_snapshot', tasks: [], close_missing: true, active_external_ids: active});
  const completedAt = new Date().toISOString();
  await client.setContext('gitlab_sync', {projects, work_items_rest: api.workItemsREST === true,
    last_sync: analysisFailures ? previous.last_sync || null : completedAt,
    last_full_sync: completedAt, retry_full: analysisFailures > 0});
  return {issues, mergeRequests, analysisFailures};
}

export async function loadConfig(path) {
  const config = JSON.parse(await readFile(path, 'utf8'));
  new GitLabAPI(config);
  if (!projectIDs(config).length && !groupIDs(config).length)
    throw new Error('Выберите проекты или группы GitLab');
  const interval = Number(config.poll_interval_seconds || 300);
  if (!Number.isInteger(interval) || interval < 30 || interval > 86400)
    throw new Error('Интервал опроса: от 30 до 86400 секунд');
  return config;
}

export function createGitLabClient(common, signedTransport = createSignedTransport,
    llmTransport = createLLMTransport) {
  const client = new PluginClient({
    taskTransport: signedTransport({...common, resource: 'tasks'}),
    llmTransport: llmTransport(common),
    statusTransport: signedTransport({...common, resource: 'status'}),
    contextTransport: {
      get: signedTransport({...common, resource: 'contextGet'}),
      put: signedTransport({...common, resource: 'contextPut'}),
      delete: signedTransport({...common, resource: 'contextDelete'}),
    },
  });
  for (const [name, resource] of Object.entries({taskBatch: 'tasks', taskList: 'taskList', taskState: 'taskState',
    taskDelete: 'taskDelete', taskAnalysisResult: 'taskAnalysisResult', documentExtract: 'documentExtract',
    workflowSubmit:'workflowSubmit',workflowPoll:'workflowPoll',workflowDataComplete:'workflowDataComplete'}))
    client[name] = signedTransport({...common, resource});
  // The core stores opaque per-task objects with a 64 KiB wire budget.
  // Preserve full answers (including Unicode) while keeping legacy states readable.
  const taskState = client.taskState;
  client.taskState = async payload => {
    let wire = payload;
    if (payload.value !== undefined) {
      const json = Buffer.from(JSON.stringify(payload.value));
      if (json.length > 4 << 20) throw new Error('GitLab task state exceeds the recovery budget');
      if (json.length > 64 << 10) {
        const value = {_state_encoding:'gzip-base64-v1', data:gzipSync(json).toString('base64')};
        if (Buffer.byteLength(JSON.stringify(value)) > 64 << 10)
          throw new Error('GitLab task state cannot fit the transport budget');
        wire = {...payload, value};
      }
    }
    const reply = await taskState(wire);
    if (reply.value?._state_encoding === 'gzip-base64-v1') {
      const value = JSON.parse(gunzipSync(Buffer.from(reply.value.data, 'base64'), {maxOutputLength:4 << 20}));
      if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('Invalid GitLab task state');
      return {...reply, value};
    }
    return reply;
  };
  return client;
}

// Keep synchronization liveness distinct from successful completion. Stop and
// drain the heartbeat before the caller publishes the final OK/DEGRADED status.
export async function withSyncHeartbeat(client, run, intervalMs = 30000) {
  let progress = {message:'Синхронизация GitLab', metrics:{}};
  let pending = Promise.resolve();
  const pulse = () => {
    pending = pending.then(() => client.reportStatus('BUSY', progress.message, {metrics:progress.metrics})).catch(() => {});
    return pending;
  };
  await pulse();
  const timer = setInterval(pulse, intervalMs);
  try {
    return await run(async value => {
      progress = {message:`GitLab: проект ${value.index} из ${value.total}`, metrics:{projects_done:value.done,
        projects_total:value.total,assigned_issues:value.issues,assigned_merge_requests:value.mergeRequests}};
      await pulse();
    });
  } finally { clearInterval(timer); await pending; }
}

// A failed review is a result of processing an MR, not a failed GitLab connection.
export function reportSyncResult(client, result) {
  return client.reportStatus('OK', 'Назначения GitLab синхронизированы',
    {metrics:{assigned_issues:result.issues,assigned_merge_requests:result.mergeRequests}});
}

async function main() {
  const {SECRETARY_PLUGIN_ID: pluginId, SECRETARY_PLUGIN_SECRET: secret,
    SECRETARY_PLUGIN_BASE_URL: gateway, SECRETARY_PLUGIN_CONFIG_FILE: configFile} = process.env;
  if (!pluginId || !secret || !gateway || !configFile) return;
  const common = {baseUrl: gateway, pluginId, secret};
  const client = createGitLabClient(common);
  void runToolWorker({transport: common, handlers: repositoryHandlers(() => loadConfig(configFile)),
    onError: error => log('GitLab repository tool failed', 'WARN', {error_type: error.name})});
  for (;;) {
    let interval = 300;
    try {
      const config = await loadConfig(configFile);
      interval = Number(config.poll_interval_seconds || 300);
      log('GitLab sync started');
      const result = await withSyncHeartbeat(client, report =>
        syncGitLab(config, client, new GitLabAPI(config), report));
      await reportSyncResult(client, result);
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
