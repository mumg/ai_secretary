'use strict';
const { contextBridge, ipcRenderer } = require('electron');
contextBridge.exposeInMainWorld('SecretaryConnection', {
  importFile: () => ipcRenderer.invoke('import-connection'),
  themePreference: ipcRenderer.sendSync('theme:get'),
  saveTheme: value => ipcRenderer.invoke('theme:set', value)
});

if(window===window.top&&location.protocol==='http:'&&location.hostname==='127.0.0.1'&&['/app/','/app'].includes(location.pathname))contextBridge.exposeInMainWorld('SecretaryDesktopNotifications',Object.freeze({native:true}));
