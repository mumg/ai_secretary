import {fileURLToPath} from 'node:url';
import {createHash} from 'node:crypto';
import {GitLabAPI} from './gitlab.mjs';

const safePath = value => typeof value === 'string' && value.length <= 1024 && !value.startsWith('/') && !value.includes('\\') && !value.includes('\0') && !value.split('/').some(part => part === '..' || part === '.');

function repositoryAddress(api, args) {
  const url = new URL(args.repository);
  const basePath = api.base.pathname.replace(/\/$/, '');
  if (url.origin !== api.base.origin || url.username || url.password || url.search || url.hash ||
      basePath && !url.pathname.startsWith(basePath + '/')) throw Error('Репозиторий не обслуживается этим подключением');
  let project = url.pathname.slice(basePath.length).replace(/^\/+|\/+$/g, '').replace(/\.git$/, '');
  let revision = args.revision || 'HEAD', root = '';
  const at = project.indexOf('/-/tree/');
  if (at >= 0) {
    const rest = project.slice(at + 8).split('/');project = project.slice(0, at);
    revision = args.revision || decodeURIComponent(rest.shift());root = rest.map(decodeURIComponent).join('/');
  }
  if (project.split('/').length < 2 || project.includes('/-/') || !safePath(root)) throw Error('Укажите URL проекта или папки репозитория');
  return {project: encodeURIComponent(decodeURIComponent(project)), revision, root};
}

export function repositoryHandlers(config, fetchImpl = globalThis.fetch) {
  const wrap = operation => async (args, execution = {}) => {
    try {
      const settings = typeof config === 'function' ? await config() : config;
      const api = new GitLabAPI(settings, fetchImpl);
      const address = repositoryAddress(api, args);
      const revision = /^[a-f0-9]{40,64}$/i.test(address.revision) ? address.revision :
        (await api.get(`/projects/${address.project}/repository/commits/${encodeURIComponent(address.revision)}`, {}, {signal: execution.signal})).data.id;
      if (!/^[a-f0-9]{40,64}$/i.test(revision || '')) throw Error('Не удалось зафиксировать ревизию репозитория');
      if (operation === 'list') {
        const path = args.path ?? address.root;
        if (!safePath(path) || address.root && path !== address.root && !path.startsWith(address.root + '/')) throw Error('Путь вне выбранной папки репозитория');
        const page = args.cursor || '1';if (!/^[1-9]\d{0,3}$/.test(page)) throw Error('Некорректный курсор репозитория');
        const result = await api.get(`/projects/${address.project}/repository/tree`, {ref: revision, path, recursive: args.recursive ?? true, per_page: 100, page}, {signal: execution.signal});
        if (!Array.isArray(result.data) || result.data.length > 100 || result.next && !/^[1-9]\d{0,3}$/.test(result.next)) throw Error('Некорректное дерево репозитория');
        return {repository: args.repository, revision, entries: result.data.map(item => {
          if (!safePath(item.path) || !['tree', 'blob', 'commit'].includes(item.type)) throw Error('Некорректный путь репозитория');
          return {path: item.path, kind: item.type === 'tree' ? 'directory' : item.mode === '120000' ? 'symlink' : item.type === 'commit' ? 'submodule' : 'file', executable: item.mode === '100755'};
        }), next_cursor: result.next || null};
      }
      if (!safePath(args.path) || !args.path || address.root && !args.path.startsWith(address.root + '/')) throw Error('Некорректный путь файла репозитория');
      const prefix = api.base.pathname === '/' ? '' : api.base.pathname;
      const url = new URL(`${prefix}/api/v4/projects/${address.project}/repository/files/${encodeURIComponent(args.path)}/raw`, api.base.origin);
      url.searchParams.set('ref', revision);
      const response = await api.fetch(url, {headers: {'PRIVATE-TOKEN': api.token}, redirect: 'manual', signal: execution.signal || AbortSignal.timeout(30000)});
      if (!response.ok) throw Error(`GitLab HTTP ${response.status}: файл репозитория недоступен`);
      if (Number(response.headers.get('content-length') || 0) > 16 << 20) throw Error('Файл превышает 16 МиБ');
      const chunks = [];let size = 0;
      for await (const chunk of response.body) {size += chunk.length;if (size > 16 << 20) throw Error('Файл превышает 16 МиБ');chunks.push(chunk);}
      const bytes = Buffer.concat(chunks), encoding = args.encoding || 'utf8', offset = args.offset ?? 0, limit = args.limit ?? 16000;
      if (!Number.isInteger(offset) || offset < 0 || !Number.isInteger(limit) || limit < 1 || limit > 2 << 20 || !['utf8', 'base64'].includes(encoding)) throw Error('Некорректные параметры чтения');
      let content, total, end;
      if (encoding === 'base64') {total = bytes.length;end = Math.min(offset + limit, total);content = bytes.subarray(offset, end).toString('base64');}
      else {const text = [...new TextDecoder('utf-8', {fatal: true}).decode(bytes)];total = text.length;end = Math.min(offset + limit, total);content = text.slice(offset, end).join('');}
      if (offset > total) throw Error('Смещение выходит за пределы файла');
      return {repository: args.repository, revision, path: args.path, encoding, offset, total, next_offset: end < total ? end : null,
        content, sha256: createHash('sha256').update(bytes).digest('hex')};
    } catch (error) {error.outcomeUnknown = false;throw error;}
  };
  return {repository_tree: wrap('list'), repository_read_file: wrap('read_file')};
}

async function main() {
  try {
    let text = '';for await (const chunk of process.stdin) {text += chunk;if (text.length > 1 << 20) throw Error('Request too large');}
    const input = JSON.parse(text), handler = repositoryHandlers(input.settings)[input.tool];
    if (input.action !== 'repository_tool' || !handler) throw Error('Unknown repository operation');
    process.stdout.write(JSON.stringify(await handler(input.arguments)));
  } catch {process.stdout.write(JSON.stringify({error: 'Не удалось прочитать репозиторий через подключение GitLab; проверьте URL, PAT, права и прокси'}));}
}
if (process.argv[1] === fileURLToPath(import.meta.url)) void main();
