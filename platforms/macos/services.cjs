'use strict';
const { tr } = require('./i18n.cjs');

const fs = require('node:fs/promises');
const { createReadStream } = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const net = require('node:net');
const crypto = require('node:crypto');
const { spawn } = require('node:child_process');

const SERVICE_NAMES = ['database', 'embedding', 'parser', 'api', 'worker', 'proxy'];
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
const exists = async file => { try { await fs.access(file); return true; } catch { return false; } };
const readJSON = async file => JSON.parse(await fs.readFile(file, 'utf8'));
const xml = value => String(value).replace(/[<>&"']/g, c => ({ '<': '&lt;', '>': '&gt;', '&': '&amp;', '"': '&quot;', "'": '&apos;' }[c]));
function plist(value) {
  if (Array.isArray(value)) return `<array>${value.map(plist).join('')}</array>`;
  if (typeof value === 'boolean') return value ? '<true/>' : '<false/>';
  if (typeof value === 'number') return `<integer>${value}</integer>`;
  if (typeof value === 'object') return `<dict>${Object.entries(value).map(([k, v]) => `<key>${xml(k)}</key>${plist(v)}`).join('')}</dict>`;
  return `<string>${xml(value)}</string>`;
}
function compareVersions(a, b) {
  const parse = value => {
    const match = /^(\d+\.\d+\.\d+)(?:\+dev\.(\d{14}))?$/.exec(value);
    if (!match) throw Error(tr("Некорректная версия выпуска"));
    return { parts: match[1].split('.').map(Number), development: match[2] || '' };
  };
  const aa = parse(a), bb = parse(b);
  for (let i = 0; i < 3; i++) if (aa.parts[i] !== bb.parts[i]) return Math.sign(aa.parts[i] - bb.parts[i]);
  // Local builds follow the stable base and each other by UTC build identity.
  // A newer stable base always wins; the same old release cannot roll back dev.
  return Math.sign(Number(aa.development || 0) - Number(bb.development || 0));
}

async function atomic(file, value) {
  const tmp = `${file}.${crypto.randomUUID()}.tmp`;
  await fs.writeFile(tmp, value, { mode: 0o600 });
  await fs.rename(tmp, file);
}
async function json(file, value) { await atomic(file, JSON.stringify(value, null, 2) + '\n'); }
async function fileDigest(file) {
  const digest = crypto.createHash('sha256');
  for await (const chunk of createReadStream(file)) digest.update(chunk);
  return digest.digest('hex');
}
function run(executable, args = [], options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(executable, args, { env: options.env || process.env, cwd: options.cwd,
      stdio: ['pipe', 'pipe', 'pipe'] });
    let stdout = '', stderr = '';
    child.stdout.on('data', b => { stdout = (stdout + b).slice(-1048576); });
    child.stderr.on('data', b => { stderr = (stderr + b).slice(-16384); });
    const timer = setTimeout(() => child.kill('SIGKILL'), options.timeout || 120000);
    child.on('error', error => { clearTimeout(timer); reject(error); });
    child.on('close', code => {
      clearTimeout(timer);
      if (code === 0) resolve(stdout.trim());
      else reject(Error(tr("{0}: {1} (код {2})", path.basename(executable), options.private ? tr("операция не выполнена") : stderr.trim(), code)));
    });
    child.stdin.on('error', () => {});
    child.stdin.end(options.input || '');
  });
}
async function availablePort(preferred, reserved = []) {
  const probe = port => new Promise((resolve, reject) => {
    const server = net.createServer();
    server.once('error', reject);
    server.listen(port, '127.0.0.1', () => {
      const actual = server.address().port;
      server.close(() => resolve(actual));
    });
  });
  try { if (!reserved.includes(preferred)) return await probe(preferred); } catch { /* Pick an unused port. */ }
  for (;;) { const p = await probe(0); if (!reserved.includes(p)) return p; }
}
function validateConnection(c) {
  const ports = [c.apiPort, c.parserPort, c.databasePort, c.httpsPort, c.httpPort];
  if (c.embeddingPort !== undefined) ports.push(c.embeddingPort);
  if (ports.some(p => !Number.isInteger(p) || p < 1024 || p > 65535) || new Set(ports).size !== ports.length)
    throw Error(tr("В connection.json нужны пять разных портов от 1024 до 65535"));
  if (c.publicHost && !/^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/.test(c.publicHost))
    throw Error(tr("publicHost должен содержать только публичное доменное имя"));
  return c;
}

class Services {
  constructor({ payload, configurationFile, data = path.join(os.homedir(), 'Library/Application Support/AI Secretary'),
    label = 'net.muratov.secretary', progress = () => {} }) {
    if (!/^[a-zA-Z0-9.-]+$/.test(label)) throw Error('Invalid launchd label');
    this.payload = path.resolve(payload);
    this.configurationFile = configurationFile ? path.resolve(configurationFile) : path.join(path.dirname(this.payload), 'secretary-config.json');
    this.data = path.resolve(data);
    this.label = label;
    this.agents = path.join(os.homedir(), 'Library/LaunchAgents');
    this.domain = `gui/${process.getuid()}`;
    this.progress = progress;
    this.bundledEmbedding = true;
    this.fastDatabaseShutdown = true;
  }
  get serviceNames() { return SERVICE_NAMES.filter(name => this.bundledEmbedding || name !== 'embedding'); }
  target(name) { return `${this.domain}/${this.label}.${name}`; }
  agentFile(name) { return path.join(this.agents, `${this.label}.${name}.plist`); }
  async lock(action) {
    await fs.mkdir(this.data, { recursive: true, mode: 0o700 });
    await fs.chmod(this.data, 0o700);
    const file = path.join(this.data, 'setup.lock');
    let handle;
    for (let attempt = 0; attempt < 2; attempt++) {
      try { handle = await fs.open(file, 'wx', 0o600); break; }
      catch (e) {
        if (e.code !== 'EEXIST') throw e;
        const pid = Number(await fs.readFile(file, 'utf8'));
        if (!Number.isInteger(pid) || pid < 1) throw Error(tr("Другая настройка служб уже выполняется"));
        try { process.kill(pid, 0); throw Error(tr("Другая настройка служб уже выполняется")); }
        catch (err) { if (err.code !== 'ESRCH') throw err; }
        await fs.unlink(file);
      }
    }
    if (!handle) throw Error(tr("Не удалось заблокировать настройку служб"));
    try { await handle.writeFile(String(process.pid)); return await action(); }
    finally { await handle.close(); await fs.unlink(file); }
  }
  async connection() {
    const file = path.join(this.data, 'connection.json');
    if (await exists(file)) {
      const c = validateConnection(await readJSON(file));
      if (this.bundledEmbedding && c.embeddingPort === undefined) {
        c.embeddingPort = await availablePort(18090, [c.apiPort, c.parserPort, c.databasePort, c.httpsPort, c.httpPort]);
        await json(file, c);
      }
      return c;
    }
    const c = { publicHost: '' }, reserved = [];
    for (const [key, preferred] of Object.entries({ apiPort: 18000, parserPort: 18080, databasePort: 15432, httpsPort: 18443, httpPort: 18081, ...(this.bundledEmbedding ? { embeddingPort: 18090 } : {}) })) {
      c[key] = await availablePort(preferred, reserved); reserved.push(c[key]);
    }
    await json(file, c);
    return c;
  }
  environment(c) {
    return {
      APP_CONFIG_DEFAULT_FILE: this.configurationFile,
      ...(process.env.APP_CONFIG_FILE ? { APP_CONFIG_FILE: process.env.APP_CONFIG_FILE } : {}),
      DATABASE_URL: `postgresql://improver@127.0.0.1:${c.databasePort}/improver?sslmode=disable`,
      DATABASE_PASSWORD_FILE: path.join(this.data, 'secrets/database-password'),
      APP_MASTER_KEY_FILE: path.join(this.data, 'secrets/master-key'),
      CLIENT_ISSUER_CERT_FILE: path.join(this.data, 'certificates/client-ca.pem'),
      CLIENT_ISSUER_KEY_FILE: path.join(this.data, 'certificates/client-ca.key'),
      DATA_DIR: path.join(this.data, 'data'),
      SECRETARY_EDITOR_RUNTIME: process.env.APPIMAGE || process.execPath,
      SECRETARY_EDITOR_RUNTIME_ENTRY: path.join(__dirname, 'editor-worker.cjs'),
      LISTEN_ADDR: `127.0.0.1:${c.apiPort}`,
      DOCUMENT_PARSER_URL: `http://127.0.0.1:${c.parserPort}`,
      OLLAMA_BASE_URL: 'http://127.0.0.1:11434',
      ...(this.bundledEmbedding ? { RAG_EMBEDDING_URL: `http://127.0.0.1:${c.embeddingPort}/v1/embeddings`,
      RAG_EMBEDDING_MANAGED_URL: `http://127.0.0.1:${c.embeddingPort}`,
      LOCAL_LLM_URL: `http://127.0.0.1:${c.embeddingPort}`,
      RAG_EMBEDDING_KEY_FILE: path.join(this.data, 'secrets/embedding-key') } : {}),
      LOCAL_WEB_ONLY: String(!c.publicHost),
      PUBLIC_URL: c.publicHost ? `https://${c.publicHost}` : `http://127.0.0.1:${c.apiPort}`,
      LANG: 'en_US.UTF-8', LC_ALL: 'en_US.UTF-8'
    };
  }
  async secrets() {
    const cluster = await exists(path.join(this.data, 'postgres/PG_VERSION'));
    for (const name of ['master-key', 'database-password', 'postgres-admin-password']) {
      const file = path.join(this.data, 'secrets', name);
      if (await exists(file)) {
        if ((await fs.readFile(file, 'utf8')).trim().length < 32) throw Error(tr("Повреждён secrets/{0}", name));
      } else {
        if (cluster) throw Error(tr("Отсутствует secrets/{0}; восстановите резервную копию", name));
        await atomic(file, crypto.randomBytes(48).toString('hex') + '\n');
      }
    }
    const embeddingKey = path.join(this.data, 'secrets/embedding-key');
    if (this.bundledEmbedding && !await exists(embeddingKey)) await atomic(embeddingKey, crypto.randomBytes(48).toString('hex') + '\n');
  }
  async certificates() {
    const dir = path.join(this.data, 'certificates');
    const cert = path.join(dir, 'client-ca.pem'), key = path.join(dir, 'client-ca.key');
    if (await exists(cert) && await exists(key)) return;
    if (await exists(cert) || await exists(key)) throw Error(tr("Неполный комплект клиентской CA"));
    await run('/usr/bin/openssl', ['req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256',
      '-nodes', '-keyout', key, '-out', cert, '-days', '3650', '-subj', '/CN=AI Secretary Client CA',
      '-config', path.join(this.runtime, 'ca.cnf')]);
    await fs.chmod(key, 0o600);
  }
  definition(name, c) {
    const binary = n => path.join(this.runtime, 'bin', n);
    let args, env = this.environment(c);
    switch (name) {
      case 'database':
        args = [path.join(this.runtime, 'postgres/bin/postgres'), '-D', path.join(this.data, 'postgres'),
          '-p', String(c.databasePort), '-h', '127.0.0.1', '-c', "unix_socket_directories=", '-c', 'password_encryption=scram-sha-256'];
        if (this.fastDatabaseShutdown) args.unshift('/bin/sh', path.join(this.runtime, 'postgres-launch.sh'));
        env = { LANG: 'en_US.UTF-8', LC_ALL: 'en_US.UTF-8' }; break;
      case 'parser': args = [binary('document-parser'), 'serve', '--listen', `127.0.0.1:${c.parserPort}`]; break;
      case 'embedding':
        args = [binary('node'), path.join(this.runtime, 'embedding/desktop.cjs')];
        env = { ...env, EMBEDDING_PORT: String(c.embeddingPort), EMBEDDING_DATA_DIR: path.join(this.data, 'embedding') }; break;
      case 'api': args = [binary('improver'), 'serve', '--listen', `127.0.0.1:${c.apiPort}`, '--web-dir', path.join(this.runtime, 'web')]; break;
      case 'worker': args = [binary('improver'), 'worker']; break;
      case 'proxy':
        args = [binary('caddy'), 'run', '--config', path.join(this.data, 'Caddyfile'), '--adapter', 'caddyfile'];
        env = { XDG_DATA_HOME: path.join(this.data, 'caddy'), XDG_CONFIG_HOME: path.join(this.data, 'caddy') }; break;
      default: throw Error('Unknown service');
    }
    return { Label: `${this.label}.${name}`, ProgramArguments: args, EnvironmentVariables: env,
      // Let macOS attribute background jobs to the app instead of the signing identity.
      AssociatedBundleIdentifiers: ['net.muratov.secretary.desktop'],
      WorkingDirectory: this.data, RunAtLoad: true, KeepAlive: true, ThrottleInterval: 10,
      ExitTimeOut: name === 'database' ? 120 : 60, Umask: 63,
      // The worker also serves interactive chat; launchd Background throttles
      // its preparation and delivery even when the model itself is idle.
      ProcessType: name === 'embedding' ? 'Background' : 'Standard',
      StandardOutPath: path.join(this.data, 'logs', `${name}.log`),
      StandardErrorPath: path.join(this.data, 'logs', `${name}.log`) };
  }
  async loaded(name) {
    try { return await run('/bin/launchctl', ['print', this.target(name)]); } catch { return ''; }
  }
  async launchControl(args) { return run('/bin/launchctl', args); }
  loginDefinition(application) {
    const root = path.resolve(application);
    if (!root.endsWith('.app') || root.startsWith('/Volumes/')) throw Error('Login application must be installed outside the DMG');
    return { Label: `${this.label}.login`, ProgramArguments: ['/usr/bin/open', '-a', root, '--args', '--login'],
      AssociatedBundleIdentifiers: ['net.muratov.secretary.desktop'], LimitLoadToSessionType: 'Aqua',
      RunAtLoad: true, KeepAlive: false, ProcessType: 'Standard',
      StandardOutPath: path.join(this.data, 'logs/desktop-launch.log'),
      StandardErrorPath: path.join(this.data, 'logs/desktop-launch.log') };
  }
  async installLoginItem(application) {
    const definition = this.loginDefinition(application);
    const content = `<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n<plist version="1.0">${plist(definition)}</plist>\n`;
    await fs.mkdir(this.agents, { recursive: true });
    await fs.mkdir(path.join(this.data, 'logs'), { recursive: true, mode: 0o700 });
    const file = this.agentFile('login');
    let previous = ''; try { previous = await fs.readFile(file, 'utf8'); } catch { /* first registration */ }
    if (previous !== content) { await this.stop('login'); await atomic(file, content); }
    const disabled = await this.launchControl(['print-disabled', this.domain]).catch(() => '');
    if (disabled.split('\n').some(line => line.includes(JSON.stringify(definition.Label)) && /=>\s*(true|disabled)\b/.test(line)))
      return { enabled: false, reason: 'disabled_in_macos' };
    if (!await this.loaded('login')) {
      await this.launchControl(['enable', this.target('login')]);
      await this.launchControl(['bootstrap', this.domain, file]);
    }
    return { enabled: true };
  }
  async start(name, c) {
    const definition = this.definition(name, c);
    const content = `<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n<plist version="1.0">${plist(definition)}</plist>\n`;
    const file = this.agentFile(name);
    let previous = ''; try { previous = await fs.readFile(file, 'utf8'); } catch { /* first install */ }
    if (previous !== content) { await this.stop(name); await atomic(file, content); }
    if (!await this.loaded(name)) {
      await run('/bin/launchctl', ['enable', this.target(name)]);
      await run('/bin/launchctl', ['bootstrap', this.domain, file]);
    }
  }
  async stop(name) {
    const loaded = await this.loaded(name);
    if (!loaded) return;
    const pid = Number(loaded.match(/\bpid = (\d+)/)?.[1]);
    await run('/bin/launchctl', ['bootout', this.target(name)], { timeout: 90000 });
    if (pid) {
      for (let i = 0; i < 300; i++) {
        try { process.kill(pid, 0); } catch (e) { if (e.code === 'ESRCH') return; throw e; }
        await sleep(200);
      }
      throw Error(tr("Служба {0} не завершилась; обновление отменено", name));
    }
  }
  async stopAll() { for (const name of [...this.serviceNames].reverse()) await this.stop(name); }
  async restoreService(name) { await run('/bin/launchctl', ['bootstrap', this.domain, this.agentFile(name)]); }
  async prepareRuntime() {}
  async uninstall() {
    return this.lock(async () => {
      await this.stopAll();
      await this.stop('login');
      await fs.rm(this.agentFile('login'), { force: true });
      for (const name of this.serviceNames) await fs.rm(this.agentFile(name), { force: true });
    });
  }
  async sql(c, statement, database = 'postgres') {
    const password = (await fs.readFile(path.join(this.data, 'secrets/postgres-admin-password'), 'utf8')).trim();
    return run(path.join(this.runtime, 'postgres/bin/psql'), ['-X', '-w', '-h', '127.0.0.1', '-p', String(c.databasePort),
      '-U', 'postgres', '-d', database, '-At', '-v', 'ON_ERROR_STOP=1'], {
      env: { ...process.env, PGPASSWORD: password, PGCONNECT_TIMEOUT: '3' }, input: statement, private: true, timeout: 10000
    });
  }
  async waitDatabase(c) {
    for (let i = 0; i < 90; i++) {
      try { await this.sql(c, 'SELECT 1;'); return; }
      catch {
        if (i === 5) this.progress(tr("База данных запускается или восстанавливается после перезагрузки…"));
        await sleep(1000);
      }
    }
    throw Error(tr("PostgreSQL не запустился. Подробности в logs/database.log"));
  }
  async waitURL(url, version) {
    for (let i = 0; i < 90; i++) {
      try {
        const response = await fetch(url, { signal: AbortSignal.timeout(2000) });
        if (response.ok && (!version || (await response.json()).version === version)) return;
      } catch { /* launchd is starting the service */ }
      await sleep(1000);
    }
    throw Error(tr("Сервер не запустился. Откройте журнал через меню приложения"));
  }
  async installBundledPlugins(origin) {
    const directory = path.join(path.dirname(this.payload), 'plugins');
    const packages = await readJSON(path.join(directory, 'plugins.json'));
    const response = await fetch(`${origin}/api/v1/admin/plugins`, { signal: AbortSignal.timeout(10000) });
    if (!response.ok) throw Error(tr("Не удалось получить список установленных плагинов: HTTP {0}", response.status));
    const installed = (await response.json()).items;
    if (!Array.isArray(installed)) throw Error(tr("Некорректный список установленных плагинов"));
    for (const item of packages) {
      if (!['jira_resources', 'confluence_resources', 'mts_link_meetings', 'gitlab_resources', 'microsoft_office', 'plantuml', 'mermaid', 'drawio'].includes(item.id) ||
          !/^(jira|confluence|mts_link|gitlab|office|plantuml|mermaid|drawio)\.secretary-plugin$/.test(item.file) ||
          !/^\d+\.\d+\.\d+$/.test(item.version) || !/^[a-f0-9]{64}$/.test(item.sha256))
        throw Error(tr("Повреждён список встроенных плагинов"));
      const current = installed.find(plugin => plugin.id === item.id);
      if (current?.package_sha256 === item.sha256 ||
          (current?.package_version && compareVersions(current.package_version, item.version) >= 0)) continue;
      const data = await fs.readFile(path.join(directory, item.file));
      if (!data.length || data.length > 32 * 1024 * 1024 ||
          crypto.createHash('sha256').update(data).digest('hex') !== item.sha256)
        throw Error(tr("Повреждён пакет плагина: {0}", item.file));
      const uploaded = await fetch(`${origin}/api/v1/admin/plugins/packages`, {
        method: 'POST', headers: { 'Content-Type': 'application/octet-stream', 'X-Plugin-Filename': item.file },
        body: data, signal: AbortSignal.timeout(60000)
      });
      if (uploaded.status !== 200 && uploaded.status !== 201)
        throw Error(tr("Не удалось установить плагин {0}: HTTP {1}", item.id, uploaded.status));
    }
  }
  async installBundledSkills(origin) {
    const directory = path.join(path.dirname(this.payload), 'plugins');
    const packages = await readJSON(path.join(directory, 'skills.json'));
    const response = await fetch(`${origin}/api/v1/admin/skills`, { signal: AbortSignal.timeout(10000) });
    if (!response.ok) throw Error(`Cannot list bundled skills: HTTP ${response.status}`);
    const installed = (await response.json()).items;
    if (!Array.isArray(installed)) throw Error('Invalid installed skill list');
    for (const item of packages) {
      if (!['mts-presentation', 'merge-request-review', 'mts-arch-c4', 'mts-arch-adr', 'mts-arch-ops', 'skill-creator'].includes(item.id) || item.file !== `${item.id}.zip` || !/^[a-f0-9]{64}$/.test(item.sha256))
        throw Error('Invalid bundled skill manifest');
      const current = installed.find(skill => skill.id === item.id);
      const replacements = item.replaces || [];
      if (!Array.isArray(replacements) || replacements.some(value => !/^[a-f0-9]{64}$/.test(value)))
        throw Error('Invalid bundled skill replacement manifest');
      // Replace only an exact curated predecessor. Local edits and unknown
      // revisions are preserved; the API also preserves the enabled state.
      if (current && !replacements.includes(current.digest)) continue;
      const data = await fs.readFile(path.join(directory, item.file));
      if (!data.length || data.length > 32 * 1024 * 1024 || crypto.createHash('sha256').update(data).digest('hex') !== item.sha256)
        throw Error('Invalid bundled skill checksum');
      const uploaded = await fetch(`${origin}/api/v1/admin/skills/packages${current ? '?replace_digest=' + current.digest : ''}`, {
        method: 'POST', headers: { 'Content-Type': 'application/zip' }, body: data, signal: AbortSignal.timeout(60000)
      });
      if (uploaded.status !== 200 && uploaded.status !== 201) throw Error(`Cannot install bundled skill: HTTP ${uploaded.status}`);
    }
  }
  async ensure() { return this.lock(() => this.configure()); }
  async configure() {
    this.progress(tr("Подготовка серверных компонентов…"));
    for (const name of ['runtime', 'data', 'secrets', 'certificates', 'caddy', 'logs'])
      await fs.mkdir(path.join(this.data, name), { recursive: true, mode: 0o700 });
    await fs.mkdir(this.agents, { recursive: true });
    const manifest = await readJSON(path.join(this.payload, 'release.json'));
    if (!/^[a-f0-9]{64}$/.test(manifest.digest)) throw Error(tr("Повреждён манифест приложения"));
    compareVersions(manifest.version, manifest.version);
    this.runtime = path.join(this.data, 'runtime', `${manifest.version}-${manifest.digest.slice(0, 16)}`);
    await this.prepareRuntime();
    const installedPath = path.join(this.data, 'installed.json');
    const installed = await exists(installedPath) ? await readJSON(installedPath) : null;
    if (installed && compareVersions(manifest.version, installed.version) < 0) throw Error(tr("Установка более старой версии запрещена"));
    if (installed && manifest.version === installed.version && manifest.digest !== installed.digest)
      throw Error(tr("Код этой версии отличается от установленного. Требуется новый номер выпуска"));
    const cluster = path.join(this.data, 'postgres');
    const hasCluster = await exists(path.join(cluster, 'PG_VERSION'));
    if (hasCluster && (await fs.readFile(path.join(cluster, 'PG_VERSION'), 'utf8')).trim() !== '17')
      throw Error(tr("Обновление major-версии PostgreSQL требует отдельной миграции"));
    const c = await this.connection();
    await this.secrets();
    const upgrading = hasCluster && (!installed || installed.digest !== manifest.digest);
    if (!await exists(this.runtime)) {
      const filesData = await fs.readFile(path.join(this.payload, 'files.json'));
      if (crypto.createHash('sha256').update(filesData).digest('hex') !== manifest.digest)
        throw Error(tr("Повреждён список серверных компонентов"));
      for (const [name, expected] of Object.entries(JSON.parse(filesData))) {
        const source = path.resolve(this.payload, name);
        if (!source.startsWith(this.payload + path.sep)) throw Error(tr("Недопустимый путь в манифесте"));
        const actual = expected.startsWith('symlink:') ? 'symlink:' + await fs.readlink(source) :
          await fileDigest(source);
        if (actual !== expected) throw Error(tr("Повреждён компонент: {0}", name));
      }
      const temporary = `${this.runtime}.partial`;
      await fs.rm(temporary, { force: true, recursive: true });
      await fs.cp(this.payload, temporary, { recursive: true, verbatimSymlinks: true });
      await fs.rename(temporary, this.runtime);
    }
    if (upgrading) {
      await this.stopAll();
      await json(path.join(this.data, 'upgrade.json'), { phase: 'prepared', target: manifest.version });
      // A failed migration must not let old API/worker jobs restart on the next login.
      for (const name of this.serviceNames) await fs.rm(this.agentFile(name), { force: true });
    }
    await this.certificates();
    if (!hasCluster) {
      this.progress(tr("Создание локальной базы данных…"));
      // Interrupted initdb must not leave a half-created cluster in its final location.
      const temp = path.join(this.data, 'postgres.initializing');
      await fs.rm(temp, { recursive: true, force: true });
      await run(path.join(this.runtime, 'postgres/bin/initdb'), ['-D', temp, '-U', 'postgres',
        '--pwfile', path.join(this.data, 'secrets/postgres-admin-password'), '--auth=scram-sha-256', '--encoding=UTF8', '--locale=en_US.UTF-8']);
      await fs.rename(temp, cluster);
    }
    this.progress(tr("Запуск базы данных…"));
    await this.start('database', c);
    await this.waitDatabase(c);
    if (!installed || upgrading) {
      if (await this.sql(c, "SELECT 1 FROM pg_roles WHERE rolname='improver';") !== '1') {
        const password = (await fs.readFile(path.join(this.data, 'secrets/database-password'), 'utf8')).trim();
        if (!/^[a-f0-9]+$/.test(password)) throw Error(tr("Некорректный пароль базы"));
        await this.sql(c, `CREATE ROLE improver LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '${password}';`);
      }
      if (await this.sql(c, "SELECT 1 FROM pg_database WHERE datname='improver';") !== '1')
        await this.sql(c, 'CREATE DATABASE improver OWNER improver;');
      await this.sql(c, `DO $$ BEGIN
        IF EXISTS(SELECT 1 FROM pg_available_extensions WHERE name='vector') THEN
          CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;
        END IF;
      END $$;`, 'improver');
      this.progress(tr("Подготовка схемы базы данных…"));
      await run(path.join(this.runtime, 'bin/improver'), ['migrate'], { env: { ...process.env, ...this.environment(c) }, timeout: 300000 });
    }
    this.progress(tr("Запуск сервера и обработчика задач…"));
    if (this.bundledEmbedding) await this.start('embedding', c);
    await this.start('parser', c);
    await this.waitURL(`http://127.0.0.1:${c.parserPort}/health`);
    await this.start('api', c);
    const origin = `http://127.0.0.1:${c.apiPort}`;
    await this.waitURL(`${origin}/health/live`, manifest.version);
    await this.waitURL(`${origin}/health/ready`);
    this.progress(tr("Установка встроенных плагинов…"));
    await this.installBundledPlugins(origin);
    await this.installBundledSkills(origin);
    if (c.publicHost) {
      const ca = JSON.stringify(path.join(this.data, 'certificates/client-ca.pem'));
      await atomic(path.join(this.data, 'Caddyfile'), `{
  admin off
  http_port ${c.httpPort}
  https_port ${c.httpsPort}
}
${c.publicHost} {
  tls {
    client_auth {
      mode require_and_verify
      trust_pool file {
        pem_file ${ca}
      }
    }
  }
  reverse_proxy 127.0.0.1:${c.apiPort}
}
`);
      await run(path.join(this.runtime, 'bin/caddy'), ['validate', '--config', path.join(this.data, 'Caddyfile'), '--adapter', 'caddyfile']);
      await this.start('proxy', c);
    } else { await this.stop('proxy'); await fs.rm(this.agentFile('proxy'), { force: true }); }
    await this.start('worker', c);
    await json(installedPath, { ...manifest, runtime: this.runtime, origin });
    await json(path.join(this.data, 'upgrade.json'), { phase: 'complete', version: manifest.version });
    return origin;
  }
}

module.exports = { Services, SERVICE_NAMES, run, plist, compareVersions, validateConnection, availablePort };
