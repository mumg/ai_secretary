(function(root){
 'use strict';
 function create({host,timeline=null,api,onError=()=>{},isVisible=()=>true,tr=s=>s}){
  let session=null,serial=0,items=[],loading=false,last='',destroyed=false,mounted=[];
  const selected=new Map();
  const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const downloadIcon='<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/></svg>';
  function render(){
   mounted.forEach(el=>el.remove());mounted=[];
   host.hidden=!items.length;
   host.innerHTML=[...items].sort((a,b)=>(Date.parse(a.created_at)||0)-(Date.parse(b.created_at)||0)||String(a.preview_id).localeCompare(String(b.preview_id))).map(p=>{
    const pages=p.pages||[],index=Math.max(0,Math.min(selected.get(p.preview_id)||0,pages.length-1)),page=pages[index];
    selected.set(p.preview_id,index);
    const version=p.context_ref?.revision;
    return `<section class="chat-preview" data-preview-id="${esc(p.preview_id)}" aria-label="${esc(tr('Предпросмотр'))}">
     <header><div><h3>${esc(p.title||tr('Предпросмотр'))}</h3><p>${esc(tr('Макет'))}${version?` · ${esc(tr('Версия'))} ${esc(version)}`:''}</p></div></header>
     ${p.source_file?`<a href="${esc(p.source_file.download_url)}" download="${esc(p.source_file.filename)}">${esc(p.source_file.filename)}</a>`:''}
     ${page?`${pages.length>1?`<div class="preview-pages" role="group" aria-label="${esc(tr('Страницы'))}">
       <button type="button" data-preview-step="-1" aria-label="${esc(tr('Предыдущая страница'))}" ${index===0?'disabled':''}>←</button>
       <select data-preview-select aria-label="${esc(tr('Страницы'))}">${pages.map((s,i)=>`<option value="${i}" ${i===index?'selected':''}>${Number(s.position)+1}. ${esc(s.title)}</option>`).join('')}</select>
       <span class="preview-page-count muted">${index+1} / ${pages.length}</span>
       <button type="button" data-preview-step="1" aria-label="${esc(tr('Следующая страница'))}" ${index===pages.length-1?'disabled':''}>→</button>
      </div>`:''}
      <figure><a class="preview-save-image image-save-icon" title="${esc(tr("Сохранить изображение"))}" aria-label="${esc(tr("Сохранить изображение"))}" href="${esc(page.image_url)}" download="${esc((page.title||'image').replace(/[\\/:*?"<>|]/g,'_'))}.png">${downloadIcon}</a><img src="${esc(page.image_url)}" alt="${esc(page.title)}" data-preview-image><figcaption><span>${esc(page.title)}</span></figcaption></figure>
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
    }
    host.hidden=true;
   }
  }
  function selectSession(value){if(value!==session){session=value;serial++;items=[];last='';render();}}
  async function refresh(value=session){
   if(destroyed)return;selectSession(value);
   if(!session||loading||!isVisible())return;
   const token=serial,current=session;loading=true;
   try{const response=await api(`/chat/sessions/${encodeURIComponent(current)}/previews`);if(token!==serial||current!==session)return;
    const next=response.items||[],key=JSON.stringify(next);if(key!==last){items=next;last=key;render();}
   }catch(e){if(token===serial)onError(e.message||String(e));}finally{loading=false;}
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
  const onClick=event=>{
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
  return {refresh,render,selectSession,destroy(){destroyed=true;serial++;mounted.forEach(el=>el.remove());host.removeEventListener('error',onImageError,true);timeline?.removeEventListener('error',onImageError,true);host.removeEventListener('click',onClick);timeline?.removeEventListener('click',onClick);host.removeEventListener('change',onChange);timeline?.removeEventListener('change',onChange);host.replaceChildren();}};
 }
 root.SecretaryChatPreviews={create};
 if(typeof module!=='undefined')module.exports={create};
})(typeof window!=='undefined'?window:globalThis);
