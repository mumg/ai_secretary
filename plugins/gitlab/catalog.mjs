import {GitLabAPI} from './gitlab.mjs';
import tls from 'node:tls';

if (['darwin', 'win32'].includes(process.platform) &&
    typeof tls.getCACertificates === 'function' && typeof tls.setDefaultCACertificates === 'function') {
  tls.setDefaultCACertificates([...tls.getCACertificates('default'), ...tls.getCACertificates('system')]);
}

async function main() {
  let input;
  try { input = JSON.parse(await new Promise((resolve, reject) => {
    let body = '';
    process.stdin.setEncoding('utf8');
    process.stdin.on('data', chunk => { body += chunk; if (body.length > 1 << 20) reject(new Error('Request too large')); });
    process.stdin.on('end', () => resolve(body));
    process.stdin.on('error', reject);
  })); } catch { process.stdout.write(JSON.stringify({error: 'Некорректный запрос каталога'})); return; }
  try {
    const api = new GitLabAPI(input.settings || {});
    const user = await api.user();
    if (!user?.id) throw new Error('Не удалось определить пользователя GitLab');
    const projects = await api.projects();
    process.stdout.write(JSON.stringify({items: projects.map(project => ({id: String(project.id),
      name: project.path_with_namespace || project.name_with_namespace || project.name})).filter(item => /^\d+$/.test(item.id) && item.name)}));
  } catch (error) {
    process.stdout.write(JSON.stringify({error: String(error?.message || error)}));
  }
}

main();
