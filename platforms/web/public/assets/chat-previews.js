(function(root){
 'use strict';
 function create({host,timeline=null,api,onError=()=>{},isVisible=()=>true,tr=s=>s}){
  let session=null,serial=0,items=[],loading=false,last='',destroyed=false,mounted=[],refreshQueued=false;
  const selected=new Map();
  const previewStates=new Map();
  const textStates=new Map();
  let previewQueue=Promise.resolve();
  const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const icon=body=>`<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${body}</svg>`;
  const saveIcon=icon('<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h12l4 4v12a2 2 0 0 1-2 2Z"/><path d="M7 3v6h10V3M7 21v-8h10v8"/>');
  const editIcon=icon('<path d="m16 3 5 5M3 21l5-1L21 7a2 2 0 0 0-5-5L3 15Z"/>');
  const hourglassIcon=icon('<path d="M6 2h12M6 22h12M7 2v4c0 3 10 9 10 12v4M17 2v4c0 3-10 9-10 12v4"/><path d="m8 19 4-3 4 3Z"/>');
  const errorIcon=icon('<circle cx="12" cy="12" r="9"/><path d="M12 7v6m0 4h.01"/>');
  const hiddenPageCopies=new Set();
  function restorePageCopies(){
   for(const paragraph of hiddenPageCopies)paragraph.hidden=false;
   hiddenPageCopies.clear();
  }
  function hidePageCopies(answer,pages){
   if(!answer||!pages?.length)return;
   const labels=new Map(pages.map(page=>[page.download_url,`Слайд ${page.position+1}`]));
   for(const image of answer.querySelectorAll('p > .chat-inline-image:only-child > img')){
    const paragraph=image.parentElement.parentElement;
    if(!paragraph.hidden&&!paragraph.textContent.trim()&&labels.get(image.getAttribute('src'))===image.alt){
     paragraph.hidden=true;
     hiddenPageCopies.add(paragraph);
    }
   }
  }
  function render(){
   restorePageCopies();
   mounted.forEach(el=>el.remove());mounted=[];
   host.hidden=!items.length;
   host.innerHTML=[...items].sort((a,b)=>(Date.parse(a.created_at)||0)-(Date.parse(b.created_at)||0)||String(a.preview_id).localeCompare(String(b.preview_id))).map(p=>{
    const pages=p.pages||[],index=Math.max(0,Math.min(selected.get(p.preview_id)||0,pages.length-1)),page=pages[index];
    selected.set(p.preview_id,index);
    const version=p.display_revision??p.context_ref?.revision;
    const state=previewStates.get(p.source_file?.id);
    const file=p.source_file;
    const textState=textStates.get(p.preview_id);
    const previewError=state?.error||(state?.complete&&p.preview_pending?tr('Предпросмотр пока недоступен'):null);
    const pngLink=page?`<a class="preview-save-image" href="${esc(page.image_url)}" download="${esc((page.title||'image').replace(/[\\/:*?"<>|]/g,'_'))}.png">${esc(tr('Сохранить PNG'))}</a>`:'';
    return `<section class="chat-preview" data-preview-id="${esc(p.preview_id)}" aria-label="${esc(tr(p.format==='text'?'Текстовое превью':p.format==='download'?'Файл для скачивания':'Предпросмотр'))}">
     <header class="preview-toolbar"><span class="preview-version">${version?`${esc(tr('Версия'))} ${esc(version)}`:''}</span><div class="preview-actions">
      <details class="preview-download"><summary class="preview-icon-button" title="${esc(tr('Сохранить'))}" aria-label="${esc(tr('Сохранить'))}">${saveIcon}</summary><div class="preview-download-menu">
       ${file?`<a href="${esc(file.download_url)}" download="${esc(file.filename)}">${esc(tr('Сохранить исходник'))}</a>`:''}${pngLink}
       ${!file&&!page?`<span>${esc(tr('Файл ещё не готов'))}</span>`:''}
      </div></details>
      ${file?.editor?`<button type="button" class="preview-icon-button" data-preview-edit title="${esc(tr('Редактировать'))}" aria-label="${esc(tr('Редактировать'))}">${editIcon}</button>`:''}
     </div></header>
     ${p.format==='text'?`<div class="preview-text-actions"><span>${esc(p.language||'text')}</span><button type="button" data-preview-copy ${typeof textState?.text==='string'?'':'disabled'}>${esc(tr(textState?.copied?'Скопировано':'Скопировать'))}</button></div>${textState?.error?`<p role="alert">${esc(textState.error)}</p>`:typeof textState?.text==='string'?`<pre class="preview-source"><code>${esc(textState.text)}</code></pre>`:`<p role="status">${esc(tr('Загружаю текст…'))}</p>`}`:''}
     ${p.format==='download'&&file?`<p class="preview-file-download"><a href="${esc(file.download_url)}" download="${esc(file.filename)}">${esc(tr('Скачать файл'))}: ${esc(file.filename)}</a></p>`:''}
     ${p.preview_pending?`<div class="preview-render-state" role="status" aria-live="polite" ${previewError?'tabindex="0"':''} aria-label="${esc(previewError?tr('Не удалось создать предпросмотр')+': '+previewError:tr('Создание предпросмотра'))}" title="${esc(previewError||tr('Создание предпросмотра'))}">${previewError?`<span class="preview-render-error">${errorIcon}</span>`:`<span class="preview-hourglass">${hourglassIcon}</span>`}</div>`:''}
     ${page?`${pages.length>1?`<div class="preview-pages" role="group" aria-label="${esc(tr('Страницы'))}">
       <button type="button" data-preview-step="-1" aria-label="${esc(tr('Предыдущая страница'))}" ${index===0?'disabled':''}>←</button>
       <select data-preview-select aria-label="${esc(tr('Страницы'))}">${pages.map((s,i)=>`<option value="${i}" ${i===index?'selected':''}>${Number(s.position)+1}. ${esc(s.title)}</option>`).join('')}</select>
       <span class="preview-page-count muted">${index+1} / ${pages.length}</span>
       <button type="button" data-preview-step="1" aria-label="${esc(tr('Следующая страница'))}" ${index===pages.length-1?'disabled':''}>→</button>
      </div>`:''}
      <figure><img src="${esc(page.image_url)}" alt="${esc(page.title)}" data-preview-image><figcaption><span>${esc(page.title)}</span></figcaption></figure>
      ${page.notes?`<details><summary>${esc(tr('Заметки докладчика'))}</summary><p class="preview-notes">${esc(page.notes)}</p></details>`:''}
      `:''}
    </section>`;
   }).join('');
   if(timeline){
    for(const node of [...host.children]){
     const item=items.find(p=>p.preview_id===node.dataset.previewId);
     const turn=[...timeline.querySelectorAll('[data-request-id]')].find(el=>el.dataset.requestId===item?.request_id);
     if(!turn){node.remove();continue;}
     const later=[...turn.querySelectorAll('[data-chat-message-at]')].find(el=>Date.parse(el.dataset.chatMessageAt)>Date.parse(item.created_at));
     const end=turn.querySelector('.answer:not(.chat-dialogue-message)');
     turn.insertBefore(node,later||end||null);mounted.push(node);
     hidePageCopies(end,item.pages);
    }
    host.hidden=true;
   }
  }
  function selectSession(value){if(value!==session){session=value;serial++;items=[];last='';textStates.clear();for(const [id,state] of previewStates)if(!state.loading)previewStates.delete(id);render();}}
  async function loadText(item){
   const current=session,token=serial,state={loading:true};textStates.set(item.preview_id,state);
   try{const result=await api(item.text_url.replace(/^\/api\/v1/,''));if(destroyed||session!==current||token!==serial)return;
    if(typeof result.text!=='string')throw Error(tr('Не удалось загрузить текст'));
    textStates.set(item.preview_id,{text:result.text});
   }catch(error){if(!destroyed&&session===current&&token===serial)textStates.set(item.preview_id,{error:tr('Не удалось загрузить текст')});}
   finally{if(!destroyed&&session===current&&token===serial)render();}
  }
  async function refresh(value=session){
   if(destroyed)return;selectSession(value);
   if(!session||loading||!isVisible())return;
   const token=serial,current=session;loading=true;
   try{const response=await api(`/chat/sessions/${encodeURIComponent(current)}/previews`);if(token!==serial||current!==session)return;
    const next=response.items||[],key=JSON.stringify(next);if(key!==last){items=next;last=key;render();}
    for(const item of items)if(item.format==='text'&&item.text_url&&!textStates.has(item.preview_id))void loadText(item);
    for(const item of items)if(item.preview_pending&&item.source_file?.id&&!previewStates.has(item.source_file.id))void generate(item.source_file);
   }catch(e){if(token===serial)onError(e.message||String(e));}finally{loading=false;if(refreshQueued){refreshQueued=false;void refresh();}}
  }
  const onImageError=event=>{if(event.target.matches?.('[data-preview-image]'))event.target.alt=tr('Не удалось загрузить изображение страницы.');};
  host.addEventListener('error',onImageError,true);timeline?.addEventListener('error',onImageError,true);
  function choosePage(id,value,focusSelector){
   const item=items.find(p=>p.preview_id===id),count=item?.pages?.length||0;
   if(!count||!Number.isInteger(value))return;
   selected.set(id,Math.max(0,Math.min(value,count-1)));render();
   const section=[...(timeline||host).querySelectorAll('[data-preview-id]')].find(el=>el.dataset.previewId===id);
   const target=section?.querySelector(focusSelector);
   (target?.disabled?section.querySelector('[data-preview-select]'):target)?.focus({preventScroll:true});
  }
  function generate(file){
   const current=session,state={loading:true};previewStates.set(file.id,state);render();
   previewQueue=previewQueue.then(async()=>{
   if(destroyed||previewStates.get(file.id)!==state)return;
   if(session!==current){previewStates.delete(file.id);return;}
   try{
    await api(`/files/${encodeURIComponent(file.id)}/editor-preview`,{method:'POST',body:'{}'});
    // Keep a completed marker to avoid automatic retry loops on stale responses.
    previewStates.set(file.id,{complete:true});refreshQueued=loading;await refresh();
   }catch(e){previewStates.set(file.id,{error:e.message||String(e)});}
   finally{if(!destroyed)render();}
   });
   return previewQueue;
  }
  const onClick=event=>{
   const copy=event.target.closest('[data-preview-copy]');
   if(copy&&!copy.disabled){
    const id=copy.closest('[data-preview-id]').dataset.previewId,state=textStates.get(id),current=session,token=serial;
    if(typeof state?.text==='string'){
     copy.disabled=true;
     void Promise.resolve().then(()=>root.navigator.clipboard.writeText(state.text)).then(()=>{
      if(!destroyed&&session===current&&serial===token){state.copied=true;render();}
     }).catch(error=>{if(!destroyed&&session===current&&serial===token){onError(tr('Не удалось скопировать текст'));render();}});
    }
    return;
   }
   const edit=event.target.closest('[data-preview-edit]');
   if(edit){
    const file=items.find(p=>p.preview_id===edit.closest('[data-preview-id]').dataset.previewId)?.source_file;
    if(file?.id)void root.SecretaryPluginEditors?.open(file.id);return;
   }
   const button=event.target.closest('[data-preview-step]');if(!button||button.disabled)return;
   const id=button.closest('[data-preview-id]').dataset.previewId,step=Number(button.dataset.previewStep);
   choosePage(id,(selected.get(id)||0)+step,`[data-preview-step="${step}"]`);
  };
  const onChange=event=>{
   const select=event.target.closest('[data-preview-select]');if(!select)return;
   choosePage(select.closest('[data-preview-id]').dataset.previewId,Number(select.value),'[data-preview-select]');
  };
  host.addEventListener('click',onClick);timeline?.addEventListener('click',onClick);
  host.addEventListener('change',onChange);timeline?.addEventListener('change',onChange);
  const editorChanged=event=>{
   const file=event.detail?.file;
   if(file?.id){
    if(event.type==='secretary-editor-saved')previewStates.set(file.id,{loading:true});
    else if(event.detail?.error)previewStates.set(file.id,{error:String(event.detail.error)});
    else previewStates.set(file.id,{complete:true});
   }
   const documentId=event.detail?.file?.editor?.document_id;
   if(!documentId||!items.some(p=>p.source_file?.editor?.document_id===documentId))return;
   render();
   if(loading)refreshQueued=true;else void refresh();
  };
  root.addEventListener('secretary-editor-saved',editorChanged);
  root.addEventListener('secretary-editor-preview',editorChanged);
  return {refresh,render,selectSession,destroy(){restorePageCopies();destroyed=true;serial++;root.removeEventListener('secretary-editor-saved',editorChanged);root.removeEventListener('secretary-editor-preview',editorChanged);mounted.forEach(el=>el.remove());host.removeEventListener('error',onImageError,true);timeline?.removeEventListener('error',onImageError,true);host.removeEventListener('click',onClick);timeline?.removeEventListener('click',onClick);host.removeEventListener('change',onChange);timeline?.removeEventListener('change',onChange);host.replaceChildren();}};
 }
 root.SecretaryChatPreviews={create};
 if(typeof module!=='undefined')module.exports={create};
})(typeof window!=='undefined'?window:globalThis);
