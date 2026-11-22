'use strict';

const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { Services, run } = require('./services.cjs');

const dataHome = () => process.env.XDG_DATA_HOME && path.isAbsolute(process.env.XDG_DATA_HOME)
  ? process.env.XDG_DATA_HOME : path.join(os.homedir(), '.local/share');
const configHome = () => process.env.XDG_CONFIG_HOME && path.isAbsolute(process.env.XDG_CONFIG_HOME)
  ? process.env.XDG_CONFIG_HOME : path.join(os.homedir(), '.config');
const unitQuote = (value, command = false) => `"${String(value).replaceAll('\\', '\\\\').replaceAll('"', '\\"').replaceAll('%', '%%').replaceAll('$', () => command ? '$$' : '$')}"`;
const unitPath = value => {
  if (/[\r\n\0]/.test(value)) throw Error('Invalid systemd path');
  return String(value).replaceAll('\\', '\\x5c').replaceAll('%', '%%');
};

class LinuxServices extends Services {
  constructor({ payload, configurationFile = '/etc/ai-secretary/secretary-config.json',
    data = path.join(dataHome(), 'ai-secretary'), label = 'net.muratov.secretary', progress = () => {} }) {
    super({ payload, configurationFile, data, label, progress });
    this.fastDatabaseShutdown = false;
    this.agents = path.join(configHome(), 'systemd/user');
  }
  target(name) { return `${this.label}.${name}.service`; }
  agentFile(name) { return path.join(this.agents, this.target(name)); }
  async prepareRuntime() {
    this.libraryPath = path.join(this.runtime, 'postgres/lib');
    process.env.LD_LIBRARY_PATH = this.libraryPath;
  }
  environment(c) {
    return { ...super.environment(c), LANG: 'C.UTF-8', LC_ALL: 'C.UTF-8', LD_LIBRARY_PATH: this.libraryPath, ...(process.env.DISPLAY ? {DISPLAY: process.env.DISPLAY} : {}), ...(process.env.XAUTHORITY ? {XAUTHORITY: process.env.XAUTHORITY} : {}) };
  }
  definition(name, c) {
    const job = super.definition(name, c);
    if (name === 'database') job.EnvironmentVariables = {
      LANG: 'C.UTF-8', LC_ALL: 'C.UTF-8', LD_LIBRARY_PATH: this.libraryPath,
    };
    else if (name === 'embedding') delete job.EnvironmentVariables.LD_LIBRARY_PATH;
    else job.EnvironmentVariables.LD_LIBRARY_PATH = this.libraryPath;
    return job;
  }
  unit(name, c) {
    const job = this.definition(name, c);
    const dependencies = {
      database: [], embedding: [], parser: [], api: ['database', 'parser'],
      worker: ['database', 'api'], proxy: ['api'],
    }[name].map(part => this.target(part));
    const environment = Object.entries(job.EnvironmentVariables)
      .map(([key, value]) => `Environment=${unitQuote(`${key}=${value}`)}`).join('\n');
    return `[Unit]\nDescription=AI Secretary ${name}\n${dependencies.length ? `After=${dependencies.join(' ')}\n` : ''}
[Service]\nType=simple\nExecStart=${job.ProgramArguments.map(arg => unitQuote(arg, true)).join(' ')}\nWorkingDirectory=${unitPath(this.data)}
${environment}\nRestart=always\nRestartSec=10\nTimeoutStopSec=60\nUMask=0077\nNoNewPrivileges=true
StandardOutput=append:${unitPath(path.join(this.data, 'logs', `${name}.log`))}
StandardError=append:${unitPath(path.join(this.data, 'logs', `${name}.log`))}

[Install]\nWantedBy=default.target\n`;
  }
  async loaded(name) {
    try { return (await run('systemctl', ['--user', 'is-active', this.target(name)])).trim() === 'active' ? 'active' : ''; }
    catch { return ''; }
  }
  async start(name, c) {
    const file = this.agentFile(name);
    const content = this.unit(name, c);
    let previous = '';
    try { previous = await fs.readFile(file, 'utf8'); } catch { /* First installation. */ }
    if (content !== previous) {
      await this.stop(name);
      await fs.writeFile(`${file}.tmp`, content, { mode: 0o600 });
      await fs.rename(`${file}.tmp`, file);
      await run('systemctl', ['--user', 'daemon-reload']);
    }
    await run('systemctl', ['--user', 'enable', this.target(name)]);
    if (!await this.loaded(name)) await run('systemctl', ['--user', 'start', this.target(name)]);
  }
  async stop(name) {
    try { await fs.access(this.agentFile(name)); }
    catch { return; }
    await run('systemctl', ['--user', 'stop', this.target(name)], { timeout: 90000 });
  }
  async restoreService(name) { await run('systemctl', ['--user', 'start', this.target(name)]); }
  async uninstall() {
    return this.lock(async () => {
      await this.stopAll();
      for (const name of this.serviceNames) {
        await run('systemctl', ['--user', 'disable', this.target(name)]).catch(() => {});
        await fs.rm(this.agentFile(name), { force: true });
      }
      await run('systemctl', ['--user', 'daemon-reload']);
    });
  }
}

module.exports = { LinuxServices, dataHome, configHome, unitQuote };
