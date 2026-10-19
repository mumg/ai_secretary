(() => {
  'use strict';
  const $ = id => document.getElementById(id), t = globalThis.SecretaryI18n?.t || (s => s);
  if (!$('localModels')) return;
  let busy = false;
  async function api(path, method='GET', body) {
    const r = await fetch('/api/v1/admin'+path, {method,cache:'no-store',headers:{'Content-Type':'application/json'},...(body ? {body:JSON.stringify(body)} : {})});
    const data = await r.json(); if(!r.ok)throw Error(data.detail || t('Операция с локальной моделью не выполнена'));return data;
  }
  const text = (tag, value) => { const node=document.createElement(tag);node.textContent=value;return node; };
  function button(action, label, model) {
    const node=text('button',t(label));node.type='button';node.dataset.model=model;node.dataset.action=action;node.disabled=busy;return node;
  }
  function render(state, registry) {
    $('localModels').dataset.generationManaged=String(!!state.managed);
    $('localModels').hidden=!state.managed&&$('localModels').dataset.embeddingManaged!=='true';
    $('localModelsStatus').hidden=!state.managed;
    $('localModelsList').hidden=!state.managed;
    if(!state.managed)return;
    const a=state.acceleration, runtime=state.runtime_acceleration;
    if(runtime){
      const labels={gpu:'Работает на GPU',cpu_fallback:'Используется CPU после проверки GPU',recovering:'Возврат на GPU',idle:'Модели не загружены',cpu_requested:'Выбран режим CPU',gpu_unconfirmed:'GPU не подтверждён'};
      $('localModelsStatus').textContent='llama.cpp · '+t(labels[runtime.state]||'GPU не подтверждён')+' · '+t('Движков на GPU: {0} из {1}').replace('{0}',runtime.gpu_engines||0).replace('{1}',runtime.running_engines||0);
    }else $('localModelsStatus').textContent=a ? t('Ускорение')+': '+a.backend.toUpperCase()+(a.gpu_layers != null ? ' · '+a.gpu_layers+'/'+(a.total_layers || '?')+' '+t('слоёв на GPU') : '')+(a.fallback_reason ? ' · '+t('Используется CPU после проверки GPU') : '') : '';
    const connections=registry.items||[];
    const defaultConnection=connections.find(c=>c.is_selected_default);
    const nodes=(state.models||[]).map(model=>{
      const downloading=model.state==='downloading';
      const active=state.loaded_model===model.id;
      const connected=connections.some(c=>c.provider==='llama_cpp'&&c.model===model.id);
      const selected=defaultConnection?.provider==='llama_cpp'&&defaultConnection.model===model.id;
      const card=document.createElement('article');card.className='source-card local-model-card';
      card.dataset.state=downloading?'downloading':active?'active':model.installed?'installed':'missing';
      card.append(text('h4',model.label),text('p',(model.bytes/1073741824).toFixed(1)+' GB · '+model.license));
      card.append(text('p',downloading ? t('Загрузка')+': '+Math.round(100*(model.downloaded||0)/model.bytes)+'%' : active?t('Загружена в память'):model.installed?t('Скачана · не загружена'):t('Не скачана')));
      if(connected||selected){const tags=document.createElement('div');tags.className='source-tags';if(connected)tags.append(text('span',t('Подключена')));if(selected)tags.append(text('span',t('По умолчанию')));card.append(tags);}
      if(model.error)card.append(text('p',t(model.error)));
      const actions=document.createElement('div');actions.className='card-actions';
      if(downloading)actions.append(button('cancel','Отменить загрузку',model.id));
      else if(!model.installed)actions.append(button('download','Скачать',model.id));
      else {
        actions.append(button(active?'deactivate':'activate',active?'Деактивировать':'Активировать',model.id));
        if(!selected)actions.append(button('default','Назначить по умолчанию',model.id));
        if(!active)actions.append(button('delete','Удалить',model.id));
      }
      card.append(actions);return card;
    });
    $('localModelsList').replaceChildren(...nodes);
  }
  async function load(){
    try {const state=await api('/llm/local-models');const registry=state.managed?await api('/llm/connections'):{};render(state,registry);}
    catch(error){$('localModelsStatus').textContent=error.message;}
  }
  $('localModelsList').onclick=async event=>{
    const target=event.target.closest('button[data-model]');if(!target||busy)return;
    busy=true;target.disabled=true;const {model,action}=target.dataset;let failure='';
    try {
      if(action==='activate'||action==='default'){
        await api('/llm/local-models/'+encodeURIComponent(model)+'/activate','POST',{});
        if(action==='default'){
          const registry=await api('/llm/connections');
          const connection=(registry.items||[]).find(c=>c.enabled&&c.provider==='llama_cpp'&&c.model===model);
          if(!connection)throw Error(t('Подключение модели недоступно'));
          const result=await api('/llm/connections/'+encodeURIComponent(connection.id)+'/default','POST',{});
          window.dispatchEvent(new CustomEvent('local-llm-selected',{detail:result}));
        }
        await globalThis.SecretaryLLMRouting?.reload();
      }else await api('/llm/local-models/'+encodeURIComponent(model)+'/'+action,'POST',{});
    }catch(error){failure=error.message;}
    finally{busy=false;await load();if(failure)$('localModelsStatus').textContent=failure;}
  };
  document.querySelector('[data-panel="analysisConfig"]')?.addEventListener('click',load);
  setInterval(()=>{if(($('analysisConfig')?.classList.contains('active')||document.body.classList.contains('setup-model'))&&!busy)void load();},2000);
  void load();
})();
