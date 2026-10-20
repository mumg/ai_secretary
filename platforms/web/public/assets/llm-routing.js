(() => {
  'use strict';
  const root = document.getElementById('llmRouting');
  if (!root) return;
  const $ = id => document.getElementById(id);
  const t = globalThis.SecretaryI18n?.t || (value => value);
  const escape = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const parameters = [
    ['context_length','Контекст, токенов',4096,131072,1], ['max_context_length','Предел контекста локальных моделей',4096,131072,1], ['max_output_tokens','Лимит ответа (0 — остаток контекста)',0,131072,1],
    ['temperature','Температура',0,2,.05], ['request_timeout_seconds','Таймаут без данных, секунд',10,1800,1],
    ['max_parallel_requests','Параллельных запросов',1,16,1], ['top_p','Top P',0,1,.05],
    ['top_k','Top K (локальные модели)',0,1000,1], ['repeat_penalty','Штраф повторов (локальные модели)',0,2,.05], ['seed','Seed',-1,2147483647,1],
  ];
  let connections = [], types = [], defaults = {}, editingConnection = null, editingType = null, steps = [], inheritedRoute = false, revision = 0;
  const message = value => { $('llmRoutingStatus').textContent = value; };
  async function api(path, method = 'GET', body) {
    const response = await fetch('/api/v1/admin/llm' + path, {method, cache:'no-store',
      ...(body === undefined ? {} : {headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})});
    if (response.status === 204) return null;
    const value = await response.json();
    if (!response.ok) throw Error(value.detail || t('Не удалось сохранить настройки'));
    return value;
  }
  function fields(container, values = {}, inherited = defaults) {
    const contextLabels={auto:t('Автоматический'),maximum:t('Максимальный')};
    container.innerHTML = `<label>${escape(t('Режим контекста'))}<select data-llm-parameter="context_mode"><option value="">${escape(contextLabels[inherited.context_mode || 'auto'])} (${escape(t('по умолчанию'))})</option><option value="auto" ${values.context_mode==='auto'?'selected':''}>${escape(contextLabels.auto)}</option><option value="maximum" ${values.context_mode==='maximum'?'selected':''}>${escape(contextLabels.maximum)}</option></select></label>` + parameters.map(([key,label,min,max,step]) => `<label><span class="llm-parameter-label">${escape(t(label))}</span><input type="number" data-llm-parameter="${key}" min="${min}" max="${max}" step="${step}" value="${escape(values[key] ?? '')}" placeholder="${escape(inherited[key] ?? t('По умолчанию API'))}"></label>`).join('') +
      `<label class="llm-prompt">${escape(t('Дополнительные требования к ответу'))}<textarea data-llm-parameter="prompt_correction" rows="3" maxlength="4000" placeholder="${escape(inherited.prompt_correction || t('Без дополнительных требований'))}">${escape(values.prompt_correction || '')}</textarea></label>`;
  }
  function readFields(container) {
    const result = {};
    for (const input of container.querySelectorAll('[data-llm-parameter]')) {
      if (!input.reportValidity()) throw Error(t('Проверьте настройки запроса'));
      if (input.value.trim() !== '') result[input.dataset.llmParameter] = (input.tagName === 'TEXTAREA' || input.dataset.llmParameter === 'context_mode') ? input.value.trim() : Number(input.value);
    }
    return result;
  }
  function render() {
    $('llmConnectionList').innerHTML = connections.map(c => {
      const local=c.provider==='llama_cpp'||(c.provider==='ollama'&&/^https?:\/\/(?:localhost|127\.0\.0\.1)(?::|\/|$)/i.test(c.base_url||''));
      const title=local?t('Локальная модель')+' — '+c.model:c.label;
      const details=local?'':`<p>${escape(c.provider)} · ${escape(c.model)}</p><p>${escape(c.base_url)}</p>`;
      const key=local?'':` · ${escape(t(c.api_key_configured ? 'Ключ сохранён' : 'Ключ не настроен'))}`;
      const status=local&&c.enabled?'':`<small>${escape(t(c.enabled ? 'Подключение включено' : 'Подключение выключено'))}${key}</small>`;
      const makeDefault=c.enabled&&!c.is_selected_default?`<button type="button" data-connection-default="${escape(c.id)}">${escape(t('Назначить по умолчанию'))}</button>`:'';
      return `<article class="llm-connection-card${c.is_selected_default?' is-default':''}"><div><strong>${escape(title)}</strong>${details}${status}</div><div class="actions"><button type="button" data-connection-edit="${escape(c.id)}">${escape(t('Изменить'))}</button><button type="button" data-connection-test="${escape(c.id)}">${escape(t('Проверить'))}</button>${makeDefault}<button type="button" data-connection-delete="${escape(c.id)}">${escape(t('Удалить'))}</button></div></article>`;
    }).join('');
    $('llmDefaultHint').hidden=connections.some(c=>c.is_selected_default);
    $('llmAnalysisTypeList').innerHTML = types.map(type => {
      const names = (type.steps || []).map(step => step.connection_id==='default'?t('Модель по умолчанию'):connections.find(c => c.id === step.connection_id)?.label || t('Недоступная модель'));
      return `<article class="llm-analysis-row"><div><strong>${escape(t(type.label))}</strong><p>${escape(names.length ? names.join(' → ') : t('Модель по умолчанию'))}</p>${type.description ? `<small>${escape(type.description)}</small>` : ''}</div><button type="button" data-cascade-edit="${escape(type.id)}">${escape(t('Настроить каскад'))}</button></article>`;
    }).join('');
  }
  async function reload() {
    const [models, registry] = await Promise.all([api('/connections'), api('/analysis-types')]);
    connections = models.items || []; defaults = models.default_settings || {}; types = registry.items || [];
    render();
    if ($('metricModels')) $('metricModels').textContent = connections.length;
  }
  function editConnection(id) {
    editingConnection = connections.find(c => c.id === id) || null;
    revision++;
    const c = editingConnection || {provider:'ollama',base_url:'http://127.0.0.1:11434',enabled:true};
    for (const [field,key] of [['Label','label'],['Provider','provider'],['Url','base_url'],['Model','model']]) $('llmConnection'+field).value = c[key] || '';
    $('llmConnectionKey').value = ''; $('llmConnectionClearKey').checked = false;
    $('llmConnectionEnabled').checked = c.enabled;
    $('llmConnectionModels').replaceChildren(new Option(t('Загрузите список или введите модель вручную'),''));
    fields($('llmConnectionDefaults'), c.settings || {});
    $('llmConnectionForm').hidden = false;
    $('llmConnectionLabel').focus();
    builtinFields();
  }
  function builtinFields(){
    const builtin=$('llmConnectionProvider').value==='llama_cpp';
    for(const id of ['llmConnectionUrl','llmConnectionKey','llmConnectionClearKey']){
      $(id).closest('label').hidden=builtin;$(id).disabled=builtin;
    }
    if(builtin)$('llmConnectionUrl').value='http://127.0.0.1';
  }
  function collectSteps() {
    return [...$('llmCascadeSteps').querySelectorAll('[data-cascade-step]')].map(row => ({
      connection_id:row.querySelector('[data-step-model]').value, settings:readFields(row),
    }));
  }
  function renderSteps() {
    const selected=connections.find(c=>c.is_selected_default);
    const defaultLabel=t('Модель по умолчанию')+' · '+(selected?selected.label+' · '+selected.model:t('Выберите модель'));
    $('llmCascadeSteps').innerHTML = steps.map((step,index) => `<section class="llm-cascade-step" data-cascade-step="${index}"><div class="section-heading"><h4>${escape(t('Попытка'))} ${index+1}</h4><div class="actions"><button type="button" data-step-up="${index}" ${index ? '' : 'disabled'} aria-label="${escape(t('Переместить выше'))}">↑</button><button type="button" data-step-down="${index}" ${index<steps.length-1 ? '' : 'disabled'} aria-label="${escape(t('Переместить ниже'))}">↓</button><button type="button" data-step-remove="${index}">${escape(t('Удалить'))}</button></div></div><label>${escape(t('Модель'))}<select data-step-model>${step.connection_id==='default'||connections.some(c => c.id === step.connection_id) ? '' : `<option selected value="${escape(step.connection_id)}">${escape(t('Недоступная модель'))}</option>`}<option value="default" ${step.connection_id==='default'?'selected':''}>${escape(defaultLabel)}</option>${connections.map(c => `<option value="${escape(c.id)}" ${c.id===step.connection_id?'selected':''}>${escape(c.label)} · ${escape(c.model)}${c.enabled?'':' · '+escape(t('Выключено'))}</option>`).join('')}</select></label><div class="llm-parameter-grid" data-step-settings></div></section>`).join('');
    for (const [index,row] of [...$('llmCascadeSteps').children].entries()) {
      const connection = connections.find(c => c.id === steps[index].connection_id) || (steps[index].connection_id==='default'?selected:null);
      fields(row.querySelector('[data-step-settings]'),steps[index].settings,{...defaults,...connection?.settings,...editingType?.default_settings,...readFields($('llmTypeDefaults'))});
    }
    $('llmCascadeAdd').disabled = steps.length >= 8;
  }
  function editCascade(id) {
    editingType = types.find(type => type.id===id); if (!editingType) return;
    $('llmCascadeTitle').textContent = t(editingType.label);
    fields($('llmTypeDefaults'),editingType.settings,{...defaults,...editingType.default_settings});
    inheritedRoute = !(editingType.steps || []).length;
    steps = inheritedRoute ? [{connection_id:'default',settings:{}}] : structuredClone(editingType.steps);
    renderSteps(); $('llmCascadeForm').hidden = false; $('llmCascadeForm').scrollIntoView?.({block:'center'});
  }
  $('llmConnectionAdd').addEventListener('click',() => editConnection(null));
  $('llmConnectionCancel').addEventListener('click',() => {revision++;$('llmConnectionForm').hidden=true;$('llmConnectionKey').value='';});
  for (const id of ['llmConnectionUrl','llmConnectionProvider','llmConnectionKey','llmConnectionClearKey']) $(id).addEventListener('input',() => {revision++;$('llmConnectionModels').replaceChildren(new Option(t('Загрузите список или введите модель вручную'),''));});
  $('llmConnectionProvider').addEventListener('change',() => {
    revision++; $('llmConnectionKey').value=''; $('llmConnectionClearKey').checked=false;
    const urls={ollama:'http://127.0.0.1:11434',openai:'https://api.openai.com/v1',lmstudio:'http://127.0.0.1:1234/v1'};
    $('llmConnectionUrl').value=urls[$('llmConnectionProvider').value] || '';
    builtinFields();
  });
  $('llmConnectionModels').addEventListener('change',() => {if ($('llmConnectionModels').value) $('llmConnectionModel').value=$('llmConnectionModels').value;});
  $('llmConnectionDiscover').addEventListener('click',async () => {
    const token = ++revision;
    try {
      message(t('Загрузка списка моделей…'));
      const result = await api('/models','POST',{connection_id:editingConnection?.id || '',provider:$('llmConnectionProvider').value,base_url:$('llmConnectionUrl').value.trim(),api_key:$('llmConnectionKey').value.trim(),clear_api_key:$('llmConnectionClearKey').checked});
      if (token!==revision) return;
      $('llmConnectionModels').replaceChildren(new Option(t('Выберите модель'),''),...(result.models || []).map(name => new Option(name,name)));
      message(result.models?.length ? t('Список моделей загружен') : t('Сервер не вернул моделей. Можно указать название вручную.'));
    } catch(error) {if(token===revision) message(error.message);}
  });
  $('llmConnectionForm').addEventListener('submit',async event => {
    event.preventDefault();
    try {
      if (!$('llmConnectionForm').reportValidity()) return;
      const body={label:$('llmConnectionLabel').value.trim(),provider:$('llmConnectionProvider').value,base_url:$('llmConnectionUrl').value.trim(),model:$('llmConnectionModel').value.trim(),api_key:$('llmConnectionKey').value.trim(),clear_api_key:$('llmConnectionClearKey').checked,enabled:$('llmConnectionEnabled').checked,settings:readFields($('llmConnectionDefaults'))};
      await api('/connections'+(editingConnection ? '/'+encodeURIComponent(editingConnection.id) : ''),editingConnection?'PUT':'POST',body);
      revision++; $('llmConnectionForm').hidden=true; $('llmConnectionKey').value=''; await reload(); message(t('Подключение модели сохранено'));
    } catch(error) {message(error.message);}
  });
  root.addEventListener('click',async event => {
    const target=event.target.closest('button'); if (!target) return;
    try {
      if (target.dataset.connectionEdit) editConnection(target.dataset.connectionEdit);
      if (target.dataset.cascadeEdit) editCascade(target.dataset.cascadeEdit);
      if (target.dataset.connectionTest) {target.disabled=true;message(t('Проверка модели…'));await api('/connections/'+encodeURIComponent(target.dataset.connectionTest)+'/test','POST',{});message(t('Модель отвечает'));}
      if (target.dataset.connectionDefault) {target.disabled=true;const result=await api('/connections/'+encodeURIComponent(target.dataset.connectionDefault)+'/default','POST',{});window.dispatchEvent(new CustomEvent('local-llm-selected',{detail:result}));await reload();message(t('Модель назначена по умолчанию'));}
      if (target.dataset.connectionDelete) {await api('/connections/'+encodeURIComponent(target.dataset.connectionDelete),'DELETE');await reload();message(t('Подключение модели удалено'));}
      if (target.dataset.stepRemove!==undefined) {steps=collectSteps();steps.splice(Number(target.dataset.stepRemove),1);renderSteps();}
      for (const [attr,delta] of [['stepUp',-1],['stepDown',1]]) if (target.dataset[attr]!==undefined) {
        steps=collectSteps();const i=Number(target.dataset[attr]);[steps[i],steps[i+delta]]=[steps[i+delta],steps[i]];renderSteps();
      }
    } catch(error) {message(error.message);} finally {if(target.dataset.connectionTest||target.dataset.connectionDefault) target.disabled=false;}
  });
  root.addEventListener('change',event => {if (event.target.matches('[data-step-model], #llmTypeDefaults input, #llmTypeDefaults textarea')) {try {steps=collectSteps();renderSteps();}catch(error){message(error.message);}}});
  $('llmCascadeAdd').addEventListener('click',() => {try {steps=collectSteps();if(steps.length<8)steps.push({connection_id:'default',settings:{}});renderSteps();}catch(error){message(error.message);}});
  $('llmCascadeReset').addEventListener('click',() => {inheritedRoute=true;steps=[{connection_id:'default',settings:{}}];renderSteps();});
  $('llmCascadeCancel').addEventListener('click',() => {$('llmCascadeForm').hidden=true;});
  $('llmCascadeForm').addEventListener('submit',async event => {
    event.preventDefault();
    try {const selected=collectSteps();const inherit=inheritedRoute && selected.length===1 && selected[0].connection_id==='default' && Object.keys(selected[0].settings).length===0;await api('/analysis-types/'+encodeURIComponent(editingType.id),'PUT',{steps:inherit?[]:selected,settings:readFields($('llmTypeDefaults'))});$('llmCascadeForm').hidden=true;await reload();message(t('Каскад анализа сохранён'));}
    catch(error){message(error.message);}
  });
  globalThis.SecretaryLLMRouting={reload};
  reload().catch(error => message(error.message));
})();
