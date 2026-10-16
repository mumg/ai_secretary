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
  function render(state) {
    $('localModels').dataset.generationManaged=String(!!state.managed);
    $('localModels').hidden=!state.managed&&$('localModels').dataset.embeddingManaged!=='true';
    $('localModelsStatus').hidden=!state.managed;
    $('localModelsList').hidden=!state.managed;
    if(!state.managed)return;
    const a=state.acceleration;
    $('localModelsStatus').textContent=a ? `${t('Ускорение')}: ${a.backend.toUpperCase()}${a.gpu_layers != null ? ` · ${a.gpu_layers}/${a.total_layers || '?'} ${t('слоёв на GPU')}` : ''}${a.fallback_reason ? ' · '+t('Используется CPU после проверки GPU') : ''}` : t('Модель загружается в память при первом запросе');
    const nodes=(state.models||[]).map(model=>{
      const card=document.createElement('article');card.className='source-card';
      card.append(text('h4',model.label),text('p',`${(model.bytes/1073741824).toFixed(1)} GB · ${model.license}`));
      const downloading=model.state==='downloading';
      card.append(text('p',downloading ? `${t('Загрузка')}: ${Math.round(100*(model.downloaded||0)/model.bytes)}%` : model.installed?t('Модель установлена'):t('Модель не установлена')));
      if(model.error)card.append(text('p',t(model.error)));
      const buttons=downloading ? [['cancel','Отменить загрузку']] : model.installed ? [['connect','Подключить модель'],['default','Использовать по умолчанию'],['delete','Удалить модель']] : [['download','Загрузить']];
      for(const [action,label] of buttons){const button=text('button',t(label));button.type='button';button.dataset.model=model.id;button.dataset.action=action;button.disabled=busy;card.append(button);}
      return card;
    });
    $('localModelsList').replaceChildren(...nodes);
  }
  async function load(){try{render(await api('/llm/local-models'));}catch(error){$('localModelsStatus').textContent=error.message;}}
  $('localModelsList').onclick=async event=>{
    const button=event.target.closest('button[data-model]');if(!button||busy)return;busy=true;button.disabled=true;
    const {model,action}=button.dataset;
    let failure='';
    try{
      if(action==='connect'){
        await api('/llm/connections','POST',{label:model,provider:'llama_cpp',base_url:'http://127.0.0.1',model,settings:{},enabled:true});
        await globalThis.SecretaryLLMRouting?.reload();
        $('llmRouting').scrollIntoView?.({block:'start'});
      }else if(action==='default'){
        const result=await api('/settings','PUT',{settings:{llm:{provider:'llama_cpp',base_url:'http://127.0.0.1',model}}});
        window.dispatchEvent(new CustomEvent('local-llm-selected',{detail:result}));
        await globalThis.SecretaryLLMRouting?.reload();
      }else render(await api('/llm/local-models/'+encodeURIComponent(model)+'/'+action,'POST',{}));
    }catch(error){failure=error.message;}
    finally{busy=false;await load();if(failure)$('localModelsStatus').textContent=failure;}
  };
  document.querySelector('[data-panel="analysisConfig"]')?.addEventListener('click',load);
  setInterval(()=>{if(($('analysisConfig')?.classList.contains('active')||document.body.classList.contains('setup-model'))&&!busy)void load();},2000);
  void load();
})();
