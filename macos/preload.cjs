// Sandboxed preload: narrowly scoped native message contracts, no general IPC,
// filesystem, command execution or Node objects are exposed to the web page.
const { ipcRenderer } = require('electron');
const pluginAuthChannel = 'secretary:plugin-auth';
const pluginAuthWebChannel = 'improver-plugin-auth-v1';
if (window === window.top && ['/admin', '/admin/'].includes(location.pathname) &&
    location.protocol === 'http:' && location.hostname === '127.0.0.1') {
  window.addEventListener('message', event => {
    if (event.source !== window || event.origin !== location.origin ||
        event.data?.channel !== pluginAuthWebChannel || event.data?.from !== 'admin') return;
    const { action, flowId, pluginId, authFlowId, authorizationUrl, ticket } = event.data;
    if (['ping', 'start', 'cancel'].includes(action))
      ipcRenderer.send(pluginAuthChannel, { action, flowId, pluginId, authFlowId, authorizationUrl, ticket });
  });
  ipcRenderer.on(pluginAuthChannel, (_event, message) => {
    window.postMessage({ ...message, channel: pluginAuthWebChannel, from: 'desktop' }, location.origin);
  });
}

// Only a validated language enum crosses this channel; the main process also
// checks the exact renderer and main frame before reading/writing preferences.
if (window === window.top && ['/app/', '/app', '/admin', '/admin/'].includes(location.pathname) &&
    location.protocol === 'http:' && location.hostname === '127.0.0.1') {
  const choice = ipcRenderer.sendSync('secretary:language');
  if (['system', 'ru', 'en', 'zh'].includes(choice)) localStorage.setItem('secretary.language', choice);
  window.addEventListener('secretary-language', event => {
    if (['system', 'ru', 'en', 'zh'].includes(event.detail)) ipcRenderer.sendSync('secretary:language', event.detail);
  });
}
