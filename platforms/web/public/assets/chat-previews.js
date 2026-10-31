(function(root){
 'use strict';
 function create({host,api,onError=()=>{},isVisible=()=>true,tr=s=>s}){
  let session=null,serial=0,items=[],loading=false,last='',destroyed=false;
  const selected=new Map();
  const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  function render(){
   host.hidden=!items.length;
   host.innerHTML=items.map(p=>{
    const pages=p.pages||[],index=Math.max(0,Math.min(selected.get(p.preview_id)||0,pages.length-1)),page=pages[index];
    const version=p.context_ref?.revision;
    return `<section class="chat-preview" data-preview-id="${esc(p.preview_id)}" aria-label="${esc(tr('Предпросмотр'))}">
     <header><div><h3>${esc(p.title||tr('Предпросмотр'))}</h3><p>${esc(tr('Макет'))}${version?` · ${esc(tr('Версия'))} ${esc(version)}`:''}</p></div></header>
     ${page?`<div class="preview-pages" role="group" aria-label="${esc(tr('Страницы'))}">${pages.map((s,i)=>`<button type="button" data-preview-page="${i}" aria-pressed="${i===index}">${Number(s.position)+1}. ${esc(s.title)}</button>`).join('')}</div>
      <figure><img src="${esc(page.image_url)}" alt="${esc(page.title)}" data-preview-image><figcaption>${esc(page.title)}</figcaption></figure>
      ${page.notes?`<details><summary>${esc(tr('Заметки докладчика'))}</summary><p class="preview-notes">${esc(page.notes)}</p></details>`:''}
      <p class="muted preview-render-note">${esc(tr('Предпросмотр макета. Отображение шрифтов и диаграмм в PowerPoint может отличаться.'))}</p>`:''}
    </section>`;
   }).join('');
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
  host.addEventListener('error',event=>{if(event.target.matches?.('[data-preview-image]'))event.target.alt=tr('Не удалось загрузить изображение страницы.');},true);
  host.addEventListener('click',event=>{
   const button=event.target.closest('[data-preview-page]');if(!button)return;
   const id=button.closest('[data-preview-id]').dataset.previewId;
   if(items.some(p=>p.preview_id===id)){selected.set(id,Number(button.dataset.previewPage));render();}
  });
  return {refresh,render,selectSession,destroy(){destroyed=true;serial++;host.replaceChildren();}};
 }
 root.SecretaryChatPreviews={create};
 if(typeof module!=='undefined')module.exports={create};
})(typeof window!=='undefined'?window:globalThis);
