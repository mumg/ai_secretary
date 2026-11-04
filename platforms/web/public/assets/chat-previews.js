(function(root){
 'use strict';
 function create({host,timeline=null,api,onError=()=>{},isVisible=()=>true,tr=s=>s}){
  let session=null,serial=0,items=[],loading=false,last='',destroyed=false,mounted=[];
  const selected=new Map();
  const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  function render(){
   mounted.forEach(el=>el.remove());mounted=[];
   host.hidden=!items.length;
   host.innerHTML=[...items].sort((a,b)=>(Date.parse(a.created_at)||0)-(Date.parse(b.created_at)||0)||String(a.preview_id).localeCompare(String(b.preview_id))).map(p=>{
    const pages=p.pages||[],index=Math.max(0,Math.min(selected.get(p.preview_id)||0,pages.length-1)),page=pages[index];
    const version=p.context_ref?.revision;
    return `<section class="chat-preview" data-preview-id="${esc(p.preview_id)}" aria-label="${esc(tr('Предпросмотр'))}">
     <header><div><h3>${esc(p.title||tr('Предпросмотр'))}</h3><p>${esc(tr('Макет'))}${version?` · ${esc(tr('Версия'))} ${esc(version)}`:''}</p></div></header>
     ${page?`<div class="preview-pages" role="group" aria-label="${esc(tr('Страницы'))}">${pages.map((s,i)=>`<button type="button" data-preview-page="${i}" aria-pressed="${i===index}">${Number(s.position)+1}. ${esc(s.title)}</button>`).join('')}</div>
      <figure><img src="${esc(page.image_url)}" alt="${esc(page.title)}" data-preview-image><figcaption><span>${esc(page.title)}</span> <a class="preview-save-image" href="${esc(page.image_url)}" download="${esc((page.title||'image').replace(/[\\/:*?"<>|]/g,'_'))}.png">${esc(tr("Сохранить изображение"))}</a></figcaption></figure>
      ${page.notes?`<details><summary>${esc(tr('Заметки докладчика'))}</summary><p class="preview-notes">${esc(page.notes)}</p></details>`:''}
      <p class="muted preview-render-note">${esc(tr('Предпросмотр макета. Отображение шрифтов и диаграмм в PowerPoint может отличаться.'))}</p>`:''}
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
  const onClick=event=>{
   const button=event.target.closest('[data-preview-page]');if(!button)return;
   const id=button.closest('[data-preview-id]').dataset.previewId;
   if(items.some(p=>p.preview_id===id)){selected.set(id,Number(button.dataset.previewPage));render();}
  };
  host.addEventListener('click',onClick);timeline?.addEventListener('click',onClick);
  return {refresh,render,selectSession,destroy(){destroyed=true;serial++;mounted.forEach(el=>el.remove());host.removeEventListener('error',onImageError,true);timeline?.removeEventListener('error',onImageError,true);host.removeEventListener('click',onClick);timeline?.removeEventListener('click',onClick);host.replaceChildren();}};
 }
 root.SecretaryChatPreviews={create};
 if(typeof module!=='undefined')module.exports={create};
})(typeof window!=='undefined'?window:globalThis);
