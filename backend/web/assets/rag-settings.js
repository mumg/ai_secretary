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
  function renderEmbedding(state) {
    $('rag-embedding').hidden=!state.managed;
    if(!state.managed)return;
    const labels={starting:t('Загрузка модели'),ready:t('Модель готова'),downloading:t('Загрузка обновления'),validating:t('Проверка новой модели'),unavailable:t('Сервис эмбеддингов недоступен'),failed:t('Сервис эмбеддингов недоступен')};
    const progress=state.total?` · ${Math.round((state.downloaded||0)/1048576)} / ${Math.round(state.total/1048576)} MB`:'';
    $('rag-embedding-status').textContent=[labels[state.state]||state.state,state.model,state.revision?.slice(0,12)].filter(Boolean).join(' · ')+(state.state==='downloading'?progress:'');
    $('rag-embedding-update-info').textContent=state.candidate?t('Доступно обновление модели. После установки поисковый индекс будет перестроен.') : state.checked?t('Установлена актуальная модель'):'';
    $('rag-embedding-check').disabled=embeddingBusy||state.busy||!state.ready;
    $('rag-embedding-update').disabled=embeddingBusy||state.busy||!state.candidate||!state.ready;
    $('rag-embedding-error').textContent=state.error?t('Операция с моделью не выполнена. Сохранена предыдущая рабочая модель. Проверьте подключение и повторите попытку.'):'';
  }
  async function loadEmbedding(){try{renderEmbedding(await api('/rag/embedding'));}catch{$('rag-embedding-error').textContent=t('Сервис эмбеддингов недоступен');}}
  for(const action of ['check','update'])$('rag-embedding-'+action).onclick=async()=>{
    if(embeddingBusy)return;embeddingBusy=true;
    $('rag-embedding-check').disabled=true;$('rag-embedding-update').disabled=true;
    try{renderEmbedding(await api('/rag/embedding/'+action,{method:'POST'}));}
    catch{$('rag-embedding-error').textContent=t('Не удалось выполнить операцию. Проверьте подключение и повторите попытку.');}
    finally{embeddingBusy=false;await loadEmbedding();}
  };
  setInterval(()=>{if(document.getElementById('knowledge')?.classList.contains('active'))void loadEmbedding();},5000);
  async function load() {
    void loadEmbedding();
    try {
      const status=await api('/rag/status');
      $('rag-status').textContent=[status.vector_available?t('Векторный поиск доступен'):t('pgvector не установлен: доступен поиск по словам'),status.embedding_configured?t('Сервис эмбеддингов настроен'):t('Сервис эмбеддингов не настроен'),...(status.documents||[]).map(s=>`${s.state}: ${s.count}`)].join(' · ');
    }catch(err){$('rag-status').textContent=err.message;}
  }
  document.querySelector('[data-panel="knowledge"]')?.addEventListener('click',load);
})();
