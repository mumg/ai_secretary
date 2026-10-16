/* Personal knowledge-source settings; existing /tags identifiers remain compatible. */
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
      $('rag-embedding-source-status').textContent=state.runtime_warning?t(state.runtime_warning):t('Источник эмбеддингов сохранён');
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
    $('rag-embedding').hidden=!state.managed;
    $('localModels').dataset.embeddingManaged=String(!!state.managed);
    $('localModels').hidden=!state.managed&&$('localModels').dataset.generationManaged!=='true';
    if(!state.managed)return;
    const labels={idle:t('Модель будет загружена в память при первом запросе'),disabled:t('Встроенные эмбеддинги отключены'),starting:t('Загрузка модели'),ready:t('Модель готова'),downloading:t('Загрузка обновления'),validating:t('Проверка новой модели'),unavailable:t('Сервис эмбеддингов недоступен'),failed:t('Сервис эмбеддингов недоступен')};
    const progress=state.total?` · ${Math.round((state.downloaded||0)/1048576)} / ${Math.round(state.total/1048576)} MB`:'';
    const acceleration=state.acceleration;
    const placement=acceleration ? ` · ${acceleration.backend.toUpperCase()}${acceleration.gpu_layers != null ? ` · ${acceleration.gpu_layers}/${acceleration.total_layers || '?'} GPU` : ''}` : '';
    $('rag-embedding-status').textContent=[labels[state.state]||state.state,state.model,state.revision?.slice(0,12)].filter(Boolean).join(' · ')+(state.state==='downloading'?progress:'')+placement;
    $('rag-embedding-update-info').textContent=state.candidate?t('Доступно обновление модели. После установки поисковый индекс будет перестроен.') : state.checked?t('Установлена актуальная модель'):'';
    const available=state.ready||state.state==='idle';
    $('rag-embedding-check').disabled=embeddingBusy||state.busy||!available;
    $('rag-embedding-update').disabled=embeddingBusy||state.busy||!state.candidate||!available;
    $('rag-embedding-error').textContent=state.error?t('Операция с моделью не выполнена. Сохранена предыдущая рабочая модель. Проверьте подключение и повторите попытку.'):'';
  }
  async function loadEmbedding(){try{const state=await api('/rag/embedding');renderSource(state);renderEmbedding(state);}catch{$('rag-embedding-error').textContent=t('Сервис эмбеддингов недоступен');}}
  for(const action of ['check','update'])$('rag-embedding-'+action).onclick=async()=>{
    if(embeddingBusy)return;embeddingBusy=true;
    $('rag-embedding-check').disabled=true;$('rag-embedding-update').disabled=true;
    try{renderEmbedding(await api('/rag/embedding/'+action,{method:'POST'}));}
    catch{$('rag-embedding-error').textContent=t('Не удалось выполнить операцию. Проверьте подключение и повторите попытку.');}
    finally{embeddingBusy=false;await loadEmbedding();}
  };
  const modelPanelActive=()=>['knowledge','analysisConfig'].some(id=>$(id)?.classList.contains('active'));
  setInterval(()=>{if(modelPanelActive())void loadEmbedding();},5000);
  async function load() {
    void loadEmbedding();
    try {
      const status=await api('/rag/status');
      $('rag-status').textContent=[status.vector_available?t('Векторный поиск доступен'):t('pgvector не установлен: доступен поиск по словам'),status.embedding_configured?t('Сервис эмбеддингов настроен'):t('Сервис эмбеддингов не настроен'),...(status.documents||[]).map(s=>`${s.state}: ${s.count}`)].join(' · ');
    }catch(err){$('rag-status').textContent=err.message;}
  }
  document.querySelector('[data-panel="knowledge"]')?.addEventListener('click',load);
  document.querySelector('[data-panel="analysisConfig"]')?.addEventListener('click',loadEmbedding);
  void loadEmbedding();
})();
