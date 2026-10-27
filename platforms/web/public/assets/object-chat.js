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
  function dialogueHTML(messages) {
    return (Array.isArray(messages) ? messages : []).map(message => `<div class="chat-dialogue-message ${message.role === 'user' ? 'question' : 'answer'}">${esc(message.content)}</div>`).join('');
  }
  function suggestionsHTML(suggestions) {
    return (Array.isArray(suggestions) ? suggestions : []).map(choice => `<button type="button" data-quick-reply="${esc(choice.text)}">${esc(choice.label)}</button>`).join('');
  }
  function progressHTML(row) {
    if (['COMPLETED','FAILED'].includes(row.status)) return '';
    const live = row.live || {}, steps = Array.isArray(live.steps) ? live.steps : [];
    const message = item => item.stage === 'waiting_llm' ? tr('Ожидаю свободный слот LLM') : item.message || tr('Ответ готовится на сервере…');
    return `<div class="chat-progress" role="status">${steps.length > 1 ? `<div class="chat-progress-steps">${steps.slice(0,-1).map(step => `<div>${esc(message(step))}</div>`).join('')}</div>` : ''}<div class="chat-progress-title">${esc(message(live))}</div></div>`;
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
      host.innerHTML = `<details><summary>${esc(tr('Чат с AI по объекту'))}</summary><div class="object-chat-messages"></div><form><div class="chat-quick-replies" aria-live="polite"></div><label>${esc(tr('Поручение или вопрос по объекту'))}<textarea name="query" maxlength="8000" required></textarea></label><button>${esc(tr('Отправить'))}</button></form><p class="object-chat-error" role="alert"></p></details>`;
      current = {key, host, selection, session:null, busy:false};
      states.set(key, current);
      const state = current;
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
        const form = event.target, button = form.querySelector('button:not([data-quick-reply])'), query = form.elements.query.value.trim();
        if (!query || button.disabled) return;
        button.disabled = true;
        state.sending = true;
        host.querySelector('.chat-quick-replies').replaceChildren();
        try {
          await ensureSession(state);
          await api('/chat/requests', {session_id:state.session, query});
          if (form.elements.query.value.trim() === query) form.reset();
          await refresh(state);
        } catch (error) { host.querySelector('.object-chat-error').textContent = error.message; }
        finally { button.disabled = false; state.sending = false; }
      };
    }
    container.append(current.host);
  }
  async function ensureSession(state) {
    if (state.session) return;
    const sessions = await api(`/chat/sessions?context_type=${state.selection.kind}&context_id=${encodeURIComponent(state.selection.id)}`);
    state.session = sessions[0]?.id;
    if (!state.session) state.session = (await api('/chat/sessions', {context_type:state.selection.kind, context_id:state.selection.id, title:tr('Чат по объекту')})).id;
  }
  async function refresh(state) {
    if (state.busy || !state.host.isConnected || !state.host.querySelector('details').open) return;
    state.busy = true;
    try {
      await ensureSession(state);
      const rows = await api(`/chat/requests?session_id=${state.session}&limit=100`);
      if (!state.host.isConnected) return;
      const box = state.host.querySelector('.object-chat-messages'), key = JSON.stringify(rows);
      if (box.dataset.value !== key) {
        const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80, scroll = box.scrollTop;
        box.innerHTML = rows.map(row => `<article class="chat-turn"><div class="question">${esc(row.query)}</div>${dialogueHTML(row.messages)}${progressHTML(row)}<div class="object-chat-answer">${esc(row.answer || row.error || row.live?.partial_answer || '')}</div></article>`).join('');
        box.dataset.value = key;
        box.scrollTop = atBottom ? box.scrollHeight : scroll;
      }
      const active = [...rows].reverse().find(row => !['COMPLETED','FAILED'].includes(row.status));
      state.host.querySelector('.chat-quick-replies').innerHTML = suggestionsHTML(state.sending ? [] : active?.suggestions);
      state.host.querySelector('.object-chat-error').textContent = '';
    } catch (error) { state.host.querySelector('.object-chat-error').textContent = error.message; }
    finally { state.busy = false; }
  }
  setInterval(() => { if (!document.hidden && current) void refresh(current); }, 3000);
  window.SecretaryObjectChat = {attach, dialogueHTML, suggestionsHTML};
})();
