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
    assert.equal((await fetch(`${origin}/health/ready`).then(r => r.json())).status, 'ready');
    assert.equal(await services.sql(c, "SELECT extname FROM pg_extension WHERE extname='vector';", 'improver'), 'vector');
    const rag = await fetch(`${origin}/api/v1/rag/status`).then(r => r.json());
    assert.equal(rag.vector_available, true);
    assert.equal(rag.embedding_configured, true);
    let embedding;
    for (let attempt = 0; attempt < 120; attempt++) {
      embedding = await fetch(`${origin}/api/v1/rag/embedding`).then(r => r.json());
      if (embedding.ready || embedding.state === 'idle') break;
      await new Promise(resolve => setTimeout(resolve, 1000));
    }
    assert.ok(embedding.ready || embedding.state === 'idle', JSON.stringify(embedding));
    const embeddingKey = (await fs.readFile(path.join(data, 'secrets/embedding-key'), 'utf8')).trim();
    const vectors = await fetch(`http://127.0.0.1:${c.embeddingPort}/v1/embeddings`, { method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + embeddingKey },
      body: JSON.stringify({ model: 'google/embeddinggemma-2', input: ['task: search result | query: Sample instruction'], dimensions: 768 }) }).then(r => r.json());
    assert.equal(vectors.data[0].embedding.length, 768);
    assert.equal(vectors.profile, embedding.profile);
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
      assert.equal(renderer.tabs, 7);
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
    await services.stopAll();
    await services.ensure();
    assert.equal(await services.sql(c, 'SELECT id FROM secretary_smoke_marker;'), '42');
    assert.deepEqual(await fs.readFile(path.join(data, 'secrets/master-key')), key);
    // Simulate a previous release to exercise the real cold-backup/migration path.
    const current = JSON.parse(await fs.readFile(path.join(data, 'installed.json')));
    await fs.writeFile(path.join(data, 'installed.json'), JSON.stringify({ ...current, version: '0.0.1', digest: '0'.repeat(64) }));
    await services.ensure();
    const backups = await fs.readdir(path.join(data, 'backups'));
    assert.equal(backups.length, 1);
    assert.deepEqual(await fs.readFile(path.join(data, 'backups', backups[0], 'secrets/master-key')), key);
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
