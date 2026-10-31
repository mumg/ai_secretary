(() => {
  'use strict';
  const $ = id => document.getElementById(id), t = globalThis.SecretaryI18n?.t || (s => s);
  if (!$('ryzenAI')) return;
  let busy = false;
  const labels = { unchecked:'Проверка NPU ещё не выполнена', ready:'NPU готов. Активированная модель загрузится при первом запросе.', loaded:'Модель загружена на NPU', loading:'Загрузка модели на NPU', downloading:'Загрузка модели NPU', hardware_missing:'Совместимый NPU XDNA 2 не найден', driver_required:'Установите или обновите драйвер AMD NPU и повторите проверку', runtime_missing:'FastFlowLM отсутствует. Обновите Windows-приложение.', settings_error:'Не удалось прочитать настройки NPU', check_failed:'Не удалось проверить NPU. Проверьте оборудование и драйвер AMD.', load_failed:'Не удалось загрузить модель на NPU. Проверьте драйвер и свободную память.' };
  const text = (tag, value) => { const node = document.createElement(tag); node.textContent = value; return node; };
  async function api(suffix = '', method = 'GET') {
    const response = await fetch('/api/v1/admin/llm/ryzen-ai' + suffix, { method, cache:'no-store', ...(method === 'POST' ? { headers:{'Content-Type':'application/json'}, body:'{}' } : {}) });
    const state = await response.json(); if (!response.ok) throw Error(state.detail || t('Операция с моделью NPU не выполнена')); return state;
  }
  function render(state) {
    $('ryzenAI').hidden = !state.managed; if (!state.managed) return;
    $('ryzenAIStatus').textContent = t(labels[state.state] || 'NPU недоступен') + (state.error ? ' · ' + t(state.error) : '');
    $('ryzenAICheck').disabled = busy || ['loading','downloading','loaded'].includes(state.state);
    $('ryzenAIModels').replaceChildren(...(state.models || []).map(model => {
      const card = text('article',''); card.className='source-card'; card.append(text('h4',model.label),text('p',(model.bytes/1e9).toFixed(1)+' GB'));
      card.append(text('p',t(model.downloading ? 'Загрузка модели NPU' : model.enabled ? 'Подключена' : model.installed ? 'Скачана · не загружена' : 'Не скачана')));
      const actions = model.downloading ? [] : !model.installed ? [['download','Скачать']] : model.enabled ? [['deactivate','Деактивировать']] : [['activate','Подключить'],['delete','Удалить']];
      for (const [action,label] of actions) { const button=text('button',t(label));button.type='button';button.disabled=busy || !state.compatible || state.state==='downloading';button.onclick=()=>void act('/'+encodeURIComponent(model.id)+'/'+action);card.append(button); }
      return card;
    }));
  }
  async function load() { try { render(await api()); } catch (error) { $('ryzenAIStatus').textContent=error.message; } }
  async function act(suffix) {
    if (busy) return; busy=true;$('ryzenAICheck').disabled=true;let failure='';
    try { render(await api(suffix,'POST')); await globalThis.SecretaryLLMRouting?.reload(); }
    catch (error) { failure=error.message; }
    finally { busy=false; await load();if(failure)$('ryzenAIStatus').textContent=failure; }
  }
  $('ryzenAICheck').onclick=()=>void act('/check');
  document.querySelector('[data-panel="analysisConfig"]')?.addEventListener('click',load);
  setInterval(()=>{if ($('analysisConfig')?.classList.contains('active') && !busy) void load();},3000);
  void load();
})();
