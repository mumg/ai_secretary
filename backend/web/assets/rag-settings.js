/* Personal knowledge-source settings; existing /tags identifiers remain compatible. */
(() => {
  'use strict';
  const $=id=>document.getElementById(id), t=globalThis.SecretaryI18n?.t || (s=>s);
  if (!$('rag-folder-form')) return;
  const escape=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  async function api(path,options={}) {
    const r=await fetch('/api/v1'+path,{credentials:'same-origin',...options,headers:{'Content-Type':'application/json'}});
    if(!r.ok){const data=await r.json().catch(()=>({}));throw new Error(data.detail||t('Ошибка загрузки'));}return r.status===204?null:r.json();
  }
  let projects=[];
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
  function projectOptions(current) {return `<option value="">${t('Общее пространство')}</option>`+projects.map(p=>`<option value="${escape(p.id)}" ${p.id===current?'selected':''}>${escape(p.name)}</option>`).join('');}
  async function load() {
    void loadEmbedding();
    try {
      const [folders,status,tags]=await Promise.all([api('/rag/folders'),api('/rag/status'),api('/admin/tags')]);projects=tags;
      const value=$('rag-folder-project').value;$('rag-folder-project').innerHTML=projectOptions(value);
      $('rag-status').textContent=[status.vector_available?t('Векторный поиск доступен'):t('pgvector не установлен: доступен поиск по словам'),status.embedding_configured?t('Сервис эмбеддингов настроен'):t('Сервис эмбеддингов не настроен'),...(status.documents||[]).map(s=>`${s.state}: ${s.count}`)].join(' · ');
      $('rag-folder-list').innerHTML=folders.map(f=>`<article class="source-card" data-folder="${escape(f.id)}"><h3>${escape(f.label)}</h3><p>${escape(f.root)}</p><p>${escape(f.document_count)} · ${escape(f.scanned_at || t('Ожидает синхронизации'))}</p>${f.error?`<p role="alert">${escape(f.error)}</p>`:''}<label>${t('Проект')}<select data-folder-project>${projectOptions(f.project_id)}</select></label><button data-folder-toggle="${f.enabled?'false':'true'}">${f.enabled?t('Приостановить'):t('Включить')}</button><button data-folder-scan>${t('Обновить')}</button><button data-folder-delete>${t('Отключить папку')}</button></article>`).join('')||`<p>${t('Папки не подключены')}</p>`;
      $('rag-folder-error').textContent='';
    }catch(err){$('rag-folder-error').textContent=err.message;}
  }
  $('rag-folder-form').onsubmit=async ev=>{
    ev.preventDefault();const form=ev.currentTarget;const data=Object.fromEntries(new FormData(form));data.project_id=data.project_id||null;data.excludes=data.excludes.split('\n').map(x=>x.trim()).filter(Boolean);
    const button=form.querySelector('button');button.disabled=true;
    try{await api('/rag/folders',{method:'POST',body:JSON.stringify(data)});form.reset();await load();}catch(err){$('rag-folder-error').textContent=err.message;}finally{button.disabled=false;}
  };
  $('rag-folder-list').addEventListener('click',async ev=>{
    const b=ev.target.closest('button'),card=b?.closest('[data-folder]');if(!card)return;
    try {const path='/rag/folders/'+card.dataset.folder;
      if(b.hasAttribute('data-folder-scan'))await api(path+'/scan',{method:'POST'});
      if(b.hasAttribute('data-folder-toggle'))await api(path,{method:'PATCH',body:JSON.stringify({enabled:b.dataset.folderToggle==='true'})});
      if(b.hasAttribute('data-folder-delete')&&confirm(t('Отключить папку и удалить её поисковый индекс? Файлы сохранятся.')))await api(path,{method:'DELETE'});
      await load();
    }catch(err){$('rag-folder-error').textContent=err.message;}
  });
  $('rag-folder-list').addEventListener('change',async ev=>{if(!ev.target.matches('[data-folder-project]'))return;try{await api('/rag/folders/'+ev.target.closest('[data-folder]').dataset.folder,{method:'PATCH',body:JSON.stringify({project_id:ev.target.value||null})});await load();}catch(err){$('rag-folder-error').textContent=err.message;}});
  document.querySelector('[data-panel="knowledge"]')?.addEventListener('click',load);
})();
