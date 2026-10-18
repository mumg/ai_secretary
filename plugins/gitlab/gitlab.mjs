import { createHash } from 'node:crypto';
import tls from 'node:tls';

if (['darwin', 'win32'].includes(process.platform) &&
    typeof tls.getCACertificates === 'function' && typeof tls.setDefaultCACertificates === 'function') {
  tls.setDefaultCACertificates([...tls.getCACertificates('default'), ...tls.getCACertificates('system')]);
}

const MAX_RESPONSE = 16 << 20;
const MAX_UPLOAD = 256 << 10;
const diagnostic = value => (process.env.SECRETARY_PLUGIN_ID ? console.log : console.error)(JSON.stringify(value));
export const digest = value => createHash('sha256').update(typeof value === 'string' ? value : JSON.stringify(value)).digest('hex');

export function normalizeBaseURL(raw) {
  const url = new URL(raw);
  if (url.protocol !== 'https:' || !url.hostname || url.username || url.password || url.search || url.hash)
    throw new Error('Укажите полный HTTPS URL GitLab');
  url.pathname = url.pathname.replace(/\/+$/, '');
  return url;
}

export function selectionScopes(config, key) {
 let value;
 try {value=JSON.parse(config[key] || '[]');} catch {throw new Error('Некорректный выбор GitLab');}
 const mapping=Array.isArray(value) ? Object.fromEntries(value.map(id=>[String(id),'root'])) : value;
 if(!mapping || typeof mapping!=='object' || Object.keys(mapping).length>500 ||
  Object.entries(mapping).some(([id,scope])=>!/^\d+$/.test(id) || typeof scope!=='string' || scope!=='root' && !/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(scope))) throw new Error('Некорректный выбор GitLab');
 return mapping;
}
export const projectIDs = config => Object.keys(selectionScopes(config,'project_ids'));
export const groupIDs = config => Object.keys(selectionScopes(config,'group_ids'));

export async function resolveProjectScopes(config, api) {
 const direct=selectionScopes(config,'project_ids'), groups=selectionScopes(config,'group_ids');
 const resolved={...direct};
 for(const [group,scope] of Object.entries(groups)) {
  for(const project of await api.groupProjects(group)) {
   const id=String(project.id);if(!/^\d+$/.test(id)||Object.hasOwn(direct,id))continue;
   if(Object.hasOwn(resolved,id)&&resolved[id]!==scope)throw new Error('Группы GitLab задают разные проекты приложения для одного репозитория. Выберите проект для репозитория явно.');
   resolved[id]=scope;
  }
 }
 if(Object.keys(resolved).length>500)throw new Error('Выбрано более 500 проектов GitLab');
 return resolved;
}

export class GitLabAPI {
  constructor(config, fetchImpl = globalThis.fetch) {
    this.base = normalizeBaseURL(config.base_url);
    if (!config.api_token || typeof config.api_token !== 'string' || /[\r\n]/.test(config.api_token))
      throw new Error('Укажите PAT GitLab');
    this.token = config.api_token;
    this.fetch = fetchImpl;
    this.workItemsREST = null;
  }

  async get(path, params = {}, {signal, optional404 = false} = {}) {
    const prefix = this.base.pathname === '/' ? '' : this.base.pathname;
    const url = new URL(`${prefix}/api/v4${path}`, this.base.origin);
    for (const [key, value] of Object.entries(params)) if (value !== undefined && value !== null) url.searchParams.set(key, String(value));
    const started = Date.now();
    try {
      const response = await this.fetch(url, {headers: {'PRIVATE-TOKEN': this.token, Accept: 'application/json'},
        redirect: 'manual', signal: signal || AbortSignal.timeout(30000)});
      if (!response.ok) {
        const error = new Error(`GitLab HTTP ${response.status} ${path}`);
        error.status = response.status;
        throw error;
      }
      const length = Number(response.headers.get('content-length') || 0);
      if (length > MAX_RESPONSE) throw new Error(`GitLab response too large: ${path}`);
      const chunks = [];
      let size = 0;
      for await (const chunk of response.body) {
        size += chunk.length;
        if (size > MAX_RESPONSE) throw new Error(`GitLab response too large: ${path}`);
        chunks.push(chunk);
      }
      const data = Buffer.concat(chunks).toString('utf8');
      diagnostic({event: 'GitLab response', level: 'INFO', path, http_status: response.status,
        duration_ms: Date.now() - started});
      return {data: JSON.parse(data), next: response.headers.get('x-next-page') || ''};
    } catch (error) {
      diagnostic(error.status === 404 && optional404
        ? {event: 'GitLab optional endpoint unavailable', level: 'INFO', path,
          duration_ms: Date.now() - started}
        : {event: 'GitLab request failed', level: 'WARN', path,
          duration_ms: Date.now() - started, error: String(error?.stack || error)});
      throw error;
    }
  }

  async pages(path, params = {}, options = {}) {
    const values = [];
    for (let page = 1; page <= 100; page++) {
      const response = await this.get(path, {...params, per_page: params.per_page || 100, page}, options);
      if (!Array.isArray(response.data)) throw new Error(`GitLab returned invalid list: ${path}`);
      values.push(...response.data);
      if (values.length > 10000) throw new Error(`GitLab list exceeds limit: ${path}`);
      if (!response.next) return values;
    }
    throw new Error(`GitLab pagination exceeds limit: ${path}`);
  }

  async page(path, params = {}, page = 1, options = {}) {
    const response = await this.get(path, {...params, per_page: params.per_page || 100, page}, options);
    if (!Array.isArray(response.data)) throw new Error(`GitLab returned invalid list: ${path}`);
    const next = response.next ? Number(response.next) : null;
    if (next !== null && (!Number.isInteger(next) || next <= page || next > 200))
      throw new Error(`GitLab returned invalid next page: ${path}`);
    return {items: response.data, next};
  }

  async user(options) { return (await this.get('/user', {}, options)).data; }
  async projects(options) {
    return this.pages('/projects', {membership: true, simple: true, order_by: 'name', sort: 'asc'}, options);
  }
  async groups(options) {
    return this.pages('/groups', {all_available: false, order_by: 'name', sort: 'asc'}, options);
  }
  async groupProjects(group, options) {
    return this.pages(`/groups/${group}/projects`,
      {include_subgroups: true, with_shared: true, simple: true, order_by: 'name', sort: 'asc'}, options);
  }
  async assignedIssues(project, user, options) {
    return this.pages(`/projects/${project}/issues`, {assignee_id: user, state: 'all',
      updated_before: options?.before}, options);
  }
  async issuePage(project, user, page, {since, before, full = false} = {}) {
    return this.page(`/projects/${project}/issues`, {state: 'all',
      order_by: 'created_at', sort: 'asc',
      assignee_id: full ? user : undefined, updated_after: full ? undefined : since,
      updated_before: before}, page);
  }
  async mrPage(project, user, role, page, {since, before, full = false, openOnly = false} = {}) {
    return this.page(`/projects/${project}/merge_requests`, {state: openOnly ? 'opened' : 'all',
      order_by: 'created_at', sort: 'asc',
      [role === 'reviewer' ? 'reviewer_id' : 'assignee_id']: full ? user : undefined,
      updated_after: full ? undefined : since, updated_before: before}, page);
  }
  async assignedWorkItems(project, user, options) {
    if (this.workItemsREST !== false) try {
      const items = await this.pages(`/projects/${project}/-/work_items`,
        {assignee_id: user, state: 'all', updated_after: options?.since,
          updated_before: options?.before}, {...options, optional404: true});
      if (this.workItemsREST !== false) this.workItemsREST = true;
      return items.filter(item => String(item.type?.name || item.type ||
        item.work_item_type?.name || '').toUpperCase() !== 'ISSUE');
    } catch (error) {
      if (error.status === 404) {
        this.workItemsREST = false;
      } else throw error;
    }
    if (this.workItemsREST === false) {
        // GitLab 17.x exposes Task, Incident and Test Case through the Issues API.
        // The regular issues list can include these too; the caller deduplicates by IID.
        const result = [];
        for (const type of ['task', 'incident', 'test_case']) {
          const items = await this.pages(`/projects/${project}/issues`,
            {assignee_id: user, state: 'all', issue_type: type});
          result.push(...items.map(item => ({...item, legacy_issue_api: true,
            type: type.toUpperCase()})));
        }
        diagnostic({event: 'GitLab work items loaded through Issues API', level: 'INFO',
          types: 3, items: result.length});
      return result;
    }
    return [];
  }
  async assignedMRs(project, user, role, options) {
    return this.pages(`/projects/${project}/merge_requests`, {[role === 'reviewer' ? 'reviewer_id' : 'assignee_id']: user,
      state: 'all'}, options);
  }
  async notes(project, kind, iid, options) {
    return this.pages(`/projects/${project}/${kind}/${iid}/notes`, {sort: 'asc', order_by: 'created_at'}, options);
  }
  async workItemNotes(project, iid, options) {
    return this.pages(`/projects/${project}/-/work_items/${iid}/notes`,
      {sort: 'asc', order_by: 'created_at'}, options);
  }
  async workItemLinks(project, iid, options) {
    return this.pages(`/projects/${project}/-/work_items/${iid}/linked_items`, {}, options);
  }
  async workItemRelatedMRs(project, iid, options) {
    return this.pages(`/projects/${project}/-/work_items/${iid}/related_merge_requests`, {}, options);
  }
  async issueLinks(project, iid, options) {
    return this.pages(`/projects/${project}/issues/${iid}/links`, {}, options);
  }
  async relatedMRs(project, iid, options) {
    return this.pages(`/projects/${project}/issues/${iid}/related_merge_requests`, {}, options);
  }
  async mrDiffs(project, iid, options) {
    return this.pages(`/projects/${project}/merge_requests/${iid}/diffs`, {per_page: 20}, options);
  }
  async compare(project, from, to, options) {
    return (await this.get(`/projects/${project}/repository/compare`, {from, to, straight: true}, options)).data;
  }
  async approvals(project, iid, options) {
    return (await this.get(`/projects/${project}/merge_requests/${iid}/approvals`, {}, options)).data;
  }
  async pipelines(project, iid, options) {
    return this.pages(`/projects/${project}/merge_requests/${iid}/pipelines`, {}, options);
  }
  async downloadUpload(project, secret, filename, {signal} = {}) {
    const prefix = this.base.pathname === '/' ? '' : this.base.pathname;
    const path = `/projects/${project}/uploads/${secret}/${encodeURIComponent(filename)}`;
    const url = new URL(`${prefix}/api/v4${path}`, this.base.origin);
    const response = await this.fetch(url, {headers: {'PRIVATE-TOKEN': this.token},
      redirect: 'manual', signal: signal || AbortSignal.timeout(20000)});
    if (!response.ok) throw new Error(`GitLab HTTP ${response.status} ${path}`);
    const contentType = response.headers.get('content-type') || '';
    const maxBytes = 16 << 20;
    if (Number(response.headers.get('content-length') || 0) > maxBytes) return null;
    const chunks = [];
    let length = 0;
    for await (const chunk of response.body) {
      length += chunk.length;
      if (length > maxBytes) return null;
      chunks.push(chunk);
    }
    return {data: Buffer.concat(chunks), contentType};
  }
  async rawFile(project, path, ref, {signal} = {}) {
    const prefix = this.base.pathname === '/' ? '' : this.base.pathname;
    const encoded = encodeURIComponent(path);
    const url = new URL(`${prefix}/api/v4/projects/${project}/repository/files/${encoded}/raw`, this.base.origin);
    url.searchParams.set('ref', ref);
    const response = await this.fetch(url, {headers: {'PRIVATE-TOKEN': this.token},
      redirect: 'manual', signal: signal || AbortSignal.timeout(20000)});
    if (!response.ok) throw Object.assign(new Error(`GitLab HTTP ${response.status} raw file ${path}`), {status: response.status});
    if (Number(response.headers.get('content-length') || 0) > MAX_UPLOAD) return null;
    const chunks = [];
    let length = 0;
    for await (const chunk of response.body) {
      length += chunk.length;
      if (length > MAX_UPLOAD) return null;
      chunks.push(chunk);
    }
    const data = Buffer.concat(chunks);
    return data.includes(0) ? null : data.toString('utf8');
  }
}

export function assignmentDate(notes, username, createdAt, kind) {
  const handle = `@${String(username || '').toLowerCase()}`;
  const relevant = notes.filter(note => note.system && typeof note.body === 'string' &&
    note.body.toLowerCase().includes(handle) &&
    (kind === 'issue' ? /assign/i.test(note.body) : /assign|review/i.test(note.body)));
  const latest = relevant.at(-1);
  return latest?.created_at || createdAt;
}

export function mrActive(mr, userId, approved = false) {
  if (mr.state !== 'opened') return false;
  const assigned = (mr.assignees || (mr.assignee ? [mr.assignee] : [])).some(person => person.id === userId);
  const reviewer = (mr.reviewers || []).some(person => person.id === userId);
  return assigned || reviewer && !approved;
}

export function issueActive(issue, userId) {
  return issue.state === 'opened' && (issue.assignees || (issue.assignee ? [issue.assignee] : []))
    .some(person => person.id === userId);
}

export function externalID(project, kind, iid) { return `gitlab:${project}:${kind}:${iid}`; }
