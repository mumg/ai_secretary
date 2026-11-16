'use strict';

// Native editing commands use the clicked frame and its actual edit flags.
// This does not expose clipboard access to renderer JavaScript.
function installContextMenu(app, Menu, BrowserWindow, tr) {
  app.on('web-contents-created', (_event, contents) => {
    contents.on('context-menu', (_event, params) => {
      if (contents.isDestroyed()) return;
      const owner = BrowserWindow.fromWebContents(contents);
      if (!owner || owner.isDestroyed?.()) return;
      const flags = params.editFlags || {};
      const item = (role, label, enabled) => ({ role, label: tr(label), enabled: Boolean(enabled) });
      let template;
      if (params.isEditable) {
        template = [
          item('undo', 'Отменить действие', flags.canUndo),
          item('redo', 'Повторить действие', flags.canRedo),
          { type: 'separator' },
          item('cut', 'Вырезать', flags.canCut),
          item('copy', 'Копировать', flags.canCopy),
          item('paste', 'Вставить', flags.canPaste),
          item('pasteAndMatchStyle', 'Вставить без форматирования', flags.canPaste),
          { type: 'separator' },
          item('selectAll', 'Выделить всё', flags.canSelectAll),
        ];
      } else if (params.selectionText) {
        template = [item('copy', 'Копировать', flags.canCopy),
          item('selectAll', 'Выделить всё', flags.canSelectAll)];
      } else {
        return;
      }
      Menu.buildFromTemplate(template).popup({ window: owner,
        ...(params.frame ? { frame: params.frame } : {}),
        ...(params.menuSourceType ? { sourceType: params.menuSourceType } : {}),
      });
    });
  });
}

module.exports = { installContextMenu };
