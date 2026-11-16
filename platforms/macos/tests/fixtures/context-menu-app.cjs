'use strict';
const { app, BrowserWindow, Menu, clipboard, ClipboardItem } = require('electron');
const path = require('node:path');
const fs = require('node:fs');
const { installContextMenu } = require('../../context-menu.cjs');

process.on('uncaughtException', error => { console.error(error.stack); app.exit(1); });
const root = process.env.SECRETARY_CONTEXT_TEST_ROOT;
if (!root || !path.isAbsolute(root)) throw Error('Isolated context-menu test root required');
fs.mkdirSync(path.join(root, 'electron'), { recursive: true });
app.setPath('userData', path.join(root, 'electron'));
app.whenReady().then(async () => {
  // Snapshot all formats in memory only. Electron 44 uses asynchronous
  // ClipboardItems; no clipboard data is logged or written to artifacts.
  const saved = await Promise.all((await clipboard.read()).map(async item =>
    new ClipboardItem(Object.fromEntries(await Promise.all(item.types.map(async type => [type, await item.getType(type)]))))));
  let restoring = false;
  app.on('before-quit', event => {
    if (restoring) return;
    event.preventDefault(); restoring = true;
    const restored = saved.length ? clipboard.write(saved) : Promise.resolve(clipboard.clear());
    void restored.finally(() => app.quit());
  });
  global.contextMenuTest = { menu: null, popup: null };
  const build = Menu.buildFromTemplate.bind(Menu);
  Menu.buildFromTemplate = template => {
    const menu = build(template);
    // Show the real OS popup, then dismiss it so Chromium automation can
    // continue. Commands below still use the real native MenuItems.
    const popup = menu.popup.bind(menu);
    menu.popup = options => {
      global.contextMenuTest.popup = options;
      popup(options);
      setTimeout(() => menu.closePopup(options.window), 100);
    };
    global.contextMenuTest.menu = menu;
    return menu;
  };
  Menu.setApplicationMenu(null);
  installContextMenu(app, Menu, BrowserWindow, x => x);
  app.on('web-contents-created', (_event, contents) => contents.on('context-menu', (_e, params) => {
    global.contextMenuTest.capabilities = { isEditable: params.isEditable, selectionLength: params.selectionText.length, ...params.editFlags };
  }));
  const win = new BrowserWindow({ width: 800, height: 600,
    title: 'AI Secretary — context menu check',
    webPreferences: { nodeIntegration: false, contextIsolation: true, sandbox: true } });
  await win.loadURL('data:text/html;charset=utf-8,' + encodeURIComponent(`<!doctype html><html lang="ru"><body>
    <p id="answer">Учебный ответ для копирования</p>
    <textarea id="composer" aria-label="Вопрос" rows="4" cols="60"></textarea>
    <pre id="source">Памятка: проверить сроки и согласовать бюджет.</pre>
    <input id="readonly" readonly value="Неизменяемый учебный текст">
    <iframe srcdoc='<input id="inside" aria-label="Редактор">'></iframe>
    </body></html>`));
  app.focus({ steal: true }); win.focus(); win.webContents.focus();
}).catch(error => { console.error(error.stack); app.exit(1); });
app.on('window-all-closed', () => app.quit());
