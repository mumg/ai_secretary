(() => {
  'use strict';
  const root=document.querySelector('[data-dictionary]');
  if (!root) return;
  const tr=globalThis.SecretaryI18n?.t || (s=>s);
  const $=id=>document.getElementById(id);
  const element=(tag,text,className)=>{const node=document.createElement(tag);if(text!=null)node.textContent=String(text);if(className)node.className=className;return node;};
  const message=value=>{$('dictionary-message').textContent=value;};
  const button=(text,fn)=>{const b=element('button',tr(text));b.type='button';b.onclick=()=>run(fn,b);return b;};
  async function request(path,method='GET',body) {
    const response=await fetch('/api/v1/terminology'+path,{method,credentials:'same-origin',cache:'no-store',headers:body===undefined?{}:{'Content-Type':'application/json'},...(body===undefined?{}:{body:JSON.stringify(body)})});
    const value=await response.json();if(!response.ok)throw Error(value.detail||`HTTP ${response.status}`);return value;
  }
  async function run(fn,b) {if(b)b.disabled=true;try{const result=await fn();if(typeof result==='string')message(result);}catch(error){message(error.message);}finally{if(b)b.disabled=false;}}
  let total=0,requestVersion=0,saving=null,pageState=null,removing=0;
  const grid=root.querySelector('.dictionary-grid-scroll');
  const dirty=new Map();
  const serialize=values=>(values||[]).join('; ');
  const variants=value=>value.split(/[;\r\n]+/).map(v=>v.trim()).filter(Boolean);
  const markDirty=row=>{
    const changed=row._inputs.some(input=>input.value!==input.dataset.saved);
    if(changed)dirty.set(row.dataset.termId,row);else dirty.delete(row.dataset.termId);
    row.classList.toggle('dictionary-dirty',changed);
    $('dictionary-save').disabled=dirty.size===0||!!saving;
    message(dirty.size?tr('Есть несохранённые изменения'):'');
  };
  function cellInput(row,field,value,label) {
    const input=element('input');input.value=value;input.dataset.saved=value;input.dataset.field=field;
    input.setAttribute('aria-label',tr(label));input.title=value;input.autocomplete='off';
    input.oninput=()=>markDirty(row);
    input.onkeydown=event=>{
      if(event.key==='Escape'){event.preventDefault();input.value=input.dataset.saved;markDirty(row);}
      if(event.key==='Enter'){
        event.preventDefault();const next=row.nextElementSibling?.querySelector(`[data-field="${field}"]`);next?.focus();next?.select();
      }
    };
    row._inputs.push(input);return input;
  }
  async function saveAll() {
    if(saving)return saving;
    if(!dirty.size)return;
    $('dictionary-save').disabled=true;
    const rows=[...dirty.values()];
    for(const row of rows)for(const input of row._inputs)input.readOnly=true;
    saving=(async()=>{
      for(const row of rows) {
        const body={};for(const input of row._inputs)body[input.dataset.field]=input.dataset.field==='canonical'?input.value:variants(input.value);
        const term=await request('/terms/'+row.dataset.termId,'PUT',body);
        for(const input of row._inputs){input.value=input.dataset.field==='canonical'?term.canonical:serialize(term[input.dataset.field]);input.dataset.saved=input.value;input.title=input.value;}
        dirty.delete(row.dataset.termId);row.classList.remove('dictionary-dirty');
      }
      message(tr('Сохранено'));
    })();
    try{await saving;}finally{
      saving=null;for(const row of rows)for(const input of row._inputs)input.readOnly=false;
      $('dictionary-save').disabled=dirty.size===0;
    }
  }
  $('dictionary-save').onclick=()=>run(()=>saveAll());
  root.addEventListener('keydown',event=>{if((event.ctrlKey||event.metaKey)&&event.key.toLowerCase()==='s'){event.preventDefault();run(()=>saveAll());}});
  window.addEventListener('beforeunload',event=>{if(dirty.size){event.preventDefault();event.returnValue='';}});
  function renderTerm(term) {
    const row=element('tr');row.dataset.termId=term.id;row._inputs=[];
    const phrase=element('td'),pronunciations=element('td');
    const name=cellInput(row,'canonical',term.canonical,'Словосочетание');name.maxLength=160;
    if(term.project_name)name.title=term.canonical+' · '+term.project_name;
    const remove=button('Удалить',()=>removeTerm(row));
    remove.className='dictionary-remove';remove.tabIndex=-1;remove.textContent='×';remove.title=tr('Удалить');remove.setAttribute('aria-label',tr('Удалить'));
    const phraseCell=element('div',null,'dictionary-phrase');phraseCell.append(name,remove);phrase.append(phraseCell);
    const readings=element('div',null,'dictionary-readings');
    readings.append(cellInput(row,'generated_pronunciations',serialize(term.generated_pronunciations),'Рассчитанные произношения'),cellInput(row,'user_pronunciations',serialize(term.user_pronunciations),'Пользовательские варианты'));
    pronunciations.append(readings);row.append(phrase,pronunciations);$('dictionary-terms').append(row);
  }
  const current=state=>state===pageState&&state?.version===requestVersion;
  function updateCount(state) {
    $('dictionary-count').textContent=tr('Словосочетаний: {0}').replace('{0}',String(state.count));
    $('dictionary-clear').disabled=total===0;
  }
  function loadPage(state=pageState) {
    if(!current(state)||removing||!state.hasMore)return Promise.resolve();
    if(state.pending)return state.pending;
    grid.setAttribute('aria-busy','true');
    let loaded=false;
    const query=new URLSearchParams({limit:'100',offset:String(state.offset),q:state.query});
    state.pending=(async()=>{
      const page=await request('/terms?'+query);
      if(!current(state))return;
      if(state.replace){$('dictionary-terms').replaceChildren();grid.scrollTop=0;state.replace=false;}
      for(const term of page.items)renderTerm(term);
      state.offset+=page.items.length;state.count=page.total??state.offset;
      state.hasMore=!!page.has_more&&page.items.length>0;
      total=page.total_all??state.count;updateCount(state);loaded=true;
    })().catch(error=>{if(current(state))throw error;}).finally(()=>{
      state.pending=null;
      if(current(state)){grid.setAttribute('aria-busy','false');if(loaded)maybeLoad();}
    });
    return state.pending;
  }
  function maybeLoad() {
    if(!current(pageState)||removing)return;
    if(pageState.replace||(grid.clientHeight>0&&grid.scrollHeight-grid.scrollTop-grid.clientHeight<240))run(()=>loadPage());
  }
  async function refresh() {
    const version=++requestVersion;
    await saveAll();
    if(version!==requestVersion)return;
    pageState={version,query:$('dictionary-query').value.trim(),offset:0,count:0,hasMore:true,replace:true,pending:null};
    await loadPage();
  }
  async function removeTerm(row) {
    // Finish a page fetched at the old offset before excluding a row from that range.
    const state=pageState;removing++;
    try {
      await state?.pending?.catch(()=>{});
      await saveAll();
      for(const input of row._inputs)input.readOnly=true;
      await request('/terms/'+row.dataset.termId+'/exclude','POST');
      if(row.isConnected) {
        const scrollTop=grid.scrollTop;row.remove();grid.scrollTop=scrollTop;
        if(current(state)){state.offset=Math.max(0,state.offset-1);state.count=Math.max(0,state.count-1);updateCount(state);}
      }
    } finally {
      for(const input of row._inputs)input.readOnly=false;
      removing--;maybeLoad();
    }
  }
  grid.addEventListener('scroll',maybeLoad,{passive:true});
  window.addEventListener('resize',maybeLoad);
  if(globalThis.ResizeObserver)new ResizeObserver(maybeLoad).observe(grid);
  let searchTimer;
  $('dictionary-query').oninput=()=>{requestVersion++;grid.setAttribute('aria-busy','false');clearTimeout(searchTimer);searchTimer=setTimeout(()=>run(()=>refresh()),200);};
  $('dictionary-add').onsubmit=event=>{event.preventDefault();const input=event.currentTarget.elements.canonical;run(async()=>{await saveAll();await request('/terms','POST',{canonical:input.value});input.value='';$('dictionary-query').value='';await refresh();},event.currentTarget.querySelector('button'));};
  function download(value,name) {
    const url=URL.createObjectURL(new Blob([JSON.stringify(value,null,2)],{type:'application/json'}));
    const link=element('a');link.href=url;link.download=name;link.click();setTimeout(()=>URL.revokeObjectURL(url),1000);
  }
  $('dictionary-export').onclick=()=>run(async()=>{await saveAll();download(await request('/export'),'dictionary.json');},$('dictionary-export'));
  $('dictionary-import').onclick=()=>{$('dictionary-file').value='';$('dictionary-file').click();};
  $('dictionary-file').onchange=()=>run(async()=>{
    const file=$('dictionary-file').files[0];if(!file)return;
    if(file.size>8*1024*1024)throw Error(tr('Файл словаря превышает 8 МиБ'));
    const contents=JSON.parse(await file.text());await saveAll();
    const result=await request('/import','POST',contents);
    await refresh();return tr('Добавлено: {0}, объединено: {1}').replace('{0}',result.added).replace('{1}',result.merged);
  });
  const clearDialog=$('dictionary-clear-dialog');
  $('dictionary-clear').onclick=()=>{$('dictionary-clear-count').textContent=String(total);clearDialog.showModal();};
  $('dictionary-clear-cancel').onclick=()=>clearDialog.close();
  $('dictionary-clear-confirm').onclick=()=>run(async()=>{if(saving)await saving;await request('/terms','DELETE',{confirm:true});dirty.clear();$('dictionary-save').disabled=true;clearDialog.close();await refresh();},$('dictionary-clear-confirm'));
  async function showTranscript(id) {
    const correction = await request('/transcripts/' + encodeURIComponent(id));
    const container = $('transcript'); container.replaceChildren();
    container.append(button('Пересчитать по текущему словарю', async () => {
      await request('/transcripts/' + id + '/correct', 'POST'); await showTranscript(id);
    }));
    container.append(button('Обработать встречу заново', async () => {
      await request('/transcripts/' + id + '/reanalyze', 'POST'); message('Встреча поставлена в очередь анализа');
    }));
    container.append(element('h3', 'Исходная расшифровка'), element('pre', correction.original_body));
    container.append(element('h3', 'Текст для следующего анализа'), element('pre', correction.effective_body || correction.corrected_body));
    for (const [index, replacement] of (correction.replacements || []).entries()) {
      const row = element('article');
      row.append(element('p', `${replacement.original} → ${replacement.corrected} · термин ${replacement.term_id} · оценка совпадения правила ${replacement.confidence} (без аудио)`));
      row.append(button('Верно', async () => { await request('/transcripts/' + id + '/feedback', 'POST',
        { correction_id: correction.id, replacement_index: index, accepted: true }); await showTranscript(id); }));
      row.append(button('Неверно', async () => { await request('/transcripts/' + id + '/feedback', 'POST',
        { correction_id: correction.id, replacement_index: index, accepted: false }); await showTranscript(id); }));
      container.append(row);
    }
    for (const fragment of correction.ambiguous || []) container.append(element('p',
      `Без замены: ${fragment.original} · возможный термин ${fragment.candidate || 'не определён'} · ${fragment.reason}`));
  }
  if($('transcript-form')) {
    $('transcript-form').onsubmit=event=>{event.preventDefault();run(()=>showTranscript(event.currentTarget.elements.id.value.trim()));};
    const transcript=new URLSearchParams(location.search).get('transcript');
    if(transcript&&/^[0-9a-fA-F-]{36}$/.test(transcript)) {
      $('transcript-section').hidden=false;$('transcript-form').elements.id.value=transcript;run(()=>showTranscript(transcript));
    }
  }
  run(()=>refresh());
})();
