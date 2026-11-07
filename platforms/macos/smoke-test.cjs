// Isolated real launchd/PostgreSQL smoke test. Never uses the normal application's data.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const { Services, run, availablePort } = require('./services.cjs');
const { tr } = require('./i18n.cjs');

// CI runners start in a Background launchd session without a GUI domain.
// Exercise the packaged services directly there; interactive Macs retain the
// full LaunchAgents and Electron lifecycle check below.
class HeadlessServices extends Services {
  constructor(options) { super(options); this.children = new Map(); }
  async loaded(name) {
    const child = this.children.get(name);
    return child && child.exitCode === null && child.signalCode === null ? 'state = running' : '';
  }
  async start(name, connection) {
    if (await this.loaded(name)) return;
    const definition = this.definition(name, connection);
    const log = await fs.open(definition.StandardOutPath, 'a', 0o600);
    try {
      const child = spawn(definition.ProgramArguments[0], definition.ProgramArguments.slice(1), {
        cwd: definition.WorkingDirectory,
        env: { ...process.env, ...definition.EnvironmentVariables },
        stdio: ['ignore', log.fd, log.fd],
      });
      await once(child, 'spawn');
      this.children.set(name, child);
    } finally { await log.close(); }
  }
  async stop(name) {
    const child = this.children.get(name);
    if (!child) return;
    this.children.delete(name);
    if (child.exitCode !== null || child.signalCode !== null) return;
    const closed = once(child, 'close');
    child.kill('SIGTERM');
    const timeout = setTimeout(() => child.kill('SIGKILL'), 30000);
    try { await closed; } finally { clearTimeout(timeout); }
  }
}

async function main() {
  const payload = path.resolve(process.argv[2] || 'dist/macos/payload');
  const data = await fs.mkdtemp(path.join(os.homedir(), 'Library/Application Support/AI Secretary smoke тест & '));
  const guiDomain = await run('/bin/launchctl', ['print', `gui/${process.getuid()}`]).then(() => true, () => false);
  const headless = !guiDomain || process.env.AI_SECRETARY_HEADLESS_SMOKE === '1';
  const services = new (headless ? HeadlessServices : Services)({ payload, data, label: `net.muratov.secretary.smoke.${process.pid}`, progress: console.log });
  if (headless) console.log('Background launchd session: testing packaged services as direct processes');
  assert.equal((await run(path.join(payload, 'bin/node'), ['--version'])).trim(), 'v24.14.0');
  assert.equal(await run(path.join(payload, 'bin/node'), ['-e', 'process.stdout.write("ready")']), 'ready');
  const c = { publicHost: '' }, used = [];
  for (const key of ['apiPort', 'parserPort', 'databasePort', 'httpsPort', 'httpPort', 'embeddingPort']) {
    c[key] = await availablePort(0, used); used.push(c[key]);
  }
  await fs.writeFile(path.join(data, 'connection.json'), JSON.stringify(c));
  try {
    const origin = await services.ensure();
    assert.equal(await services.sql(c, "SELECT lower('Таблица');"), 'таблица');
    const plugins = await fetch(`${origin}/api/v1/admin/plugins`).then(r => r.json());
    for (const id of ['jira_resources', 'confluence_resources', 'mts_link_meetings', 'gitlab_resources', 'microsoft_office', 'plantuml', 'mermaid'])
      assert.ok(plugins.items.some(plugin => plugin.id === id && plugin.package_sha256), `Bundled plugin missing: ${id}`);
    const skills = await fetch(`${origin}/api/v1/admin/skills`).then(r => r.json());
    for (const id of ['mts-presentation', 'merge-request-review', 'mts-arch-c4', 'mts-arch-adr', 'mts-arch-ops', 'skill-creator'])
      assert.ok(skills.items.some(skill => skill.id === id), `Bundled skill missing: ${id}`);
    const presentation = skills.items.find(skill => skill.id === 'mts-presentation');
    assert.ok(presentation?.enabled);
    assert.equal(presentation.dependencies.available, true);
    assert.equal((await fetch(`${origin}/health/ready`).then(r => r.json())).status, 'ready');
    assert.equal(await services.sql(c, "SELECT to_regclass('chat_session_compactions') IS NOT NULL;", 'improver'), 't');
    const components = await fetch(`${origin}/api/v1/admin/workflow-components`).then(r => r.json());
    assert.ok(components.items.some(component => component.id === 'core.chat_context.list_messages'));
    assert.equal(await services.sql(c, "SELECT extname FROM pg_extension WHERE extname='vector';", 'improver'), 'vector');
    const rag = await fetch(`${origin}/api/v1/rag/status`).then(r => r.json());
    assert.equal(rag.vector_available, true);
    assert.equal(rag.embedding_configured, true);
    // API readiness precedes the independently started embedding service.
    let embedding;
    for (let attempt = 0; attempt < 40; attempt++) {
      embedding = await fetch(`${origin}/api/v1/rag/embedding`).then(r => r.json());
      if (embedding.state !== 'unavailable') break;
      await new Promise(resolve => setTimeout(resolve, 250));
    }
    assert.equal(embedding.state, 'missing');
    assert.equal(embedding.local.models.length, 2);
    assert.ok(embedding.local.models.every(model => !model.installed));
    for (const route of ['/app/', '/admin', '/app/assets/app.js', '/api/v1/admin/settings', '/api/v1/admin/gateway']) {
      const r = await fetch(origin + route);
      assert.equal(r.status, 200, route);
    }
    const pdf = await fs.readFile(path.join(__dirname, '../../document-parser/testdata/text.pdf'));
    const form = new FormData(); form.append('file', new Blob([pdf], { type: 'application/pdf' }), 'text.pdf');
    const parsed = await fetch(`http://127.0.0.1:${c.parserPort}/extract`, { method: 'POST', body: form });
    assert.equal(parsed.status, 200, `parser: ${await parsed.text()}`);
    for (const name of ['database', 'parser', 'api', 'worker']) assert.match(await services.loaded(name), /state = running/);
    const executable = path.resolve(payload, '../../MacOS/AI Secretary');
    if (!headless && await fs.stat(executable).then(s => s.isFile(), () => false)) {
      await run(executable, ['--secretary-smoke-test'], { env: { ...process.env,
        AI_SECRETARY_SMOKE_ROOT: data, AI_SECRETARY_SMOKE_LABEL: services.label }, timeout: 180000 });
      const renderer = JSON.parse(await fs.readFile(path.join(data, 'electron-smoke.json')));
      assert.equal(renderer.tabs, 9);
      assert.equal(renderer.node, 'undefined');
      assert.equal(renderer.require, 'undefined');
      assert.equal(renderer.pluginAuth, true);
      await fs.mkdir('dist/macos', { recursive: true });
      await fs.copyFile(path.join(data, 'electron-app.png'), 'dist/macos/smoke-electron.png');
      // The actual Electron process has exited; all launchd jobs must remain running.
      for (const name of ['database', 'parser', 'api', 'worker']) assert.match(await services.loaded(name), /state = running/);
      console.log('PASS: packaged Electron renders app/settings with sandbox; services survive UI exit');
    }
    const key = await fs.readFile(path.join(data, 'secrets/master-key'));
    const keyPath = path.join(data, 'secrets/master-key');
    await fs.rename(keyPath, keyPath + '.saved');
    try {
      await assert.rejects(() => services.ensure(), {
        message: tr('Отсутствует secrets/{0}; восстановите резервную копию', 'master-key'),
      });
      assert.match(await services.loaded('api'), /state = running/);
    } finally { await fs.rename(keyPath + '.saved', keyPath); }
    await services.sql(c, 'CREATE TABLE secretary_smoke_marker (id int); INSERT INTO secretary_smoke_marker VALUES (42);');
    // Death of the UI/installer does not own the services. Exercise an actual API crash/restart.
    if (headless) {
      await services.stop('api');
      await services.start('api', c);
    } else {
      await run('/bin/launchctl', ['kill', 'SIGKILL', services.target('api')]);
    }
    await services.waitURL(`${origin}/health/live`);
    // A logout signals all user jobs, including a database with live clients.
    // The supervisor must request fast shutdown and leave a clean control file.
    const held = services.sql(c, "SET application_name='secretary_stop_probe'; SELECT pg_sleep(60);", 'improver').then(() => false, () => true);
    let connected = false;
    for (let n = 0; n < 30; n++) {
      if (Number(await services.sql(c, "SELECT count(*) FROM pg_stat_activity WHERE application_name='secretary_stop_probe';")) > 0) { connected = true; break; }
      await new Promise(resolve => setTimeout(resolve, 100));
    }
    assert.ok(connected, 'shutdown probe did not connect');
    const stoppingAt = Date.now();
    await services.stop('database');
    assert.ok(Date.now() - stoppingAt < 15000, 'database waited for clients during logout');
    assert.equal(await held, true);
    const control = await run(path.join(services.runtime, 'postgres/bin/pg_controldata'), [path.join(data, 'postgres')],
      { env: { ...process.env, LANG: 'C', LC_ALL: 'C' } });
    assert.match(control, /Database cluster state:\s+shut down\b/);
    await services.stopAll();
    // Emulate login: launchd loads independent plists, and may start API/worker
    // before PostgreSQL. Neither Electron nor ensure() may be needed to recover.
    const bootAt = Date.now() / 1000;
    for (const name of ['api', 'worker', 'parser', 'embedding']) await services.start(name, c);
    await new Promise(resolve => setTimeout(resolve, 300));
    await services.start('database', c);
    await services.waitDatabase(c);
    await services.waitURL(`${origin}/health/ready`);
    let heartbeat = false;
    for (let n = 0; n < 90; n++) {
      if (Number(await services.sql(c, `SELECT count(*) FROM worker_watchdog_instances WHERE started_at>=to_timestamp(${bootAt.toFixed(3)}) AND heartbeat_at>now()-interval '20 seconds' AND state NOT IN ('stopped','restart_required');`, 'improver')) > 0) { heartbeat = true; break; }
      await new Promise(resolve => setTimeout(resolve, 250));
    }
    assert.ok(heartbeat, 'worker did not resume after login ordering');
    assert.equal(await services.sql(c, 'SELECT id FROM secretary_smoke_marker;'), '42');
    console.log('PASS: clean PostgreSQL logout with active clients; independent login startup without Electron');
    await services.ensure();
    assert.equal(await services.sql(c, 'SELECT id FROM secretary_smoke_marker;'), '42');
    assert.deepEqual(await fs.readFile(path.join(data, 'secrets/master-key')), key);
    // Simulate a previous release to exercise the real migration path without creating a backup.
    const current = JSON.parse(await fs.readFile(path.join(data, 'installed.json')));
    await fs.writeFile(path.join(data, 'installed.json'), JSON.stringify({ ...current, version: '0.0.1', digest: '0'.repeat(64) }));
    await services.ensure();
    await assert.rejects(fs.stat(path.join(data, 'backups')), { code: 'ENOENT' });
    assert.deepEqual(await fs.readFile(path.join(data, 'secrets/master-key')), key);
    const upgrade = JSON.parse(await fs.readFile(path.join(data, 'upgrade.json')));
    assert.equal(upgrade.phase, 'complete');
    assert.equal(upgrade.backup, undefined);
    assert.equal(await services.sql(c, 'SELECT id FROM secretary_smoke_marker;'), '42');
    // Uninstall preserves data, reinstall attaches the same cluster and secrets.
    await services.uninstall();
    assert.ok(await fs.stat(path.join(data, 'postgres/PG_VERSION')));
    await services.ensure();
    assert.equal(await services.sql(c, 'SELECT id FROM secretary_smoke_marker;'), '42');
    const installed = JSON.parse(await fs.readFile(path.join(data, 'installed.json')));
    await fs.writeFile(path.join(data, 'installed.json'), JSON.stringify({ ...installed, version: '999.0.0' }));
    await assert.rejects(() => services.ensure(), { message: tr('Установка более старой версии запрещена') });
    await fs.writeFile(path.join(data, 'installed.json'), JSON.stringify(installed));
    console.log('PASS: services, database, API, web, parser, restart, reinstall, data preservation, downgrade guard');
  } finally {
    await services.uninstall();
    await fs.rm(data, { recursive: true, force: true });
  }
}
main().catch(error => { console.error(error); process.exitCode = 1; });
