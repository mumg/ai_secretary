(() => {
  'use strict';
  const key = 'secretary.theme';
  const choices = ['system', 'light', 'dark'];
  const read = () => {
    const remote = globalThis.SecretaryConnection?.themePreference;
    if (choices.includes(remote)) return remote;
    try { return localStorage.getItem(key) || 'dark'; } catch { return 'dark'; }
  };
  let preference = choices.includes(read()) ? read() : 'dark';
  const media = matchMedia('(prefers-color-scheme: dark)');
  const resolved = () => preference === 'system' ? (media.matches ? 'dark' : 'light') : preference;
  const apply = () => {
    const theme = resolved();
    document.documentElement.dataset.theme = theme;
    const meta = document.querySelector('meta[name="color-scheme"]');
    if (meta) meta.content = theme;
  };
  const api = {
    get preference() { return preference; },
    get theme() { return resolved(); },
    setTheme(value) {
      if (!choices.includes(value)) return;
      preference = value;
      try { localStorage.setItem(key, value); } catch { /* Storage may be unavailable. */ }
      globalThis.SecretaryConnection?.saveTheme?.(value)?.catch?.(() => {});
      apply();
      document.querySelectorAll('[data-theme-settings] select').forEach(select => { select.value = value; });
    }
  };
  globalThis.SecretaryTheme = api;
  apply();
  const mount = () => {
    const tr = globalThis.SecretaryI18n?.t || (value => value);
    for (const host of document.querySelectorAll('[data-theme-settings]')) {
      const label = document.createElement('label');
      label.textContent = tr('Тема') + ' ';
      const select = document.createElement('select');
      select.setAttribute('aria-label', tr('Тема'));
      for (const [value, title] of [['system', tr('Как в системе')], ['light', tr('Светлая')], ['dark', tr('Тёмная')]]) {
        const option = document.createElement('option');
        option.value = value;
        option.textContent = title;
        select.append(option);
      }
      select.value = preference;
      select.addEventListener('change', () => api.setTheme(select.value));
      label.append(select);
      host.replaceChildren(label);
    }
  };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', mount, {once: true});
  else mount();
  media.addEventListener?.('change', () => { if (preference === 'system') apply(); });
  window.addEventListener('storage', event => {
    if (event.key !== key) return;
    preference = choices.includes(event.newValue) ? event.newValue : 'dark';
    apply();
    document.querySelectorAll('[data-theme-settings] select').forEach(select => { select.value = preference; });
  });
})();
