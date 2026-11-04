'use strict';
const { app, BrowserWindow, dialog, ipcMain, Menu, nativeTheme, safeStorage, shell } = require('electron');
const { spawn } = require('node:child_process');
const fs = require('node:fs/promises');
const path = require('node:path');
const notificationsModule=app.isPackaged?require('./desktop-notifications.cjs'):require('../macos/desktop-notifications.cjs');

let window, bridge, origin,desktopNotifications,quitting=false;
const connectionPath = () => path.join(app.getPath('userData'), 'connection.enc');
const appearancePath = () => path.join(app.getPath('userData'), 'appearance.json');
const themeChoices = new Set(['system', 'light', 'dark']);
let themePreference = 'dark';
let themeWrite = Promise.resolve();
async function loadAppearance() {
  try {
    const saved = JSON.parse(await fs.readFile(appearancePath(), 'utf8'));
    if (themeChoices.has(saved.theme)) themePreference = saved.theme;
  } catch { /* Use the default until the user selects a theme. */ }
}
function saveTheme(value) {
  if (!themeChoices.has(value)) throw Error('Unsupported theme');
  themeWrite = themeWrite.catch(() => {}).then(async () => {
    await fs.mkdir(app.getPath('userData'), { recursive: true, mode: 0o700 });
    await fs.writeFile(appearancePath() + '.tmp', JSON.stringify({ theme: value }), { mode: 0o600 });
    await fs.rename(appearancePath() + '.tmp', appearancePath());
    themePreference = value;
    return value;
  });
  return themeWrite;
}
const secureStorageAvailable = () => safeStorage.isEncryptionAvailable() &&
  (process.platform !== 'linux' || safeStorage.getSelectedStorageBackend() !== 'basic_text');
const webDir = () => app.isPackaged ? path.join(process.resourcesPath, 'web') : path.resolve(__dirname, '../web/public');
const binary = () => app.isPackaged
  ? path.join(process.resourcesPath, 'bin', process.platform === 'win32' ? 'secretary-light-bridge.exe' : 'secretary-light-bridge')
  : path.join(__dirname, 'bin', process.platform === 'win32' ? 'secretary-light-bridge.exe' : 'secretary-light-bridge');

async function stopBridge() {
  desktopNotifications?.stop();
  if (bridge) { bridge.kill(); bridge = null; }
  origin = null;
}
async function startBridge(data) {
  await stopBridge();
  let parsed;
  try { parsed = JSON.parse(data); }
  catch { throw Error('Некорректный файл подключения'); }
  if (parsed.version !== 1 || typeof parsed.gateway !== 'string' || !parsed.gateway.startsWith('https://') || typeof parsed.id !== 'string')
    throw Error('Неподдерживаемый файл подключения');
  const child = spawn(binary(), ['--web-dir', webDir()], { stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
  bridge = child;
  child.stdin.end(data);
  const address = await new Promise((resolve, reject) => {
    let output = '', failure = '';
    const timer = setTimeout(() => reject(Error('Локальный интерфейс не запустился')), 15000);
    const done = (err, value) => { clearTimeout(timer); child.stdout.removeAllListeners('data'); child.stderr.removeAllListeners('data'); child.removeAllListeners('exit'); child.removeAllListeners('error'); err ? reject(err) : resolve(value); };
    child.stdout.on('data', chunk => {
      output += chunk.toString();
      if (output.length > 1024) return done(Error('Некорректный ответ локального интерфейса'));
      const line = output.split('\n')[0].trim();
      if (output.includes('\n')) done(null, line);
    });
    child.stderr.on('data', chunk => { failure = (failure + chunk.toString()).slice(-2000); });
    child.once('exit', () => done(Error(failure || 'Локальный интерфейс не запустился')));
    child.once('error', err => done(err));
  });
  if (!/^http:\/\/127\.0\.0\.1:\d+\/app\/\?connect=[a-f0-9]{64}$/.test(address)) { child.kill(); throw Error('Некорректный адрес локального интерфейса'); }
  origin = new URL(address).origin;
  child.once('exit', () => { if (bridge === child) { desktopNotifications?.stop(); bridge = null; origin = null; if (window && !window.isDestroyed()) void window.loadFile(path.join(__dirname, 'connect.html')); } });
  await window.loadURL(address);
  if(!process.argv.includes('--secretary-smoke-test'))void desktopNotifications.start(origin).catch(()=>{});
}
async function importConnection() {
  const selected = await dialog.showOpenDialog(window, { properties: ['openFile'], filters: [{ name: 'AI Secretary connection', extensions: ['secretary-connection'] }] });
  if (selected.canceled || !selected.filePaths.length) return { ok: false };
  try {
    if (!secureStorageAvailable()) throw Error('Защищённое хранилище системы недоступно');
    const stat = await fs.stat(selected.filePaths[0]);
    if (stat.size < 100 || stat.size > 65536) throw Error('Некорректный размер файла подключения');
    const data = await fs.readFile(selected.filePaths[0], 'utf8');
    await startBridge(data);
    await fs.mkdir(app.getPath('userData'), { recursive: true, mode: 0o700 });
    const target = connectionPath();
    await fs.writeFile(target + '.tmp', safeStorage.encryptString(data), { mode: 0o600 });
    await fs.rename(target + '.tmp', target);
    return { ok: true };
  } catch (err) {
    await stopBridge();
    await window.loadFile(path.join(__dirname, 'connect.html'));
    return { ok: false, error: err.message };
  }
}
function createWindow() {
  const dark = themePreference === 'dark' || (themePreference === 'system' && nativeTheme.shouldUseDarkColors);
  window = new BrowserWindow({ width: 1320, height: 900, minWidth: 800, minHeight: 600, show: false,
    title: 'AI Secretary Remote', backgroundColor: dark ? '#101824' : '#f4f7f7',
    webPreferences: { preload: path.join(__dirname, 'preload.cjs'), nodeIntegration: false, contextIsolation: true, sandbox: true, webSecurity: true } });
  window.once('ready-to-show', () => window.show());
  window.on('close',event=>{if(!quitting&&origin&&!process.argv.includes('--secretary-smoke-test')){event.preventDefault();window.hide();}});
  window.webContents.setWindowOpenHandler(({ url }) => {
    if (origin && url.startsWith(origin + '/app/')) void window.loadURL(url);
    else if (/^(https:|mailto:)/.test(url)) void shell.openExternal(url);
    return { action: 'deny' };
  });
  window.webContents.on('will-navigate', (event, url) => {
    if (origin && url.startsWith(origin + '/app/')) return;
    if (url === `file://${path.join(__dirname, 'connect.html')}`) return;
    event.preventDefault();
    if (/^(https:|mailto:)/.test(url)) void shell.openExternal(url);
  });
  window.webContents.on('will-attach-webview', event => event.preventDefault());
  return window.loadFile(path.join(__dirname, 'connect.html'));
}
if (!app.requestSingleInstanceLock()) app.quit();
else {
  app.whenReady().then(async () => {
    await loadAppearance();
    desktopNotifications=new notificationsModule.DesktopNotifications({electron:require('electron'),stateFile:path.join(app.getPath('userData'),'notifications.json'),iconPath:app.isPackaged?path.join(__dirname,'notification-icon.png'):path.join(__dirname,'../macos/assets/notification-icon.png'),appId:'net.muratov.secretary.remote',
      open:async item=>{if(!window)await createWindow();if(item&&origin){const target=notificationsModule.notificationURL(origin,item);if(target)await window.loadURL(target);}window.show();if(window.isMinimized())window.restore();window.focus();}});
    ipcMain.handle('import-connection', importConnection);
    ipcMain.on('theme:get', event => { event.returnValue = themePreference; });
    ipcMain.handle('theme:set', (_event, value) => saveTheme(value));
    Menu.setApplicationMenu(Menu.buildFromTemplate([{ label: 'Подключение', submenu: [
      { label: 'Заменить файл подключения…', click: () => { void importConnection().then(result => {
        if (result.error) dialog.showErrorBox('Не удалось подключиться', result.error);
      }); } },
      { role: 'quit' }
    ] }]));
    await createWindow();
    if (process.argv.includes('--secretary-smoke-test')) {
      try {
        const target = process.env.AI_SECRETARY_REMOTE_SMOKE_DIR;
        if (!target) throw Error('Smoke directory is required');
        const resource = await fs.stat(binary());
        const page = await fs.stat(path.join(webDir(), 'app.html'));
        if (!resource.isFile() || !page.isFile()) throw Error('Remote resources are missing');
        const title = await window.webContents.executeJavaScript('document.title');
        if (!title || !window.webContents.getURL().endsWith('/connect.html')) throw Error('Connection window did not load');
        await fs.writeFile(path.join(target, 'remote-smoke.json'), JSON.stringify({ title, bridge: true, web: true }));
        app.quit();
      } catch (err) { console.error(err); app.exit(1); }
      return;
    }
    try {
      if (secureStorageAvailable()) {
        const encrypted = await fs.readFile(connectionPath());
        await startBridge(safeStorage.decryptString(encrypted));
      }
    } catch { await stopBridge(); await window.loadFile(path.join(__dirname, 'connect.html')); }
  });
  app.on('before-quit', () => {quitting=true;desktopNotifications?.destroy();void stopBridge();});
  app.on('activate', () => {if(window){window.show();window.focus();}else void createWindow();});
}
