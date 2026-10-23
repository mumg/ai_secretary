/* Embedding source settings live alongside analysis model routing. */
(() => {
  'use strict';
  const $=id=>document.getElementById(id), t=globalThis.SecretaryI18n?.t || (s=>s);
  if (!$('rag-status')) return;
  async function api(path,options={}) {
    const r=await fetch('/api/v1'+path,{credentials:'same-origin',...options,headers:{'Content-Type':'application/json'}});
    if(!r.ok){const data=await r.json().catch(()=>({}));throw new Error(data.detail||t('Ошибка загрузки'));}return r.status===204?null:r.json();
  }
  let embeddingBusy=false;
  let sourceLoaded=false, sourceDirty=false, savedSource='';
  function sourceVisibility(){
    const external=$('rag-embedding-source-type').value==='external';
    $('rag-embedding-external').hidden=!external;
    for(const id of ['url','model'])$('rag-embedding-'+id).required=external;
  }
  $('rag-embedding-source').addEventListener('input',()=>{sourceDirty=true;sourceVisibility();});
  function renderSource(state){
    if(!sourceLoaded||!sourceDirty){
      const settings=state.settings||{source:state.managed?'builtin':'external',url:'',model:'google/embeddinggemma-2',revision:''};
      $('rag-embedding-source-type').value=settings.source;
      for(const id of ['url','model','revision'])$('rag-embedding-'+id).value=settings[id]||'';
      savedSource=settings.source;
      $('rag-embedding-key-status').textContent=state.api_key_configured?t('Ключ сохранён'):t('Ключ не задан');
      sourceLoaded=true;sourceVisibility();
    }
    const status=$('rag-embedding-source-status');
    if(!sourceDirty&&state.configuration_error){
      status.textContent=t(state.configuration_message);status.dataset.configurationError='true';status.classList.add('error');status.setAttribute('role','alert');
    }else if(status.dataset.configurationError){
      status.textContent='';delete status.dataset.configurationError;status.classList.remove('error');status.setAttribute('role','status');
    }
  }
  $('rag-embedding-source').onsubmit=async event=>{
    event.preventDefault();if(embeddingBusy)return;embeddingBusy=true;$('rag-embedding-save').disabled=true;
    const settings={source:$('rag-embedding-source-type').value};
    for(const id of ['url','model','revision'])settings[id]=$('rag-embedding-'+id).value.trim();
    try{
      const external=settings.source==='external';
      const state=await api('/rag/embedding',{method:'PUT',body:JSON.stringify({settings,embedding_api_key:external?$('rag-embedding-key').value:'',clear_embedding_api_key:external&&$('rag-embedding-clear-key').checked})});
      sourceDirty=false;$('rag-embedding-key').value='';$('rag-embedding-clear-key').checked=false;
      renderSource(state);renderEmbedding(state);
      $('rag-embedding-source-status').textContent=state.configuration_error?t(state.configuration_message):state.runtime_warning?t(state.runtime_warning):t('Источник эмбеддингов сохранён');
      await load();
    }catch(err){$('rag-embedding-source-status').textContent=err.message;}
    finally{embeddingBusy=false;$('rag-embedding-save').disabled=false;}
  };
  $('rag-embedding-test').onclick=async()=>{
    if(embeddingBusy)return;
    if(sourceDirty||$('rag-embedding-source-type').value!==savedSource){$('rag-embedding-source-status').textContent=t('Сначала сохраните источник эмбеддингов');return;}
    embeddingBusy=true;$('rag-embedding-test').disabled=true;
    try{await api('/rag/embedding/test',{method:'POST'});$('rag-embedding-source-status').textContent=t('Подключение проверено');}
    catch(err){$('rag-embedding-source-status').textContent=err.message;}
    finally{embeddingBusy=false;$('rag-embedding-test').disabled=false;}
  };
  function renderEmbedding(state) {
    const local=state.local||(state.managed?state:null);
    const availableModels=Array.isArray(local?.models);
    $('rag-embedding').hidden=!availableModels;
    $('localModels').dataset.embeddingManaged=String(availableModels);
    $('localModels').hidden=!availableModels&&$('localModels').dataset.generationManaged!=='true';
    if(!availableModels)return;
    const labels={missing:t('Модель эмбеддингов не скачана'),idle:t('Модель будет загружена в память при первом запросе'),disabled:t('Встроенные эмбеддинги отключены'),starting:t('Загрузка модели'),ready:t('Модель готова'),downloading:t('Загрузка обновления'),validating:t('Проверка новой модели'),unavailable:t('Сервис эмбеддингов недоступен'),failed:t('Сервис эмбеддингов недоступен')};
    const progress=local.total?` · ${Math.round((local.downloaded||0)/1048576)} / ${Math.round(local.total/1048576)} MB`:'';
    const acceleration=local.acceleration;
    const placement=acceleration ? ` · ${acceleration.backend.toUpperCase()}${acceleration.gpu_layers != null ? ` · ${acceleration.gpu_layers}/${acceleration.total_layers || '?'} GPU` : ''}` : '';
    $('rag-embedding-status').hidden=local.state==='ready';
    $('rag-embedding-status').textContent=local.state==='ready'?'':[labels[local.state]||local.state,local.model,local.revision?.slice(0,12)].filter(Boolean).join(' · ')+(local.state==='downloading'?progress:'')+placement;
    const selected=state.settings?.source!=='external' ? local.selected_model : null;
    const cards=local.models.map(model=>{
      const card=document.createElement('article');card.className='source-card local-model-card';
      const downloading=model.state==='downloading', active=local.loaded_model===model.id&&!!selected;
      card.dataset.state=downloading?'downloading':active?'active':model.installed?'installed':'missing';
      const heading=document.createElement('h4');heading.textContent=model.label;card.append(heading);
      const size=document.createElement('p');size.textContent=Math.round(model.bytes/1048576)+' MB';card.append(size);
      const status=document.createElement('p');status.textContent=downloading?t('Загрузка')+': '+Math.round(100*(model.downloaded||0)/model.bytes)+'%':active?t('Загружена в память'):model.installed?t('Скачана · не загружена'):t('Не скачана');card.append(status);
      if(selected===model.id){const tags=document.createElement('div');tags.className='source-tags';const badge=document.createElement('span');badge.textContent=t('По умолчанию');tags.append(badge);card.append(tags);}
      if(model.error){const error=document.createElement('p');error.textContent=t(model.error);card.append(error);}
      const actions=document.createElement('div');actions.className='card-actions';
      const add=(action,label)=>{const button=document.createElement('button');button.type='button';button.dataset.embeddingModel=model.id;button.dataset.embeddingAction=action;button.textContent=t(label);button.disabled=embeddingBusy||local.busy;actions.append(button);};
      if(!downloading){
        if(!model.installed)add('download','Скачать');
        else {
          add(active?'deactivate':'activate',active?'Деактивировать':'Активировать');
          if(selected!==model.id)add('activate','Назначить по умолчанию');
          if(!active)add('delete','Удалить');
        }
      }
      card.append(actions);return card;
    });
    $('embeddingModelsList').replaceChildren(...cards);
    const updateAvailable=state.settings?.source!=='external'&&local.selected_model==='embeddinggemma-2-bf16';
    $('rag-embedding-updates').hidden=!updateAvailable;
    $('rag-embedding-update-info').textContent=updateAvailable?(local.candidate?t('Доступно обновление модели. После установки поисковый индекс будет перестроен.') : local.checked?t('Установлена актуальная модель'):''):'';
    const available=local.ready||local.state==='idle';
    $('rag-embedding-check').disabled=embeddingBusy||local.busy||!available;
    $('rag-embedding-update').disabled=embeddingBusy||local.busy||!local.candidate||!available;
    const missing=state.settings?.source!=='external'&&local.state==='missing';
    $('rag-embedding-error').textContent=missing?t('Ошибка настройки: скачайте выбранную модель EmbeddingGemma 2 в «Локальных моделях» или выберите внешний источник эмбеддингов.'):local.error?t('Операция с моделью не выполнена. Сохранена предыдущая рабочая модель. Проверьте подключение и повторите попытку.'):'';
  }
  $('embeddingModelsList').onclick=async event=>{
    const button=event.target.closest('button[data-embedding-model]');if(!button||embeddingBusy)return;
    embeddingBusy=true;button.disabled=true;
    try {
      const action=button.dataset.embeddingAction, id=button.dataset.embeddingModel;
      await api('/rag/embedding/models/'+encodeURIComponent(id)+'/'+action,{method:'POST'});
      if(action==='activate'){sourceDirty=false;sourceLoaded=false;}
      $('rag-embedding-error').textContent='';
    }catch(error){$('rag-embedding-error').textContent=error.message;}
    finally{embeddingBusy=false;await load();}
  };
  async function loadEmbedding(){try{const state=await api('/rag/embedding');renderSource(state);renderEmbedding(state);}catch{$('rag-embedding-error').textContent=t('Сервис эмбеддингов недоступен');}}
  for(const action of ['check','update'])$('rag-embedding-'+action).onclick=async()=>{
    if(embeddingBusy)return;embeddingBusy=true;
    $('rag-embedding-check').disabled=true;$('rag-embedding-update').disabled=true;
    try{renderEmbedding(await api('/rag/embedding/'+action,{method:'POST'}));}
    catch{$('rag-embedding-error').textContent=t('Не удалось выполнить операцию. Проверьте подключение и повторите попытку.');}
    finally{embeddingBusy=false;await loadEmbedding();}
  };
  const modelPanelActive=()=>$('analysisConfig')?.classList.contains('active');
  setInterval(()=>{if(modelPanelActive())void loadEmbedding();},5000);
  async function load() {
    void loadEmbedding();
    try {
      const status=await api('/rag/status');
      $('rag-status').textContent=[status.vector_available?t('Векторный поиск доступен'):t('pgvector не установлен: доступен поиск по словам'),status.embedding_configured?t('Сервис эмбеддингов настроен'):t('Сервис эмбеддингов не настроен'),...(status.documents||[]).map(s=>`${s.state}: ${s.count}`)].join(' · ');
    }catch(err){$('rag-status').textContent=err.message;}
  }
  document.querySelector('[data-panel="analysisConfig"]')?.addEventListener('click',load);
  void loadEmbedding();
})();
