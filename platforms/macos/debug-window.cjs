'use strict';
function debugWindowOptions(url, origin) {
  try {
    const target = new URL(url);
    const keys = [...target.searchParams.keys()];
    const history = target.searchParams.get('errors') === '1' && keys.length === new Set(keys).size &&
      keys.every(key => key === 'errors' || key === 'request_id') &&
      (!target.searchParams.has('request_id') || /^[1-9]\d*$/.test(target.searchParams.get('request_id')));
    if (!origin || target.origin !== origin || target.pathname !== '/app/chat-debug' || target.username || target.password || target.hash || (target.search && !history)) return null;
    return { width: 1100, height: 820, minWidth: 600, minHeight: 400, title: history ? 'Ошибки LLM' : 'Отладка LLM',
      webPreferences: { nodeIntegration: false, contextIsolation: true, sandbox: true, webSecurity: true, webviewTag: false } };
  } catch { return null; }
}
module.exports = { debugWindowOptions };
