/* Context links use existing controls; they do not restyle other application areas. */
(() => {
  'use strict';
  const e = value => String(value ?? '').replace(/[&<>"']/g, x => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[x]));
  const kinds = {task:'Задача',delegation:'Поручение',thread:'Переписка',result:'Итоги встречи',event:'Сообщение'};
  const relations = {related:'Связано',depends_on:'Зависит от',supports:'Подтверждает',contradicts:'Противоречит',result_of:'Является результатом'};
  let api, refresh;
  function html(kind,id,data) {
    if (!kinds[kind]) return '';
    return `<section data-context-links data-kind="${e(kind)}" data-id="${e(id)}"><h3>Связанные материалы</h3><button data-link-add data-link-kind="${e(kind)}" data-link-id="${e(id)}">＋ Связать</button><div data-link-items>${items(data?.items || [],kind,id)}</div>${data?.next_offset != null ? `<button data-link-more="${data.next_offset}">Показать ещё</button>` : ''}</section>`;
  }
  function items(rows,kind,id) {
    return rows.map(row => `<article class="source"><strong>${e(kinds[row.target_kind])}: ${e(row.title)}</strong><p class="muted">${e(relations[row.relation])}${row.left_kind !== kind || row.left_id !== id ? ' ←' : ' →'} · ${row.state === 'suggested' ? 'Предложено автоматически' : row.origin === 'ai' ? 'Связано через AI' : 'Подтверждено'}${row.reason ? `<br>${e(row.reason)}` : ''}</p><div class="actions"><button data-open-kind="${e(row.target_kind)}" data-open-id="${e(row.target_id)}">Открыть</button>${row.state === 'suggested' ? `<button data-link-confirm="${e(row.id)}">Подтвердить</button>` : ''}<button data-link-remove="${e(row.id)}">${row.state === 'suggested' ? 'Отклонить' : 'Отвязать'}</button></div></article>`).join('') || '<p class="muted">Связей пока нет. Используйте «Связать», чтобы добавить контекст.</p>';
  }
  async function picker(kind,id) {
    const dialog = document.createElement('dialog');
    dialog.className='context-links-dialog';
    dialog.innerHTML=`<header class="context-links-heading"><h2>Связать элементы</h2><button type="button" data-close aria-label="Закрыть" title="Закрыть">×</button></header><form class="context-links-body"><label>Тип материала<select name="kind"><option value="">Все, кроме отдельных сообщений</option>${Object.entries(kinds).map(([k,v])=>`<option value="${k}">${v}</option>`).join('')}</select></label><label>Поиск<input name="query" maxlength="200" placeholder="Название, номер задачи или слова из текста"></label><button type="submit">Найти</button><label>Тип связи<select name="relation">${Object.entries(relations).map(([k,v])=>`<option value="${k}">${v}</option>`).join('')}</select></label><p class="muted">Направление: текущий элемент → выбранный элемент.</p><label>Почему связаны (необязательно)<textarea name="reason" maxlength="2000" placeholder="Можно оставить пустым"></textarea></label><p role="alert" class="inline-error"></p><div data-results></div><button type="button" data-more hidden>Ещё</button></form>`;
    const form=dialog.querySelector('form'), output=dialog.querySelector('[data-results]'), error=dialog.querySelector('[role=alert]');
    let found=[],next=null,serial=0,controller;
    dialog.addEventListener('close',()=>{serial++;controller?.abort();dialog.remove();});
    dialog.querySelector('[data-close]').onclick=()=>dialog.close();
    async function search(more=false){
      const token=++serial;controller?.abort();controller=new AbortController();error.textContent='';
      try{
        const result=await api(`/context-links/search?${new URLSearchParams({kind:form.elements.kind.value,q:form.elements.query.value,offset:more?next:0})}`,{signal:controller.signal});
        if(token!==serial||!dialog.isConnected)return;
        found=more?[...found,...result.items]:result.items;next=result.next_offset;
        output.innerHTML=found.filter(x=>x.id!==id||x.kind!==kind).map((x,i)=>`<article class="source"><strong>${e(kinds[x.kind])}: ${e(x.title)}</strong><p>${e(x.content?.slice(0,250))}</p><button type="button" data-pick-kind="${e(x.kind)}" data-pick-id="${e(x.id)}">Связать</button>${kind==='task'&&x.kind==='task'?` <button type="button" data-duplicate-id="${e(x.id)}">Дубликат</button>`:''}</article>`).join('')||'<p>Ничего не найдено.</p>';
        dialog.querySelector('[data-more]').hidden=next==null;
      }catch(err){if(err.name!=='AbortError')error.textContent=err.message;}
    }
    form.onsubmit=event=>{event.preventDefault();void search();};dialog.querySelector('[data-more]').onclick=()=>search(true);
    output.onclick=async event=>{
      const duplicate=event.target.closest('[data-duplicate-id]');
      if(duplicate){
        serial++;controller?.abort();
        duplicate.disabled=true;
        try {await mergeChoice(dialog,form,id,duplicate.dataset.duplicateId);}
        catch(err){error.textContent=err.message;duplicate.disabled=false;}
        return;
      }
      const button=event.target.closest('[data-pick-id]');if(!button)return;
      const reason=form.elements.reason.value.trim();
      button.disabled=true;
      try{await api('/context-links',{method:'POST',body:JSON.stringify({kind,id,target_kind:button.dataset.pickKind,target_id:button.dataset.pickId,relation:form.elements.relation.value,reason})});dialog.close();await refresh();}
      catch(err){error.textContent=err.message;button.disabled=false;}
    };
    document.body.append(dialog);dialog.showModal();form.elements.query.focus();void search();
  }
  async function mergeChoice(dialog,form,currentID,otherID){
    const records=await Promise.all([api(`/tasks/${currentID}`),api(`/tasks/${otherID}`)]);
    if(!dialog.isConnected)return;
    const tasks=records.map(x=>x.task);
    if(tasks.some(x=>x.merged_into_id))throw Error('Одна из задач уже объединена. Обновите список.');
    dialog.querySelector('h2').textContent='Объединить дубликаты';
    const status={NEW:'Новая',NEEDS_CONFIRMATION:'Нужно подтвердить',IN_PROGRESS:'В работе',POSSIBLY_COMPLETED:'Возможно выполнена',COMPLETED:'Завершена',CANCELLED:'Отменена'};
    form.innerHTML=`<p>Выберите основную задачу. Её название, описание, статус, приоритет и срок сохранятся. Все связи, первоисточники и напоминания обеих задач будут доступны в ней. Вторая задача останется в архиве с отметкой «Объединена». Внешние задачи не изменятся.</p><fieldset><legend>Основная задача — обязательный выбор</legend>${tasks.map(t=>`<label class="task-merge-choice"><input type="radio" name="primary" value="${e(t.id)}" required><span><strong>${e(t.title)}</strong><span class="muted">${e(status[t.status]||t.status)} · ${e(t.priority)} · ${e(t.due_at?new Date(t.due_at).toLocaleString():'Без срока')}</span><span>${e((t.description||'Описание отсутствует').slice(0,500))}</span></span></label>`).join('')}</fieldset><p role="alert" class="inline-error"></p><div class="actions"><button type="submit" data-merge-submit disabled>Объединить</button><button type="button" data-merge-back>Назад к поиску</button></div>`;
    form.scrollTop=0;
    const submit=form.querySelector('[data-merge-submit]'),close=dialog.querySelector('[data-close]');
    form.onchange=()=>{submit.disabled=!form.elements.primary.value;};
    form.querySelector('[data-merge-back]').onclick=()=>{dialog.close();void picker('task',currentID);};
    let saving=false;
    form.onsubmit=async event=>{
      event.preventDefault();if(saving)return;
      const primaryID=form.elements.primary.value;
      if(!tasks.some(x=>x.id===primaryID))return;
      saving=true;submit.disabled=true;close.disabled=true;
      form.querySelector('[data-merge-back]').disabled=true;
      try{
        const result=await api(`/tasks/${primaryID}/merge`,{method:'POST',body:JSON.stringify({duplicate_id:tasks.find(x=>x.id!==primaryID).id})});
        dialog.close();await refresh(result.task.id);
      }catch(err){form.querySelector('[role=alert]').textContent=err.message;}
      finally{saving=false;submit.disabled=false;close.disabled=false;form.querySelector('[data-merge-back]').disabled=false;}
    };
  }
  function init(options){
    api=options.api;refresh=options.refresh;
    document.addEventListener('click',async event=>{
      const button=event.target.closest('[data-link-add],[data-link-remove],[data-link-confirm],[data-link-more]');if(!button)return;
      const section=button.closest('[data-context-links]') || [...document.querySelectorAll('[data-context-links]')].find(x=>x.dataset.kind===button.dataset.linkKind&&x.dataset.id===button.dataset.linkId);if(!section)return;
      const {kind,id}=section.dataset;button.disabled=true;
      try{
        if(button.hasAttribute('data-link-add')){await picker(kind,id);return;}
        if(button.dataset.linkRemove){await api(`/context-links/${button.dataset.linkRemove}`,{method:'DELETE'});await refresh();return;}
        if(button.dataset.linkConfirm){
          // Resolve the complete link, preserving directed relations from either endpoint.
          let offset=0,row;
          do {const page=await api(`/context-links?${new URLSearchParams({kind,id,offset})}`);row=page.items.find(x=>x.id===button.dataset.linkConfirm);offset=page.next_offset;}while(!row&&offset!=null);
          if(!row)throw Error('Связь изменилась. Обновите карточку.');
          await api('/context-links',{method:'POST',body:JSON.stringify({kind:row.left_kind,id:row.left_id,target_kind:row.right_kind,target_id:row.right_id,relation:row.relation,reason:row.reason})});await refresh();return;
        }
        const page=await api(`/context-links?${new URLSearchParams({kind,id,offset:button.dataset.linkMore})}`);
        if(!section.isConnected)return;
        section.querySelector('[data-link-items]').insertAdjacentHTML('beforeend',items(page.items,kind,id));
        if(page.next_offset==null)button.remove();else button.dataset.linkMore=page.next_offset;
      }catch(err){let box=section.querySelector('[role=alert]');if(!box){box=document.createElement('p');box.className='inline-error';box.setAttribute('role','alert');section.append(box);}box.textContent=err.message;}
      finally{button.disabled=false;}
    });
  }
  window.SecretaryContextLinks={init,html};
})();
