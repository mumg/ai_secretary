'use strict';
if (process.argv.includes('--secretary-editor-worker')) {
  require('./editor-worker.cjs');
} else {
const language = require('./i18n.cjs');
const { tr } = language;

const electron = require('electron');
const { app, BrowserWindow, Menu, dialog, shell, session } = electron;
const path = require('node:path');
const fs = require('node:fs/promises');
const os = require('node:os');
const { Services } = require('./services.cjs');
const { WindowsServices } = require('./windows-services.cjs');
const { LinuxServices } = require('./linux-services.cjs');
const { PluginAuth } = require('./plugin-auth.cjs');
const { debugWindowOptions } = require('./debug-window.cjs');
const {DesktopNotifications,notificationURL}=require('./desktop-notifications.cjs');
const isWindows = process.platform === 'win32';
const isLinux = process.platform === 'linux';

let window, services, origin, desktopNotifications, quitting=false, busy = false;
const startedAt = Date.now();
let startupJournal = Promise.resolve();
function recordStartup(event, details = {}) {
  if (process.platform !== 'darwin' || !services) return Promise.resolve();
  startupJournal = startupJournal.then(async () => {
    const directory = path.join(services.data, 'logs');
    await fs.mkdir(directory, { recursive: true, mode: 0o700 });
    await fs.appendFile(path.join(directory, 'desktop.log'), JSON.stringify({ time: new Date().toISOString(),
      pid: process.pid, event, elapsed_ms: Date.now() - startedAt, ...details }) + '\n', { mode: 0o600 });
  }).catch(() => {});
  return startupJournal;
}
const splash = path.join(__dirname, 'splash.html');
// CI uses a separate userData directory, data root and launchd labels. This is
// only enabled by an explicit command-line switch, never by renderer content.
const smoke = process.argv.includes('--secretary-smoke-test');
const smokeRoot = process.env.AI_SECRETARY_SMOKE_ROOT;
if (smoke) {
  const validRoot = smokeRoot && (isWindows
    ? path.dirname(smokeRoot) === os.tmpdir() && path.basename(smokeRoot).startsWith('AI Secretary smoke ')
    : isLinux
      ? path.dirname(smokeRoot) === os.tmpdir() && path.basename(smokeRoot).startsWith('AI Secretary smoke ') &&
        /^net\.muratov\.secretary\.smoke\.\d+$/.test(process.env.AI_SECRETARY_SMOKE_LABEL || '')
    : path.dirname(smokeRoot) === path.join(os.homedir(), 'Library/Application Support') &&
      path.basename(smokeRoot).startsWith('AI Secretary smoke ') &&
      /^net\.muratov\.secretary\.smoke\.\d+$/.test(process.env.AI_SECRETARY_SMOKE_LABEL || ''));
  if (!validRoot)
    throw Error('Invalid isolated smoke-test configuration');
  app.setPath('userData', path.join(smokeRoot, 'electron'));
}
function internal(url) {
  try { return origin && new URL(url).origin === origin; } catch { return false; }
}
function external(url) {
  try { if (['https:', 'http:', 'mailto:'].includes(new URL(url).protocol)) void shell.openExternal(url); } catch { /* Invalid link. */ }
}
async function status(text) {
  if (!window || window.isDestroyed() || !window.webContents.getURL().startsWith('file:')) return;
  await window.webContents.executeJavaScript(`document.getElementById('status').textContent = ${JSON.stringify(text)}`).catch(() => {});
}
async function localizeSplash() {
  const values = ['AI Секретарь', 'Запуск локального сервера…', 'При первом запуске подготовка может занять несколько минут.'].map(value => tr(value));
  await window.webContents.executeJavaScript(`(() => { const v = ${JSON.stringify(values)}; document.documentElement.lang = ${JSON.stringify(language.language)}; document.title = v[0]; document.querySelector('h1').textContent = v[0]; document.querySelectorAll('p').forEach((p, i) => p.textContent = v[i + 1]); })()`);
}
function createWindow() {
  window = new BrowserWindow({ width: 1320, height: 900, minWidth: 800, minHeight: 600,
    title: tr("AI Секретарь"), show: false, backgroundColor: '#f5f7fa',
    webPreferences: { preload: path.join(__dirname, 'preload.cjs'), nodeIntegration: false,
      contextIsolation: true, sandbox: true, webviewTag: false, webSecurity: true }
  });
  window.once('ready-to-show', () => window.show());
  window.on('close',event=>{if(!quitting&&!smoke&&origin){event.preventDefault();window.hide();}});
  window.on('closed', () => { window = null; });
  window.webContents.setWindowOpenHandler(({ url }) => {
    const debug = debugWindowOptions(url, origin);
    if (debug) return { action: 'allow', overrideBrowserWindowOptions: { ...debug, parent: window, modal: false } };
    if (internal(url)) void window.loadURL(url); else external(url);
    return { action: 'deny' };
  });
  window.webContents.on('did-create-window', popup => {
    popup.webContents.setWindowOpenHandler(({ url }) => { if (!internal(url)) external(url); return { action: 'deny' }; });
    popup.webContents.on('will-navigate', (event, url) => { if (!debugWindowOptions(url, origin)) { event.preventDefault(); if (!internal(url)) external(url); } });
    popup.webContents.on('will-redirect', (event, url) => { if (!debugWindowOptions(url, origin)) event.preventDefault(); });
    popup.webContents.on('will-attach-webview', event => event.preventDefault());
  });
  window.webContents.on('will-navigate', (event, url) => {
    if (!internal(url)) { event.preventDefault(); external(url); }
  });
  window.webContents.on('will-redirect', (event, url) => {
    if (!internal(url)) event.preventDefault();
  });
  window.webContents.on('will-attach-webview', event => event.preventDefault());
  new PluginAuth(electron, window, () => origin);
  return window.loadFile(splash).then(() => localizeSplash());
}
async function start() {
  if (busy) return;
  busy = true;
  try {
    if (!window) await createWindow(); else { await window.loadFile(splash); await localizeSplash(); }
    origin = await services.ensure();
    await recordStartup('server-ready', { version: app.getVersion() });
    if (window && !window.isDestroyed()) {
      await window.loadURL(`${origin}${process.argv.includes('--settings') && !smoke ? '/admin' : '/app/'}`);
      await recordStartup('window-ready', { version: app.getVersion() });
      if(!smoke)void desktopNotifications.start(origin).catch(error=>recordStartup('notifications-failed',{error_type:error.name}));
      if (smoke) {
        // Wait for a real API-backed render, not just the initial HTML skeleton.
        await window.webContents.executeJavaScript(`new Promise((resolve, reject) => {
          let attempts = 0;
          const check = () => {
            if (document.getElementById('updated')?.textContent &&
                document.getElementById('list-error')?.hidden) return resolve(true);
            if (++attempts > 60) return reject(new Error('Application data did not load'));
            setTimeout(check, 500);
          };
          check();
        })`);
        const state = await window.webContents.executeJavaScript(`({ title: document.title,
          tabs: Array.from(document.querySelectorAll('#tabs button[data-tab]'), button => button.dataset.tab),
          node: typeof process, require: typeof require })`);
        const requiredTabs = ['chat', 'review', 'important', 'tasks', 'delegations', 'meetings', 'results', 'threads', 'memory', 'status'];
        if (requiredTabs.some(tab => !state.tabs.includes(tab)) || state.node !== 'undefined' || state.require !== 'undefined') throw Error('Renderer smoke check failed');
        await fs.writeFile(path.join(smokeRoot, 'electron-app.png'), (await window.webContents.capturePage()).toPNG());
        await window.loadURL(`${origin}/admin`);
        state.settings = await window.webContents.executeJavaScript('document.querySelectorAll("input").length');
        if (!state.settings) throw Error('Settings page did not load');
        state.pluginAuth = await window.webContents.executeJavaScript(`new Promise((resolve, reject) => {
          const timer = setTimeout(() => reject(new Error('Plugin authentication bridge unavailable')), 5000);
          const listener = event => {
            if (event.source === window && event.origin === location.origin &&
                event.data?.channel === 'improver-plugin-auth-v1' && event.data?.action === 'ready' &&
                event.data?.transport === 'desktop') {
              clearTimeout(timer); window.removeEventListener('message', listener); resolve(true);
            }
          };
          window.addEventListener('message', listener);
          window.postMessage({ channel: 'improver-plugin-auth-v1', from: 'admin', action: 'ping' }, location.origin);
        })`);
        await fs.writeFile(path.join(smokeRoot, 'electron-smoke.json'), JSON.stringify(state));
        app.exit(0); return;
      }
    }
  } catch (error) {
    await recordStartup('failed', { error_type: error.code || error.name });
    if (smoke) { console.error(error); app.exit(1); return; }
    await status(tr("Не удалось запустить сервер. Откройте журналы или перезапустите приложение."));
    const result = await dialog.showMessageBox({ type: 'error', title: tr("AI Секретарь"), message: tr("Не удалось запустить службы"),
      detail: error.message, buttons: [tr("Закрыть"), tr("Открыть журналы")], defaultId: 0 });
    if (result.response === 1) await shell.openPath(path.join(services.data, 'logs'));
  } finally { busy = false; }
}
async function stopAndQuit(remove = false) {
  if (busy) return;
  const result = await dialog.showMessageBox({ type: 'question', message: remove ? tr("Удалить фоновые службы?") : tr("Остановить сервер и закрыть приложение?"),
    detail: remove ? tr("Данные и резервные копии сохранятся. Следующий запуск приложения восстановит службы.") :
      tr("Обработка данных и удалённое подключение остановятся. Службы запустятся при следующем входе в систему или запуске приложения."),
    buttons: [tr("Отмена"), remove ? tr("Удалить службы") : tr("Остановить")], cancelId: 0, defaultId: 0 });
  if (result.response !== 1) return;
  busy = true;
  try {
    if (remove) await services.uninstall(); else await services.lock(() => services.stopAll());
    app.quit();
  } catch (error) { dialog.showErrorBox(tr("Не удалось остановить службы"), error.message); }
  finally { busy = false; }
}

if (!app.requestSingleInstanceLock()) app.quit();
else {
  app.on('second-instance', (_event, argv) => {
    if (!isWindows && (argv.includes('--stop-services') || argv.includes('--remove-services'))) {
      void stopAndQuit(argv.includes('--remove-services')); return;
    }
    if (window) { window.show(); window.restore(); window.focus(); if (origin && argv.includes('--settings')) void window.loadURL(`${origin}/admin`); }
    else void start();
    if (!origin && !busy) void start();
  });
  app.on('activate', () => {
    if (!services) return;
    if (window) { window.show(); window.focus(); }
    if (!origin && !busy) void start();
  });
  app.on('before-quit',()=>{quitting=true;desktopNotifications?.destroy();});
  app.on('window-all-closed', () => {if(smoke||quitting||!origin)app.quit();});
  app.whenReady().then(async () => {
    language.configure(app);
    desktopNotifications=new DesktopNotifications({electron,stateFile:path.join(app.getPath('userData'),'notifications.json'),iconPath:path.join(__dirname,'assets/notification-icon.png'),tr,
      open:async item=>{if(!window)await start();if(!window||!origin)return;if(item){const target=notificationURL(origin,item);if(target)await window.loadURL(target);}window.show();if(window.isMinimized())window.restore();window.focus();},
      log:error_type=>{void recordStartup('notification-error',{error_type});}});
    language.registerIPC(electron.ipcMain, () => window?.webContents, internal);
    require('./generated-files.cjs').registerIPC(electron.ipcMain, () => window?.webContents, () => origin, shell, os.tmpdir(), {dialog});
    if (!isWindows && app.isPackaged && process.execPath.startsWith('/Volumes/')) {
      dialog.showErrorBox(tr("Установка AI Секретаря"), tr("Перетащите AI Secretary в папку «Программы», затем запустите его оттуда."));
      app.quit(); return;
    }
    const canWriteClipboard = (contents, permission, requestingURL) =>
      permission === 'clipboard-sanitized-write' && contents === window?.webContents &&
      internal(contents.getURL()) && internal(requestingURL);
    session.defaultSession.setPermissionRequestHandler((contents, permission, callback, details) =>
      callback(canWriteClipboard(contents, permission, details.requestingUrl)));
    session.defaultSession.setPermissionCheckHandler((contents, permission, requestingOrigin) =>
      canWriteClipboard(contents, permission, requestingOrigin));
    const payload = app.isPackaged ? path.join(process.resourcesPath, 'server') : path.join(__dirname, `../../dist/${isLinux ? 'linux' : 'macos'}/payload`);
    services = isWindows ? new WindowsServices({ progress: text => void status(text) }) :
      isLinux ? new LinuxServices({ payload,
        ...(smoke ? { data: smokeRoot, label: process.env.AI_SECRETARY_SMOKE_LABEL } : {}), progress: text => void status(text) }) :
      new Services({ configurationFile: path.join(app.isPackaged ? path.resolve(process.resourcesPath, '../../..') : path.resolve(__dirname, '../..'), 'secretary-config.json'),
        payload, ...(smoke ? { data: smokeRoot, label: process.env.AI_SECRETARY_SMOKE_LABEL } : {}), progress: text => {
          void recordStartup('progress', { message: text }); void status(text);
        } });
    Menu.setApplicationMenu(null);
    require('./context-menu.cjs').installContextMenu(app, Menu, BrowserWindow, tr);
    if (process.platform === 'darwin') {
      // macOS normally dispatches these shortcuts through the application menu.
      app.on('web-contents-created', (_event, contents) => contents.on('before-input-event', (event, input) => {
        if (input.type !== 'keyDown' || !input.meta || input.control || input.alt) return;
        const edit = { KeyA: 'selectAll', KeyC: 'copy', KeyX: 'cut',
          KeyV: input.shift ? 'pasteAndMatchStyle' : 'paste', KeyZ: input.shift ? 'redo' : 'undo' }[input.code];
        if (edit) { event.preventDefault(); contents[edit](); }
        else if (input.code === 'KeyQ') { event.preventDefault(); app.quit(); }
        else if (input.code === 'KeyW') { event.preventDefault(); BrowserWindow.fromWebContents(contents)?.close(); }
      }));
    }
    if (!isWindows && (process.argv.includes('--stop-services') || process.argv.includes('--remove-services'))) {
      await stopAndQuit(process.argv.includes('--remove-services'));
      app.quit(); return;
    }
    await recordStartup('start', { version: app.getVersion(), at_login: process.argv.includes('--login') });
    if (process.platform === 'darwin' && app.isPackaged && !smoke) {
      try { await recordStartup('login-item', await services.installLoginItem(path.resolve(process.resourcesPath, '../..'))); }
      catch (error) { await recordStartup('login-item-failed', { error_type: error.code || error.name }); }
    }
    await start();
  }).catch(error => { dialog.showErrorBox(tr("AI Секретарь"), error.message); app.quit(); });
}

}
