import {GitLabAPI} from './gitlab.mjs';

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
    const groups = input.field === 'group_ids';
    const values = groups ? await api.groups() : await api.projects();
    process.stdout.write(JSON.stringify({items: values.map(item => ({id: String(item.id),
      name: groups ? item.full_name || item.full_path || item.name :
        item.name_with_namespace || item.path_with_namespace || item.name})).filter(item => /^\d+$/.test(item.id) && item.name)}));
  } catch (error) {
    process.stdout.write(JSON.stringify({error: String(error?.message || error)}));
  }
}

main();
