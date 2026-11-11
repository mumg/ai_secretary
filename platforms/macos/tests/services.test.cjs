const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');
const { Services, plist, compareVersions, validateConnection } = require('../services.cjs');
const connection = { apiPort: 18000, parserPort: 18080, databasePort: 15432, httpsPort: 18443, httpPort: 18081, embeddingPort: 18090, publicHost: '' };

test('launchd runs independent jobs with private secret files, loopback ports and escaped paths', { skip: process.platform === 'win32' }, () => {
  const s = new Services({ payload: '/tmp/payload', data: '/tmp/AI Secretary & тест' });
  s.runtime = '/tmp/runtime & version';
  for (const name of ['database', 'embedding', 'parser', 'api', 'worker', 'proxy']) {
    const job = s.definition(name, connection);
    assert.equal(job.KeepAlive, true);
    assert.equal(job.RunAtLoad, true);
    assert.equal(job.Umask, 63);
    if (name === 'database') {
      assert.equal(job.ProgramArguments[0], '/bin/sh');
      assert.equal(job.ProgramArguments[1], path.join(s.runtime, 'postgres-launch.sh'));
      assert.equal(job.ProgramArguments[2], path.join(s.runtime, 'postgres/bin/postgres'));
      assert.equal(job.ExitTimeOut, 120);
    } else assert.ok(job.ProgramArguments[0].startsWith(s.runtime));
    assert.ok(!JSON.stringify(job).includes('PGPASSWORD'));
    assert.ok(!JSON.stringify(job).includes('Electron'));
    assert.match(plist(job), /&amp;/);
  }
  assert.equal(s.environment(connection).LOCAL_WEB_ONLY, 'true');
  assert.equal(s.environment(connection).LISTEN_ADDR, '127.0.0.1:18000');
  for (const name of ['api', 'worker']) {
    assert.equal(s.definition(name, connection).EnvironmentVariables.LISTEN_ADDR, '127.0.0.1:18000');
    assert.equal(s.definition(name, connection).EnvironmentVariables.RAG_EMBEDDING_URL, 'http://127.0.0.1:18090/v1/embeddings');
  }
  assert.equal(s.environment({ ...connection, publicHost: 'secretary.example.org' }).PUBLIC_URL, 'https://secretary.example.org');
  assert.ok(s.definition('database', connection).ProgramArguments.includes('127.0.0.1'));
  for (const name of ['database', 'api', 'parser', 'proxy', 'worker']) assert.equal(s.definition(name, connection).ProcessType, 'Standard');
  assert.equal(s.definition('embedding', connection).ProcessType, 'Background');
});

test('login launch agent opens the installed application once and registration is idempotent', { skip: process.platform === 'win32' },async t=>{
 const directory=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-login-'));t.after(()=>fs.rm(directory,{recursive:true,force:true}));
 const s=new Services({payload:'/tmp/payload',data:path.join(directory,'data'),label:'net.muratov.secretary.test'});s.agents=path.join(directory,'agents');
 const application=path.join(directory,'Программы & тест','AI Secretary.app');
 let loaded=false;const calls=[];
 s.stop=async name=>{assert.equal(name,'login');loaded=false;};s.loaded=async()=>loaded?'state = waiting':'';
 s.launchControl=async args=>{calls.push(args);if(args[0]==='bootstrap')loaded=true;return '';};
 assert.deepEqual(await s.installLoginItem(application),{enabled:true});
 assert.deepEqual(await s.installLoginItem(application),{enabled:true});
 assert.equal(calls.filter(a=>a[0]==='bootstrap').length,1);
 const definition=s.loginDefinition(application);
 assert.deepEqual(definition.ProgramArguments,['/usr/bin/open','-a',application,'--args','--login']);
 assert.equal(definition.RunAtLoad,true);assert.equal(definition.KeepAlive,false);assert.equal(definition.LimitLoadToSessionType,'Aqua');
 assert.match(await fs.readFile(s.agentFile('login'),'utf8'),/Программы &amp; тест/);
 assert.equal((await fs.stat(s.agentFile('login'))).mode&0o777,0o600);
 s.stopAll=async()=>{};
 await s.uninstall();await assert.rejects(fs.stat(s.agentFile('login')),{code:'ENOENT'});
 assert.throws(()=>s.loginDefinition('/Volumes/Test/AI Secretary.app'));
});

test('login registration respects an explicit macOS disable', { skip: process.platform === 'win32' },async t=>{
 const directory=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-login-disabled-'));t.after(()=>fs.rm(directory,{recursive:true,force:true}));
 const s=new Services({payload:'/tmp/payload',data:directory,label:'net.muratov.secretary.test'});s.agents=path.join(directory,'agents');s.stop=async()=>{};
 s.launchControl=async args=>{assert.equal(args[0],'print-disabled');return '"net.muratov.secretary.test.login" => disabled';};
 assert.deepEqual(await s.installLoginItem('/Applications/AI Secretary.app'),{enabled:false,reason:'disabled_in_macos'});
});
test('versions compare release bases and unique development identities', () => {
  assert.equal(compareVersions('0.1.10', '0.1.9'), 1);
  assert.equal(compareVersions('0.1.9', '0.2.0'), -1);
  assert.equal(compareVersions('1.0.0', '1.0.0'), 0);
  assert.throws(() => compareVersions('../secret', '1.0.0'));
  assert.equal(compareVersions('0.8.50+dev.20261019090000', '0.8.50'), 1);
  assert.equal(compareVersions('0.8.50+dev.20261019090100', '0.8.50+dev.20261019090000'), 1);
  assert.equal(compareVersions('0.8.50', '0.8.50+dev.20261019090000'), -1);
  assert.equal(compareVersions('0.8.51', '0.8.50+dev.20261019090000'), 1);
  assert.equal(compareVersions('0.8.50+dev.20261019090000', '0.8.50+dev.20261019090000'), 0);
  for (const value of ['0.8.50+dev../bad', '0.8.50-dev.1', '0.8.50+dev.1'])
    assert.throws(() => compareVersions(value, '0.8.50'));

});
test('connection configuration cannot inject Caddy directives or collide ports', () => {
  assert.deepEqual(validateConnection(connection), connection);
  for (const publicHost of ['https://example.org', 'example.org\nadmin :2019', 'example.org {', '../file'])
    assert.throws(() => validateConnection({ ...connection, publicHost }));
  assert.throws(() => validateConnection({ ...connection, apiPort: 5432, databasePort: 5432 }));
  assert.throws(() => validateConnection({ ...connection, httpsPort: 443 }));
});
test('stop order drains HTTP and worker clients before PostgreSQL', { skip: process.platform === 'win32' }, async () => {
  const s = new Services({ payload: '/tmp/payload' });
  const stopped = []; s.stop = async name => stopped.push(name);
  await s.stopAll();
  assert.deepEqual(stopped, ['proxy', 'worker', 'api', 'parser', 'embedding', 'database']);
});

test('preconfiguration uses a stable policy path for API, worker and migration', { skip: process.platform === 'win32' }, () => {
  const configurationFile = '/Applications/Корпоративные приложения/secretary-config.json';
  const s = new Services({ payload: '/tmp/payload', configurationFile });
  s.runtime = '/tmp/runtime';
  assert.equal(s.environment(connection).APP_CONFIG_DEFAULT_FILE, configurationFile);
  for (const name of ['api', 'worker']) {
    assert.equal(s.definition(name, connection).EnvironmentVariables.APP_CONFIG_DEFAULT_FILE, configurationFile);
  }
});

test('bundled plugins install once and leave same or newer installed packages intact', { skip: process.platform === 'win32' }, async t => {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'secretary-plugins-'));
  t.after(() => fs.rm(directory, { recursive: true, force: true }));
  const s = new Services({ payload: path.join(directory, 'server'), data: directory });
  s.runtime = directory;
  const pluginDir = path.join(directory, 'plugins');
  await fs.mkdir(pluginDir);
  const packages = [];
  for (const name of ['jira', 'confluence', 'mts_link', 'gitlab', 'office', 'plantuml', 'mermaid', 'drawio']) {
    const file = `${name}.secretary-plugin`;
    const data = Buffer.from(`fictional ${name} package`);
    await fs.writeFile(path.join(pluginDir, file), data);
    packages.push({ id: ({mts_link:'mts_link_meetings',office:'microsoft_office',plantuml:'plantuml',mermaid:'mermaid',drawio:'drawio'})[name] || `${name}_resources`, version: '1.2.0', file,
      sha256: crypto.createHash('sha256').update(data).digest('hex') });
  }
  await fs.writeFile(path.join(pluginDir, 'plugins.json'), JSON.stringify(packages));
  const originalFetch = global.fetch;
  t.after(() => { global.fetch = originalFetch; });
  const uploads = [];
  global.fetch = async (url, options) => {
    if (url.endsWith('/admin/plugins')) return { ok: true, json: async () => ({ items: [
      { id: 'confluence_resources', package_version: '1.3.0' },
      { id: 'microsoft_office', package_version: '1.0.15' }
    ] }) };
    uploads.push({ url, options });
    return { status: 201 };
  };
  await s.installBundledPlugins('http://127.0.0.1:18000');
  assert.equal(uploads.length, packages.length - 1);
  assert.equal(uploads[0].options.headers['X-Plugin-Filename'], 'jira.secretary-plugin');
  assert.equal(uploads[1].options.headers['X-Plugin-Filename'], 'mts_link.secretary-plugin');
  assert.equal(uploads[2].options.headers['X-Plugin-Filename'], 'gitlab.secretary-plugin');
  assert.equal(uploads[3].options.headers['X-Plugin-Filename'], 'office.secretary-plugin');
  assert.equal(uploads[4].options.headers['X-Plugin-Filename'], 'plantuml.secretary-plugin');
  assert.equal(uploads[5].options.headers['X-Plugin-Filename'], 'mermaid.secretary-plugin');
  assert.equal(uploads[6].options.headers['X-Plugin-Filename'], 'drawio.secretary-plugin');
  global.fetch = async (url) => ({ ok: true, json: async () => ({ items: [
    { id: 'jira_resources', package_sha256: packages[0].sha256 },
    { id: 'confluence_resources', package_version: '1.3.0' },
    { id: 'mts_link_meetings', package_sha256: packages[2].sha256 },
    { id: 'gitlab_resources', package_sha256: packages[3].sha256 },
    { id: 'microsoft_office', package_sha256: packages[4].sha256 },
    { id: 'plantuml', package_sha256: packages[5].sha256 },
    { id: 'mermaid', package_sha256: packages[6].sha256 },
    { id: 'drawio', package_sha256: packages[7].sha256 }
  ] }) });
  await s.installBundledPlugins('http://127.0.0.1:18000');
  assert.equal(uploads.length, packages.length - 1);
  global.fetch = async (url, options) => {
    assert.notEqual(options?.method, 'POST', 'same-version packages must not be uploaded again');
    return { ok: true, json: async () => ({ items: packages.map(item => ({
      id: item.id, package_version: item.version, package_sha256: 'different-package-digest'
    })) }) };
  };
  await s.installBundledPlugins('http://127.0.0.1:18000');
  assert.equal(uploads.length, packages.length - 1);
  // A clean installation must upload every bundled package, including tools.
  global.fetch = async (url, options) => {
    if (url.endsWith('/admin/plugins')) return {ok:true,json:async()=>({items:[]})};
    uploads.push({url,options});return {status:201};
  };
  await s.installBundledPlugins('http://127.0.0.1:18000');
  assert.equal(uploads.length, packages.length * 2 - 1);
  assert.deepEqual(new Set(uploads.slice(packages.length - 1).map(item=>item.options.headers['X-Plugin-Filename'])),
    new Set(packages.map(item=>item.file)));
});


for (const skillName of ['mts-presentation', 'merge-request-review', 'mts-arch-c4', 'mts-arch-adr', 'mts-arch-ops', 'skill-creator']) test(`bundled ${skillName} skill installs offline once, preserves local edits and rejects corruption`, { skip: process.platform === 'win32' },async t=>{
 const directory=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-skills-'));
 t.after(()=>fs.rm(directory,{recursive:true,force:true}));
 const s=new Services({payload:path.join(directory,'server'),data:directory});
 const dir=path.join(directory,'plugins');await fs.mkdir(dir);
 const data=Buffer.from('synthetic skill archive');
 const predecessor='b'.repeat(64);
 const item={id:skillName,file:`${skillName}.zip`,sha256:crypto.createHash('sha256').update(data).digest('hex'),replaces:[predecessor]};
 await fs.writeFile(path.join(dir,item.file),data);await fs.writeFile(path.join(dir,'skills.json'),JSON.stringify([item]));
 const original=global.fetch;t.after(()=>{global.fetch=original;});
 let installed=[],uploads=0;
 global.fetch=async(url,options)=>{
  if(url.endsWith('/admin/skills'))return {ok:true,json:async()=>({items:installed})};
  assert.ok(url.endsWith('/skills/packages')||url.endsWith('/skills/packages?replace_digest='+predecessor));assert.deepEqual(options.body,data);uploads++;
  return {status:201};
 };
 await s.installBundledSkills('http://127.0.0.1:18000');assert.equal(uploads,1);
 installed=[{id:item.id,digest:predecessor,enabled:false}];
 await s.installBundledSkills('http://127.0.0.1:18000');assert.equal(uploads,2);
 installed=[{id:item.id,digest:'local-modification',enabled:false}];
 await s.installBundledSkills('http://127.0.0.1:18000');assert.equal(uploads,2);
 installed=[];await fs.writeFile(path.join(dir,item.file),'corrupt');
 await assert.rejects(()=>s.installBundledSkills('http://127.0.0.1:18000'),/checksum/);assert.equal(uploads,2);
});

test('legacy chat mode settings cannot configure api or worker execution', { skip: process.platform === 'win32' }, async t => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'services-chat-'));
  t.after(() => fs.rm(dir, { recursive: true, force: true }));
  const s = new Services({ payload: '/tmp/payload', data: dir });
  s.runtime = '/tmp/runtime';
  const file = path.join(dir, 'connection.json');
  const first = await s.connection();
  assert.equal(Object.hasOwn(first, 'chatProgramMode'), false);
  for (const mode of ['off', 'read', 'full', 'stepwise']) {
    await fs.writeFile(file, JSON.stringify({ ...first, chatProgramMode: mode }));
    const persisted = await s.connection();
    assert.equal(Object.hasOwn(s.environment(persisted), 'AI_CHAT_PROGRAM_MODE'), false);
    for (const name of ['api', 'worker']) {
      assert.equal(Object.hasOwn(s.definition(name, persisted).EnvironmentVariables, 'AI_CHAT_PROGRAM_MODE'), false);
    }
  }
});
