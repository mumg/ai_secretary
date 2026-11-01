(() => {
  'use strict';
  const tr = window.SecretaryI18n?.t || (s => s);
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  async function api(path, body) {
    const response = await fetch('/api/v1' + path, body ? {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)} : {});
    const value = await response.json();
    if (!response.ok) throw Error(value.detail || response.status);
    return value;
  }
  function messageMarkdown(value, role) {
    const core = window.SecretaryCore;
    const render = role === 'user' ? core?.markdown : core?.chatMarkdown;
    return render ? render(value) : esc(value);
  }
  function dialogueHTML(messages) {
    return (Array.isArray(messages) ? messages : []).map(message => `<div class="chat-dialogue-message markdown ${message.role === 'user' ? 'question' : 'answer'}">${messageMarkdown(message.content, message.role)}</div>`).join('');
  }
  function suggestionsHTML(suggestions) {
    return (Array.isArray(suggestions) ? suggestions : []).map(choice => `<button type="button" data-quick-reply="${esc(choice.text)}">${esc(choice.label)}</button>`).join('');
  }
  function elapsedText(start, now = Date.now()) {
    const seconds = Math.max(0, Math.floor((now - start) / 1000));
    const hours = Math.floor(seconds / 3600), minutes = Math.floor(seconds % 3600 / 60), rest = seconds % 60;
    return (hours ? String(hours).padStart(2, '0') + ':' : '') + String(minutes).padStart(2, '0') + ':' + String(rest).padStart(2, '0');
  }
  const pausedClocks = new Map();
  function workStateHTML(row) {
    if (['COMPLETED', 'FAILED'].includes(row.status)) return '';
    const live = row.live || {};
    let state = row.work_state || live.work_state;
    if (row.control_state === 'PAUSED') state = 'paused';
    else if (row.control_state === 'INPUT_PENDING') state = 'working';
    if (!state) state = live.stage === 'waiting_llm' ? 'waiting_model' : row.status === 'PENDING' ? 'queued' : 'working';
    const labels = {working:tr('Работаю…'), queued:tr('В очереди…'), paused:tr('Приостановлено'), waiting_user:tr('Ожидаю вашего ответа'), waiting_model:tr('Ожидаю модель…'), waiting:tr('Ожидаю…')};
    if (!labels[state]) state = 'working';
    const start = Date.parse(row.created_at || live.created_at || '');
    const key = row.id || String(start);
    let end = Date.now();
    if (state === 'paused') {
      const stopped = Date.parse(row.updated_at || live.updated_at || '');
      end = Number.isFinite(stopped) ? stopped : pausedClocks.get(key) ?? end;
      pausedClocks.set(key, end);
    } else pausedClocks.delete(key);
    const ticking = state === 'paused' ? '' : ` data-chat-elapsed-start="${start}"`;
    const clock = Number.isFinite(start) ? `<span aria-hidden="true">·</span><time class="chat-elapsed"${ticking} aria-live="off" title="${esc(tr('Время с начала запроса'))}">${elapsedText(start, end)}</time>` : '';
    return `<div class="chat-work-state" data-chat-work-state="${state}"><span class="chat-work-dot" aria-hidden="true"></span><span>${esc(labels[state])}</span>${clock}</div>`;
  }
  function tickElapsed() {
    if (document.hidden) return;
    for (const clock of document.querySelectorAll('[data-chat-elapsed-start]')) {
      const start = Number(clock.dataset.chatElapsedStart);
      if (Number.isFinite(start)) clock.textContent = elapsedText(start);
    }
  }
  const expandedProgress = new Set();
  document.addEventListener('toggle', event => {
    const panel = event.target;
    if (!panel.matches?.('details[data-chat-progress-id]') || !panel.isConnected) return;
    if (panel.open) expandedProgress.add(panel.dataset.chatProgressId);
    else expandedProgress.delete(panel.dataset.chatProgressId);
  }, true);
  function progressHTML(row) {
    if (['COMPLETED','FAILED'].includes(row.status)) return '';
    const live = row.live || {}, steps = Array.isArray(live.steps) ? live.steps : [];
    const message = item => item.stage === 'waiting_llm' ? tr('Ожидаю свободный слот LLM') : item.message || tr('Ответ готовится на сервере…');
    const full = message(live).trim(), firstLine = full.split(/\r?\n/)[0];
    const title = firstLine.length > 160 ? firstLine.slice(0, 157).trimEnd() + '…' : firstLine;
    const history = steps.map(message).filter((text, i, all) => text && text !== all[i - 1]);
    if (history.at(-1) === full) history.pop();
    if (title !== full) history.push(full);
    const sources = Array.isArray(live.sources) ? live.sources : [];
    const id = String(row.id || '');
    const details = history.length || sources.length ? `<details class="chat-progress-details" data-chat-progress-id="${esc(id)}"${id && expandedProgress.has(id) ? ' open' : ''}><summary>${esc(tr('Подробности'))}</summary><div class="chat-progress-detail-body">${history.length ? `<div class="chat-progress-steps">${history.map(text => `<div>${esc(text)}</div>`).join('')}</div>` : ''}${sources.length ? `<div class="chat-progress-sources">${sources.map(source => `<div>${esc(source.key || '')} · ${esc(source.source_label || tr('База знаний'))} · ${esc(source.title || tr('Без названия'))}</div>`).join('')}</div>` : ''}</div></details>` : '';
    return `<div class="chat-progress"><div role="status">${workStateHTML(row)}<div class="chat-progress-title">${esc(title)}</div></div>${details}</div>`;
  }
  const states = new Map();
  let current = null;
  function attach(container, selection) {
    if (!selection || !['result','task','delegation','review','thread'].includes(selection.kind)) { current = null; return; }
    const key = selection.kind + ':' + selection.id;
    current = states.get(key);
    if (!current) {
      const host = document.createElement('section');
      host.className = 'object-chat';
      host.innerHTML = `<details><summary>${esc(tr('Чат с AI по объекту'))}</summary><div class="object-chat-messages"></div><form><div class="chat-quick-replies" aria-live="polite"></div><label>${esc(tr('Поручение или вопрос по объекту'))}<textarea name="query" maxlength="262144" required></textarea></label><div class="object-chat-actions"><button type="submit">${esc(tr('Отправить'))}</button><button type="button" data-object-chat-reset>${esc(tr('Сбросить'))}</button></div></form><p class="object-chat-error" role="alert"></p></details>`;
      current = {key, host, selection, session:null, pollRevision:null, revision:0};
      states.set(key, current);
      const state = current;
      const reset = host.querySelector('[data-object-chat-reset]'), send = host.querySelector('button[type="submit"]');
      reset.onclick = async () => {
        if (state.resetting || state.sending) return;
        state.resetting = true;
        state.revision++;
        reset.disabled = send.disabled = true;
        try {
          if (state.sessionPromise) await state.sessionPromise.catch(() => {});
          const session = await api('/chat/sessions/reset', {context_type:state.selection.kind, context_id:state.selection.id});
          state.session = session.id;
          const box = host.querySelector('.object-chat-messages');
          for (const panel of box.querySelectorAll('[data-chat-progress-id]')) expandedProgress.delete(panel.dataset.chatProgressId);
          box.replaceChildren();
          delete box.dataset.value;
          host.querySelector('.chat-quick-replies').replaceChildren();
          host.querySelector('form').reset();
          host.querySelector('.object-chat-error').textContent = '';
          host.querySelector('textarea').focus({preventScroll:true});
        } catch (error) { host.querySelector('.object-chat-error').textContent = error.message; }
        finally { state.resetting = false; reset.disabled = send.disabled = false; }
      };
      host.querySelector('details').addEventListener('toggle', () => { if (host.querySelector('details').open) void refresh(state); });
      host.querySelector('.chat-quick-replies').onclick = event => {
        const button = event.target.closest('[data-quick-reply]');
        if (!button || state.sending) return;
        const form = host.querySelector('form');
        form.elements.query.value = button.dataset.quickReply;
        form.requestSubmit();
      };
      host.querySelector('form').onsubmit = async event => {
        event.preventDefault();
        const form = event.target, button = form.querySelector('button:not([data-quick-reply])'), query = form.elements.query.value;
        if (!query.trim() || button.disabled || state.resetting || state.sending) return;
        button.disabled = true;
        state.sending = true;
        reset.disabled = true;
        host.querySelector('.chat-quick-replies').replaceChildren();
        try {
          await ensureSession(state);
          await api('/chat/requests', {session_id:state.session, query});
          if (form.elements.query.value === query) form.reset();
          await refresh(state);
        } catch (error) { host.querySelector('.object-chat-error').textContent = error.message; }
        finally { button.disabled = false; state.sending = false; reset.disabled = false; }
      };
    }
    container.append(current.host);
  }
  async function ensureSession(state) {
    if (state.session) return;
    if (state.sessionPromise) return state.sessionPromise;
    const revision = state.revision;
    state.sessionPromise = (async () => {
      const sessions = await api(`/chat/sessions?context_type=${state.selection.kind}&context_id=${encodeURIComponent(state.selection.id)}`);
      if (revision !== state.revision) return;
      const session = sessions[0] || await api('/chat/sessions', {context_type:state.selection.kind, context_id:state.selection.id, title:tr('Чат по объекту')});
      if (revision === state.revision) state.session = session.id;
    })();
    try { await state.sessionPromise; } finally { state.sessionPromise = null; }
  }
  async function refresh(state) {
    if (state.pollRevision === state.revision || state.resetting || !state.host.isConnected || !state.host.querySelector('details').open) return;
    const revision = state.revision;
    state.pollRevision = revision;
    try {
      await ensureSession(state);
      if (revision !== state.revision) return;
      const rows = await api(`/chat/requests?session_id=${state.session}&limit=100`);
      if (!state.host.isConnected || revision !== state.revision) return;
      const box = state.host.querySelector('.object-chat-messages'), key = JSON.stringify(rows);
      if (box.dataset.value !== key) {
        const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80, scroll = box.scrollTop;
        box.innerHTML = rows.map(row => `<article class="chat-turn"><div class="question markdown">${messageMarkdown(row.query, 'user')}</div>${dialogueHTML(row.messages)}${progressHTML(row)}<div class="object-chat-answer markdown">${messageMarkdown(row.answer || row.error || row.live?.partial_answer || '', 'assistant')}</div></article>`).join('');
        box.dataset.value = key;
        box.scrollTop = atBottom ? box.scrollHeight : scroll;
      }
      const active = [...rows].reverse().find(row => !['COMPLETED','FAILED'].includes(row.status));
      state.host.querySelector('.chat-quick-replies').innerHTML = suggestionsHTML(state.sending ? [] : active?.suggestions);
      state.host.querySelector('.object-chat-error').textContent = '';
    } catch (error) { if (revision === state.revision) state.host.querySelector('.object-chat-error').textContent = error.message; }
    finally { if (state.pollRevision === revision) state.pollRevision = null; }
  }
  setInterval(() => { if (!document.hidden && current) void refresh(current); }, 3000);
  setInterval(tickElapsed, 1000);
  window.SecretaryObjectChat = {attach, dialogueHTML, suggestionsHTML, workStateHTML, tickElapsed, progressHTML};
})();
