(() => {
  'use strict';
  const root = document.getElementById('llmRouting');
  if (!root) return;
  const $ = id => document.getElementById(id);
  const t = globalThis.SecretaryI18n?.t || (value => value);
  const escape = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const parameters = [
    ['temperature','Температура',0,2,.05], ['request_timeout_seconds','Таймаут без данных, секунд',10,1800,1],
    ['max_parallel_requests','Параллельных запросов',1,16,1], ['top_p','Top P',0,1,.05],
    ['top_k','Top K (локальные модели)',0,1000,1], ['repeat_penalty','Штраф повторов (локальные модели)',0,2,.05], ['seed','Seed',-1,2147483647,1],
    ['thinking','Рассуждения модели: 1 — включить, 0 — выключить, пусто — по типу запроса',0,1,1],
    ['server_context_length','Окно контекста сервера, токенов (если сервер его не сообщает)',4096,4194304,1],
  ];
  let connections = [], types = [], defaults = {}, editingConnection = null, revision = 0, editorContext = null, saving = false;
  const pendingRoutes=new Map();
  let loadRevision=0;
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
    container.innerHTML = parameters.map(([key,label,min,max,step]) => `<label><span class="llm-parameter-label">${escape(t(label))}</span><input type="number" data-llm-parameter="${key}" min="${min}" max="${max}" step="${step}" value="${escape(values[key] ?? '')}" placeholder="${escape(inherited[key] ?? t('По умолчанию API'))}"></label>`).join('');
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
      const local=['llama_cpp','fastflowlm'].includes(c.provider)||(c.provider==='ollama'&&/^https?:\/\/(?:localhost|127\.0\.0\.1)(?::|\/|$)/i.test(c.base_url||''));
      const title=c.provider==='fastflowlm'?'Ryzen AI NPU — '+c.model:local?t('Локальная модель')+' — '+c.model:c.label;
      const details=local?'':`<p>${escape(c.provider)} · ${escape(c.model)}</p><p>${escape(c.base_url)}</p>`;
      const key=local?'':` · ${escape(t(c.api_key_configured ? 'Ключ сохранён' : 'Ключ не настроен'))}`;
      const status=local&&c.enabled?'':`<small>${escape(t(c.enabled ? 'Подключение включено' : 'Подключение выключено'))}${key}</small>`;
      const makeDefault=c.enabled&&!c.is_selected_default?`<button type="button" data-connection-default="${escape(c.id)}">${escape(t('Назначить по умолчанию'))}</button>`:'';
      return `<article class="llm-connection-card${c.is_selected_default?' is-default':''}"><div><strong>${escape(title)}</strong>${details}${status}</div><div class="actions"><button type="button" data-connection-edit="${escape(c.id)}">${escape(t('Изменить'))}</button><button type="button" data-connection-test="${escape(c.id)}">${escape(t('Проверить'))}</button>${makeDefault}<button type="button" data-connection-delete="${escape(c.id)}">${escape(t('Удалить'))}</button></div></article>`;
    }).join('');
    $('llmDefaultHint').hidden=connections.some(c=>c.is_selected_default);
    renderRoutes();
  }
  function routeOptions(current) {
    const selected=connections.find(c=>c.is_selected_default);
    return (current!=='default'&&!connections.some(c=>c.id===current)?`<option selected disabled value="${escape(current)}">${escape(t('Недоступная модель'))}</option>`:'')+
      `<option value="default" ${current==='default'?'selected':''}>${escape(t('Модель по умолчанию'))}${selected?' · '+escape(selected.label+' · '+selected.model):''}</option>`+
      connections.filter(c=>c.id!=='default').map(c=>`<option value="${escape(c.id)}" ${c.id===current?'selected':''} ${!c.enabled?'disabled':''}>${escape(c.label)} · ${escape(c.model)}${c.enabled?'':' · '+escape(t('Выключено'))}</option>`).join('');
  }
  function renderRoutes() {
    $('llmAnalysisTypeList').innerHTML=types.map(type=>{
      const pending=pendingRoutes.get(type.id),id=pending?.next || type.connection_id || 'default';
      return `<tr data-request-type="${escape(type.id)}"><td><strong>${escape(t(type.label))}</strong>${type.description?`<small>${escape(type.description)}</small>`:''}</td><td><select data-route-model="${escape(type.id)}" aria-label="${escape(t('Модель для типа запроса {0}').replace('{0}',t(type.label)))}" ${pending?'disabled':''}>${routeOptions(id)}</select><small data-route-status role="status" aria-live="polite">${pending?escape(t('Сохранение…')):''}</small></td></tr>`;
    }).join('');
  }
  function routeControl(id){return [...root.querySelectorAll('[data-route-model]')].find(node=>node.dataset.routeModel===id);}

  async function reload() {
    const token=++loadRevision;
    const [models, registry] = await Promise.all([api('/connections'), api('/analysis-types')]);
    if(token!==loadRevision)return;
    connections = models.items || []; defaults = models.default_settings || {}; types = registry.items || [];
    render();
  }
  function editConnection(id, context = null) {
    editorContext=context;
    editingConnection = connections.find(c => c.id === id) || null;
    revision++;
    const c = editingConnection || {provider:'ollama',base_url:'http://127.0.0.1:11434',enabled:true};
    for (const [field,key] of [['Label','label'],['Provider','provider'],['Url','base_url']]) $('llmConnection'+field).value = c[key] || '';
    $('llmConnectionKey').value = ''; $('llmConnectionClearKey').checked = false;
    $('llmConnectionEnabled').checked = c.enabled;
    $('llmConnectionModels').replaceChildren(new Option(t('Загрузите список моделей'),''));
    if (c.model) { $('llmConnectionModels').add(new Option(c.model,c.model)); $('llmConnectionModels').value=c.model; }
    fields($('llmConnectionDefaults'), c.settings || {});
    $('llmConnectionForm').hidden = false;
    if (context?.makeDefault && !editingConnection) $('llmConnectionLabel').value=t('Модель по умолчанию');
    $('llmConnectionLabel').focus();
    builtinFields();
  }
  function builtinFields(){
    const builtin=['llama_cpp','fastflowlm'].includes($('llmConnectionProvider').value);
    for(const id of ['llmConnectionUrl','llmConnectionKey','llmConnectionClearKey']){
      $(id).closest('label').hidden=builtin;$(id).disabled=builtin;
    }
    if(builtin)$('llmConnectionUrl').value='http://127.0.0.1';
  }
  $('llmConnectionAdd').addEventListener('click',() => editConnection(null));
  function closeEditor() {revision++;editorContext=null;$('llmConnectionForm').hidden=true;$('llmConnectionKey').value='';}
  $('llmConnectionCancel').addEventListener('click',closeEditor);
  for (const id of ['llmConnectionUrl','llmConnectionProvider','llmConnectionKey','llmConnectionClearKey']) $(id).addEventListener('input',() => {revision++;$('llmConnectionModels').replaceChildren(new Option(t('Загрузите список моделей'),''));});
  $('llmConnectionProvider').addEventListener('change',() => {
    revision++; $('llmConnectionModels').replaceChildren(new Option(t('Загрузите список моделей'),'')); $('llmConnectionKey').value=''; $('llmConnectionClearKey').checked=false;
    const provider=$('llmConnectionProvider').value;
    const urls={ollama:'http://127.0.0.1:11434',vllm:'http://127.0.0.1:8000/v1',llama_cpp_external:'http://127.0.0.1:8080/v1',openai:'https://api.openai.com/v1',lmstudio:'http://127.0.0.1:1234/v1'};
    if (!editingConnection || !['vllm','llama_cpp_external'].includes(provider)) $('llmConnectionUrl').value=urls[provider] || '';
    builtinFields();
  });
  $('llmConnectionDiscover').addEventListener('click',async () => {
    const token = ++revision;
    try {
      message(t('Загрузка списка моделей…'));
      const result = await api('/models','POST',{connection_id:editingConnection?.id || '',provider:$('llmConnectionProvider').value,base_url:$('llmConnectionUrl').value.trim(),api_key:$('llmConnectionKey').value.trim(),clear_api_key:$('llmConnectionClearKey').checked});
      if (token!==revision) return;
      const selected = $('llmConnectionModels').value;
      $('llmConnectionModels').replaceChildren(new Option(t('Выберите модель'),''),...(result.models || []).map(name => new Option(name,name)));
      if ((result.models || []).includes(selected)) $('llmConnectionModels').value=selected;
      message(result.models?.length ? t('Список моделей загружен') : t('Сервер не вернул моделей. Проверьте подключение и обновите список.'));
    } catch(error) {if(token===revision) message(error.message);}
  });
  $('llmConnectionForm').addEventListener('submit',async event => {
    event.preventDefault();
    if (saving || !$('llmConnectionForm').reportValidity()) return;
    saving=true;const submit=$('llmConnectionForm').querySelector('[type="submit"]');submit.disabled=true;
    const context=editorContext;
    try {
      const body={label:$('llmConnectionLabel').value.trim(),provider:$('llmConnectionProvider').value,base_url:$('llmConnectionUrl').value.trim(),model:$('llmConnectionModels').value,api_key:$('llmConnectionKey').value.trim(),clear_api_key:$('llmConnectionClearKey').checked,enabled:$('llmConnectionEnabled').checked,settings:readFields($('llmConnectionDefaults'))};
      const saved=await api('/connections'+(editingConnection ? '/'+encodeURIComponent(editingConnection.id) : ''),editingConnection?'PUT':'POST',body);
      editingConnection=saved;revision++;$('llmConnectionKey').value='';
      if(context?.makeDefault){const selected=await api('/connections/'+encodeURIComponent(saved.id)+'/default','POST',{});window.dispatchEvent(new CustomEvent('local-llm-selected',{detail:{...selected,editorSave:true}}));}
      await reload();message(t('Подключение модели сохранено'));
      const verified=context?.onSaved?await context.onSaved():true;
      if(verified!==false)closeEditor();
    } catch(error) {message(error.message);} finally {saving=false;submit.disabled=false;}
  });
  root.addEventListener('click',async event => {
    const target=event.target.closest('button'); if (!target) return;
    try {
      if (target.dataset.connectionEdit) editConnection(target.dataset.connectionEdit);
      if (target.dataset.connectionTest) {target.disabled=true;message(t('Проверка модели…'));await api('/connections/'+encodeURIComponent(target.dataset.connectionTest)+'/test','POST',{});message(t('Модель отвечает'));}
      if (target.dataset.connectionDefault) {target.disabled=true;const result=await api('/connections/'+encodeURIComponent(target.dataset.connectionDefault)+'/default','POST',{});window.dispatchEvent(new CustomEvent('local-llm-selected',{detail:result}));await reload();message(t('Модель назначена по умолчанию'));}
      if (target.dataset.connectionDelete) {await api('/connections/'+encodeURIComponent(target.dataset.connectionDelete),'DELETE');await reload();message(t('Подключение модели удалено'));}

    } catch(error) {message(error.message);} finally {if(target.dataset.connectionTest||target.dataset.connectionDefault) target.disabled=false;}
  });
  root.addEventListener('change',async event=>{
    const select=event.target.closest('select[data-route-model]');if(!select)return;
    const id=select.dataset.routeModel,type=types.find(item=>item.id===id);if(!type||pendingRoutes.has(id))return;
    const previous=type.connection_id || 'default',next=select.value;
    if(next===previous)return;
    ++loadRevision;pendingRoutes.set(id,{next});select.disabled=true;
    const status=select.closest('td').querySelector('[data-route-status]');status.textContent=t('Сохранение…');status.classList.remove('error');
    let error;
    try{
      await api('/analysis-types/'+encodeURIComponent(id),'PUT',{connection_id:next,settings:type.settings || {}});
      ++loadRevision;const current=types.find(item=>item.id===id);if(current)current.connection_id=next;
    }catch(failure){error=failure;}
    finally{
      pendingRoutes.delete(id);
      const current=routeControl(id);if(current){current.disabled=false;current.value=error?previous:next;const state=current.closest('td').querySelector('[data-route-status]');state.textContent=error?error.message:t('Сохранено');state.classList.toggle('error',!!error);}
      if(error)message(error.message);
    }
  });
  globalThis.SecretaryLLMRouting={reload,closeEditor,async editDefault(context={}){await reload();editConnection(connections.find(c=>c.is_selected_default)?.id || null,context);}};
  reload().catch(error => message(error.message));
})();
