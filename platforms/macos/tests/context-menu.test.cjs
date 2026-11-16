const { test } = require('node:test');
const assert = require('node:assert/strict');
const { EventEmitter } = require('node:events');
const { createRequire } = require('node:module');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function startupEditing() {
  const main = path.join(__dirname, '../main.cjs');
  const source = fs.readFileSync(main, 'utf8');
  const app = new EventEmitter(), contents = new EventEmitter();
  const owner = {}, popups = [];
  const Menu = { setApplicationMenu() {}, buildFromTemplate(template) {
    return { popup(options) { popups.push({ template, options }); } };
  } };
  contents.isDestroyed = () => false;
  const context = { require: createRequire(main), app, Menu, BrowserWindow: { fromWebContents: () => owner }, process: { platform: 'darwin' }, tr: x => x };
  const start = source.indexOf('    Menu.setApplicationMenu(null);');
  const end = source.indexOf("    if (!isWindows && (process.argv.includes('--stop-services')", start);
  assert.ok(start >= 0 && end > start, 'desktop startup editing seam');
  vm.runInNewContext(source.slice(start, end), context);
  app.emit('web-contents-created', {}, contents);
  return { app, contents, owner, popups };
}

test('desktop right click opens editing menu for composer and selection', () => {
  for (const editable of [true, false]) {
    const { contents, owner, popups } = startupEditing();
    contents.emit('context-menu', {}, { isEditable: editable, selectionText: 'Учебный текст', editFlags: { canUndo: true, canRedo: false, canCut: editable, canCopy: true, canPaste: editable, canSelectAll: true } });
    assert.equal(popups.length, 1, 'right click must show a native menu');
    assert.equal(popups[0].options.window, owner);
    const items = popups[0].template;
    assert.ok(items.some(x => x.role === 'copy' && x.enabled));
    assert.ok(items.some(x => x.role === 'selectAll'));
    assert.equal(items.some(x => x.role === 'paste'), editable);
  }
});

test('editing menu respects permissions and the clicked frame', () => {
  const { contents, popups } = startupEditing(), frame = {};
  contents.emit('context-menu', {}, { isEditable: true, selectionText: '', frame, menuSourceType: 'mouse', editFlags: { canPaste: true } });
  const { template, options } = popups[0];
  assert.equal(options.frame, frame);
  assert.equal(options.sourceType, 'mouse');
  for (const role of ['undo', 'redo', 'cut', 'copy', 'selectAll']) assert.equal(template.find(x => x.role === role).enabled, false, role);
  assert.equal(template.find(x => x.role === 'paste').enabled, true);
  assert.equal(template.find(x => x.role === 'pasteAndMatchStyle').enabled, true);
});

test('blank pages and destroyed contents do not open an editing menu', () => {
  const { contents, popups } = startupEditing();
  contents.emit('context-menu', {}, { isEditable: false, selectionText: '', editFlags: {} });
  contents.isDestroyed = () => true;
  contents.emit('context-menu', {}, { isEditable: true, editFlags: { canPaste: true } });
  assert.equal(popups.length, 0);
});

test('secondary windows get their own context-menu handler', () => {
  const { app, popups } = startupEditing();
  const secondary = new EventEmitter(); secondary.isDestroyed = () => false;
  app.emit('web-contents-created', {}, secondary);
  secondary.emit('context-menu', {}, { isEditable: true, editFlags: { canPaste: true } });
  assert.equal(popups.length, 1);
});

test('all full desktop packages include the editing module', () => {
  for (const platform of ['macos', 'windows', 'linux']) {
    const config = require(path.join(__dirname, '../../', platform, 'electron-builder.cjs'));
    assert.ok(config.files.includes('context-menu.cjs'), platform);
  }
});
