'use strict';
const { contextBridge, ipcRenderer } = require('electron');
contextBridge.exposeInMainWorld('SecretaryConnection', {
  importFile: () => ipcRenderer.invoke('import-connection'),
  themePreference: ipcRenderer.sendSync('theme:get'),
  saveTheme: value => ipcRenderer.invoke('theme:set', value)
});
