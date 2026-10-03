'use strict';
const { contextBridge, ipcRenderer } = require('electron');
contextBridge.exposeInMainWorld('SecretaryConnection', {
  importFile: () => ipcRenderer.invoke('import-connection')
});
