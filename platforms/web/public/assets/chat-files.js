(() => {
  'use strict';
  const t=(...args)=>globalThis.SecretaryI18n?.t(...args)||args[0];
  window.SecretaryChatFiles={create({pane,list,button,input,getKey,upload,onError}) {
    const drafts=new Map();let depth=0,busy=false;
    const extensions=new Set([".docx",".xlsx",".pptx",".pdf",".txt",".md",".csv",".yaml",".yml",".json",".png",".jpg",".jpeg"]);
    window.SecretaryPluginEditors?.formats.then(items=>{for(const ext of items)extensions.add(ext);input.accept=[...extensions].join(",");});
    const key=()=>getKey(), items=(id=key())=>drafts.get(id)||[];
    function render() {
      pane.dataset.fileDraftKey=key();list.replaceChildren();
      for(const item of items()) {
        const chip=document.createElement('span');chip.className='chat-file-chip';
        const name=document.createElement('span');name.textContent=item.filename;chip.append(name);
        const remove=document.createElement('button');remove.type='button';remove.textContent='×';remove.disabled=busy;
        remove.setAttribute('aria-label',t('Убрать файл {0}',item.filename));
        remove.onclick=()=>{drafts.set(key(),items().filter(row=>row!==item));if(item.token)window.SecretaryDesktopFiles?.forget?.(item.token);render();};
        chip.append(remove);list.append(chip);
      }
      button.disabled=busy;input.disabled=busy;
    }
    function add(files,id=key()) {
      const rows=files.map(file=>file.token?file:{file,filename:file.name,size_bytes:file.size});
      if(items(id).length+rows.length>10 || rows.some(row=>!row.size_bytes||row.size_bytes>2*1024*1024*1024||!extensions.has("."+row.filename.split(".").pop().toLowerCase()))) {
        for(const row of rows)if(row.token)window.SecretaryDesktopFiles?.forget?.(row.token);
        onError(t('Прикрепите до 10 файлов: DOCX, XLSX, PPTX, PDF, TXT, Markdown, CSV, YAML, JSON, PNG или JPEG. До 2 ГБ на файл.'));return;
      }
      drafts.set(id,[...items(id),...rows]);render();
    }
    button.onclick=async()=>{
      if(busy)return;const id=key();
      if(window.SecretaryDesktopFiles?.choose) {
        try {const result=await window.SecretaryDesktopFiles.choose();if(result.error)throw Error();add(result.files||[],id);}
        catch {onError(t('Не удалось выбрать файлы. Проверьте формат, размер и доступ к файлу.'));}
      } else input.click();
    };
    input.onchange=()=>{add(Array.from(input.files||[]));input.value='';};
    const fileDrag=event=>Array.from(event.dataTransfer?.types||[]).includes('Files');
    pane.addEventListener('dragenter',event=>{if(!fileDrag(event))return;event.preventDefault();if(!busy){depth++;pane.classList.add('chat-file-hover');}});
    pane.addEventListener('dragover',event=>{if(!fileDrag(event))return;event.preventDefault();event.dataTransfer.dropEffect=busy?'none':'copy';});
    pane.addEventListener('dragleave',event=>{if(!fileDrag(event))return;if(--depth<=0){depth=0;pane.classList.remove('chat-file-hover');}});
    pane.addEventListener('drop',event=>{depth=0;pane.classList.remove('chat-file-hover');if(!fileDrag(event))return;event.preventDefault();if(!busy)add(Array.from(event.dataTransfer.files||[]));});
    window.addEventListener('message',event=>{
      if(event.source!==window||event.origin!==location.origin||event.data?.channel!=='secretary-chat-files')return;
      depth=0;pane.classList.remove('chat-file-hover');if(busy)return;
      if(event.data.error)onError(t('Не удалось выбрать файлы. Проверьте формат, размер и доступ к файлу.'));
      else add(event.data.files||[],event.data.draftKey||key());
    });
    // A dropped document outside the composer must never replace the app page.
    for(const name of ['dragover','drop'])document.addEventListener(name,event=>{if(fileDrag(event))event.preventDefault();});
    return {render,add,items,move(from,to){if(from!==to){drafts.set(to,items(from));drafts.delete(from);}render();},
      setBusy(value){busy=value;render();},
      async collect(session,id=key()) {
        const result=[];
        for(const item of items(id)) {
          if(!item.saved||item.session!==session) {
            if(!item.token&&window.SecretaryDesktopFiles?.attach)throw Error(t('Не удалось прикрепить файл. Проверьте доступ к нему и повторите отправку.'));
            item.saved=item.token?await window.SecretaryDesktopFiles.attach(item.token,session):await upload(session,item.file);
            if(!item.saved?.id||item.saved.error)throw Error(t('Не удалось прикрепить файл. Проверьте доступ к нему и повторите отправку.'));
            item.session=session;
          }
          result.push(item.saved.id);
        }
        return result;
      },clear(id){for(const item of items(id))if(item.token)window.SecretaryDesktopFiles?.forget?.(item.token);drafts.delete(id);render();}};
  }};
})();
