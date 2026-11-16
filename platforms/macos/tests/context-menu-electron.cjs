// Explicit native Electron acceptance; no server, database or LLM is started.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { _electron } = require('../../web/node_modules/playwright-core');

(async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'secretary-context-menu-'));
  const env = { ...process.env }; delete env.ELECTRON_RUN_AS_NODE;
  env.SECRETARY_CONTEXT_TEST_ROOT = root;
  let app;
  try {
    app = await _electron.launch({ executablePath: require('../node_modules/electron'),
      args: [path.join(__dirname, 'fixtures/context-menu-app.cjs')], env });
    const page = await app.firstWindow();
    console.log('Electron window ready');
    await page.locator('#answer').waitFor();
    const open = async locator => {
      await app.evaluate(() => { global.contextMenuTest.menu = null; });
      await locator.click({ button: 'right' });
      await app.evaluate(() => { if (!global.contextMenuTest.menu) throw Error('No native context menu'); });
      return app.evaluate(() => global.contextMenuTest.menu.items.map(x => ({ role: x.role, enabled: x.enabled })));
    };
    const choose = role => app.evaluate(async ({ BrowserWindow, Menu }, role) => {
      const menu = global.contextMenuTest.menu, item = menu.items.find(x => x.role?.toLowerCase() === role.toLowerCase());
      if (!item || !item.enabled) throw Error('Unavailable native command: ' + role + ' ' + JSON.stringify(global.contextMenuTest.capabilities));
      const win = BrowserWindow.getFocusedWindow();
      menu.closePopup(win);
      await new Promise(resolve => setTimeout(resolve, 150));
      // macOS dispatches role-based commands through Cocoa, rather than the
      // MenuItem's JS click callback. Exercise that same native action.
      if (process.platform === 'darwin') Menu.sendActionToFirstResponder(role + ':');
      else item.click({}, win, win.webContents);
    }, role);
    const select = async selector => {
      await page.locator(selector).click();
      await page.locator(selector).evaluate(el => {
        const selection = getSelection(); selection.removeAllRanges();
        const range = document.createRange(); range.selectNodeContents(el); selection.addRange(range);
      });
    };
    await select('#answer');
    let items = await open(page.locator('#answer'));
    assert.ok(items.some(x => x.role === 'copy' && x.enabled));
    assert.ok(!items.some(x => x.role === 'paste'));
    await choose('copy');
    console.log('Answer copied through native menu action');
    await page.locator('#composer').click();
    items = await open(page.locator('#composer'));
    assert.ok(items.some(x => x.role === 'paste' && x.enabled));
    await choose('paste');
    assert.equal(await page.locator('#composer').inputValue(), 'Учебный ответ для копирования');
    await page.locator('#composer').click();
    await open(page.locator('#composer')); await choose('selectAll');
    await open(page.locator('#composer')); await choose('cut');
    assert.equal(await page.locator('#composer').inputValue(), '');
    await open(page.locator('#composer')); await choose('undo');
    assert.equal(await page.locator('#composer').inputValue(), 'Учебный ответ для копирования');
    await select('#source'); await open(page.locator('#source')); await choose('copy');
    const inside = page.frameLocator('iframe').locator('#inside');
    await inside.click(); await open(inside); await choose('paste');
    assert.equal(await inside.inputValue(), 'Памятка: проверить сроки и согласовать бюджет.');
    await page.locator('#readonly').click();
    await page.locator('#readonly').evaluate(el => el.select());
    items = await open(page.locator('#readonly'));
    assert.ok(!items.some(x => x.role === 'paste' && x.enabled), 'readonly cannot paste');
    await app.evaluate(({ BrowserWindow }) => global.contextMenuTest.menu?.closePopup(BrowserWindow.getFocusedWindow()));
    console.log('PASS: native right-click menu; copy/paste; cut/undo; source text; iframe; readonly');
  } finally {
    if (app) await app.close();
    fs.rmSync(root, { recursive: true, force: true });
  }
})().catch(error => { console.error(error.message); process.exitCode = 1; });
