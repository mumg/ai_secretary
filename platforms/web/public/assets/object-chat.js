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
    return (Array.isArray(messages) ? messages : []).filter(message => !message.is_operation).map(message => `<div data-chat-message-at="${esc(message.created_at || '')}" class="chat-dialogue-message markdown ${message.role === 'user' ? 'question' : 'answer'}">${messageMarkdown(message.content, message.role)}</div>`).join('');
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
  function workStateHTML(row, persistent = false) {
    const terminal = ['COMPLETED', 'FAILED'].includes(row.status);
    if (terminal && !persistent) return '';
    const live = row.live || {};
    let state = row.work_state || live.work_state;
    if (terminal) state = row.status === 'COMPLETED' ? 'complete' : row.control_state === 'CANCELLED' ? 'cancelled' : 'failed';
    else if (row.control_state === 'PAUSED') state = 'paused';
    else if (row.control_state === 'INPUT_PENDING') state = 'working';
    if (!state) state = live.stage === 'waiting_llm' ? 'waiting_model' : row.status === 'PENDING' ? 'queued' : 'working';
    const labels = {working:tr('Работаю…'), queued:tr('В очереди…'), paused:tr('Приостановлено'), waiting_user:tr('Ожидаю вашего ответа'), waiting_model:tr('Ожидаю модель…'), waiting:tr('Ожидаю…')};
    if (persistent) Object.assign(labels, {working:tr('Работаю'), waiting_user:tr('Ожидание ответа'), complete:tr('Завершено'), failed:tr('Ошибка'), cancelled:tr('Отменено')});
    if (!labels[state]) state = 'working';
    const start = Date.parse(row.created_at || live.created_at || '');
    const key = row.id || String(start);
    let end = Date.now();
    if (terminal) {
      const stopped = Date.parse(row.completed_at || live.completed_at || row.updated_at || live.updated_at || '');
      end = Number.isFinite(stopped) ? stopped : start;
    } else if (state === 'paused') {
      const stopped = Date.parse(row.updated_at || live.updated_at || '');
      end = Number.isFinite(stopped) ? stopped : pausedClocks.get(key) ?? end;
      pausedClocks.set(key, end);
    } else pausedClocks.delete(key);
    const ticking = terminal || state === 'paused' ? '' : ` data-chat-elapsed-start="${start}"`;
    const clock = Number.isFinite(start) ? `<span aria-hidden="true">·</span><time class="chat-elapsed"${ticking} aria-live="off" title="${esc(tr('Время с начала запроса'))}">${elapsedText(start, end)}</time>` : '';
    return `<div class="chat-work-state" data-chat-work-state="${state}">${persistent ? statusIcon(state) : '<span class="chat-work-dot" aria-hidden="true"></span>'}<span>${esc(labels[state])}</span>${clock}</div>`;
  }
  function statusIcon(state) {
    const shape = {
      working:'<path d="M5 3h14M5 21h14M7 3v4l10 10v4M17 3v4L7 17v4"/>',
      complete:'<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>',
      failed:'<circle cx="12" cy="12" r="9"/><path d="M12 7v6M12 17h.01"/>',
      cancelled:'<circle cx="12" cy="12" r="9"/><path d="m9 9 6 6m0-6-6 6"/>',
      paused:'<path d="M9 5v14M15 5v14"/>',
      waiting_user:'<path d="M21 11.5a8.4 8.4 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.4 8.4 0 0 1-3.8-.9L3 21l1.9-5.7a8.4 8.4 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.4 8.4 0 0 1 3.8-.9H13a8.5 8.5 0 0 1 8 8v.5Z"/>'
    }[state] || '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>';
    return `<svg class="chat-status-icon${state === 'working' ? ' chat-hourglass' : ''}" viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${shape}</svg>`;
  }
  // Compact stepper of the accepted execution plan: done, current and
  // pending steps followed by the result flag. Titles stay in tooltips.
  function planProgressHTML(progress, compact = false) {
    const fmt = (text, ...args) => String(tr(text, ...args)).replace(/\{(\d+)\}/g, (match, index) => args[index] ?? match);
    const steps = Array.isArray(progress?.steps) ? progress.steps : [];
    if (!steps.length) return '';
    const names = {done:tr('выполнен'), current:tr('выполняется'), pending:tr('ожидает'), failed:tr('ошибка')};
    const icons = {
      done:'<path d="m4.5 8.2 2.3 2.3 4.7-5"/>',
      failed:'<path d="M8 4.5v4.2M8 11.2h.01"/>',
      current:'<circle cx="8" cy="8" r="2.4" fill="currentColor" stroke="none"/>'
    };
    const node = (state, label, body, agent = false) => `<li class="chat-plan-step" data-state="${esc(state)}"${agent ? ' data-kind="agent"' : ''} title="${esc(label)}" aria-label="${esc(label)}"><svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">${body || ''}</svg></li>`;
    const items = steps.map((step, index) => node(names[step.state] ? step.state : 'pending', fmt('Шаг {0} из {1}: {2} — {3}', index + 1, steps.length, step.title || '', names[step.state] || names.pending), step.kind === 'agent' && step.state === 'current' ? '<rect x="6" y="6" width="4" height="4" fill="currentColor" stroke="none"/>' : icons[step.state], step.kind === 'agent'));
    const result = ['done', 'current', 'stopped'].includes(progress.result) ? progress.result : 'pending';
    const resultName = {done:tr('цель достигнута'), current:tr('проверка результата'), stopped:tr('остановлено'), pending:tr('ожидает')}[result];
    items.push(node(`result-${result}`, fmt('Итог: {0}', resultName), '<path d="M5.5 12.5v-9m0 .6h5.2l-1.2 2 1.2 2H5.5"/>'));
    const current = steps.find(step => step.state === 'current') || steps.find(step => step.state === 'failed');
    const done = steps.filter(step => step.state === 'done').length;
    const caption = current ? current.title : result === 'done' ? tr('Все шаги выполнены') : result === 'current' ? tr('Проверка результата') : '';
    if (compact) return `<div class="chat-plan chat-plan-compact" role="group" aria-label="${esc(fmt('Ход плана: выполнено {0} из {1}', done, steps.length))}"><ol class="chat-plan-track">${items.join('')}</ol></div>`;
    return `<div class="chat-plan" role="group" aria-label="${esc(fmt('Ход плана: выполнено {0} из {1}', done, steps.length))}"><ol class="chat-plan-track">${items.join('')}</ol><span class="chat-plan-count">${done}/${steps.length}</span>${caption ? `<span class="chat-plan-caption" title="${esc(caption)}">${esc(caption)}</span>` : ''}</div>`;
  }
  function durationHTML(row) {
    if (!['COMPLETED','FAILED'].includes(row.status)) return '';
    const start=Date.parse(row.created_at || ''), end=Date.parse(row.completed_at || row.updated_at || '');
    return Number.isFinite(start) && Number.isFinite(end) ? `<span aria-hidden="true"> · </span><time class="chat-elapsed" title="${esc(tr('Время с начала запроса'))}">${elapsedText(start,end)}</time>` : '';
  }
  const operationVerbs = {
    создать:'Создаю', сформировать:'Формирую', подготовить:'Готовлю', построить:'Строю',
    найти:'Ищу', искать:'Ищу', подобрать:'Подбираю', выбрать:'Выбираю', прочитать:'Читаю', читать:'Читаю',
    получить:'Получаю', извлечь:'Извлекаю', проверить:'Проверяю', обновить:'Обновляю',
    сохранить:'Сохраняю', добавить:'Добавляю', удалить:'Удаляю', изменить:'Изменяю',
    открыть:'Открываю', закрыть:'Закрываю', запустить:'Запускаю', остановить:'Останавливаю',
    выполнить:'Выполняю', отправить:'Отправляю', запросить:'Запрашиваю', дождаться:'Ожидаю',
    ожидать:'Ожидаю', продолжить:'Продолжаю', отменить:'Отменяю', согласовать:'Согласовываю',
    подключить:'Подключаю', загрузить:'Загружаю', скачать:'Скачиваю', установить:'Устанавливаю',
    преобразовать:'Преобразую', конвертировать:'Конвертирую', отрисовать:'Отрисовываю',
    нарисовать:'Рисую', рассчитать:'Рассчитываю', обработать:'Обрабатываю',
    просмотреть:'Просматриваю', зарегистрировать:'Регистрирую', сканировать:'Сканирую',
    индексировать:'Индексирую', синхронизировать:'Синхронизирую', очистить:'Очищаю'
  };
  function operationText(value) {
    return String(value || '').split(/\r?\n/).map(line => line.trim()
      .replace(/^(?:(?:Выполняю|Получен результат|Шаг остановлен|Готовлю вызов|Готовлю действие|Executing|Result received|Step stopped|Preparing call|Preparing action|正在执行|已收到结果|步骤已停止|正在准备调用|正在准备操作)\s*[:：]\s*)+/iu, '')
      .replace(/^[\p{L}]+/u, verb => operationVerbs[verb.toLocaleLowerCase('ru')] || verb)
    ).filter(Boolean).join('\n');
  }
  // The stepper replaces the server's "preparing the step" label.
  const stepLabel = /^(?:Готовлю шаг|Preparing the step|正在准备步骤)\s*[:：]\s*/u;
  function composerStatusHTML(row) {
    if (!row) return '';
    const live=row.live || {};
    const message = operationText(live.stage === 'waiting_llm' ? tr('Ожидаю свободный слот LLM') : live.message || row.error || '');
    const history=(Array.isArray(live.steps)?live.steps:[]).map(step=>operationText(step.stage==='waiting_llm'?tr('Ожидаю свободный слот LLM'):step.message)).filter(Boolean);
    if (message && history.at(-1)!==message) history.push(message);
    const sources=Array.isArray(live.sources)?live.sources:[];
    const id=String(row.id || '');
    const details=history.length || sources.length ? `<details class="chat-progress-details" data-chat-progress-id="${esc(id)}"${expandedProgress.has(id)?' open':''}><summary>${esc(tr('Подробности'))}</summary><div class="chat-progress-detail-body"><div class="chat-progress-title">${esc(history.at(-1)||'')}</div>${history.slice(0,-1).map(text=>`<div>${esc(text)}</div>`).join('')}${sources.map(source=>`<div>${esc(source.key||'')} · ${esc(source.source_label||tr('База знаний'))} · ${esc(source.title||tr('Без названия'))}</div>`).join('')}</div></details>` : '';
    const progress = live.plan_progress || row.plan_progress;
    const plan = planProgressHTML(progress, true);
    const agent = progress?.active_agent;
    const owner = progress?.steps?.findIndex(step => step.kind === 'agent' && step.state === 'current') ?? -1;
    const hasBranch = owner >= 0 && Array.isArray(agent?.steps) && agent.steps.length > 0 && !['COMPLETED','FAILED','CANCELLED'].includes(row.status);
    const branch = hasBranch ? `<div class="chat-agent-plan" style="--agent-index:${owner}">${planProgressHTML(agent, true)}</div>` : '';
    const tracks = plan ? `<div class="chat-plan-rails"><div class="chat-plan-lanes">${plan}${branch}</div></div>` : '';
    const shown = plan ? message.replace(stepLabel, '') : message;
    const operation = shown ? `<span class="chat-current-operation" title="${esc(shown)}">${esc(shown.split('\n')[0])}</span>` : '';
    const assignment = hasBranch ? `<span class="chat-agent-assignment" title="${esc(agent.title)}">${esc(agent.title)}</span>` : '';
    return `<div class="chat-status-line" data-request-id="${esc(id)}"><div role="status"${plan ? ' class="chat-tracking-status"' : ''}>${workStateHTML(row,true)}${tracks}${operation}${assignment}</div>${details}</div>`;
  }
  function renderComposerStatus(host, row) {
    const previous = host.querySelector('.chat-plan-rails');
    const offset = previous?.scrollLeft || 0;
    const oldFocus = previous?.dataset.focus;
    host.innerHTML = composerStatusHTML(row);
    const rails = host.querySelector('.chat-plan-rails');
    if (!rails) return;
    const active = rails.querySelector('.chat-agent-plan [data-state="current"]') || rails.querySelector('[data-state="current"], [data-state="result-current"], [data-state="result-done"]');
    const owner = rails.querySelector('.chat-plan-lanes > .chat-plan [data-state="current"]');
    rails.dataset.focus = JSON.stringify([row.id, owner?.title, active?.title]);
    rails.scrollLeft = offset;
    if (!active || oldFocus === rails.dataset.focus) return;
    const marker = active.querySelector('svg').getBoundingClientRect();
    const view = rails.getBoundingClientRect();
    if (marker.right + 4 > view.right) rails.scrollLeft += marker.right + 4 - view.right;
    else if (marker.left - 4 < view.left) rails.scrollLeft += marker.left - 4 - view.left;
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
    if ((live.plan_progress || row.plan_progress)?.steps?.length) return composerStatusHTML(row);
    const message = item => operationText(item.stage === 'waiting_llm' ? tr('Ожидаю свободный слот LLM') : item.message || tr('Ответ готовится на сервере…'));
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
  window.SecretaryObjectChat = {attach, dialogueHTML, suggestionsHTML, workStateHTML, tickElapsed, progressHTML, composerStatusHTML, renderComposerStatus, durationHTML, planProgressHTML};
})();
